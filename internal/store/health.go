package store

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
)

var ErrOffline = errors.New("original database unavailable")
var ErrLedger = errors.New("ledger inconsistent")
var ErrCorrupt = errors.New("invalid database")

func (d *DB) present() error {
	if d.file == nil {
		return nil
	}
	info, err := os.Stat(d.path)
	if err != nil || !os.SameFile(info, d.file) {
		return ErrOffline
	}
	return nil
}
func (d *DB) Check(version int, stacks []int) error {
	if err := d.present(); err != nil {
		return err
	}
	var text string
	if err := d.db.QueryRow("PRAGMA quick_check").Scan(&text); err != nil {
		return err
	}
	if text != "ok" {
		return ErrCorrupt
	}
	var v, n, bad int
	if err := d.db.QueryRow(`SELECT max(version),count(*),(SELECT count(*) FROM receipts r LEFT JOIN events e USING(version) WHERE e.version IS NULL) FROM events`).Scan(&v, &n, &bad); err != nil {
		return err
	}
	if v != version || v != n || bad > 0 {
		return ErrLedger
	}
	for i, stack := range stacks {
		var sum int
		if err := d.db.QueryRow("SELECT coalesce(sum(delta),0) FROM ledger WHERE seat=?", i).Scan(&sum); err != nil {
			return err
		}
		if sum != stack {
			return fmt.Errorf("%w: seat %d", ErrLedger, i)
		}
	}
	return nil
}
func (d *DB) Beat(ms int64) error {
	if err := d.present(); err != nil {
		return err
	}
	_, err := d.db.Exec("REPLACE INTO heartbeat VALUES(1,?)", ms)
	return err
}
func (d *DB) Last() int64 {
	var ms int64
	d.db.QueryRow("SELECT at FROM heartbeat WHERE id=1").Scan(&ms)
	return ms
}
func Fault(err error) (string, bool) {
	msg := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, ErrLedger):
		return "数据一致性异常 · 核对账目后手动复核", false
	case errors.Is(err, ErrCorrupt) || strings.Contains(msg, "malformed") || strings.Contains(msg, "not a database"):
		return "数据库损坏 · 修复原库后手动复核", false
	case errors.Is(err, syscall.ENOSPC) || strings.Contains(msg, "database or disk is full"):
		return "磁盘空间不足 · 请释放空间，正在自动复查", true
	case errors.Is(err, ErrOffline) || strings.Contains(msg, "disk i/o") || strings.Contains(msg, "unable to open"):
		return "存储设备离线 · 等待原设备自动重连", true
	default:
		return "短暂写入失败 · 正在核对回执并自动重试", true
	}
}
