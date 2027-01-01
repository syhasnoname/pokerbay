package engine

import "testing"

func TestStandardDeck(t *testing.T) {
	deck := StandardDeck()
	if deck != StandardDeck() {
		t.Fatal("deck order changed between calls")
	}

	seen := make(map[Card]bool)
	for _, card := range deck {
		if seen[card] {
			t.Fatalf("duplicate card %v", card)
		}
		seen[card] = true
	}
	for _, suit := range []Suit{Spades, Hearts, Diamonds, Clubs} {
		for rank := Rank(2); rank <= 14; rank++ {
			if !seen[Card{rank, suit}] {
				t.Errorf("missing rank %d of suit %d", rank, suit)
			}
		}
	}
}

func TestRejectBadCards(t *testing.T) {
	deck := StandardDeck()
	for _, tc := range []struct {
		name string
		card Card
		want error
	}{
		{"duplicate", deck[0], ErrDuplicateCard},
		{"empty", Card{}, ErrInvalidCard},
		{"rank below two", Card{1, Hearts}, ErrInvalidCard},
		{"rank above ace", Card{Ace + 1, Spades}, ErrInvalidCard},
		{"missing suit", Card{Two, 0}, ErrInvalidCard},
		{"unknown suit", Card{King, Clubs + 1}, ErrInvalidCard},
	} {
		t.Run(tc.name, func(t *testing.T) {
			five := [5]Card(deck[:5])
			five[4] = tc.card
			if _, err := EvaluateFive(five); err != tc.want {
				t.Errorf("EvaluateFive error = %v, want %v", err, tc.want)
			}

			// The first five already make a straight flush.
			seven := [7]Card(deck[:7])
			seven[6] = tc.card
			if _, _, err := BestFive(seven); err != tc.want {
				t.Errorf("BestFive error = %v, want %v", err, tc.want)
			}
		})
	}
}
