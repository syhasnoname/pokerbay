// Package engine implements deterministic poker rules.
package engine

import "errors"

type Rank uint8

const (
	Two Rank = iota + 2
	Three
	Four
	Five
	Six
	Seven
	Eight
	Nine
	Ten
	Jack
	Queen
	King
	Ace
)

type Suit uint8

const (
	Spades Suit = iota + 1
	Hearts
	Diamonds
	Clubs
)

type Card struct {
	Rank Rank
	Suit Suit
}

// StandardDeck returns a fresh, unshuffled deck in suit order, two through ace.
func StandardDeck() [52]Card {
	var deck [52]Card
	i := 0
	for suit := Spades; suit <= Clubs; suit++ {
		for rank := Two; rank <= Ace; rank++ {
			deck[i] = Card{rank, suit}
			i++
		}
	}
	return deck
}

var (
	ErrInvalidCard   = errors.New("engine: invalid card rank or suit")
	ErrDuplicateCard = errors.New("engine: duplicate card")
)

func validateCards(cards []Card) error {
	var seen [Ace + 1][Clubs + 1]bool
	for _, card := range cards {
		if card.Rank < Two || card.Rank > Ace || card.Suit < Spades || card.Suit > Clubs {
			return ErrInvalidCard
		}
		if seen[card.Rank][card.Suit] {
			return ErrDuplicateCard
		}
		seen[card.Rank][card.Suit] = true
	}
	return nil
}
