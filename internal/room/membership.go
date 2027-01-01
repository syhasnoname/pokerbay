package room

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"pokerbay/internal/config"
	"pokerbay/internal/engine"
)

const Ended = "ended"
const hold = 10 * time.Minute

var errUnavailable = errors.New("座位已变化，请重新选择")

func fresh(rules config.Values) state {
	return state{Session: rand.Text(), Rules: rules, Invite: rand.Text(), Phase: Lobby, Hand: engine.Hand{Dealer: -1, Actor: -1}}
}
func (s state) clone() state {
	s.trace = nil
	s.Devices = slices.Clone(s.Devices)
	s.Messages = slices.Clone(s.Messages)
	s.Guests = slices.Clone(s.Guests)
	return s
}
func (s *state) find(id string) (int, *member) {
	if id != "" {
		for i := range s.Seats {
			if s.Seats[i].Key == id {
				return i, &s.Seats[i]
			}
		}
		for i := range s.Guests {
			if s.Guests[i].Key == id {
				return -1, &s.Guests[i]
			}
		}
	}
	return -1, nil
}

func (s *state) available(i int) bool {
	if i < 0 || i >= s.Rules.Seats || s.Seats[i].Key != "" {
		return false
	}
	for _, g := range s.Guests {
		if g.Offer == i+1 {
			return false
		}
	}
	return true
}
func (s *state) free() int {
	for i := 0; i < s.Rules.Seats; i++ {
		if s.available(i) {
			return i
		}
	}
	return -1
}
func (s *state) reserve(now time.Time) {
	for i := range s.Guests {
		g := &s.Guests[i]
		if g.Status != "queue" || g.Offer != 0 {
			continue
		}
		j := s.free()
		if j < 0 {
			return
		}
		g.Offer = j + 1
		g.Until = now.Add(time.Duration(s.Rules.Offer) * time.Second).UnixMilli()
	}
}
func (s *state) seat(m member, i, amount int, now time.Time) error {
	if i < 0 || i >= s.Rules.Seats || s.Seats[i].Key != "" || m.Offer != i+1 && !s.available(i) {
		return errUnavailable
	}
	if m.Paid == 0 {
		if amount == 0 {
			amount = s.Rules.Initial
		}
		if amount < s.Rules.Min || amount > s.Rules.Max {
			return errors.New("带入超出范围")
		}
		m.Buys = []int{amount}
		m.Paid = amount
		m.Stack = amount
		m.Bank = int64(s.Rules.Bank) * 1000
	}
	m.Joined = now.UnixMilli()
	m.Ready = s.Number > 0
	m.ReadyVersion = s.Version + 1
	m.Status = ""
	m.Offer = 0
	m.Until = 0
	m.Away = m.Stack == 0
	if !m.Online || m.Away {
		m.Until = now.Add(hold).UnixMilli()
	}
	s.announce(m.Name, "join", "", now)
	s.Seats[i] = m
	s.wait(now)
	return nil
}

func (s *state) stand(i int, now time.Time) {
	m := s.Seats[i]
	if m.Joined > 0 {
		m.Played += max(0, now.UnixMilli()-m.Joined)
		m.Joined = 0
	}
	m.Next = ""
	m.Pre = ""
	m.Until = 0
	m.Request = 0
	s.announce(m.Name, "leave", "", now)
	m.Status = "idle"
	m.Ready = false
	s.Guests = append(s.Guests, m)
	s.announce(m.Name, "join", "", now)
	s.Seats[i] = member{}
	s.reserve(now)
	s.wait(now)
}

func (s *state) validInvite(invite string) bool {
	return s.Phase != Ended && (invite == s.Invite || (invite == "public" && s.Rules.Access != "invite"))
}
func (r *Room) Join(j Join) (seat int, err error) {
	if b, e := hex.DecodeString(j.Token); e != nil || len(b) != 32 {
		return -1, ErrSession
	}
	j.Name = strings.TrimSpace(j.Name)
	id := key(j.Token)
	r.sync(func() {
		s := r.s.clone()
		seat = -1
		if !s.validInvite(j.Invite) {
			err = ErrInvite
			return
		}
		if i, m := s.find(id); m != nil {
			seat = i
			return
		}
		if j.Name == "" {
			err = ErrSession
			return
		}
		if r.fault != "" || r.recoverUntil > 0 || s.Locked || s.Pause > 0 {
			err = errors.New("房间当前暂停入场")
			return
		}
		if utf8.RuneCountInString(j.Name) > 12 || strings.IndexFunc(j.Name, unicode.IsControl) >= 0 || j.Avatar < 0 || j.Avatar >= 10 {
			err = errors.New("请填写 1–12 字昵称并选择头像")
			return
		}
		if len(s.Guests) >= 256 {
			err = errors.New("房间已满")
			return
		}
		for _, m := range append(s.Seats[:], s.Guests...) {
			if strings.EqualFold(m.Name, j.Name) {
				err = errors.New("昵称已被使用，请换一个")
				return
			}
		}
		if s.Rules.Access == "password" && bcrypt.CompareHashAndPassword(s.Password, []byte(j.Password)) != nil {
			err = errors.New("入房密码不正确")
			return
		}
		now := time.Now()
		m := member{Key: id, Name: j.Name, Avatar: j.Avatar}
		seat = j.Seat - 1
		if j.Seat == 0 {
			seat = s.free()
		}
		if s.Rules.Access == "approval" {
			m.Status = "pending"
			s.Guests = append(s.Guests, m)
			seat = -1
		} else if seat < 0 && j.Seat == 0 {
			m.Status = "queue"
			s.Guests = append(s.Guests, m)
		} else if err = s.seat(m, seat, j.Amount, now); err != nil {
			return
		}
		err = r.commit(s, struct {
			Join int
			Name string
		}{seat, j.Name}, nil)
	})
	return
}

type Identity struct{ id, session string }

func (r *Room) Connect(invite, token string) (who Identity, err error) {
	r.sync(func() {
		id := key(token)
		_, m := r.s.find(id)
		if m == nil || r.s.Phase == Ended || (invite != r.s.Invite && invite != "public") {
			err = ErrSession
			return
		}
		who = Identity{id, r.s.Session}
		r.online[id]++
		if r.online[id] == 1 {
			r.presence(id, true)
		}
	})
	return
}
func (r *Room) Disconnect(who Identity) {
	r.sync(func() {
		if who.session != r.s.Session {
			return
		}
		r.online[who.id]--
		if r.online[who.id] <= 0 {
			delete(r.online, who.id)
			r.presence(who.id, false)
		}
	})
}
func (r *Room) presence(id string, online bool) {
	if r.s.Phase == Ended {
		return
	}
	if r.recoverUntil > 0 || r.fault != "" {
		r.notify()
		return
	}
	s := r.s.clone()
	i, m := s.find(id)
	if m == nil || m.Online == online {
		return
	}
	now := time.Now()
	if s.Pause > 0 {
		now = time.UnixMilli(s.Pause)
	}
	s.presence(i, m, online, now)
	r.commit(s, "presence", nil)
}
func (s *state) presence(i int, m *member, online bool, now time.Time) {
	m.Online = online
	if i < 0 {
		return
	}
	if online && !m.Away {
		m.Until = 0
	} else if !online && m.Until == 0 {
		m.Until = now.Add(hold).UnixMilli()
	}
	if i == s.Hand.Actor && s.Phase == Playing && !s.Rules.Timer {
		if online && s.Due > 0 {
			s.Offline = max(1, s.Due-now.UnixMilli())
			s.Due = 0
		} else if !online && s.Due == 0 {
			s.Due = now.UnixMilli() + s.Offline
		}
	}
}
