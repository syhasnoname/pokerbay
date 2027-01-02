// Package room serializes seat, action and clock changes on one queue.
// It never performs network I/O on that queue.
package room

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"strings"
	"time"

	"pokerbay/internal/config"
	"pokerbay/internal/engine"
	"pokerbay/internal/store"
)

type Room struct {
	onEnd                               func(*store.Snapshot)
	managers                            map[string]time.Time
	frozenAt                            int64
	synced                              map[string]bool
	pending                             *store.Change
	retry                               bool
	quit                                chan struct{}
	db                                  *store.DB
	s                                   state
	jobs                                chan func()
	changed                             chan struct{}
	online                              map[string]int
	fault                               string
	faultAt, recoverUntil, recoverStart int64
	countdown                           bool
	nowTick                             int64

	stopped chan struct{}
}

var ErrStorage = errors.New("存储异常，暂时无法确认操作")
var ErrSession = errors.New("会话无效，请重新加入")
var ErrInvite = errors.New("邀请无效，请联系房主")

func Open(path string) (*Room, error) {
	return OpenWith(path, config.Defaults())
}
func OpenWith(path string, rules config.Values) (*Room, error) {
	db, err := store.Open(path)
	if err != nil {
		return nil, err
	}
	r := &Room{managers: map[string]time.Time{}, quit: make(chan struct{}), online: map[string]int{}, db: db, jobs: make(chan func(), 64), changed: make(chan struct{}), stopped: make(chan struct{})}
	ok, err := db.Load(&r.s)
	if err != nil {
		db.Close()
		return nil, err
	}
	if !ok {
		s := fresh(rules)
		if err = r.commit(s, "open", nil); err != nil {
			db.Close()
			return nil, err
		}
	}
	if r.s.Rules.Seats == 0 {
		r.s.Rules = config.Defaults()
		r.s.Hand.Blind = 10
	}
	if r.s.Session == "" {
		r.s.Session = rand.Text()
		for i, m := range r.s.Seats {
			if m.Name != "" {
				r.s.Seats[i].Paid = r.s.Rules.Initial
				r.s.Seats[i].Bank = int64(r.s.Rules.Bank) * 1000
				r.s.Dealt[i] = m.Key
			}
		}
	}
	if err := r.s.check(db); err != nil {
		db.Close()
		return nil, err
	}
	r.frozenAt = max(r.s.Saved, db.Last())
	if r.frozenAt == 0 {
		r.frozenAt = time.Now().UnixMilli()
	}
	if ok {
		r.buffer(time.Now())
	}
	go r.run()
	return r, nil
}

func (r *Room) Invite() (v string) { r.sync(func() { v = r.s.Invite }); return }

// Close after transports stop.
func (r *Room) Close() error { close(r.quit); <-r.stopped; return r.db.Close() }

func (r *Room) run() {
	defer close(r.stopped)
	clock := time.NewTicker(100 * time.Millisecond)
	defer clock.Stop()
	for {
		select {
		case <-r.quit:
			return
		case job, ok := <-r.jobs:
			if !ok {
				return
			}
			job()
		case now := <-clock.C:
			r.clock(now)
		}
	}
}
func (r *Room) sync(job func()) {
	done := make(chan struct{})
	select {
	case r.jobs <- func() { job(); close(done) }:
	case <-r.stopped:
		return
	}
	select {
	case <-done:
	case <-r.stopped:
	}
}

func (r *Room) commit(next state, event any, receipt *store.Receipt) error {
	if r.fault != "" {
		return ErrStorage
	}
	if !next.balanced() {
		r.freeze(store.ErrLedger)
		return errors.New("筹码核对失败")
	}
	next.Saved = max(r.s.Saved, time.Now().UnixMilli())
	next.Version++
	delta := map[int]int{}
	for i, p := range next.Seats {
		if diff := p.Stack - r.s.Seats[i].Stack; diff != 0 {
			delta[i] = diff
		}
	}
	ended := next.Phase == Ended && r.s.Phase != Ended
	if (next.Phase == Countdown || next.Phase == Result) && next.Prepared == nil && !next.Last {
		p, e := prepare(next.Number + 1)
		if e != nil {
			return e
		}
		next.Prepared = p
	}
	next.playback(ended)
	frame := r.project(&next, -1, Identity{})
	if ended && r.s.Phase == Result {
		frame = r.project(&r.s, -1, Identity{})
		frame.Version = next.Version
		frame.Due = 0
	}
	frame.Now = next.Saved
	logged := entry{Detail: event, Public: frame}
	if ended {
		logged.archive = next.archive("正常散场", [engine.Seats]int{})
	}
	next.journal(&logged, &r.s)
	event = logged
	change := store.Change{Version: next.Version, Due: next.Due, Snapshot: next, Event: event, Delta: delta, Receipt: receipt}
	if err := r.db.Save(change); err != nil {
		r.pending = &change
		r.freeze(err)
		return ErrStorage
	}
	r.frozenAt = next.Saved
	r.publish(next)
	if ended && r.onEnd != nil {
		if image, e := r.db.Snapshot(); e == nil {
			r.onEnd(image)
		}
	}
	return nil
}
func (r *Room) publish(next state) {
	r.s = next
	r.notify()
}
func (r *Room) notify() {
	close(r.changed)
	r.changed = make(chan struct{})
}
func (r *Room) advance(now time.Time) error {
	next := r.s.clone()
	if next.Pause > 0 || r.recoverUntil > 0 || r.fault != "" {
		return nil
	}
	expired := next.expire(now)
	if next.Due == 0 || now.UnixMilli() < next.Due {
		if expired {
			return r.commit(next, "expire", nil)
		}
		return nil
	}
	if (next.Phase == Countdown || next.Phase == Result) && !next.Last && next.Prepared == nil {
		next.Due = now.Add(5 * time.Second).UnixMilli()
		return r.commit(next, "prepare", nil)
	}
	if err := next.tick(now); err != nil {
		return err
	}
	return r.commit(next, struct {
		Timer int64
		Actor int
	}{r.s.Due, r.s.Hand.Actor}, nil)
}

type Join struct {
	Invite, Token, Name, Password string
	Amount                        int
	Avatar                        int
	Seat                          int // 1-based; zero selects the first free seat
}

func key(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

type Command struct {
	ID            string
	Version, Hand int
	Action        string
	Amount        int
}
type Ack struct {
	Pending bool
	ID      string
	Version int
	Error   string
}

func (r *Room) Perform(who Identity, c Command) Ack { return r.perform(-1, who, c) }
func (r *Room) Apply(seat int, c Command) Ack       { return r.perform(seat, Identity{}, c) }
func (r *Room) perform(seat int, who Identity, c Command) Ack {
	ack := Ack{ID: c.ID}
	r.sync(func() {
		if who.id != "" {
			if who.session != r.s.Session {
				ack.Error = ErrSession.Error()
				return
			}
			seat, _ = r.s.find(who.id)
		}
		version, err := r.apply(seat, who.id, c)
		if err != nil {
			ack.Error = err.Error()
			ack.Pending = r.fault != ""
		} else {
			ack.Version = version
		}
	})
	return ack
}

func (r *Room) apply(seat int, id string, c Command) (int, error) {
	if id == "" && seat >= 0 && seat < r.s.Rules.Seats {
		id = r.s.Seats[seat].Key
	}
	if id == "" || len(c.ID) < 1 || len(c.ID) > 80 || r.s.Phase == Ended {
		return 0, ErrSession
	}
	data, _ := json.Marshal(c)
	rec := store.Receipt{Player: r.s.Session + ":" + id, Op: c.ID, Request: data}
	if v, err := r.db.Lookup(rec); v > 0 || err != nil {
		if err != nil && !errors.Is(err, store.ErrConflict) {
			r.freeze(err)
			return 0, ErrStorage
		}
		return v, err
	}
	if r.s.Phase == Ended || r.s.Pause > 0 || r.fault != "" || r.recoverUntil > 0 {
		return 0, errors.New("牌局已暂停")
	}
	now := time.Now()
	if err := r.advance(now); err != nil {
		return 0, err
	}
	s := r.s.clone()
	seat, m := s.find(id)
	if m == nil {
		return 0, ErrSession
	}
	// Other seats can ready concurrently against the same lobby snapshot.
	// Never allow an old cancellation to override a later choice at this seat.
	ready := seat >= 0 && (c.Action == "ready" || c.Action == "cancel")
	minVersion := s.Version
	if ready {
		minVersion = s.Seats[seat].ReadyVersion
	}
	if c.Hand != s.Number || c.Version < minVersion || c.Version > s.Version {
		return 0, errors.New("牌桌已更新，请确认后再行动")
	}
	if seat < 0 {
		if err := s.guestAction(id, c, now); err != nil {
			return 0, err
		}
	} else if strings.HasPrefix(c.Action, "chat:") {
		if err := s.say(m, strings.TrimPrefix(c.Action, "chat:"), now); err != nil {
			return 0, err
		}
	} else if ready {
		if s.Number != 0 || (s.Phase != Lobby && s.Phase != Countdown) || c.Amount != 0 || s.Seats[seat].Stack == 0 {
			return 0, engine.ErrAction
		}
		s.Seats[seat].Ready = c.Action == "ready"
		s.Seats[seat].ReadyVersion = s.Version + 1
		s.wait(now)
	} else if err := s.action(seat, c, now); err != nil {
		return 0, err
	}
	err := r.commit(s, struct {
		Seat    int
		Command Command
	}{seat, c}, &rec)
	return r.s.Version, err
}
