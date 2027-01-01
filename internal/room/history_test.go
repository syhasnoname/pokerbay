package room

import (
	"encoding/json"
	"path/filepath"
	"pokerbay/internal/config"
	"reflect"
	"strings"
	"testing"
)

func TestPrivateHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	r, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	a, b := join(r, 0), join(r, 1)
	for i, j := range []Join{a, b} {
		if _, e = r.Join(j); e != nil {
			t.Fatal(e)
		}
		act(t, r, i, "ready", 0)
	}
	before, _ := r.View(0)
	tick(t, r)
	after, _ := r.View(0)
	if len(before.NextCommitment) != 52 || !reflect.DeepEqual(before.NextCommitment, after.Commitment) {
		t.Fatal("commitment missing")
	}
	act(t, r, 0, "fold", 0)
	act(t, r, 0, "show", 2)
	if e = r.Manage("end", "", "", config.Defaults()); e != nil {
		t.Fatal(e)
	}
	if e = r.Manage("new", "", "", config.Defaults()); e != nil {
		t.Fatal(e)
	}
	r.Close()
	r, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	data, e := r.History(b.Token)
	if e != nil || !data.Complete || data.Stack != 1005 || len(data.Games) != 1 {
		t.Fatal(e, data.Summary)
	}
	h := data.Games[0]
	if len(h.Steps) != 3 || len(h.Evidence) != 3 || h.Steps[1].Seats[0].Cards != nil || h.Steps[2].Seats[0].Cards[1] != after.Seats[0].Cards[1] || h.Steps[2].Seats[0].Cards[0] != "" || !reflect.DeepEqual(h.Commitment, before.NextCommitment) {
		t.Fatal("reveal timing")
	}
	raw, _ := json.Marshal(data)
	for _, secret := range []string{a.Token, b.Token, b.Invite, key(a.Token), after.Seats[0].Cards[0], "Salts", "Proof", "Deck"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("private field leaked")
		}
	}
	if _, e = r.History("not a player"); e == nil {
		t.Fatal("unauthorized")
	}
	mine, e := r.History(a.Token)
	if e != nil || mine.Stack != 995 || len(mine.Games[0].Evidence) != 2 {
		t.Fatal(e)
	}
}
