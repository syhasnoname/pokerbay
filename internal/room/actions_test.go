package room

import (
	"pokerbay/internal/config"
	"testing"
	"time"
)

func configured(t *testing.T, v config.Values) *Room {
	t.Helper()
	r, err := OpenWith(":memory:", v)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}
func guest(t *testing.T, r *Room, i int) Identity {
	t.Helper()
	j := join(r, i)
	j.Seat = 0
	if _, err := r.Join(j); err != nil {
		t.Fatal(err)
	}
	who, err := r.Connect(j.Invite, j.Token)
	if err != nil {
		t.Fatal(err)
	}
	return who
}
func play(t *testing.T, r *Room, who Identity, action string, n int) {
	t.Helper()
	v, _ := r.Private(who)
	a := r.Perform(who, Command{ID: action + time.Now().String(), Version: v.Version, Hand: v.Hand, Action: action, Amount: n})
	if a.Error != "" {
		t.Fatal(action, a.Error)
	}
}
func TestWaitlist(t *testing.T) {
	cfg := config.Defaults()
	cfg.Seats = 2
	r := configured(t, cfg)
	a, b, c, d, e := guest(t, r, 0), guest(t, r, 1), guest(t, r, 2), guest(t, r, 3), guest(t, r, 4)
	play(t, r, a, "leave", 0)
	play(t, r, b, "leave", 0)
	x, _ := r.Private(c)
	y, _ := r.Private(d)
	if x.SeatOffer != 1 || y.SeatOffer != 2 || y.Paid != 0 {
		t.Fatal(x, y)
	}
	play(t, r, d, "accept", 600)
	r.sync(func() { r.advance(time.UnixMilli(x.Until)) })
	x, _ = r.Private(c)
	y, _ = r.Private(e)
	if x.Status != "idle" || y.SeatOffer != 1 {
		t.Fatal(x, y)
	}
	play(t, r, a, "queue", 0)
	play(t, r, e, "withdraw", 0)
	play(t, r, a, "accept", 0)
	x, _ = r.Private(a)
	if x.Stack != 1000 || x.Paid != 1000 {
		t.Fatal(x)
	}
}

func TestAccess(t *testing.T) {
	cfg := config.Defaults()
	r := configured(t, cfg)
	if r.Manage("access", "approval", "", cfg) != nil {
		t.Fatal()
	}
	j := join(r, 0)
	j.Invite = "public"
	if i, err := r.Join(j); i != -1 || err != nil {
		t.Fatal(i, err)
	}
	w, err := r.Connect(j.Invite, j.Token)
	if err != nil {
		t.Fatal(err)
	}
	x, _ := r.Private(w)
	if x.Status != "pending" || x.Mine != -1 || x.Paid != 0 || x.Board != nil {
		t.Fatal(x)
	}
	if err = r.Manage("approve", j.Name, "", cfg); err != nil {
		t.Fatal(err)
	}
	play(t, r, w, "accept", 1000)
	old := r.Invite()
	r.Manage("end", "", "", cfg)
	r.Manage("new", "", "", cfg)
	if _, err = r.Connect(old, j.Token); err == nil {
		t.Fatal("stale authority")
	}
	if _, err = r.Join(Join{Invite: old, Token: j.Token, Name: "旧"}); err == nil {
		t.Fatal("stale invitation")
	}
}
func TestPreAndTimers(t *testing.T) {
	cfg := config.Defaults()
	cfg.Timer = false
	r := configured(t, cfg)
	a, b := guest(t, r, 0), guest(t, r, 1)
	play(t, r, a, "ready", 0)
	play(t, r, b, "ready", 0)
	tick(t, r)
	play(t, r, b, "pre:check", 0)
	play(t, r, a, "call", 5)
	v, _ := r.Private(b)
	if v.Street != 1 || v.Actor != 1 || v.Due != 0 {
		t.Fatal(v)
	}
	r.Disconnect(b)
	v, _ = r.Private(b)
	if v.Due <= v.Now {
		t.Fatal(v)
	}
	r.sync(func() { r.s.Due -= 12000 })
	b, err := r.Connect(r.Invite(), join(r, 1).Token)
	if err != nil {
		t.Fatal(err)
	}
	r.Disconnect(b)
	v, _ = r.Private(b)
	if v.Due-v.Now > 18100 {
		t.Fatal("reset disconnect budget")
	}
}
func TestRebuy(t *testing.T) {
	cfg := config.Defaults()
	cfg.Approval = true
	cfg.Limit = 1
	r := configured(t, cfg)
	a := guest(t, r, 0)
	guest(t, r, 1)
	r.sync(func() { r.s.Seats[0].Stack = 0; r.s.Seats[0].Away = true; r.s.Seats[1].Stack = 2000 })
	play(t, r, a, "rebuy", 500)
	v, _ := r.Private(a)
	if v.Stack != 0 || v.Paid != 1000 || v.Request != 500 {
		t.Fatal(v)
	}
	if err := r.Manage("grant", join(r, 0).Name, "", cfg); err != nil {
		t.Fatal(err)
	}
	v, _ = r.Private(a)
	if v.Stack != 500 || v.Paid != 1500 || v.Rebuy || v.Away {
		t.Fatal(v)
	}
}

func TestBankAndBoundaries(t *testing.T) {
	cfg := config.Defaults()
	r := configured(t, cfg)
	ready(t, r)
	r.sync(func() {
		for i := range 2 {
			r.s.Seats[i].Hands = 9
			r.s.Seats[i].Bank = 55000
		}
		r.s.Due = time.Now().Add(49 * time.Second).UnixMilli()
	})
	act(t, r, 0, "fold", 0)
	x, _ := r.View(0)
	y, _ := r.View(1)
	if x.Bank < 58000 || x.Bank > 59000 || y.Bank != 60000 {
		t.Fatal(x.Bank, y.Bank)
	}
	act(t, r, 0, "move", 4)
	z, _ := r.View(3)
	if z.Bank != x.Bank || z.Stack != x.Stack {
		t.Fatal(z.Bank, z.Stack)
	}
}
func TestTimeoutSitOut(t *testing.T) {
	cfg := config.Defaults()
	cfg.Timeouts = 1
	r := configured(t, cfg)
	ready(t, r)
	tick(t, r)
	x, _ := r.View(0)
	if !x.Away || x.Bank != 0 {
		t.Fatal(x.Away, x.Bank)
	}
	tick(t, r)
	x, _ = r.View(0)
	if x.Phase != Lobby {
		t.Fatal(x.Phase)
	}
}
