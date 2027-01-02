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

// Snapshot pins one committed version before asynchronous compression begins.
// File-backed rooms use a WAL reader so the single writer can keep playing.
type Snapshot struct {
	tx      *sql.Tx
	reader  *sql.DB
	state   json.RawMessage
	due     int64
	version int
}

func (s *Snapshot) Version() int { return s.version }
func (s *Snapshot) Close() {
	if s.tx != nil {
		s.tx.Rollback()
	}
	if s.reader != nil {
		s.reader.Close()
	}
}

func (d *DB) Snapshot() (*Snapshot, error) {
	db := d.db
	s := &Snapshot{}
	if d.file != nil {
		if err := d.present(); err != nil {
			return nil, err
		}
		ro, err := readOnly(d.path)
		if err != nil {
			return nil, err
		}
		s.reader = ro
		db = ro
	}
	var err error
	s.tx, err = db.Begin()
	if err == nil {
		var raw []byte
		err = s.tx.QueryRow("SELECT state,version,due FROM snapshot,timer WHERE snapshot.id=1 AND timer.id=1").Scan(&raw, &s.version, &s.due)
		s.state = raw
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// Each batch is complete before the next rows are read. Only the first
// carries state and the timer. Event versions must be dense and ordered.
func (s *Snapshot) Walk(emit func(Image) error) error {
	part := Image{State: s.state, Due: s.due}
	flush := func() error {
		err := emit(part)
		part = Image{}
		return err
	}
	const batch = 64
	count := 0
	err := readRows(s.tx, "SELECT version,detail FROM events ORDER BY version", func(rows *sql.Rows) error {
		var n int
		var b []byte
		if e := rows.Scan(&n, &b); e != nil {
			return e
		}
		count++
		if n != count {
			return ErrLedger
		}
		part.Events = append(part.Events, b)
		if len(part.Events) == batch {
			return flush()
		}
		return nil
	})
	if err != nil {
		return err
	}
	if s.version != count {
		return ErrLedger
	}
	err = readRows(s.tx, "SELECT version,seat,delta FROM ledger", func(rows *sql.Rows) error {
		var x Entry
		if e := rows.Scan(&x.Version, &x.Seat, &x.Delta); e != nil {
			return e
		}
		part.Ledger = append(part.Ledger, x)
		if len(part.Ledger) == batch {
			return flush()
		}
		return nil
	})
	if err != nil {
		return err
	}
	err = readRows(s.tx, "SELECT player,op,request,version FROM receipts", func(rows *sql.Rows) error {
		var p Proof
		if e := rows.Scan(&p.Player, &p.Op, &p.Request, &p.Version); e != nil {
			return e
		}
		part.Receipts = append(part.Receipts, p)
		if len(part.Receipts) == batch {
			return flush()
		}
		return nil
	})
	if err != nil {
		return err
	}
	if part.State != nil || len(part.Events)+len(part.Ledger)+len(part.Receipts) > 0 {
		return flush()
	}
	return nil
}

func (b *Image) Append(part Image) {
	if b.State == nil {
		b.State, b.Due = part.State, part.Due
	}
	b.Events = append(b.Events, part.Events...)
	b.Ledger = append(b.Ledger, part.Ledger...)
	b.Receipts = append(b.Receipts, part.Receipts...)
}

func (d *DB) Image() (out Image, err error) {
	s, err := d.Snapshot()
	if err != nil {
		return out, err
	}
	defer s.Close()
	err = s.Walk(func(part Image) error {
		out.Append(part)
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
	db, err := readOnly(path)
	if err != nil {
		return err
	}
	defer db.Close()
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > 3 {
		return errors.New("数据库版本高于当前程序")
	}
	if version == 3 {
		return nil
	}
	b, err := (&DB{db: db}).Image()
	if err != nil {
		return err
	}
	return save(b)
}

func readOnly(path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	name := filepath.ToSlash(abs)
	if name[0] != '/' {
		name = "/" + name
	}
	u := url.URL{Scheme: "file", Path: name, RawQuery: "mode=ro"}
	return sql.Open("sqlite", u.String())
}
