package room

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"pokerbay/internal/config"
	"pokerbay/internal/engine"
	"pokerbay/internal/store"
	"time"
)

type Summary struct {
	Buys                                []int
	Duration                            int64
	Name, Reason                        string
	Hands, Stack, Paid, Refund, Version int
}
type archive struct {
	Begin   int
	Records map[string]Summary
}
type Preview struct{ Settled, Unfinished, Version int }

func (s *state) archive(reason string, refund [engine.Seats]int) archive {
	a := archive{Begin: s.Start, Records: map[string]Summary{}}
	add := func(m member, n int) {
		if m.Paid == 0 {
			return
		}
		duration := m.Played
		if m.Joined > 0 {
			duration += max(0, s.Saved-m.Joined)
		}
		a.Records[m.Key] = Summary{m.Buys, duration, m.Name, reason, m.Hands, m.Stack, m.Paid, n, s.Version}
	}
	for i, m := range s.Seats {
		add(m, refund[i])
	}
	for _, m := range s.Guests {
		add(m, 0)
	}
	return a
}
func (r *Room) Record(token string) ([]Summary, error) {
	var out []Summary
	id := key(token)
	snapshot, err := r.db.Snapshot()
	if err != nil {
		return nil, err
	}
	defer snapshot.Close()
	err = snapshot.Walk(func(b store.Image) error {
		for _, e := range b.Events {
			var a archive
			if json.Unmarshal(e, &a) == nil {
				if rec, ok := a.Records[id]; ok {
					out = append(out, rec)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, ErrSession
	}
	return out, nil
}

func (r *Room) Capture() (store.Image, error)      { return r.db.Image() }
func (r *Room) Snapshot() (*store.Snapshot, error) { return r.db.Snapshot() }
func (r *Room) OnEnd(fn func(*store.Snapshot))     { r.sync(func() { r.onEnd = fn }) }

// Verify an isolated copy before allowing the administrator to confirm cutover.
func inspect(b store.Image) (state, Preview, error) {
	var s state
	var p Preview
	if json.Unmarshal(b.State, &s) != nil || s.Version != len(b.Events) || s.Due != b.Due {
		return s, p, store.ErrLedger
	}
	if s.Rules.Seats == 0 {
		s.Rules = config.Defaults()
		for i, m := range s.Seats {
			if m.Key != "" {
				s.Seats[i].Paid = s.Rules.Initial
			}
		}
	}
	if s.Rules.Validate() != nil || !s.balanced() {
		return s, p, store.ErrLedger
	}
	var sums [engine.Seats]int
	for _, e := range b.Ledger {
		if e.Seat < 0 || e.Seat >= engine.Seats || e.Version < 1 || e.Version > s.Version {
			return s, p, store.ErrLedger
		}
		sums[e.Seat] += e.Delta
	}
	for i, m := range s.Seats {
		if sums[i] != m.Stack || m.Stack < 0 || m.Paid < 0 {
			return s, p, store.ErrLedger
		}
		if s.Phase == Playing {
			x := s.Hand.Players[i]
			if x.Total < 0 || x.Total > 0 && (!x.In || m.Key == "") || x.In && x.Stack != m.Stack {
				return s, p, store.ErrLedger
			}
		}
	}
	for _, e := range b.Receipts {
		if e.Version < 1 || e.Version > s.Version || !json.Valid(e.Request) {
			return s, p, store.ErrLedger
		}
	}
	p.Settled = s.Number
	p.Version = s.Version
	if s.Phase == Playing {
		p.Unfinished = s.Number
		p.Settled--
	}
	return s, p, nil
}
func Inspect(b store.Image) (Preview, error) { _, p, e := inspect(b); return p, e }
func (r *Room) Restore(b store.Image, expected int) (err error) {
	s, p, err := inspect(b)
	if err != nil {
		return err
	}
	var refund [engine.Seats]int
	if s.Phase != Ended {
		if p.Unfinished > 0 {
			for i, x := range s.Hand.Players {
				s.Seats[i].Stack += x.Total
				refund[i] = x.Total
				if x.Total > 0 {
					b.Ledger = append(b.Ledger, store.Entry{Version: s.Version + 1, Seat: i, Delta: x.Total})
				}
			}
			s.Number = p.Settled
		}
		detail, _ := json.Marshal(s.archive("恢复中断", refund))
		b.Events = append(b.Events, detail)
		s.Version++
	}
	s.finish()
	s.Devices = nil
	s.Hand = engine.Hand{Actor: -1, Dealer: -1}
	s.Hole = [engine.Seats][2]engine.Card{}
	s.Board = [5]engine.Card{}
	s.Session = rand.Text()
	s.Password = nil
	s.Locked = false
	for i := range s.Seats {
		s.Seats[i].Online = false
	}
	b.Due = 0
	s.Saved = time.Now().UnixMilli()
	b.State, err = json.Marshal(s)
	if err != nil {
		return err
	}
	if _, _, err = inspect(b); err != nil {
		return err
	}
	r.sync(func() {
		if r.s.Version != expected || r.s.Phase != Ended && r.s.Pause == 0 {
			err = errors.New("当前房间已变化，请暂停后重新预览")
			return
		}
		if err = r.db.Replace(b); err != nil {
			return
		}
		r.pending = nil
		r.fault = ""
		r.faultAt = 0
		r.recoverUntil = 0
		r.online = map[string]int{}
		r.managers = map[string]time.Time{}
		r.publish(s)
	})
	return
}
