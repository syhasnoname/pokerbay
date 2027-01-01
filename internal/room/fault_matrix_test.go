package room

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pokerbay/internal/config"
)

// Abort the event INSERT inside the real SQLite transaction. These synthetic
// errors exercise the retry path without damaging a disk or a user database.
func TestFaultMatrix(t *testing.T) {
	for _, mode := range []string{"temporary", "persistent"} {
		for _, tc := range []struct {
			message, label string
			auto           bool
		}{
			{"busy", "短暂写入失败", true},
			{"database or disk is full", "磁盘空间不足", true},
			{"disk i/o error", "存储设备离线", true},
			{"database disk image is malformed", "数据库损坏", false},
			{"", "数据一致性异常", false},
		} {
			t.Run(mode+"/"+tc.label, func(t *testing.T) {
				cfg := config.Defaults()
				cfg.Mode = mode
				cfg.Small = 50
				cfg.Big = 100
				file := filepath.Join(t.TempDir(), mode+".db")
				r, err := OpenWith(file, cfg)
				if err != nil {
					t.Fatal(err)
				}
				defer r.Close()
				ready(t, r)
				if err = r.Manage("end", "", "", cfg); err != nil {
					t.Fatal(err)
				}
				before, _ := r.View(0)
				cmd := Command{"call-once", before.Version, 1, "call", 50}
				db, err := sql.Open("sqlite", file)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				execute := func(q string) {
					t.Helper()
					if _, e := db.Exec(q); e != nil {
						t.Fatal(e)
					}
				}
				r.sync(func() { r.nowTick = time.Now().Add(time.Hour).UnixMilli() })
				if tc.message != "" {
					execute("CREATE TRIGGER interrupt BEFORE INSERT ON events BEGIN SELECT RAISE(ABORT,'" + tc.message + "'); END")
					ack := r.Apply(0, cmd)
					if !ack.Pending || ack.Error == "" {
						t.Fatal("unconfirmed action not locked")
					}
					execute("DROP TRIGGER interrupt")
				} else {
					execute("UPDATE ledger SET delta=delta+1 WHERE seat=0 AND version=(SELECT min(version) FROM ledger WHERE seat=0)")
					r.sync(func() { r.freeze(r.s.check(r.db)) })
					if r.Recheck() == nil {
						t.Fatal("ledger mismatch resumed")
					}
					execute("UPDATE ledger SET delta=delta-1 WHERE seat=0 AND version=(SELECT min(version) FROM ledger WHERE seat=0)")
				}
				frozen, _ := r.View(0)
				if !strings.HasPrefix(frozen.Fault, tc.label) || frozen.Version != before.Version || frozen.Stack != before.Stack || frozen.Due != before.Due || !frozen.Last {
					t.Fatalf("freeze: %q", frozen.Fault)
				}
				if ack := r.Apply(0, cmd); ack.Error == "" {
					t.Fatal("write during freeze")
				}
				r.sync(func() {
					if r.retry != tc.auto {
						t.Error("incorrect retry policy")
					}
					r.nowTick = 0
					r.clock(time.Now())
				})
				if !tc.auto {
					if r.Info().Fault == "" {
						t.Fatal("resumed before operator check")
					}
					if err = r.Recheck(); err != nil {
						t.Fatal(err)
					}
				}
				if r.Info().Fault != "" {
					t.Fatal("did not resume")
				}
				r.sync(func() { r.clock(time.UnixMilli(r.recoverUntil)) })
				if tc.message == "" {
					// No attempt reached SQLite before the ledger check, so issue a fresh action.
					v, _ := r.View(0)
					cmd.Version = v.Version
				}
				first := r.Apply(0, cmd)
				second := r.Apply(0, cmd)
				v, _ := r.View(0)
				if first.Error != "" || second.Error != "" || first.Version != second.Version || v.Stack != 900 || v.Pot != 200 || v.Actor != 1 || !v.Last {
					t.Fatal(first, second, v.Stack, v.Pot, v.Actor)
				}
			})
		}
	}
}
