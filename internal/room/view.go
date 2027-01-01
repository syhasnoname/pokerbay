package room

import (
	"pokerbay/internal/engine"
	"time"
)

type SeatView struct {
	Name                              string
	Avatar, Stack, Bet, Won, Returned int
	In, Ready, Folded                 bool
	Cards                             []string
	Rank                              engine.HandCategory
}

type View struct {
	Version, Hand, Dealer, Small, Big, Actor, Mine, Street, Pot int
	Phase                                                       string
	Now, Due                                                    int64
	Seats                                                       []SeatView
	Board                                                       []string
	Legal                                                       *engine.Options
}

func card(c engine.Card) string {
	return string("23456789TJQKA"[c.Rank-2]) + []string{"", "♠", "♥", "♦", "♣"}[c.Suit]
}

func (r *Room) View(seat int) (v View, changed <-chan struct{}) {
	r.sync(func() {
		changed = r.changed
		s := &r.s
		h := &s.Hand
		v = View{Seats: make([]SeatView, s.Rules.Seats), Version: s.Version, Phase: s.Phase, Hand: s.Number, Dealer: -1, Actor: -1, Small: -1, Big: -1, Mine: seat, Now: time.Now().UnixMilli(), Due: s.Due}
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
			if table && p.In {
				player.In = true
				player.Folded = p.Folded
				if s.Phase == Playing {
					player.Bet = p.Bet
					v.Pot += p.Total
				}
				player.Won = s.Payout.Won[i]
				player.Returned = s.Payout.Returned[i]
				reveal := p.Live() && (s.ShowAll || (s.Phase == Result && h.LiveCount() > 1 && player.Won > 0))
				if i == seat || reveal {
					for _, c := range s.Hole[i] {
						player.Cards = append(player.Cards, card(c))
					}
					player.Rank = s.Ranks[i]
				}
			}
			v.Seats[i] = player
		}
	})
	return
}
