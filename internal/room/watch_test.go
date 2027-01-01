package room

import (
	"pokerbay/internal/config"
	"testing"
	"time"
)

func TestAudience(t *testing.T) {
	rules := config.Defaults()
	rules.Delay = 60
	rules.DisplayDelay = 15
	r, e := OpenWith(":memory:", rules)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	ready(t, r)
	w, e := r.Watch(WatchRequest{Action: "watch", Invite: r.Invite()})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.Connect(r.Invite(), w.Token); e == nil {
		t.Fatal("audience seated")
	}
	p, e := r.Watch(WatchRequest{Action: "pair"})
	if e != nil || p.Table != nil || p.Expires-time.Now().UnixMilli() > 300000 {
		t.Fatal(p, e)
	}
	if _, e = r.Display("screen-approve", p.Code, true); e != nil {
		t.Fatal(e)
	}
	if _, e = r.Display("screen-approve", p.Code, true); e == nil {
		t.Fatal("reused code")
	}
	code, e := r.Display("screen-link", "", false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.Watch(WatchRequest{Action: "link", Value: code}); e != nil {
		t.Fatal(e)
	}
	if _, e = r.Watch(WatchRequest{Action: "link", Value: code}); e == nil {
		t.Fatal("reused link")
	}
	act(t, r, 0, "chat:All In", 0)
	act(t, r, 0, "fold", 0)
	if e = r.Manage("end", "", "", rules); e != nil {
		t.Fatal(e)
	}
	rules.DisplayDelay = 0
	if e = r.Manage("new", "", "", rules); e != nil {
		t.Fatal(e)
	}
	r.sync(func() {
		for i, delay := range []int64{60000, 15000, 15000} {
			d := r.s.Devices[i]
			end := d.Tracks[0].Until - 3000
			if !d.valid(end) || d.valid(end+3000) != (i == 1) {
				t.Error("session expiry", i)
			}
			a, e := r.audience(d, end-delay)
			if e != nil || a.Table != nil {
				t.Error("early", i, e)
			}
			a, e = r.audience(d, end)
			if e != nil || a.Table == nil || a.Table.Phase != Result || a.Table.Mine != -1 || a.Table.Seats[0].Cards != nil || a.Table.Seats[1].Cards != nil || a.Table.Messages[2].Text != "All In" {
				t.Error("tail", i, a, e)
			}
		}
	})
	if _, e = r.Display("screen-revoke", r.Info().Devices[1].ID, false); e != nil {
		t.Fatal(e)
	}
	if _, e = r.Watch(WatchRequest{Action: "poll", Token: p.Token}); e == nil {
		t.Fatal("revoked")
	}
	if e = r.Manage("spectate", "", "", rules); e != nil {
		t.Fatal(e)
	}
	if _, e = r.Watch(WatchRequest{Action: "poll", Token: w.Token}); e == nil {
		t.Fatal("disabled")
	}
}
