package backup

import (
	"bytes"
	"encoding/json"
	"os"
	"pokerbay/internal/config"
	"pokerbay/internal/store"
	"testing"
	"time"
)

func TestVault(t *testing.T) {
	cfg := config.Defaults()
	cfg.Data = t.TempDir()
	cfg.Mode = "persistent"
	v, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	b := store.Image{State: json.RawMessage(`{"Hidden":"private-cards"}`), Events: []json.RawMessage{json.RawMessage(`1`)}}
	now := time.Now()
	m, err := v.Save(Manual, b, now)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := v.Download(m.ID)
	if err != nil || bytes.Contains(raw, []byte("private-cards")) || bytes.Contains(raw, []byte(v.Export())) {
		t.Fatal("plaintext leak")
	}
	other := cfg
	other.Data = t.TempDir()
	remote, err := Open(other)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = remote.Read("", "", raw); err == nil {
		t.Fatal("wrong key accepted")
	}
	if _, _, err = remote.Read("", v.Export(), raw); err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	if _, _, err = remote.Read("", v.Export(), raw); err == nil {
		t.Fatal("corruption accepted")
	}
	for i := range 11 {
		_, err = v.Save(Session, b, now.Add(time.Duration(i)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		if i < 4 {
			v.Save(Upgrade, b, now.Add(time.Duration(i)*time.Second))
		}
	}
	v.Save(Scheduled, b, now)
	v.Save(Scheduled, b, now.Add(time.Hour))
	list, err := v.List()
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, m := range list {
		count[m.Kind]++
	}
	if count[Manual] != 1 || count[Scheduled] != 1 || count[Session] != 10 || count[Upgrade] != 3 {
		t.Fatal(count)
	}
	if err = os.Rename(v.path, v.path+".offline"); err != nil {
		t.Fatal(err)
	}
	b.Events = append(b.Events, json.RawMessage(`2`))
	if _, err = v.Save(Scheduled, b, now); err == nil || v.Warning() == "" {
		t.Fatal("missing warning")
	}
	os.Rename(v.path+".offline", v.path)
	if m, err = v.Save(Scheduled, b, now.Add(time.Hour)); err != nil || !m.Valid {
		t.Fatal(err)
	}
}
func TestBuckets(t *testing.T) {
	var list []Meta
	for i := range 24 * 42 {
		list = append(list, Meta{Kind: Scheduled, Valid: true, ID: time.Unix(int64(i), 0).String(), At: time.Date(2026, 1, 26, 23-i, 0, 0, 0, time.UTC)})
	}
	n := len(list) - len(prune(list, list[0], config.Defaults()))
	if n != 24+6+2 {
		t.Fatal(n)
	}
}
