package room

import (
	"pokerbay/internal/engine"
	"time"
)

type SeatView struct {
	Shown                             int
	Name                              string
	Avatar, Stack, Bet, Won, Returned int
	In, Ready, Folded                 bool
	Cards                             []string
	Rank                              engine.HandCategory
}

type View struct {
	Begin                                                                int
	Commitment, NextCommitment                                           []string
	Chat                                                                 bool
	Messages                                                             []Message
	Status, Fault, Next, Pre                                             string
	Paused, Last, Away, Rebuy, Auto, Hosted                              bool
	Recover, Until, Bank                                                 int64
	SeatOffer, Position, Paid, Request, Stack, Initial, Min, Max, SB, BB int
	Version, Hand, Dealer, Small, Big, Actor, Mine, Street, Pot          int
	Phase                                                                string
	Now, Due                                                             int64
	Seats                                                                []SeatView
	Board                                                                []string
	Legal                                                                *engine.Options
}

func card(c engine.Card) string {
	return string("23456789TJQKA"[c.Rank-2]) + []string{"", "♠", "♥", "♦", "♣"}[c.Suit]
}

func (r *Room) View(seat int) (v View, changed <-chan struct{}) {
	return r.view(seat, Identity{})
}
func (r *Room) Private(who Identity) (View, <-chan struct{}) { return r.view(-1, who) }
func (r *Room) view(seat int, who Identity) (v View, changed <-chan struct{}) {
	r.sync(func() {
		changed = r.changed
		v = r.project(&r.s, seat, who)
	})
	return
}
func (r *Room) project(s *state, seat int, who Identity) (v View) {
	h := &s.Hand
	var m *member
	if who.id != "" {
		seat, m = s.find(who.id)
		if who.session != s.Session || m == nil {
			v.Phase = Ended
			return
		}
	} else if seat >= 0 && seat < s.Rules.Seats {
		m = &s.Seats[seat]
	}
	v = View{Seats: make([]SeatView, s.Rules.Seats), Version: s.Version, Phase: s.Phase, Hand: s.Number, Dealer: -1, Actor: -1, Small: -1, Big: -1, Mine: seat, Now: time.Now().UnixMilli(), Due: s.Due}
	v.Initial = s.Rules.Initial
	v.Min = s.Rules.Min
	v.Max = s.Rules.Max
	v.SB = s.Rules.Small
	v.BB = s.Rules.Big
	v.Hosted = s.Rules.Management == "manual" && len(r.managers) == 0
	v.Paused = s.Pause > 0
	v.Last = s.Last
	v.Fault = r.fault
	v.Recover = r.recoverUntil
	if m != nil {
		v.Status = m.Status
		v.SeatOffer = m.Offer
		v.Until = m.Until
		v.Paid = m.Paid
		v.Stack = m.Stack
		v.Away = m.Away
		v.Next = m.Next
		v.Pre = m.Pre
		if s.Rules.Timer {
			v.Bank = m.Bank
		}
		v.Request = m.Request
		v.Auto = m.Auto > 0
		v.Rebuy = s.Rules.Rebuy && (s.Rules.Limit < 0 || m.Rebuys < s.Rules.Limit)
		if seat < 0 {
			if m.Status == "queue" {
				for _, g := range s.Guests {
					if g.Status == "queue" {
						v.Position++
					}
					if g.Key == m.Key {
						break
					}
				}
			}
			return
		}
	}
	v.Begin = s.Start
	if seat >= 0 && s.Prepared != nil {
		v.NextCommitment = s.Prepared.Proof.Digests
	}
	if seat >= 0 && s.Proof != nil {
		v.Commitment = s.Proof.Digests
	}
	v.Chat = s.Rules.Chat
	v.Messages = s.Messages
	table := s.Phase == Playing || s.Phase == Result
	if table {
		v.Dealer = h.Dealer
		v.Small = h.Small
		v.Big = h.Big
		v.Actor = h.Actor
		v.Street = h.Street
		if seat >= 0 && seat == h.Actor {
			options := h.Legal()
			v.Legal = &options
		}
		if h.Street > 0 {
			for _, c := range s.Board[:2+h.Street] {
				v.Board = append(v.Board, card(c))
			}
		}
	}
	for i, m := range s.Seats[:s.Rules.Seats] {
		p := h.Players[i]
		player := SeatView{Name: m.Name, Avatar: m.Avatar, Stack: m.Stack, Ready: m.Ready}
		if s.Phase == Result && p.In && seat < 0 && m.Key != s.Dealt[i] {
			player = s.Players[i]
			player.Stack = p.Stack + s.Payout.Won[i] + s.Payout.Returned[i]
		}
		if table && p.In && (m.Key != "" && m.Key == s.Dealt[i] || s.Phase == Result && seat < 0 && player.Name != "") {
			player.In = true
			player.Folded = p.Folded
			if s.Phase == Playing {
				player.Bet = p.Bet
				v.Pot += p.Total
			}
			player.Won = s.Payout.Won[i]
			player.Returned = s.Payout.Returned[i]
			reveal := p.Live() && (s.ShowAll || (s.Phase == Result && h.LiveCount() > 1 && player.Won > 0))
			player.Shown = s.Revealed[i]
			if reveal {
				player.Shown = 3
			}
			if i == seat || player.Shown == 3 {
				for _, c := range s.Hole[i] {
					player.Cards = append(player.Cards, card(c))
				}
				player.Rank = s.Ranks[i]
			} else if player.Shown != 0 {
				player.Cards = make([]string, 2)
				for j, c := range s.Hole[i] {
					if player.Shown&(1<<j) != 0 {
						player.Cards[j] = card(c)
					}
				}
			}
		}
		v.Seats[i] = player
	}
	return
}
