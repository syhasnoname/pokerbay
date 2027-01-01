package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"pokerbay/internal/room"
	"pokerbay/internal/transport"
	"strconv"
	"time"

	"pokerbay/web"
)

const roomName = "PokerBay"

func main() {
	host := flag.String("host", "", "监听地址，留空时监听所有网络接口")
	port := flag.Int("port", 8080, "HTTP 端口，0 表示由系统分配")
	data := flag.String("data-dir", "", "数据目录，默认在程序旁的 data 下")
	flag.Parse()
	if flag.NArg() != 0 || *port < 0 || *port > 65535 {
		log.Fatal("用法：pokerbay [--host 地址] [--port 0-65535] [--data-dir 目录]")
	}

	listener, err := net.Listen("tcp", net.JoinHostPort(*host, strconv.Itoa(*port)))
	if err != nil {
		log.Fatal(err)
	}
	if *data == "" {
		exe, err := os.Executable()
		if err != nil {
			log.Fatal(err)
		}
		*data = filepath.Join(filepath.Dir(exe), "data")
	}
	if err := os.MkdirAll(*data, 0700); err != nil {
		log.Fatal(err)
	}
	game, err := room.Open(filepath.Join(*data, "room.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer game.Close()
	mux := http.NewServeMux()
	transport.Register(mux, game)
	mux.Handle("/", newHandler())
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	bound := listener.Addr().(*net.TCPAddr)
	addr := bound.String()
	if bound.IP.IsUnspecified() {
		addr = net.JoinHostPort("localhost", strconv.Itoa(bound.Port))
	}
	fmt.Printf("%s 房间入口 http://%s/\n", roomName, addr)
	invite := func(host string) { fmt.Printf("邀请链接 http://%s/#join=%s\n", host, game.Invite()) }
	invite(addr)
	if bound.IP.IsUnspecified() {
		addresses, _ := net.InterfaceAddrs()
		for _, a := range addresses {
			if network, ok := a.(*net.IPNet); ok && network.IP.To4() != nil && network.IP.IsPrivate() {
				invite(net.JoinHostPort(network.IP.String(), strconv.Itoa(bound.Port)))
			}
		}
	}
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
