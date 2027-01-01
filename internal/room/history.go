package room

import (
	"pokerbay/internal/engine"
	"pokerbay/internal/store"
)

type Move struct {
	Seat, Amount, Street int
	Action               string
}

func (s *state) note(i int, action string, amount int) {
	s.trace = append(s.trace, Move{i, amount, s.Hand.Street, action})
}

type pocket struct {
	Seat  int
	Cards [2]string
}
type dealRecord struct {
	Players map[string]pocket
	Proof   *dealProof
}
type Step struct {
	At     int64
	Moves  []Move
	Board  []string
	Seats  []SeatView
	Pot    int
	Layers []engine.Layer
}
type Replay struct {
	Format                         int
	Commitment                     []string
	Evidence                       map[string]Evidence
	Hand, Mine, Dealer, Small, Big int
	Steps                          []Step
}
type History struct {
	Summary
	Begin    int
	Complete bool
	Games    []Replay
}

func (s *state) journal(e *entry, prev *state) {
	e.Begin = s.Start
	e.Moves = s.trace
	if s.Phase == Playing && len(e.Moves) == 0 && s.Hand.Street != prev.Hand.Street {
		e.Moves = []Move{{-1, 0, s.Hand.Street, "board"}}
	}
	if s.Phase == Result && prev.Phase != Result {
		e.Layers = s.Payout.Layers
	}
	if s.Number != prev.Number && s.Number > 0 {
		e.Deal = &dealRecord{Proof: s.Proof, Players: map[string]pocket{}}
		for i, p := range s.Hand.Players {
			if p.In {
				e.Deal.Players[s.Dealt[i]] = pocket{i, [2]string{card(s.Hole[i][0]), card(s.Hole[i][1])}}
			}
		}
	}
}

// Walk session boundaries, then read only this player's session. Never send
// the journal itself, even to a seated player or the administrator.
func (r *Room) History(token string) (out History, err error) {
	id := key(token)
	var start, end int
	r.sync(func() {
		s := &r.s
		end = s.Version
		if s.Phase != Ended {
			if rec, ok := s.archive("", [engine.Seats]int{}).Records[id]; ok {
				out.Summary = rec
				start = max(1, s.Start)
			} else {
				end = s.Start - 1
			}
		}
	})
	for start == 0 && end > 0 {
		var a archive
		if err = r.db.Event(end, &a); err != nil {
			return
		}
		if rec, ok := a.Records[id]; ok {
			start = max(1, a.Begin)
			out.Summary = rec
			out.Complete = true
			break
		}
		if len(a.Records) > 0 && a.Begin > 0 && a.Begin <= end {
			end = a.Begin - 1
		} else {
			end--
		}
	}
	if start == 0 {
		return out, ErrSession
	}
	out.Begin = start
	var proof *dealProof
	var hand *Replay
	var own pocket
	settled := false
	for n := start; n <= end; n++ {
		var event entry
		if err = r.db.Event(n, &event); err != nil {
			return
		}
		v := event.Public
		if event.Deal != nil {
			hand = nil
			var ok bool
			proof = event.Deal.Proof
			own, ok = event.Deal.Players[id]
			if !ok {
				continue
			}
			hand = &Replay{Hand: v.Hand, Mine: own.Seat, Dealer: v.Dealer, Small: v.Small, Big: v.Big}
			settled = false
		}
		if hand == nil || len(event.Moves) == 0 || hand.Hand != v.Hand {
			continue
		}
		if own.Seat < 0 || own.Seat >= len(v.Seats) {
			return History{}, store.ErrLedger
		}
		v.Seats[own.Seat].Cards = own.Cards[:]
		hand.Steps = append(hand.Steps, Step{v.Now, event.Moves, v.Board, v.Seats, v.Pot, event.Layers})
		if v.Phase == Result {
			hand.visible(proof)
			if !settled {
				out.Games = append(out.Games, *hand)
				settled = true
			} else {
				out.Games[len(out.Games)-1] = *hand
			}
		}
	}
	return
}
