package room

import (
	"errors"
	"golang.org/x/crypto/bcrypt"
	"pokerbay/internal/config"
	"time"
)

type Person struct {
	Name, Status               string
	Seat, Stack, Paid, Request int
	Online, Away               bool
}
type Info struct {
	Devices                                        []DeviceInfo
	Hosted                                         bool
	Name, Invite, Access, Phase, Fault, Management string
	Small, Big, Initial, Min, Max, Number, Version int
	Locked, Paused, Last, Spectate                 bool
	FaultAt, RecoverUntil                          int64
	Players                                        []Person
	Occupied                                       []bool
}

func (r *Room) Info() (v Info) {
	r.sync(func() {
		s := &r.s
		v = Info{Hosted: s.Rules.Management == "manual" && len(r.managers) == 0, Name: s.Rules.Name, Access: s.Rules.Access, Invite: s.Invite, Management: s.Rules.Management, Phase: s.Phase, Small: s.Rules.Small, Big: s.Rules.Big, Initial: s.Rules.Initial, Min: s.Rules.Min, Max: s.Rules.Max, Number: s.Number, Version: s.Version, Locked: s.Locked, Paused: s.Pause > 0, Last: s.Last, Spectate: s.Rules.Spectate, Fault: r.fault, FaultAt: r.faultAt, RecoverUntil: r.recoverUntil}
		v.Devices = s.devices(time.Now().UnixMilli())
		add := func(m member, i int) {
			if m.Key != "" {
				v.Players = append(v.Players, Person{m.Name, m.Status, i, m.Stack, m.Paid, m.Request, m.Online, m.Away})
			}
		}
		for i, m := range s.Seats[:s.Rules.Seats] {
			v.Occupied = append(v.Occupied, !s.available(i))
			add(m, i+1)
		}
		for _, m := range s.Guests {
			add(m, 0)
		}
	})
	return
}
func (s *state) finish() {
	s.Phase = Ended
	s.Due = 0
	s.Invite = ""
	s.Last = false
	s.Pause = 0
	for i := range s.Seats {
		s.Seats[i].Request = 0
		s.Seats[i].Until = 0
	}
	for i := range s.Guests {
		s.Guests[i].Status = ""
		s.Guests[i].Offer = 0
		s.Guests[i].Until = 0
	}
}
func (s *state) shift(delta int64) {
	if s.Due > 0 {
		s.Due += delta
	}
	for i := range s.Seats {
		if s.Seats[i].Until > 0 {
			s.Seats[i].Until += delta
		}
	}
	for i := range s.Guests {
		if s.Guests[i].Until > 0 {
			s.Guests[i].Until += delta
		}
	}
}
func (r *Room) Manage(action, value, password string, rules config.Values) (err error) {
	var hash []byte
	if password != "" {
		hash, err = bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
	}
	r.sync(func() {
		s := r.s.clone()
		now := time.Now()
		if r.fault != "" || r.recoverUntil > 0 {
			err = errors.New("恢复期间暂停管理操作")
			return
		}
		if s.Phase == Ended && action != "new" && action != "spectate" {
			err = ErrInvite
			return
		}
		switch action {
		case "pause":
			if s.Pause == 0 {
				s.Pause = now.UnixMilli()
			}
		case "resume":
			if s.Pause > 0 {
				s.shift(now.UnixMilli() - s.Pause)
				s.Pause = 0
			}
		case "lock":
			s.Locked = !s.Locked
		case "spectate":
			s.Rules.Spectate = !s.Rules.Spectate
			if !s.Rules.Spectate {
				s.Devices = nil
			}
		case "access":
			if value == "password" && len(hash) == 0 {
				err = errors.New("请设置入房密码")
				return
			}
			s.Rules.Access = value
			if err = s.Rules.Validate(); err != nil {
				return
			}
			s.Password = hash
		case "approve", "deny":
			found := false
			for i := range s.Guests {
				g := &s.Guests[i]
				if g.Name != value || g.Status != "pending" {
					continue
				}
				found = true
				if action == "deny" {
					g.Status = "denied"
				} else {
					g.Status = "queue"
					s.reserve(now)
				}
				break
			}
			if !found {
				err = errUnavailable
				return
			}
		case "grant", "reject":
			found := false
			for i := range s.Seats {
				m := &s.Seats[i]
				if m.Name == value && m.Request > 0 {
					found = true
					if action == "grant" {
						m.credit(m.Request)
					}
					m.Request = 0
					s.wait(now)
					break
				}
			}
			if !found {
				err = errUnavailable
				return
			}
		case "end":
			if s.Phase == Playing {
				s.Last = true
			} else {
				s.finish()
			}
		case "new":
			if s.Phase != Ended {
				err = errors.New("请先结束当前场次")
				return
			}
			next := fresh(rules)
			next.Version = s.Version
			if rules.Spectate {
				next.Devices = s.Devices
			}
			if rules.Access == "password" {
				next.Password = s.Password
			}
			s = next
		default:
			err = errors.New("未知管理操作")
			return
		}
		err = r.commit(s, "manage:"+action, nil)
		if err == nil && action == "new" {
			r.online = map[string]int{}
		}
	})
	return
}
func (m *member) credit(amount int) {
	m.Buys = append(m.Buys[:len(m.Buys):len(m.Buys)], amount)
	m.Paid += amount
	m.Stack += amount
	m.Rebuys++
	m.Away = false
	if m.Online {
		m.Until = 0
	}
}

func (r *Room) Manager(id string, online bool) {
	r.sync(func() {
		if online {
			first := len(r.managers) == 0
			r.managers[id] = time.Now().Add(12 * time.Second)
			if first && r.s.Rules.Management == "manual" {
				r.notify()
			}
		} else {
			delete(r.managers, id)
			if len(r.managers) == 0 && r.s.Rules.Management == "manual" {
				r.notify()
			}
		}
	})
}
