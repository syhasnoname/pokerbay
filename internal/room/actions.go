package room

import (
	"errors"
	"pokerbay/internal/engine"
	"slices"
	"strings"
	"time"
)

func (s *state) guestAction(id string, c Command, now time.Time) error {
	for i, g := range s.Guests {
		if g.Key != id {
			continue
		}
		if g.Status == "pending" || g.Status == "denied" || s.Locked {
			return errUnavailable
		}
		switch c.Action {
		case "queue":
			if g.Status != "idle" {
				return errUnavailable
			}
			g.Status = "queue"
			s.Guests = append(slices.Delete(s.Guests, i, i+1), g)
		case "withdraw":
			g.Status = "idle"
			g.Until = 0
			g.Offer = 0
			s.Guests[i] = g
		case "accept":
			if g.Offer == 0 || g.Until <= now.UnixMilli() {
				return errUnavailable
			}
			if err := s.seat(g, g.Offer-1, c.Amount, now); err != nil {
				return err
			}
			s.Guests = slices.Delete(s.Guests, i, i+1)
		default:
			return engine.ErrAction
		}
		s.reserve(now)
		return nil
	}
	return ErrSession
}
func (s *state) rebuy(i, amount int, now time.Time) error {
	m := &s.Seats[i]
	v := s.Rules
	if !v.Rebuy || m.Stack != 0 || m.Request != 0 || amount < v.Min || amount > v.Max || (v.Limit != -1 && m.Rebuys >= v.Limit) || m.Paid+amount > 100000000 || s.Last || s.Phase == Playing && s.Hand.Players[i].In {
		return errors.New("当前无法补充或金额超出范围")
	}
	if v.Approval {
		m.Request = amount
	} else {
		m.credit(amount)
		s.wait(now)
	}
	return nil
}
func (s *state) action(i int, c Command, now time.Time) error {
	m := &s.Seats[i]
	playing := s.Phase == Playing && s.Hand.Players[i].In
	switch c.Action {
	case "show":
		if s.Phase != Result || !s.Hand.Players[i].In || m.Key != s.Dealt[i] || c.Amount < 1 || c.Amount > 3 {
			return engine.ErrAction
		}
		s.Revealed[i] |= c.Amount
		s.note(i, "show", c.Amount)
	case "rebuy":
		return s.rebuy(i, c.Amount, now)
	case "auto":
		if c.Amount != 0 && (c.Amount < s.Rules.Min || c.Amount > s.Rules.Max) {
			return engine.ErrAction
		}
		m.Auto = c.Amount
	case "back":
		if m.Stack == 0 {
			return engine.ErrAction
		}
		m.Away = false
		m.Until = 0
		m.Timeouts = 0
		m.Next = ""
		s.wait(now)
	case "away", "leave", "stay":
		if playing {
			m.Next = c.Action
			if c.Action == "stay" {
				m.Next = ""
			}
		} else if c.Action == "leave" {
			s.stand(i, now)
		} else if c.Action == "away" && !m.Away {
			m.Away = true
			m.Until = now.Add(hold).UnixMilli()
			s.wait(now)
		}
	case "move":
		if s.Phase == Playing || !s.available(c.Amount-1) {
			return errUnavailable
		}
		s.Seats[c.Amount-1] = *m
		*m = member{}
		s.reserve(now)
	case "pre:fold", "pre:check", "pre:check-fold", "pre:call", "pre:any", "pre:cancel":
		p := s.Hand.Players[i]
		if !playing || !p.Live() || p.Stack == 0 || s.Hand.Actor < 0 || s.Hand.Actor == i {
			return engine.ErrAction
		}
		m.Pre = strings.TrimPrefix(c.Action, "pre:")
		if m.Pre == "cancel" {
			m.Pre = ""
		}
		m.PreAmount = min(p.Stack, s.Hand.Current-p.Bet)
	default:
		if s.Phase != Playing {
			return engine.ErrAction
		}
		if err := s.Hand.Act(i, c.Action, c.Amount); err != nil {
			return err
		}
		s.note(i, c.Action, c.Amount)
		s.spend(i, now)
		m.Timeouts = 0
		return s.progress(now)
	}
	return nil
}
func (s *state) spend(i int, now time.Time) {
	if s.Rules.Timer {
		m := &s.Seats[i]
		m.Bank = max(0, min(m.Bank, s.Due-now.UnixMilli()))
	}
}
func (s *state) turn(now time.Time) error {
	i := s.Hand.Actor
	m := &s.Seats[i]
	for j, p := range s.Hand.Players {
		if s.Seats[j].Pre == "call" && min(p.Stack, s.Hand.Current-p.Bet) != s.Seats[j].PreAmount {
			s.Seats[j].Pre = ""
		}
	}
	pre := m.Pre
	m.Pre = ""
	call := s.Hand.Legal().Call
	action := ""
	switch pre {
	case "fold":
		action = "fold"
	case "check":
		if call == 0 {
			action = "check"
		}
	case "check-fold":
		action = "fold"
		if call == 0 {
			action = "check"
		}
	case "call", "any":
		action = "call"
		if call == 0 {
			action = "check"
		}
	}
	if action != "" {
		amount := 0
		if action == "call" {
			amount = call
		}
		s.note(i, action, amount)
		if err := s.Hand.Act(i, action, amount); err != nil {
			return err
		}
		m.Timeouts = 0
		return s.progress(now)
	}
	s.Offline = int64(s.Rules.Disconnect) * 1000
	s.Due = 0
	if s.Rules.Timer {
		s.Due = now.UnixMilli() + int64(s.Rules.Seconds)*1000 + m.Bank
	} else if !m.Online {
		s.Due = now.UnixMilli() + s.Offline
	}
	return nil
}

func (s *state) afterHand(now time.Time) {
	for i, p := range s.Hand.Players {
		if !p.In {
			continue
		}
		m := &s.Seats[i]
		m.Hands++
		m.Pre = ""
		if m.Hands%s.Rules.Every == 0 {
			m.Bank = min(int64(s.Rules.Cap)*1000, m.Bank+int64(s.Rules.Refill)*1000)
		}
		if s.Last {
			continue
		}
		if m.Next == "leave" {
			s.stand(i, now)
			continue
		}
		if m.Next == "away" || m.Stack == 0 {
			m.Away = true
			if m.Until == 0 {
				m.Until = now.Add(hold).UnixMilli()
			}
		}
		m.Next = ""
		if m.Stack == 0 && m.Auto > 0 {
			s.rebuy(i, m.Auto, now)
		}
	}
}
func (s *state) expire(now time.Time) bool {
	changed := false
	for i := range s.Guests {
		g := &s.Guests[i]
		if g.Until > 0 && g.Until <= now.UnixMilli() {
			g.Status = "idle"
			g.Offer = 0
			g.Until = 0
			changed = true
		}
	}
	for i, m := range s.Seats {
		if m.Until > 0 && m.Until <= now.UnixMilli() {
			if s.Phase == Playing && s.Hand.Players[i].In {
				s.Seats[i].Next = "leave"
				s.Seats[i].Until = 0
			} else {
				s.stand(i, now)
			}
			changed = true
		}
	}
	if changed {
		s.reserve(now)
	}
	return changed
}
