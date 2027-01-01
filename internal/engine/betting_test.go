package engine

import "testing"

func TestHeadsUp(t *testing.T) {
	h, err := Deal([Seats]int{0, 1000, 0, 1000}, 3)
	if err != nil || h.Small != 3 || h.Big != 1 || h.Actor != 3 || h.Legal() != (Options{5, 20, 1000}) {
		t.Fatal(h)
	}
	orig := h
	for _, a := range []struct {
		seat int
		op   string
		n    int
	}{{1, "call", 5}, {3, "raise", 19}, {3, "raise", 1001}, {3, "check", 0}, {3, "call", 10}} {
		if h.Act(a.seat, a.op, a.n) == nil || h != orig {
			t.Fatal(a)
		}
	}
	if h.Act(3, "call", 5) != nil || h.Act(1, "check", 0) != nil {
		t.Fatal(h)
	}
	for street := 1; street <= 3; street++ {
		if !h.NextStreet() || h.Street != street || h.Act(1, "check", 0) != nil || h.Act(3, "check", 0) != nil || h.Actor != -1 {
			t.Fatal(h)
		}
	}
	if h.NextStreet() {
		t.Fatal("fifth street")
	}
}

func TestShortAllIn(t *testing.T) {
	for _, stack := range []int{29, 30} {
		h, _ := Deal([Seats]int{100, 25, stack, 100}, 0)
		if h.Act(3, "raise", 20) != nil || h.Act(0, "call", 20) != nil || h.Act(1, "raise", 25) != nil || h.Act(2, "raise", stack) != nil {
			t.Fatal(h)
		}
		if (stack == 29 && h.Legal().Min != 0) || (stack == 30 && h.Legal().Min != 40) {
			t.Fatal(h.Legal())
		}
	}
	h, _ := Deal([Seats]int{100, 25, 100}, 0)
	if h.Act(0, "raise", 20) != nil || h.Act(1, "raise", 25) != nil || h.Act(2, "call", 15) != nil || h.Legal() != (Options{Call: 5}) {
		t.Fatal(h)
	}
	h, _ = Deal([Seats]int{100, 7}, 0)
	if h.Legal() != (Options{Call: 2}) || h.Act(0, "call", 2) != nil || h.Actor != -1 {
		t.Fatal(h)
	}
}

func TestA13(t *testing.T) {
	h := Hand{Dealer: 5}
	var ranks [Seats]HandRank
	for i, n := range []int{101, 101, 0, 202, 202, 202} {
		h.Players[i] = Player{Total: n, In: n > 0}
		if i%2 == 1 {
			ranks[i].Category = Flush
		}
	}
	p, err := h.Divide(ranks)
	if err != nil || p.Won != [Seats]int{0, 169, 0, 320, 0, 319} {
		t.Fatal(p, err)
	}
	h.Players[5].Total = 260
	h.Players[5].Folded = true
	p, err = h.Divide(ranks)
	if err != nil || p.Returned[5] != 58 || p.Won != [Seats]int{0, 253, 0, 555} {
		t.Fatal(p, err)
	}
}

func TestTenSeatsShortStacks(t *testing.T) {
	h, err := Deal([Seats]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, 9)
	if err != nil {
		t.Fatal(err)
	}
	for i := 2; i < Seats; i++ {
		if h.Actor != i || h.Act(i, "call", min(i+1, 9)) != nil {
			t.Fatal(h)
		}
	}
	if h.Actor != -1 {
		t.Fatal(h)
	}
	var ranks [Seats]HandRank
	for i := range ranks {
		ranks[i].Tiebreak[0] = Rank(14 - i)
	}
	p, err := h.Divide(ranks)
	if err != nil || p.Won != [Seats]int{10, 9, 8, 7, 6, 5, 4, 3, 2, 0} || p.Returned[9] != 0 || h.Players[9].Stack != 1 {
		t.Fatal(p, err)
	}
}
