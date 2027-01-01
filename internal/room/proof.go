package room

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"pokerbay/internal/engine"
)

// Separate random openings prevent disclosure of adjacent cards. Only the
// commitments are broadcast before dealing. No seed is needed for recovery.
type prepared struct {
	Deck  [52]engine.Card
	Proof dealProof
}
type dealProof struct {
	Digests []string
	Salts   [52]string
}

func prepare(hand int) (*prepared, error) {
	p := &prepared{Deck: engine.StandardDeck()}
	for i := len(p.Deck) - 1; i > 0; i-- {
		n, e := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if e != nil {
			return nil, e
		}
		p.Deck[i], p.Deck[n.Int64()] = p.Deck[n.Int64()], p.Deck[i]
	}
	for i, c := range p.Deck {
		salt := rand.Text() + rand.Text()
		p.Proof.Salts[i] = salt
		digest := sha256.Sum256([]byte(fmt.Sprintf("PokerBay-v1:%d:%d:%s:%s", hand, i, card(c), salt)))
		p.Proof.Digests = append(p.Proof.Digests, hex.EncodeToString(digest[:]))
	}
	return p, nil
}

type Evidence struct {
	Position int
	Salt     string
}

func (h *Replay) visible(proof *dealProof) {
	if proof == nil || len(h.Steps) == 0 {
		return
	}
	h.Format = 1
	h.Commitment = proof.Digests
	h.Evidence = map[string]Evidence{}
	first := h.Steps[0].Seats
	final := h.Steps[len(h.Steps)-1]
	pos := 0
	for round := 0; round < 2; round++ {
		for j := 1; j <= len(first); j++ {
			seat := (h.Dealer + j) % len(first)
			if !first[seat].In {
				continue
			}
			cards := final.Seats[seat].Cards
			if len(cards) > round && cards[round] != "" {
				h.Evidence[fmt.Sprintf("%d-%d", seat, round)] = Evidence{pos, proof.Salts[pos]}
			}
			pos++
		}
	}
	offsets := []int{1, 2, 3, 5, 7}
	for i := range final.Board {
		k := pos + offsets[i]
		h.Evidence[fmt.Sprintf("board-%d", i)] = Evidence{k, proof.Salts[k]}
	}
}
