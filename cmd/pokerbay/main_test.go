package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoom(t *testing.T) {
	server := httptest.NewServer(newHandler())
	defer server.Close()

	resp, err := server.Client().Get(server.URL + "/api/room")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("unexpected room response: %s %v", resp.Status, resp.Header)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Error("connection check must reach the server")
	}
	var room map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&room); err != nil {
		t.Fatal(err)
	}
	if len(room) != 1 || room["name"] != "PokerBay" {
		t.Fatalf("unexpected public room information: %v", room)
	}
}

func TestEntry(t *testing.T) {
	server := httptest.NewServer(newHandler())
	defer server.Close()
	for _, method := range []string{"GET", "HEAD"} {
		req, err := http.NewRequest(method, server.URL+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
			t.Fatalf("%s /: %s %v", method, resp.Status, resp.Header)
		}
		if method == "HEAD" && len(body) != 0 {
			t.Error("HEAD returned a body")
		}
		if method == "GET" && !strings.Contains(string(body), "房间入口") {
			t.Error("missing room entry")
		}
	}
}

func TestRouteBoundaries(t *testing.T) {
	handler := newHandler()
	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{"POST", "/", 405},
		{"POST", "/api/room", 405},
		{"GET", "/api/rooms/2", 404},
		{"GET", "/assets/", 404},
		{"GET", "/assets/missing.js", 404},
		{"GET", "/docs/pokerbay.html", 404},
		{"GET", "/src/main.ts", 404},
		{"GET", "/go.mod", 404},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}
