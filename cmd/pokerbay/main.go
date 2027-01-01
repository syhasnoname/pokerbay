package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"time"

	"pokerbay/web"
)

const roomName = "PokerBay"

func main() {
	host := flag.String("host", "", "监听地址，留空时监听所有网络接口")
	port := flag.Int("port", 8080, "HTTP 端口，0 表示由系统分配")
	flag.Parse()
	if flag.NArg() != 0 || *port < 0 || *port > 65535 {
		log.Fatal("用法：pokerbay [--host 地址] [--port 0-65535]")
	}

	server := &http.Server{
		Handler:           newHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(*host, strconv.Itoa(*port)))
	if err != nil {
		log.Fatal(err)
	}
	bound := listener.Addr().(*net.TCPAddr)
	addr := bound.String()
	if bound.IP.IsUnspecified() {
		addr = net.JoinHostPort("localhost", strconv.Itoa(bound.Port))
	}
	fmt.Printf("%s 房间入口 http://%s/\n", roomName, addr)
	log.Fatal(server.Serve(listener))
}

func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/room", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]string{"name": roomName})
	})
	web.Register(mux)
	return mux
}
