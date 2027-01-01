package engine

import (
	"slices"
	"strings"
	"testing"
)

func testCards(t *testing.T, text string, size int) []Card {
	t.Helper()
	fields := strings.Fields(text)
	if len(fields) != size {
		t.Fatalf("got %d cards in %q, want %d", len(fields), text, size)
	}
	cards := make([]Card, size)
	for i, field := range fields {
		if len(field) != 2 {
			t.Fatalf("invalid test card %q", field)
		}
		rank := strings.IndexByte("23456789TJQKA", field[0])
		suit := strings.IndexByte("shdc", field[1])
		if rank < 0 || suit < 0 {
			t.Fatalf("invalid test card %q", field)
		}
		cards[i] = Card{Two + Rank(rank), Spades + Suit(suit)}
	}
	return cards
}

func TestEvaluateFiveAndCompare(t *testing.T) {
	// Ordered from weakest to strongest, including the last relevant kicker.
	hands := []struct {
		cards string
		want  HandRank
	}{
		{"2s Qd 3h Ac Ks", HandRank{HighCard, [5]Rank{Ace, King, Queen, Three, Two}}},
		{"Ad Ks Qc 4s 2h", HandRank{HighCard, [5]Rank{Ace, King, Queen, Four, Two}}},
		{"2d As 3h 2c Kd", HandRank{OnePair, [5]Rank{Two, Ace, King, Three}}},
		{"Ks 2h As 4c 2s", HandRank{OnePair, [5]Rank{Two, Ace, King, Four}}},
		{"3d 3h 7s 5c 6s", HandRank{OnePair, [5]Rank{Three, Seven, Six, Five}}},
		{"As 2h 3s 2d 3c", HandRank{TwoPair, [5]Rank{Three, Two, Ace}}},
		{"4d 2s 5s 4h 2c", HandRank{TwoPair, [5]Rank{Four, Two, Five}}},
		{"3d 2s 4s 4h 3c", HandRank{TwoPair, [5]Rank{Four, Three, Two}}},
		{"4s 2s 5c 2h 2c", HandRank{ThreeOfAKind, [5]Rank{Two, Five, Four}}},
		{"As 2h 4c 3d 5s", HandRank{Straight, [5]Rank{Five}}},
		{"6h 3s 2d 5c 4h", HandRank{Straight, [5]Rank{Six}}},
		{"Ac Kd Qd Js Ts", HandRank{Straight, [5]Rank{Ace}}},
		{"Ah 9h 8h 7h 2h", HandRank{Flush, [5]Rank{Ace, Nine, Eight, Seven, Two}}},
		{"9s 3s As 8s 7s", HandRank{Flush, [5]Rank{Ace, Nine, Eight, Seven, Three}}},
		{"As 2s Ah 2h 2c", HandRank{FullHouse, [5]Rank{Two, Ace}}},
		{"3d 2c 3h 2s 3s", HandRank{FullHouse, [5]Rank{Three, Two}}},
		{"2s 2d 3h 2h 2c", HandRank{FourOfAKind, [5]Rank{Two, Three}}},
		{"2s 2d Ah 2h 2c", HandRank{FourOfAKind, [5]Rank{Two, Ace}}},
		{"4c Ac 3c 5c 2c", HandRank{StraightFlush, [5]Rank{Five}}},
		{"Ts Qs As Js Ks", HandRank{StraightFlush, [5]Rank{Ace}}},
	}
	var previous HandRank
	for i, hand := range hands {
		got, err := EvaluateFive([5]Card(testCards(t, hand.cards, 5)))
		if err != nil || got != hand.want {
			t.Errorf("%s: got %v, %v, want %v", hand.cards, got, err, hand.want)
		}
		if i > 0 && (got.Compare(previous) != 1 || previous.Compare(got) != -1) {
			t.Errorf("%s should beat %s", hand.cards, hands[i-1].cards)
		}
		previous = got
	}
}

func TestBestFive(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cards string
		want  HandRank
	}{
		{"wheel", "Ad 2c 3h 4s 9h 5d Qs", HandRank{Straight, [5]Rank{Five}}},
		{"highest straight", "As 3d 4s 2h 6c 5h 7c", HandRank{Straight, [5]Rank{Seven}}},
		{"straight flush", "As 9h 6h Kd 7h 8h Th", HandRank{StraightFlush, [5]Rank{Ten}}},
		{"straight and flush in different suits", "As Qs Js 9s 3s Td Kh", HandRank{Flush, [5]Rank{Ace, Queen, Jack, Nine, Three}}},
		{"six suited cards", "Qh 5h Ah 2h 9h 3s Kh", HandRank{Flush, [5]Rank{Ace, King, Queen, Nine, Five}}},
		{"two trips", "3s 3h Ac 3c Ad As Kc", HandRank{FullHouse, [5]Rank{Ace, Three}}},
		{"trips and two pairs", "7c Ks 2d Kd 7d 2h 7s", HandRank{FullHouse, [5]Rank{Seven, King}}},
		{"third pair as kicker", "9s Qd 4s 9d 2s 4h Qh", HandRank{TwoPair, [5]Rank{Queen, Nine, Four}}},
		{"kicker above third pair", "9s Qd 4s 9d As 4h Qh", HandRank{TwoPair, [5]Rank{Queen, Nine, Ace}}},
		{"quads kicker", "Js Ad Jd Jh 2s Jc Kh", HandRank{FourOfAKind, [5]Rank{Jack, Ace}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seven := [7]Card(testCards(t, tc.cards, 7))
			five, got, err := BestFive(seven)
			if err != nil || got != tc.want {
				t.Fatalf("BestFive = %v, %v, %v, want rank %v", five, got, err, tc.want)
			}
			for _, card := range five {
				if !slices.Contains(seven[:], card) {
					t.Errorf("selected card %v outside input %v", card, seven)
				}
			}
			if rank, err := EvaluateFive(five); err != nil || rank != got {
				t.Errorf("selected %v evaluates to %v, %v, want %v", five, rank, err, got)
			}
		})
	}
}

func TestBestFivePositions(t *testing.T) {
	// Move the two lowest cards through all 21 pairs of positions.
	original := [7]Card(testCards(t, "Ac Kd 9h 6c 5s 3d 2h", 7))
	want := HandRank{HighCard, [5]Rank{Ace, King, Nine, Six, Five}}
	for j := 1; j < len(original); j++ {
		for i := 0; i < j; i++ {
			cards := original
			cards[i], cards[5] = cards[5], cards[i]
			cards[j], cards[6] = cards[6], cards[j]
			five, rank, err := BestFive(cards)
			if err != nil || rank != want || slices.Contains(five[:], cards[i]) || slices.Contains(five[:], cards[j]) {
				t.Errorf("discard positions %d, %d: got %v, %v, %v", i, j, five, rank, err)
			}
		}
	}
}

func TestShowdown(t *testing.T) {
	for _, tc := range []struct {
		name, board, first, second string
		want                       int
	}{
		{"board plays", "As Kd Qc Jh Ts", "Ac Ah", "3h 2d", 0},
		{"suits do not break ties", "Ks 9d 6h 4c 2s", "Kh Ac", "Ad Kc", 0},
		{"unused hole cards", "8c 8s 8d 8h 3c", "Ah Qd", "Ac 2h", 0},
		{"pair third kicker", "Qh Qs As Kd 2c", "9c 3h", "8d 7c", 1},
		{"two pair kicker", "4d 4c 7d 7s 2s", "Jd 5h", "Ac 3c", -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rank := func(hole string) HandRank {
				t.Helper()
				cards := [7]Card(testCards(t, hole+" "+tc.board, 7))
				_, got, err := BestFive(cards)
				if err != nil {
					t.Fatal(err)
				}
				return got
			}
			first, second := rank(tc.first), rank(tc.second)
			if got := first.Compare(second); got != tc.want {
				t.Errorf("%v vs %v = %d, want %d", first, second, got, tc.want)
			}
		})
	}
}

func TestFiveCardDistribution(t *testing.T) {
	if testing.Short() {
		t.Skip("enumerates all 2,598,960 five-card hands")
	}
	deck := StandardDeck()
	counts := make(map[HandRank]int)
	var hand [5]Card
	var visit func(start, depth int)
	visit = func(start, depth int) {
		if depth == len(hand) {
			rank, err := EvaluateFive(hand)
			if err != nil {
				t.Fatalf("EvaluateFive(%v): %v", hand, err)
			}
			counts[rank]++
			return
		}
		for i := start; i < len(deck); i++ {
			hand[depth] = deck[i]
			visit(i+1, depth+1)
		}
	}
	visit(0, 0)

	// Count rank patterns separately from the suit combinations that tie.
	// Of C(13,5) = 1,287 distinct-rank patterns, ten are straights.
	want := map[HandCategory]struct{ patterns, suits int }{
		HighCard:      {1287 - 10, 1024 - 4},
		OnePair:       {13 * 220, 6 * 4 * 4 * 4},
		TwoPair:       {78 * 11, 6 * 6 * 4},
		ThreeOfAKind:  {13 * 66, 4 * 4 * 4},
		Straight:      {10, 1024 - 4},
		Flush:         {1287 - 10, 4},
		FullHouse:     {13 * 12, 4 * 6},
		FourOfAKind:   {13 * 12, 4},
		StraightFlush: {10, 4},
	}
	patterns := make(map[HandCategory]int)
	for rank, count := range counts {
		if expected := want[rank.Category].suits; count != expected {
			t.Fatalf("rank %v has %d hands, want %d", rank, count, expected)
		}
		patterns[rank.Category]++
	}
	for category, expected := range want {
		if got := patterns[category]; got != expected.patterns {
			t.Errorf("category %d has %d ranks, want %d", category, got, expected.patterns)
		}
	}
}
