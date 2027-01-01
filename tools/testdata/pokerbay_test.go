// Runs in the pinned upstream loop package using its in-memory runtime.
// No real provider, worktree merge or project backlog is used.
package loop

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/poteto/noodle/config"
	loopruntime "github.com/poteto/noodle/runtime"
)

func TestPokerbaySupervision(t *testing.T) {
	for _, committed := range []bool{false, true} {
		project := t.TempDir()
		dir := filepath.Join(project, ".noodle")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		path := writeTestOrders(t, dir, OrdersFile{Orders: []Order{
			testOrder("3", "execute", "execute", "codex", "gpt-6.3-astra"),
		}})
		rt := newMockRuntime()
		wt := &fakeWorktree{}
		adapter := &fakeAdapterRunner{}
		l := New(project, "noodle", config.DefaultConfig(), Dependencies{
			Runtimes: map[string]loopruntime.Runtime{"process": rt}, Worktree: wt,
			Adapter: adapter, Mise: &fakeMise{}, Monitor: fakeMonitor{}, Registry: testLoopRegistry(),
			Now: time.Now, OrdersFile: path,
		})
		cycle := func() {
			if err := l.Cycle(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		cycle()
		if len(rt.sessions) != 1 || len(wt.created) != 1 {
			t.Fatal("unexpected dispatch", len(rt.sessions), wt.created)
		}
		wt.hasUnmergedCommits = map[string]bool{wt.created[0]: committed}
		for _, session := range rt.sessions {
			session.complete("completed")
		}
		for range 50 {
			cycle()
			if len(l.cooks.activeCooksByOrder) == 0 {
				break
			}
			time.Sleep(time.Millisecond)
		}
		if len(adapter.doneCalls) != 0 || len(wt.merged) != 0 {
			t.Fatal("unapproved completion")
		}
		reviews, err := ReadPendingReview(dir)
		if err != nil {
			t.Fatal(err)
		}
		if committed {
			if len(reviews) != 1 || reviews[0].OrderID != "3" {
				t.Fatal(reviews)
			}
			if err := l.controlMerge("3"); err != nil {
				t.Fatal(err)
			}
			if len(adapter.doneCalls) != 1 || adapter.doneCalls[0] != "3" || len(wt.merged) != 1 {
				t.Fatal("missing callback", adapter.doneCalls, wt.merged)
			}
		} else {
			orders, err := readOrders(path)
			if err != nil || len(orders.Orders) != 1 || orders.Orders[0].Status != OrderStatusFailed || len(reviews) != 0 {
				t.Fatal("empty execution did not fail", err, orders)
			}
		}
	}
}
