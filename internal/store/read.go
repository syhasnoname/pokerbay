package store

import "encoding/json"

func (d *DB) Event(version int, dst any) error {
	var data []byte
	if err := d.db.QueryRow("SELECT detail FROM events WHERE version=?", version).Scan(&data); err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}
