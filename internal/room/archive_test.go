package room

import (
	"pokerbay/internal/config"
	"testing"
)

func TestRollbackRefundAndRevoke(t *testing.T) {
	cfg := config.Defaults()
	r := configured(t, cfg)
	a, b, c := guest(t, r, 0), guest(t, r, 1), guest(t, r, 2)
	for _, w := range []Identity{a, b, c} {
		play(t, r, w, "ready", 0)
	}
	tick(t, r)
	play(t, r, a, "raise", 50)
	play(t, r, b, "fold", 0)
	old := r.Invite()
	data, err := r.Capture()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Inspect(data)
	if err != nil || p.Unfinished != 1 {
		t.Fatal(err, p)
	}
	if r.Restore(data, r.Info().Version) == nil {
		t.Fatal("unpaused")
	}
	if err = r.Manage("pause", "", "", cfg); err != nil {
		t.Fatal(err)
	}
	ver := r.Info().Version
	broken := data
	broken.Ledger = append(broken.Ledger, broken.Ledger[0])
	if r.Restore(broken, ver) == nil || r.Info().Version != ver {
		t.Fatal("unbalanced")
	}
	if err = r.Restore(data, ver); err != nil {
		t.Fatal(err)
	}
	for i, n := range []int{50, 5, 10} {
		records, e := r.Record(join(r, i).Token)
		if e != nil || len(records) != 1 || records[0].Stack != 1000 || records[0].Refund != n {
			t.Fatal(e, records)
		}
	}
	if _, err = r.Connect(old, join(r, 0).Token); err == nil {
		t.Fatal("old session")
	}
	if err = r.Manage("new", "", "", cfg); err != nil {
		t.Fatal(err)
	}
	if r.Invite() == old {
		t.Fatal("old invitation")
	}
	if x, _ := r.Private(a); x.Phase != Ended {
		t.Fatal(x)
	}
}
func TestRestoreBetweenHands(t *testing.T) {
	cfg := config.Defaults()
	r := configured(t, cfg)
	ready(t, r)
	act(t, r, 0, "fold", 0)
	data, err := r.Capture()
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Manage("pause", "", "", cfg); err != nil {
		t.Fatal(err)
	}
	if err = r.Restore(data, r.Info().Version); err != nil {
		t.Fatal(err)
	}
	rows, err := r.Record(join(r, 0).Token)
	if err != nil || len(rows) != 1 || rows[0].Refund != 0 || rows[0].Stack != 995 || rows[0].Hands != 1 {
		t.Fatal(err, rows)
	}
}
