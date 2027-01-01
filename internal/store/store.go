// Package store persists one authoritative room and its append-only audit trail.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"

	_ "modernc.org/sqlite"
)

type DB struct {
	db   *sql.DB
	file os.FileInfo
	path string
}

func Open(path string) (*DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
 PRAGMA journal_mode=WAL;
 PRAGMA synchronous=FULL;
 PRAGMA busy_timeout=3000;
 CREATE TABLE IF NOT EXISTS heartbeat(id INTEGER PRIMARY KEY,at INTEGER);
 CREATE TABLE IF NOT EXISTS snapshot(id INTEGER PRIMARY KEY CHECK(id=1), state BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS events(version INTEGER PRIMARY KEY, detail BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS ledger(version INTEGER, seat INTEGER, delta INTEGER NOT NULL, PRIMARY KEY(version,seat));
 CREATE TABLE IF NOT EXISTS timer(id INTEGER PRIMARY KEY CHECK(id=1), version INTEGER, due INTEGER);
 CREATE TABLE IF NOT EXISTS receipts(player TEXT, op TEXT, request BLOB NOT NULL, version INTEGER, PRIMARY KEY(player,op)); PRAGMA user_version=3;`)
	if err != nil {
		db.Close()
		return nil, err
	}
	d := &DB{db: db, path: path}
	if path != ":memory:" {
		d.file, err = os.Stat(path)
		if err != nil {
			db.Close()
			return nil, err
		}
	}
	return d, nil
}
func (d *DB) Close() error { return d.db.Close() }
func (d *DB) Load(dst any) (bool, error) {
	var data []byte
	err := d.db.QueryRow("SELECT state FROM snapshot WHERE id=1").Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(data, dst)
}

var ErrConflict = errors.New("操作编号重复且内容不同")

type Receipt struct {
	Player, Op string
	Request    []byte
}

func (d *DB) Lookup(r Receipt) (int, error) {
	var version int
	var data []byte
	err := d.db.QueryRow("SELECT request,version FROM receipts WHERE player=? AND op=?", r.Player, r.Op).Scan(&data, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if string(data) != string(r.Request) {
		return 0, ErrConflict
	}
	return version, nil
}

type Change struct {
	Version         int
	Due             int64
	Snapshot, Event any
	Delta           map[int]int
	Receipt         *Receipt
}

func (d *DB) Save(c Change) error {
	if err := d.present(); err != nil {
		return err
	}
	snapshot, err := json.Marshal(c.Snapshot)
	if err != nil {
		return err
	}
	event, err := json.Marshal(c.Event)
	if err != nil {
		return err
	}
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Version uniqueness also fences off a stale writer.
	if _, err = tx.Exec("INSERT INTO events VALUES(?,?)", c.Version, event); err != nil {
		return err
	}
	if _, err = tx.Exec("REPLACE INTO snapshot VALUES(1,?)", snapshot); err != nil {
		return err
	}
	if _, err = tx.Exec("REPLACE INTO timer VALUES(1,?,?)", c.Version, c.Due); err != nil {
		return err
	}
	for seat, delta := range c.Delta {
		if _, err = tx.Exec("INSERT INTO ledger VALUES(?,?,?)", c.Version, seat, delta); err != nil {
			return err
		}
	}
	if r := c.Receipt; r != nil {
		if _, err = tx.Exec("INSERT INTO receipts VALUES(?,?,?,?)", r.Player, r.Op, r.Request, c.Version); err != nil {
			return err
		}
	}
	return tx.Commit()
}
