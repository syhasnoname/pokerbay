// Package transport binds requests to the seat authorized at connection time.
package transport

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"pokerbay/internal/room"
)

func Register(mux *http.ServeMux, r *room.Room) {
	mux.HandleFunc("POST /api/watch", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		var q room.WatchRequest
		if req.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, req.Body, 2048)).Decode(&q) != nil {
			http.Error(w, "invalid", 400)
			return
		}
		result, err := r.Watch(q)
		if err != nil {
			json.NewEncoder(w).Encode(map[string]string{"Error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(result)
	})
	mux.HandleFunc("POST /api/history", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		var q struct{ Token string }
		if req.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, req.Body, 1024)).Decode(&q) != nil {
			http.Error(w, "invalid", 400)
			return
		}
		data, e := r.History(q.Token)
		if e != nil {
			http.Error(w, "unavailable", 403)
			return
		}
		json.NewEncoder(w).Encode(data)
	})
	mux.HandleFunc("POST /api/records", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var q struct{ Token string }
		if req.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, req.Body, 1024)).Decode(&q) != nil {
			http.Error(w, "invalid", 400)
			return
		}
		data, err := r.Record(q.Token)
		if err != nil {
			http.Error(w, "未找到已封存的个人记录", 403)
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename=pokerbay-records.json")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(data)
	})
	mux.HandleFunc("POST /api/join", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		var j room.Join
		if req.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, req.Body, 2048)).Decode(&j) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		info := r.Info()
		if info.Phase == room.Ended || j.Invite != info.Invite && (j.Invite != "public" || info.Access == "invite") {
			json.NewEncoder(w).Encode(map[string]string{"Error": room.ErrInvite.Error()})
			return
		}
		if j.Token == "" {
			json.NewEncoder(w).Encode(map[string]any{"Spectate": info.Spectate, "Name": info.Name, "Occupied": info.Occupied, "Small": info.Small, "Big": info.Big, "Initial": info.Initial, "Min": info.Min, "Max": info.Max, "Access": info.Access})
			return
		}
		_, err := r.Join(j)
		if err != nil {
			json.NewEncoder(w).Encode(map[string]string{"Error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"OK": true})
	})

	upgrade := websocket.Upgrader{HandshakeTimeout: 5 * time.Second}
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, req *http.Request) {
		c, err := upgrade.Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer c.Close()
		c.SetReadLimit(2048)
		c.SetReadDeadline(time.Now().Add(8 * time.Second))
		var hello struct{ Invite, Token string }
		if c.ReadJSON(&hello) != nil {
			return
		}
		who, err := r.Connect(hello.Invite, hello.Token)
		if err != nil {
			c.WriteJSON(map[string]string{"Error": err.Error()})
			return
		}
		defer r.Disconnect(who)
		stream(c, r, who)
	})
}

// One reader and one writer. Slow clients skip intermediate views and
// reconnect to the last committed version if their write deadline expires.
func stream(c *websocket.Conn, r *room.Room, who room.Identity) {
	alive := func(string) error { return c.SetReadDeadline(time.Now().Add(45 * time.Second)) }
	alive("")
	c.SetPongHandler(alive)
	type incoming struct {
		command room.Command
		at      time.Time
	}
	cmds := make(chan incoming, 1)
	done := make(chan struct{})
	defer close(done)
	go func() {
		defer close(cmds)
		for {
			var cmd room.Command
			if c.ReadJSON(&cmd) != nil {
				return
			}
			select {
			case cmds <- incoming{cmd, time.Now()}:
			case <-done:
				return
			}
		}
	}()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	write := func(data any) error {
		c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return c.WriteJSON(data)
	}
	view, changed := r.Private(who)
	if write(view) != nil || view.Phase == room.Ended {
		return
	}
	r.Synced(who)
	for {
		select {
		case <-ping.C:
			if c.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
				return
			}
		case cmd, ok := <-cmds:
			if !ok {
				return
			}
			ack := r.Perform(who, cmd.command)
			result := struct {
				room.Ack
				Micros int64
			}{ack, time.Since(cmd.at).Microseconds()}
			if write(result) != nil {
				return
			}
		case <-changed:
			view, changed = r.Private(who)
			if write(view) != nil || view.Phase == room.Ended {
				return
			}
		}
	}
}
