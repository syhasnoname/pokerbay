package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
)

// Image is a logical backup. No SQL or schema definitions from a supplied file
// are executed. Each table is read from the same SQLite transaction.
type Entry struct{ Version, Seat, Delta int }
type Proof struct {
	Player, Op string
	Request    []byte
	Version    int
}
type Image struct {
	State    json.RawMessage
	Events   []json.RawMessage
	Ledger   []Entry
	Receipts []Proof
	Due      int64
}

func readRows(tx *sql.Tx, query string, read func(*sql.Rows) error) error {
	rows, err := tx.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err = read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
func (d *DB) Image() (out Image, err error) {
	tx, err := d.db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	var raw []byte
	var version int
	err = tx.QueryRow("SELECT state,version,due FROM snapshot,timer WHERE snapshot.id=1 AND timer.id=1").Scan(&raw, &version, &out.Due)
	if err != nil {
		return
	}
	out.State = raw
	err = readRows(tx, "SELECT version,detail FROM events ORDER BY version", func(rows *sql.Rows) error {
		var n int
		var b []byte
		if e := rows.Scan(&n, &b); e != nil {
			return e
		}
		if n != len(out.Events)+1 {
			return ErrLedger
		}
		out.Events = append(out.Events, b)
		return nil
	})
	if err != nil {
		return
	}
	if version != len(out.Events) {
		return out, ErrLedger
	}
	err = readRows(tx, "SELECT version,seat,delta FROM ledger", func(rows *sql.Rows) error {
		var x Entry
		if e := rows.Scan(&x.Version, &x.Seat, &x.Delta); e != nil {
			return e
		}
		out.Ledger = append(out.Ledger, x)
		return nil
	})
	if err != nil {
		return
	}
	err = readRows(tx, "SELECT player,op,request,version FROM receipts", func(rows *sql.Rows) error {
		var p Proof
		if e := rows.Scan(&p.Player, &p.Op, &p.Request, &p.Version); e != nil {
			return e
		}
		out.Receipts = append(out.Receipts, p)
		return nil
	})
	return
}

// Replace is the only cutover point. An error or process interruption before
// commit leaves all five original tables intact.
func (d *DB) Replace(b Image) error {
	if err := d.present(); err != nil {
		return err
	}
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM snapshot;DELETE FROM events;DELETE FROM receipts;DELETE FROM ledger;DELETE FROM timer;DELETE FROM heartbeat;"); err != nil {
		return err
	}
	for i, e := range b.Events {
		if _, err = tx.Exec("INSERT INTO events VALUES(?,?)", i+1, []byte(e)); err != nil {
			return err
		}
	}
	for _, e := range b.Ledger {
		if _, err = tx.Exec("INSERT INTO ledger VALUES(?,?,?)", e.Version, e.Seat, e.Delta); err != nil {
			return err
		}
	}
	for _, e := range b.Receipts {
		if _, err = tx.Exec("INSERT INTO receipts VALUES(?,?,?,?)", e.Player, e.Op, e.Request, e.Version); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("INSERT INTO timer VALUES(1,?,?)", len(b.Events), b.Due); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO snapshot VALUES(1,?)", []byte(b.State)); err != nil {
		return err
	}
	return tx.Commit()
}

// BeforeUpgrade inspects the existing schema read-only, before Open runs DDL.
func BeforeUpgrade(path string, save func(Image) error) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	name := filepath.ToSlash(abs)
	if name[0] != '/' {
		name = "/" + name
	}
	u := url.URL{Scheme: "file", Path: name, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > 2 {
		return errors.New("数据库版本高于当前程序")
	}
	if version == 2 {
		return nil
	}
	b, err := (&DB{db: db}).Image()
	if err != nil {
		return err
	}
	return save(b)
}
