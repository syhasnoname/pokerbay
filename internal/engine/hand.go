package engine

import (
	"cmp"
	"slices"
)

// HandCategory increases from weakest to strongest.
type HandCategory uint8

const (
	HighCard HandCategory = iota + 1
	OnePair
	TwoPair
	ThreeOfAKind
	Straight
	Flush
	FullHouse
	FourOfAKind
	StraightFlush
)

// HandRank holds the category and ranks in comparison order, padded with zeros.
// A straight uses only its high card. Suits never break ties.
type HandRank struct {
	Category HandCategory
	Tiebreak [5]Rank
}

// Compare returns -1, 0 or 1 if h loses, ties or wins against other.
func (h HandRank) Compare(other HandRank) int {
	if h.Category != other.Category {
		return cmp.Compare(h.Category, other.Category)
	}
	return slices.Compare(h.Tiebreak[:], other.Tiebreak[:])
}

// EvaluateFive ranks exactly five distinct cards.
func EvaluateFive(cards [5]Card) (HandRank, error) {
	if err := validateCards(cards[:]); err != nil {
		return HandRank{}, err
	}
	return rankFive(cards), nil
}

// BestFive returns a strongest five-card subset in input order and its rank.
// If several subsets tie, the first one found is kept.
func BestFive(cards [7]Card) ([5]Card, HandRank, error) {
	if err := validateCards(cards[:]); err != nil {
		return [5]Card{}, HandRank{}, err
	}

	// Omitting each pair of positions visits all 21 subsets exactly once.
	var best [5]Card
	var bestRank HandRank
	for i := 0; i < len(cards)-1; i++ {
		for j := i + 1; j < len(cards); j++ {
			var five [5]Card
			n := 0
			for k, card := range cards {
				if k != i && k != j {
					five[n] = card
					n++
				}
			}
			if rank := rankFive(five); rank.Compare(bestRank) > 0 {
				best, bestRank = five, rank
			}
		}
	}
	return best, bestRank, nil
}

func rankFive(cards [5]Card) HandRank {
	var counts [Ace + 1]int
	flush := true
	for _, card := range cards {
		counts[card.Rank]++
		flush = flush && card.Suit == cards[0].Suit
	}

	// Sort groups by size, then rank. Kickers follow the made groups.
	var ranks [5]Rank
	n := 0
	for size := 4; size >= 1; size-- {
		for rank := Ace; rank >= Two; rank-- {
			if counts[rank] == size {
				ranks[n] = rank
				n++
			}
		}
	}
	switch counts[ranks[0]] {
	case 4:
		return HandRank{FourOfAKind, ranks}
	case 3:
		if counts[ranks[1]] == 2 {
			return HandRank{FullHouse, ranks}
		}
		return HandRank{ThreeOfAKind, ranks}
	case 2:
		if counts[ranks[1]] == 2 {
			return HandRank{TwoPair, ranks}
		}
		return HandRank{OnePair, ranks}
	}

	// All five ranks are distinct here. Aces are low only in A-2-3-4-5.
	var straightHigh Rank
	switch {
	case ranks[0]-ranks[4] == 4:
		straightHigh = ranks[0]
	case ranks == [5]Rank{Ace, Five, Four, Three, Two}:
		straightHigh = Five
	}
	switch {
	case flush && straightHigh != 0:
		return HandRank{StraightFlush, [5]Rank{straightHigh}}
	case flush:
		return HandRank{Flush, ranks}
	case straightHigh != 0:
		return HandRank{Straight, [5]Rank{straightHigh}}
	default:
		return HandRank{HighCard, ranks}
	}
}
