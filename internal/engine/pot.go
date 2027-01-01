package engine

import (
	"errors"
	"slices"
)

type Layer struct {
	Amount int
	Shares [Seats]int
}
type Payout struct {
	Layers        []Layer
	Won, Returned [Seats]int
}

// Divide each layer independently. Dead money counts toward the size but
// folded hands cannot win. An unmatched top layer is a refund, never a win.
func (h *Hand) Divide(ranks [Seats]HandRank) (Payout, error) {
	var levels []int
	for _, p := range h.Players {
		if p.Total < 0 || p.Total > 1_000_000_000 {
			return Payout{}, errors.New("invalid commitment")
		}
		if p.Total > 0 {
			levels = append(levels, p.Total)
		}
	}
	slices.Sort(levels)
	var out Payout
	prev := 0
	for _, level := range slices.Compact(levels) {
		count, last := 0, 0
		var winners []int
		for j := 1; j <= Seats; j++ {
			i := (h.Dealer + j) % Seats
			p := h.Players[i]
			if p.Total < level {
				continue
			}
			count++
			last = i
			if !p.Live() {
				continue
			}
			if len(winners) == 0 || ranks[i].Compare(ranks[winners[0]]) > 0 {
				winners = []int{i}
			} else if ranks[i].Compare(ranks[winners[0]]) == 0 {
				winners = append(winners, i)
			}
		}
		amount := (level - prev) * count
		prev = level
		if count == 1 {
			out.Returned[last] += amount
			continue
		}
		if len(winners) == 0 {
			return Payout{}, errors.New("no eligible winner")
		}
		layer := Layer{Amount: amount}
		for j, i := range winners {
			before := out.Won[i]
			out.Won[i] += amount / len(winners)
			if j < amount%len(winners) {
				out.Won[i]++
			}
			layer.Shares[i] = out.Won[i] - before
		}
		out.Layers = append(out.Layers, layer)
	}
	return out, nil
}
