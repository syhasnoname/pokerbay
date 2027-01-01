package room

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func join(r *Room, i int) Join {
	return Join{Invite: r.Invite(), Name: fmt.Sprint("玩家", i), Token: fmt.Sprintf("%064x", i+1), Seat: i + 1, Avatar: i}
}

func ready(t *testing.T, r *Room) {
	t.Helper()
	for i := 0; i < 2; i++ {
		if seat, err := r.Join(join(r, i)); err != nil || seat != i {
			t.Fatal(seat, err)
		}
		act(t, r, i, "ready", 0)
	}
	v, _ := r.View(0)
	if v.Phase != Countdown {
		t.Fatal(v)
	}
	tick(t, r)
}
func act(t *testing.T, r *Room, i int, a string, n int) {
	t.Helper()
	v, _ := r.View(i)
	if ack := r.Apply(i, Command{fmt.Sprint(v.Version), v.Version, v.Hand, a, n}); ack.Error != "" {
		t.Fatal(ack)
	}
}
func tick(t *testing.T, r *Room) {
	t.Helper()
	var err error
	r.sync(func() { err = r.advance(time.UnixMilli(r.s.Due)) })
	if err != nil {
		t.Fatal(err)
	}
}

func TestHand(t *testing.T) {
	r, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ready(t, r)
	v, _ := r.View(0)
	if v.Pot != 15 || v.Actor != 0 || v.Hand != 1 || len(v.Seats[0].Cards) != 2 || v.Seats[1].Cards != nil || v.Board != nil {
		t.Fatal(v)
	}
	if _, err = r.Join(join(r, 3)); err != nil {
		t.Fatal(err)
	}
	act(t, r, 0, "call", 5)
	act(t, r, 1, "check", 0)
	for i := 1; i <= 3; i++ {
		v, _ = r.View(1)
		if v.Street != i || v.Actor != 1 || len(v.Board) != i+2 || v.Seats[3].In || v.Seats[0].Cards != nil {
			t.Fatal(v)
		}
		act(t, r, 1, "check", 0)
		act(t, r, 0, "check", 0)
	}
	v, _ = r.View(0)
	if v.Phase != Result || v.Seats[0].Stack+v.Seats[1].Stack != 2000 || v.Seats[0].Won+v.Seats[1].Won != 20 {
		t.Fatal(v)
	}
	tick(t, r)
	v, _ = r.View(1)
	if v.Hand != 2 || v.Dealer != 1 || !v.Seats[3].In {
		t.Fatal(v)
	}
}

func TestConcurrentRetryAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "room.db")
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ready(t, r)
	v, _ := r.View(0)
	j := join(r, 0)
	cmd := Command{"once", v.Version, 1, "call", 5}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if ack := r.Apply(0, cmd); ack.Version != v.Version+1 || ack.Error != "" {
				t.Error(ack)
			}
		})
	}
	wg.Wait()
	r.Close()
	r, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if seat, err := r.Join(j); err != nil || seat != 0 {
		t.Fatal(seat, err)
	}
	if ack := r.Apply(0, cmd); ack.Version != v.Version+1 {
		t.Fatal(ack)
	}
	cmd.Amount = 6
	if ack := r.Apply(0, cmd); ack.Error == "" {
		t.Fatal(ack)
	}
	got, _ := r.View(0)
	if got.Version != v.Version+1 || got.Seats[0].Stack != 990 || got.Pot != 20 || got.Due == 0 || got.Seats[0].Cards[0] != v.Seats[0].Cards[0] {
		t.Fatal(got)
	}
}

func TestTimeoutAndAllIn(t *testing.T) {
	r, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ready(t, r)
	act(t, r, 0, "raise", 1000)
	v, _ := r.View(1)
	if v.Seats[0].Cards != nil {
		t.Fatal(v)
	}
	act(t, r, 1, "call", 990)
	for i := 0; i < 3; i++ {
		v, _ = r.View(1)
		if v.Street != i || v.Actor != -1 || len(v.Seats[0].Cards) != 2 {
			t.Fatal(v)
		}
		tick(t, r)
	}
	v, _ = r.View(1)
	if v.Phase != Result || v.Seats[0].Stack+v.Seats[1].Stack != 2000 {
		t.Fatal(v)
	}
}

func TestCountdownAndFold(t *testing.T) {
	r, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ready(t, r)
	tick(t, r)
	v, _ := r.View(0)
	if v.Phase != Result || v.Seats[1].Cards != nil || v.Seats[1].Returned != 5 || v.Seats[1].Won != 10 || v.Seats[1].Stack != 1005 {
		t.Fatal(v)
	}
}

func TestSixReadyFromSameView(t *testing.T) {
	r, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for i := range Size {
		if _, err = r.Join(join(r, i)); err != nil {
			t.Fatal(err)
		}
	}
	v, _ := r.View(0)
	for i := range Size {
		if ack := r.Apply(i, Command{"ready", v.Version, 0, "ready", 0}); ack.Error != "" {
			t.Fatal(ack)
		}
	}
	if ack := r.Apply(0, Command{"old", v.Version, 0, "cancel", 0}); ack.Error == "" {
		t.Fatal("accepted stale cancellation")
	}
	act(t, r, 0, "cancel", 0)
	v, _ = r.View(0)
	if v.Phase != Lobby || v.Due != 0 {
		t.Fatal(v)
	}
	act(t, r, 0, "ready", 0)
	tick(t, r)
	for i := range Size {
		v, _ = r.View(i)
		if v.Hand != 1 || v.Actor != 3 || len(v.Seats[i].Cards) != 2 {
			t.Fatal(v)
		}
		for j, p := range v.Seats {
			if i != j && p.Cards != nil {
				t.Fatal("exposed private cards")
			}
		}
	}
}
