package transport

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"pokerbay/internal/room"
)

func TestSession(t *testing.T) {
	r, err := room.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	mux := http.NewServeMux()
	Register(mux, r)
	server := httptest.NewServer(mux)
	defer server.Close()
	j := room.Join{Invite: r.Invite(), Name: "海湾", Token: strings.Repeat("aa", 32)}
	if _, err = r.Join(j); err != nil {
		t.Fatal(err)
	}
	connect := func(j room.Join) *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws", nil)
		if err != nil {
			t.Fatal(err)
		}
		c.SetReadDeadline(time.Now().Add(time.Second))
		if err = c.WriteJSON(j); err != nil {
			t.Fatal(err)
		}
		return c
	}
	for _, bad := range []room.Join{{Invite: "wrong", Token: j.Token}, {Invite: j.Invite, Token: strings.Repeat("ee", 32), Name: "陌生人"}} {
		c := connect(bad)
		var msg room.Ack
		if c.ReadJSON(&msg) != nil || msg.Error == "" {
			t.Fatal(msg)
		}
		c.Close()
	}
	c := connect(j)
	defer c.Close()
	_, data, err := c.ReadMessage()
	if err != nil || strings.Contains(string(data), j.Token) || strings.Contains(string(data), j.Invite) || !strings.Contains(string(data), "海湾") {
		t.Fatal("unexpected public data", err)
	}
}
