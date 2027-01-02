package backup

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"pokerbay/internal/config"
	"pokerbay/internal/store"
)

func TestSnapshotRoundTrip(t *testing.T) {
	cfg := config.Defaults()
	cfg.Data, cfg.Mode, cfg.Skip = t.TempDir(), "persistent", true
	v, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(filepath.Join(cfg.Data, "room.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	write := func(n int) {
		t.Helper()
		err := db.Save(store.Change{
			Version: n, Due: int64(n), Snapshot: n, Event: n, Delta: map[int]int{1: n},
			Receipt: &store.Receipt{Player: "guest", Op: fmt.Sprint(n), Request: []byte("call")},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for n := 1; n <= 130; n++ {
		write(n)
	}
	want, err := db.Image()
	if err != nil {
		t.Fatal(err)
	}
	if len(want.Events) != 130 || len(want.Ledger) != 130 || len(want.Receipts) != 130 || want.Due != 130 {
		t.Fatal("missing rows in multi-batch image")
	}
	now := time.Now()
	old, err := v.Save(Upgrade, want, now)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := db.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	// A commit between capture and encoding must not enter any of the tables.
	write(131)
	m, err := v.SaveSnapshot(Session, snap, now)
	if err != nil {
		t.Fatal(err)
	}
	v, err = Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	files, err := v.List()
	if err != nil || len(files) != 2 || !files[0].Valid || !files[1].Valid {
		t.Fatalf("mixed formats: %v %v", files, err)
	}
	other := cfg
	other.Data = t.TempDir()
	remote, err := Open(other)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []Meta{old, m} {
		raw, err := v.Download(file.ID)
		if err != nil {
			t.Fatal(err)
		}
		meta, got, err := remote.Read("", v.Export(), raw)
		if err != nil || meta.Version != 130 || !reflect.DeepEqual(got, want) {
			t.Fatalf("round trip %s: %v", file.Kind, err)
		}
	}

	scheduled := func() Meta {
		t.Helper()
		s, err := db.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		m, err := v.SaveSnapshot(Scheduled, s, now)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	baseline := scheduled()
	if baseline.Version != 131 || scheduled().ID != "" {
		t.Fatal("scheduled skip failed")
	}
	name := filepath.Join(v.path, baseline.ID)
	stat, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 1
	if err = os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(name, stat.ModTime(), stat.ModTime()); err != nil {
		t.Fatal(err)
	}
	if replacement := scheduled(); !replacement.Valid || replacement.Version != 131 {
		t.Fatal("corruption hidden by cached metadata")
	}
	files, err = v.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.ID == baseline.ID && !file.Valid {
			return
		}
	}
	t.Fatal("corrupt file was pruned or still considered valid")
}
