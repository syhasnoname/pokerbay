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
	mux.HandleFunc("POST /api/join", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		var j room.Join
		if req.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, req.Body, 2048)).Decode(&j) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		if j.Invite != r.Invite() {
			json.NewEncoder(w).Encode(map[string]string{"Error": room.ErrInvite.Error()})
			return
		}
		if j.Token == "" {
			v, _ := r.View(-1)
			occupied := make([]bool, len(v.Seats))
			for i, p := range v.Seats {
				occupied[i] = p.Name != ""
			}
			json.NewEncoder(w).Encode(map[string]any{"Occupied": occupied})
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
		seat, err := r.Join(room.Join{Invite: hello.Invite, Token: hello.Token})
		if err != nil {
			c.WriteJSON(map[string]string{"Error": err.Error()})
			return
		}
		stream(c, r, seat)
	})
}

// One reader and one writer. Slow clients skip intermediate views and
// reconnect to the last committed version if their write deadline expires.
func stream(c *websocket.Conn, r *room.Room, seat int) {
	alive := func(string) error { return c.SetReadDeadline(time.Now().Add(45 * time.Second)) }
	alive("")
	c.SetPongHandler(alive)
	cmds := make(chan room.Command, 1)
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
			case cmds <- cmd:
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
	view, changed := r.View(seat)
	if write(view) != nil {
		return
	}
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
			if write(r.Apply(seat, cmd)) != nil {
				return
			}
		case <-changed:
			view, changed = r.View(seat)
			if write(view) != nil {
				return
			}
		}
	}
}
