package room

import (
	"errors"

	"time"

	"pokerbay/internal/config"
	"pokerbay/internal/engine"
)

const Size = 6
const buyIn = 1000
const (
	Lobby     = "lobby"
	Countdown = "countdown"
	Playing   = "playing"
	Result    = "result"
)

type member struct {
	Joined, Played                                                 int64
	Buys                                                           []int
	Spoke                                                          int64
	Status, Next, Pre                                              string
	Paid, Rebuys, Hands, Timeouts, Offer, Request, Auto, PreAmount int
	Until, Bank                                                    int64
	Online, Away                                                   bool
	Name, Key                                                      string
	Avatar, Stack                                                  int
	Ready                                                          bool
	ReadyVersion                                                   int
}

type state struct {
	Prepared              *prepared
	Proof                 *dealProof
	Revealed              [engine.Seats]int
	trace                 []Move
	Players               [engine.Seats]SeatView
	Devices               []device
	Start                 int
	Messages              []Message
	Dealt                 [engine.Seats]string
	Session               string
	Guests                []member
	Locked, Last          bool
	Password              []byte
	Pause, Saved, Offline int64

	Rules           config.Values
	Invite, Phase   string
	Version, Number int
	Seats           [engine.Seats]member
	Hand            engine.Hand
	Hole            [engine.Seats][2]engine.Card
	Board           [5]engine.Card
	Payout          engine.Payout
	Ranks           [engine.Seats]engine.HandCategory
	Due             int64
	ShowAll         bool
}

func (s *state) eligible() int {
	n := 0
	for _, m := range s.Seats {
		if m.Stack > 0 && !m.Away {
			if !m.Ready && s.Number == 0 {
				return 0
			}
			if m.Ready && !m.Away {
				n++
			}
		}
	}
	return n
}

func (s *state) wait(now time.Time) {
	if s.Phase != Lobby && s.Phase != Countdown {
		return
	}
	if s.eligible() < 2 {
		s.Phase = Lobby
		s.Due = 0
	} else if s.Phase == Lobby {
		s.Phase = Countdown
		s.Due = now.Add(5 * time.Second).UnixMilli()
	}
}

func (s *state) deal(now time.Time) error {
	if s.eligible() < 2 {
		s.Phase = Lobby
		s.Due = 0
		return nil
	}
	var stacks [engine.Seats]int
	for i, m := range s.Seats {
		if m.Ready && !m.Away {
			stacks[i] = m.Stack
		}
	}
	dealer := s.Hand.Dealer
	for {
		dealer = (dealer + 1) % s.Rules.Seats
		if stacks[dealer] > 0 {
			break
		}
	}
	h, err := engine.DealWithBlinds(stacks, dealer, s.Rules.Small, s.Rules.Big)
	if err != nil {
		return err
	}
	if s.Prepared == nil {
		return errors.New("missing pre-deal commitment")
	}
	deck := s.Prepared.Deck
	s.Proof = &s.Prepared.Proof
	s.Prepared = nil
	s.Hand = h
	s.Revealed = [engine.Seats]int{}
	for i, m := range s.Seats {
		s.Players[i] = SeatView{Name: m.Name, Avatar: m.Avatar, Stack: m.Stack}
	}
	for i, m := range s.Seats {
		s.Dealt[i] = m.Key
	}
	s.Number++
	s.note(-1, "deal", 0)
	s.Phase = Playing
	s.ShowAll = false
	s.Payout = engine.Payout{}
	s.Ranks = [engine.Seats]engine.HandCategory{}
	s.Hole = [engine.Seats][2]engine.Card{}
	k := 0
	for round := 0; round < 2; round++ {
		for j := 1; j <= s.Rules.Seats; j++ {
			i := (dealer + j) % s.Rules.Seats
			if h.Players[i].In {
				s.Hole[i][round] = deck[k]
				k++
			}
		}
	}
	// Burn one before each street. Only the visible board leaves the server.
	s.Board = [5]engine.Card{deck[k+1], deck[k+2], deck[k+3], deck[k+5], deck[k+7]}
	return s.progress(now)
}

func (s *state) progress(now time.Time) error {
	h := &s.Hand
	for i, p := range h.Players {
		if p.In {
			s.Seats[i].Stack = p.Stack
		}
	}
	if h.Actor < 0 && h.LiveCount() > 1 && h.Street < 3 {
		// Keep future cards hidden until the corresponding timer fires.
		active := 0
		for _, p := range h.Players {
			if p.Live() && p.Stack > 0 {
				active++
			}
		}
		if active < 2 {
			s.ShowAll = true
			s.Due = now.Add(time.Second).UnixMilli()
			return nil
		}
		h.NextStreet()
	}
	if h.Actor >= 0 {
		return s.turn(now)
	}
	return s.settle(now)
}

func (s *state) settle(now time.Time) error {
	var ranks [engine.Seats]engine.HandRank
	pause := 3 * time.Second
	if s.Hand.LiveCount() > 1 {
		pause = 5 * time.Second
		for i, p := range s.Hand.Players {
			if !p.Live() {
				continue
			}
			var cards [7]engine.Card
			copy(cards[:], s.Board[:])
			copy(cards[5:], s.Hole[i][:])
			_, rank, err := engine.BestFive(cards)
			if err != nil {
				return err
			}
			ranks[i] = rank
			s.Ranks[i] = rank.Category
		}
	}
	payout, err := s.Hand.Divide(ranks)
	if err != nil {
		return err
	}
	for i := range s.Seats {
		s.Seats[i].Stack += payout.Won[i] + payout.Returned[i]
	}
	s.Payout = payout
	s.Phase = Result
	s.note(-1, "settle", 0)
	s.afterHand(now)
	s.Due = now.Add(pause).UnixMilli()
	return nil
}

func (s *state) tick(now time.Time) error {
	switch s.Phase {
	case Countdown, Result:
		if s.Last {
			s.finish()
			return nil
		}
		return s.deal(now)
	case Playing:
		if s.Hand.Actor < 0 {
			if !s.Hand.NextStreet() {
				return s.settle(now)
			}
		} else {
			m := &s.Seats[s.Hand.Actor]
			if s.Rules.Timer {
				m.Bank = 0
			}
			m.Timeouts++
			if m.Timeouts >= s.Rules.Timeouts && m.Next != "leave" {
				m.Next = "away"
			}
			action := "check"
			if s.Hand.Legal().Call > 0 {
				action = "fold"
			}
			s.note(s.Hand.Actor, action, 0)
			if err := s.Hand.Act(s.Hand.Actor, action, 0); err != nil {
				return err
			}
		}
		return s.progress(now)
	}
	return errors.New("unexpected timer")
}

func (s *state) balanced() bool {
	sum := 0
	for i, m := range s.Seats {
		if m.Name != "" {
			sum -= m.Paid
		}
		sum += m.Stack
		if s.Phase == Playing {
			sum += s.Hand.Players[i].Total
		}
	}
	for _, g := range s.Guests {
		sum += g.Stack - g.Paid
	}
	return sum == 0
}
