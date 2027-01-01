package engine

import "errors"

const Seats = 10
const BigBlind = 10

type Player struct {
	Stack, Bet, Total int
	In, Folded, Acted bool
}

func (p Player) Live() bool   { return p.In && !p.Folded }
func (p Player) canAct() bool { return p.Live() && p.Stack > 0 }

type Hand struct {
	Players                    [Seats]Player
	Blind                      int
	Dealer, Small, Big, Actor  int
	Street, Current, Increment int // street 0..3; current and raises are street totals
}

type Options struct {
	Call, Min, Max int // Min == 0 when raising is closed
}

func Deal(stacks [Seats]int, dealer int) (Hand, error) {
	return DealWithBlinds(stacks, dealer, 5, BigBlind)
}
func DealWithBlinds(stacks [Seats]int, dealer, small, big int) (Hand, error) {
	if small < 1 || small >= big {
		return Hand{}, ErrAction
	}
	h := Hand{Dealer: dealer, Current: big, Increment: big, Blind: big}
	for i, s := range stacks {
		if s < 0 || s > 1_000_000_000 {
			return Hand{}, errors.New("invalid chips")
		}
		h.Players[i] = Player{Stack: s, In: s > 0}
	}
	if dealer < 0 || dealer >= Seats || !h.Players[dealer].In || h.LiveCount() < 2 {
		return Hand{}, errors.New("invalid table")
	}
	h.Small = dealer
	if h.LiveCount() > 2 {
		h.Small = h.next(dealer, Player.Live)
	}
	h.Big = h.next(h.Small, Player.Live)
	h.Players[h.Small].pay(small)
	h.Players[h.Big].pay(big)
	h.choose(h.Big)
	return h, nil
}

func (p *Player) pay(amount int) {
	amount = min(p.Stack, amount)
	p.Stack -= amount
	p.Bet += amount
	p.Total += amount
}

func (h *Hand) next(after int, eligible func(Player) bool) int {
	for n := 1; n <= Seats; n++ {
		i := (after + n) % Seats
		if eligible(h.Players[i]) {
			return i
		}
	}
	return -1
}

func (h *Hand) LiveCount() int {
	n := 0
	for _, p := range h.Players {
		if p.Live() {
			n++
		}
	}
	return n
}

func (h *Hand) contestable() bool {
	n := 0
	for _, p := range h.Players {
		if p.canAct() {
			n++
		}
	}
	return n > 1
}

func (h *Hand) choose(after int) {
	h.Actor = -1
	if h.LiveCount() < 2 {
		return
	}
	if !h.contestable() {
		// No side betting against an all-in. A short blind can only be called up to its wager.
		h.Current = 0
		for _, p := range h.Players {
			if p.Live() {
				h.Current = max(h.Current, p.Bet)
			}
		}
	}
	contested := h.contestable()
	h.Actor = h.next(after, func(p Player) bool {
		return p.canAct() && (p.Bet < h.Current || contested && !p.Acted)
	})
}

func (h *Hand) Legal() Options {
	if h.Actor < 0 {
		return Options{}
	}
	p := h.Players[h.Actor]
	due := h.Current - p.Bet
	o := Options{Call: min(due, p.Stack)}
	// Multiple incomplete all-ins can cumulatively reopen action.
	if p.Stack > due && h.contestable() && (!p.Acted || due >= h.Increment) {
		o.Max = p.Bet + p.Stack
		o.Min = min(h.Current+h.Increment, o.Max)
	}
	return o
}

var ErrAction = errors.New("非法行动或金额")

func (h *Hand) Act(seat int, action string, amount int) error {
	if seat < 0 || seat != h.Actor {
		return ErrAction
	}
	p := &h.Players[seat]
	o := h.Legal()
	switch action {
	case "fold":
		if amount != 0 {
			return ErrAction
		}
		p.Folded = true
	case "check":
		if amount != 0 || o.Call != 0 {
			return ErrAction
		}
	case "call":
		if amount != o.Call || amount == 0 {
			return ErrAction
		}
		p.pay(amount)
	case "raise":
		if o.Min == 0 || amount < o.Min || amount > o.Max {
			return ErrAction
		}
		p.pay(amount - p.Bet)
		h.Increment = max(h.Increment, amount-h.Current)
		h.Current = amount
	default:
		return ErrAction
	}
	p.Acted = true
	h.choose(seat)
	return nil
}

// NextStreet is called only once all outstanding wagers have been answered.
func (h *Hand) NextStreet() bool {
	if h.Actor != -1 || h.LiveCount() < 2 || h.Street >= 3 {
		return false
	}
	h.Street++
	h.Current = 0
	h.Increment = h.Blind
	for i := range h.Players {
		h.Players[i].Bet = 0
		h.Players[i].Acted = false
	}
	h.choose(h.Dealer)
	return true
}
