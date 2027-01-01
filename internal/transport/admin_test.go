package transport

import (
	"crypto/tls"
	"net/http/httptest"
	"pokerbay/internal/backup"
	"pokerbay/internal/config"
	"pokerbay/internal/room"
	"testing"
	"time"
)

func TestExportPolicy(t *testing.T) {
	cfg := config.Defaults()
	cfg.Data = t.TempDir()
	v, e := backup.Open(cfg)
	if e != nil {
		t.Fatal(e)
	}
	g, e := room.Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer g.Close()
	a := &Admin{game: g, vault: v, opts: &config.Options{Values: cfg}, sessions: map[string]principal{
		"admin": {true, time.Now().Add(time.Minute)}, "owner": {false, time.Now().Add(time.Minute)},
	}}
	r := httptest.NewRequest("POST", "http://192.168.10.2/api/manage", nil)
	w := httptest.NewRecorder()
	call := func(id string, q request, want bool) map[string]any {
		t.Helper()
		r.Header.Set("Authorization", "Bearer "+id)
		data, err := a.perform(w, r, q)
		if (err == nil) != want {
			t.Fatalf("%s wanted success %t: %v", q.Action, want, err)
		}
		return data
	}
	q := request{Action: "key", Confirm: true}
	call("owner", q, false)
	call("admin", q, false)
	r.TLS = &tls.ConnectionState{}
	data := call("admin", q, true)
	collect := request{Action: "collect", Confirm: true, Token: data["Challenge"].(string)}
	call("admin", collect, false)
	a.export.Approved = true
	if call("admin", collect, true)["Key"] != v.Export() {
		t.Fatal("key mismatch")
	}
	call("admin", collect, false)
	if err := a.setPassword("test-only-pass"); err != nil {
		t.Fatal(err)
	}
	call("admin", q, false)
	q.Password = "test-only-pass"
	call("admin", q, true)
	r.TLS = nil
	call("admin", q, false)
	r.Host = "localhost"
	r.RemoteAddr = "127.0.0.1:1234"
	q.Password = ""
	call("admin", q, true)
	r.Header.Set("X-Forwarded-For", "192.168.10.2")
	call("admin", q, false)
}
