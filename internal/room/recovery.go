package room

import (
	"errors"
	"pokerbay/internal/store"
	"time"
)

func (s *state) check(d *store.DB) error {
	if !s.balanced() || s.Rules.Validate() != nil {
		return store.ErrLedger
	}
	stacks := make([]int, len(s.Seats))
	for i, m := range s.Seats {
		stacks[i] = m.Stack
	}
	return d.Check(s.Version, stacks)
}
func (r *Room) freeze(err error) {
	r.fault, r.retry = store.Fault(err)
	if r.faultAt == 0 {
		r.faultAt = time.Now().UnixMilli()
	}
	r.notify()
}
func (r *Room) repair(now time.Time) error {
	var saved state
	ok, err := r.db.Load(&saved)
	if err != nil {
		return err
	}
	if !ok || saved.Version < r.s.Version {
		return store.ErrLedger
	}
	if err = saved.check(r.db); err != nil {
		return err
	}
	if c := r.pending; c != nil {
		if saved.Version == c.Version-1 {
			if err = r.db.Save(*c); err != nil {
				return err
			}
			saved = c.Snapshot.(state)
		} else if saved.Version != c.Version {
			return store.ErrLedger
		}
		if c.Receipt != nil {
			v, e := r.db.Lookup(*c.Receipt)
			if e != nil || v != c.Version {
				return store.ErrLedger
			}
		}
	}
	if err = r.db.Beat(now.UnixMilli()); err != nil {
		return err
	}
	r.s = saved
	r.pending = nil
	r.fault = ""
	r.faultAt = 0
	r.buffer(now)
	r.notify()
	return nil
}
func (r *Room) Recheck() (err error) {
	r.sync(func() {
		if r.fault == "" {
			err = errors.New("当前无需复核")
			return
		}
		err = r.repair(time.Now())
		if err != nil {
			r.freeze(err)
			err = ErrStorage
		}
	})
	return
}
func (r *Room) buffer(now time.Time) {
	if r.s.Phase == Ended {
		return
	}
	if r.s.Due == 0 && len(r.s.Guests) == 0 {
		occupied := false
		for _, m := range r.s.Seats {
			if m.Key != "" {
				occupied = true
			}
		}
		if !occupied {
			return
		}
	}
	r.recoverStart = now.UnixMilli()
	r.recoverUntil = r.recoverStart + 30000
	r.synced = map[string]bool{}
	r.countdown = false
	r.shorten(now)
}
func (r *Room) Synced(who Identity) {
	r.sync(func() {
		if r.recoverUntil > 0 && who.session == r.s.Session {
			r.synced[who.id] = true
			r.shorten(time.Now())
		}
	})
}
func (r *Room) shorten(now time.Time) {
	if r.countdown {
		return
	}
	for _, m := range r.s.Seats {
		if m.Online && !m.Away && !r.synced[m.Key] {
			return
		}
	}
	r.countdown = true
	r.recoverUntil = min(r.recoverUntil, now.UnixMilli()+3000)
	r.notify()
}
func (r *Room) resume(now time.Time) {
	s := r.s.clone()
	if s.Pause == 0 {
		s.shift(max(0, now.UnixMilli()-r.frozenAt))
	}
	for i := range s.Seats {
		m := &s.Seats[i]
		if m.Key == "" {
			continue
		}
		online := r.online[m.Key] > 0
		if m.Online != online {
			when := now
			if s.Pause > 0 {
				when = time.UnixMilli(s.Pause)
			}
			s.presence(i, m, online, when)
		}
	}
	for i := range s.Guests {
		s.Guests[i].Online = r.online[s.Guests[i].Key] > 0
	}
	r.recoverUntil = 0
	r.commit(s, "recovered", nil)
}
func (r *Room) clock(now time.Time) {
	for id, due := range r.managers {
		if now.After(due) {
			delete(r.managers, id)
			r.notify()
		}
	}
	ms := now.UnixMilli()
	if r.fault != "" {
		if r.retry && ms >= r.nowTick {
			r.nowTick = ms + 2000
			if err := r.repair(now); err != nil {
				r.freeze(err)
			}
		}
		return
	}
	if r.recoverUntil != 0 {
		if ms >= r.recoverUntil {
			r.resume(now)
		}
		return
	}
	if r.s.Phase == Ended {
		return
	}
	if ms >= r.nowTick {
		r.nowTick = ms + 1000
		if err := r.db.Beat(ms); err != nil {
			r.freeze(err)
			return
		}
		r.frozenAt = ms
	}
	r.advance(now)
}
