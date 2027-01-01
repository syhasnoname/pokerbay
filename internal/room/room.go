// Package room serializes seat, action and clock changes on one queue.
// It never performs network I/O on that queue.
package room

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"pokerbay/internal/config"
	"pokerbay/internal/engine"
	"pokerbay/internal/store"
)

type Room struct {
	db      *store.DB
	s       state
	jobs    chan func()
	changed chan struct{}
	invite  string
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
	r := &Room{db: db, jobs: make(chan func(), 64), changed: make(chan struct{}), stopped: make(chan struct{})}
	ok, err := db.Load(&r.s)
	if err != nil {
		db.Close()
		return nil, err
	}
	if !ok {
		s := state{Rules: rules, Invite: rand.Text(), Phase: Lobby, Hand: engine.Hand{Dealer: -1, Actor: -1}}
		if err = r.commit(s, "open", nil); err != nil {
			db.Close()
			return nil, err
		}
	}
	if r.s.Rules.Seats == 0 {
		r.s.Rules = config.Defaults()
		r.s.Hand.Blind = 10
	}
	r.invite = r.s.Invite
	go r.run()
	return r, nil
}

func (r *Room) Invite() string { return r.invite }

// Close after transports stop.
func (r *Room) Close() error { close(r.jobs); <-r.stopped; return r.db.Close() }

func (r *Room) run() {
	defer close(r.stopped)
	clock := time.NewTicker(100 * time.Millisecond)
	defer clock.Stop()
	for {
		select {
		case job, ok := <-r.jobs:
			if !ok {
				return
			}
			job()
		case now := <-clock.C:
			if r.s.Due > 0 && now.UnixMilli() >= r.s.Due {
				r.advance(now)
			}
		}
	}
}
func (r *Room) sync(job func()) {
	done := make(chan struct{})
	r.jobs <- func() { job(); close(done) }
	<-done
}

func (r *Room) commit(next state, event any, receipt *store.Receipt) error {
	if !next.balanced() {
		return errors.New("筹码核对失败")
	}
	next.Version++
	delta := map[int]int{}
	for i, p := range next.Seats {
		if diff := p.Stack - r.s.Seats[i].Stack; diff != 0 {
			delta[i] = diff
		}
	}
	err := r.db.Save(store.Change{Version: next.Version, Due: next.Due, Snapshot: next, Event: event, Delta: delta, Receipt: receipt})
	if err != nil {
		log.Print("commit: ", err)
		// A commit may have succeeded despite the error. Reload before any retry.
		var saved state
		if ok, e := r.db.Load(&saved); e == nil && ok && saved.Version > r.s.Version {
			r.publish(saved)
		}
		return ErrStorage
	}
	r.publish(next)
	return nil
}
func (r *Room) publish(next state) {
	r.s = next
	close(r.changed)
	r.changed = make(chan struct{})
}
func (r *Room) advance(now time.Time) error {
	next := r.s
	if next.Due == 0 || now.UnixMilli() < next.Due {
		return nil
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
	Invite, Token, Name string
	Avatar              int
	Seat                int // 1-based; zero selects the first free seat
}

func key(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func (r *Room) Join(j Join) (seat int, err error) {
	if j.Invite != r.invite {
		return -1, ErrInvite
	}
	if b, e := hex.DecodeString(j.Token); e != nil || len(b) != 32 {
		return -1, ErrSession
	}
	j.Name = strings.TrimSpace(j.Name)
	r.sync(func() {
		s := r.s
		seat = -1
		for i, m := range s.Seats {
			if m.Key == key(j.Token) {
				seat = i
				return
			}
			if i < s.Rules.Seats && m.Key == "" && seat < 0 && (j.Seat == 0 || j.Seat == i+1) {
				seat = i
			}
		}
		if j.Name == "" {
			err = ErrSession
			return
		}
		if utf8.RuneCountInString(j.Name) > 12 || strings.IndexFunc(j.Name, unicode.IsControl) >= 0 || j.Avatar < 0 || j.Avatar >= 10 {
			err = errors.New("请填写 1–12 字昵称并选择头像")
			return
		}
		for _, m := range s.Seats {
			if strings.EqualFold(m.Name, j.Name) {
				err = errors.New("昵称已被使用，请换一个")
				return
			}
		}
		if seat < 0 {
			err = errors.New("没有可用座位，请重新选择")
			return
		}
		s.Seats[seat] = member{Name: j.Name, Key: key(j.Token), Avatar: j.Avatar, Stack: s.Rules.Initial, Ready: s.Number > 0, ReadyVersion: s.Version + 1}
		s.wait(time.Now())
		err = r.commit(s, struct {
			Join int
			Name string
		}{seat, j.Name}, nil)
	})
	return
}

type Command struct {
	ID            string
	Version, Hand int
	Action        string
	Amount        int
}
type Ack struct {
	ID      string
	Version int
	Error   string
}

func (r *Room) Apply(seat int, c Command) Ack {
	ack := Ack{ID: c.ID}
	r.sync(func() {
		version, err := r.apply(seat, c)
		if err != nil {
			ack.Error = err.Error()
		} else {
			ack.Version = version
		}
	})
	return ack
}

func (r *Room) apply(seat int, c Command) (int, error) {
	if seat < 0 || seat >= r.s.Rules.Seats || r.s.Seats[seat].Key == "" || len(c.ID) < 1 || len(c.ID) > 80 {
		return 0, ErrSession
	}
	data, _ := json.Marshal(c)
	rec := store.Receipt{Player: r.s.Seats[seat].Key, Op: c.ID, Request: data}
	if v, err := r.db.Lookup(rec); v > 0 || err != nil {
		return v, err
	}
	now := time.Now()
	if err := r.advance(now); err != nil {
		return 0, err
	}
	s := r.s
	// Other seats can ready concurrently against the same lobby snapshot.
	// Never allow an old cancellation to override a later choice at this seat.
	ready := c.Action == "ready" || c.Action == "cancel"
	minVersion := s.Version
	if ready {
		minVersion = s.Seats[seat].ReadyVersion
	}
	if c.Hand != s.Number || c.Version < minVersion || c.Version > s.Version {
		return 0, errors.New("牌桌已更新，请确认后再行动")
	}
	if ready {
		if s.Number != 0 || (s.Phase != Lobby && s.Phase != Countdown) || c.Amount != 0 || s.Seats[seat].Stack == 0 {
			return 0, engine.ErrAction
		}
		s.Seats[seat].Ready = c.Action == "ready"
		s.Seats[seat].ReadyVersion = s.Version + 1
		s.wait(now)
	} else {
		if s.Phase != Playing {
			return 0, engine.ErrAction
		}
		if err := s.Hand.Act(seat, c.Action, c.Amount); err != nil {
			return 0, err
		}
		if err := s.progress(now); err != nil {
			return 0, err
		}
	}
	err := r.commit(s, struct {
		Seat    int
		Command Command
	}{seat, c}, &rec)
	return r.s.Version, err
}
