package room

import (
	"path/filepath"
	"pokerbay/internal/config"
	"pokerbay/internal/store"
	"testing"
	"time"
)

func TestRecoveryLastHand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "room.db")
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	a, b := guest(t, r, 0), guest(t, r, 1)
	play(t, r, a, "ready", 0)
	play(t, r, b, "ready", 0)
	tick(t, r)
	if err = r.Manage("end", "", "", config.Defaults()); err != nil {
		t.Fatal(err)
	}
	v, _ := r.Private(a)
	old := r.Invite()
	r.Close()
	r, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	x, _ := r.Private(a)
	if !x.Last || x.Recover-x.Now < 27000 || x.Pot != v.Pot || x.Seats[0].Cards[1] != v.Seats[0].Cards[1] {
		t.Fatal(x)
	}
	for i := range 2 {
		who, err := r.Connect(old, join(r, i).Token)
		if err != nil {
			t.Fatal(err)
		}
		r.Synced(who)
	}
	x, _ = r.Private(a)
	if x.Recover-x.Now > 3000 || x.Recover <= x.Now {
		t.Fatal(x)
	}
	r.sync(func() { r.frozenAt -= 120000; r.clock(time.UnixMilli(x.Recover)) })
	x, _ = r.Private(a)
	if x.Recover != 0 || x.Due < v.Due+120000 {
		t.Fatal("timer not frozen")
	}
	play(t, r, a, "fold", 0)
	tick(t, r)
	if r.Info().Phase != Ended || r.Invite() != "" {
		t.Fatal("last hand dealt twice")
	}
}
func TestFaultFreeze(t *testing.T) {
	r := configured(t, config.Defaults())
	ready(t, r)
	r.sync(func() { r.freeze(store.ErrLedger) })
	v, _ := r.View(0)
	if v.Fault == "" || r.Apply(0, Command{"freeze", v.Version, 1, "fold", 0}).Error == "" {
		t.Fatal(v)
	}
	if err := r.Recheck(); err != nil {
		t.Fatal(err)
	}
	if r.Info().RecoverUntil == 0 {
		t.Fatal("missing recovery")
	}
}
