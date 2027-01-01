package room

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pokerbay/internal/config"
)

func TestPairExpiryAndConcurrentRedemption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "room.db")
	r, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	p, e := r.Watch(WatchRequest{Action: "pair"})
	if e != nil {
		t.Fatal(e)
	}
	code, e := r.Display("screen-link", "", false)
	if e != nil {
		t.Fatal(e)
	}
	var deadline int64
	r.sync(func() {
		for i, d := range r.s.Devices {
			if !d.valid(d.Expires-1) || d.valid(d.Expires) || d.valid(d.Expires+1) {
				t.Error("expiry boundary")
			}
			if i == 1 {
				deadline = d.Expires
				if deadline-time.Now().UnixMilli() > 600000 || deadline-time.Now().UnixMilli() < 590000 {
					t.Error("link TTL")
				}
			}
		}
	})
	r.Close()
	r, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	a, e := r.Watch(WatchRequest{Action: "poll", Token: p.Token})
	if e != nil || p.Expires != a.Expires || a.Code != p.Code {
		t.Fatal("pair changed after restart")
	}
	r.sync(func() {
		if r.s.Devices[1].Expires != deadline {
			t.Error("link renewed")
		}
	})
	var links, pairs atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := r.Watch(WatchRequest{Action: "link", Value: code}); e == nil {
				links.Add(1)
			}
			if _, e := r.Display("screen-approve", p.Code, false); e == nil {
				pairs.Add(1)
			}
		}()
	}
	wg.Wait()
	if links.Load() != 1 || pairs.Load() != 1 {
		t.Fatal(links.Load(), pairs.Load())
	}
	old, e := r.Display("screen-link", "", false)
	if e != nil {
		t.Fatal(e)
	}
	cfg := config.Defaults()
	if e = r.Manage("end", "", "", cfg); e != nil {
		t.Fatal(e)
	}
	if e = r.Manage("new", "", "", cfg); e != nil {
		t.Fatal(e)
	}
	if _, e = r.Watch(WatchRequest{Action: "link", Value: old}); e == nil {
		t.Fatal("expired session accepted")
	}
}
