package store

import (
	"errors"
	"syscall"
	"testing"
)

func TestRollback(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	change := Change{1, 12, "before", "call", map[int]int{0: -5}, &Receipt{"player", "once", []byte("call")}}
	if err = db.Save(change); err != nil {
		t.Fatal(err)
	}
	change.Version = 2
	change.Due = 34
	change.Snapshot = "after"
	if db.Save(change) == nil {
		t.Fatal("duplicate receipt committed")
	}
	var state string
	if _, err = db.Load(&state); err != nil || state != "before" {
		t.Fatal(state, err)
	}
	var due, total, count int
	err = db.db.QueryRow("SELECT due, (SELECT sum(delta) FROM ledger), (SELECT count(*) FROM events) FROM timer").Scan(&due, &total, &count)
	if err != nil || due != 12 || total != -5 || count != 1 {
		t.Fatal(err, due, total, count)
	}
}

func TestFaultTypes(t *testing.T) {
	seen := map[string]bool{}
	for i, e := range []error{errors.New("busy"), syscall.ENOSPC, ErrOffline, ErrCorrupt, ErrLedger} {
		label, auto := Fault(e)
		if auto != (i < 3) || seen[label] {
			t.Fatal(label, auto)
		}
		seen[label] = true
	}
}
