package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"pokerbay/internal/backup"
	"pokerbay/internal/config"
	"pokerbay/internal/room"
	"pokerbay/internal/store"
	"pokerbay/internal/transport"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"pokerbay/web"
)

const roomName = "PokerBay"

func main() {
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	opts, err := config.Load(filepath.Dir(exe), os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if opts.Supervise && os.Getenv("POKERBAY_WORKER") == "" {
		opts.Close()
		if err := supervise(exe, os.Args[1:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	defer opts.Close()
	if err := serve(opts); err != nil {
		log.Fatal(err)
	}
}
func serve(opts *config.Options) error {
	listener, err := net.Listen("tcp", net.JoinHostPort(opts.Host, strconv.Itoa(opts.Port)))
	if err != nil {
		return err
	}
	defer listener.Close()
	marker := opts.DB() + ".active"
	if _, err := os.Stat(marker); err == nil {
		if file, e := os.Stat(opts.DB()); e != nil || file.Size() == 0 {
			return fmt.Errorf("原数据库不可用，停止启动，请检查存储 %s", opts.DB())
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	var vault *backup.Vault
	if opts.Mode == "persistent" {
		vault, err = backup.Open(opts.Values)
		if err != nil {
			return err
		}
		err = store.BeforeUpgrade(opts.DB(), func(b store.Image) error {
			if _, err := room.Inspect(b); err != nil {
				return err
			}
			_, err := vault.Save(backup.Upgrade, b, time.Now())
			return err
		})
		if err != nil {
			return fmt.Errorf("升级前检查未通过，保留原库: %w", err)
		}
	}
	game, err := room.OpenWith(opts.DB(), opts.Values)
	if err != nil {
		return err
	}
	if err := config.Write(marker, []byte("PokerBay room v3\n")); err != nil {
		game.Close()
		return err
	}
	mux := http.NewServeMux()
	transport.Register(mux, game)
	admin, entry, err := transport.Management(mux, game, opts)
	if err != nil {
		return err
	}
	stopBackups := admin.Backups(vault)
	mux.Handle("/", handler(opts.Name))
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	bound := listener.Addr().(*net.TCPAddr)
	addr := bound.String()
	if bound.IP.IsUnspecified() {
		addr = net.JoinHostPort("localhost", strconv.Itoa(bound.Port))
	}
	scheme := "http://"
	cert, key := os.Getenv("POKERBAY_TLS_CERT"), os.Getenv("POKERBAY_TLS_KEY")
	if cert != "" || key != "" {
		scheme = "https://"
	}
	fmt.Printf("%s 房间入口 %s%s/\n", opts.Name, scheme, addr)
	invite := func(host string) {
		if game.Invite() != "" {
			fmt.Printf("邀请链接 %s%s/#join=%s\n", scheme, host, game.Invite())
		}
	}
	invite(addr)
	adminURL := scheme + addr + "/#admin=" + entry
	fmt.Println("一次性管理入口", adminURL)
	if opts.OpenBrowser || (runtime.GOOS == "windows" && len(os.Args) == 1) {
		command := exec.Command("xdg-open", adminURL)
		if runtime.GOOS == "windows" {
			command = exec.Command("rundll32", "url.dll,FileProtocolHandler", adminURL)
		}
		if runtime.GOOS == "darwin" {
			command = exec.Command("open", adminURL)
		}
		if e := command.Start(); e == nil {
			go command.Wait()
		}
	}
	if bound.IP.IsUnspecified() {
		addresses, _ := net.InterfaceAddrs()
		for _, a := range addresses {
			if network, ok := a.(*net.IPNet); ok && network.IP.To4() != nil && network.IP.IsPrivate() {
				lan := net.JoinHostPort(network.IP.String(), strconv.Itoa(bound.Port))
				invite(lan)
				fmt.Println("局域网管理入口", scheme+lan+"/#admin="+entry)
			}
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() { <-ctx.Done(); server.Close() }()
	if scheme == "https://" {
		err = server.ServeTLS(listener, cert, key)
	} else {
		err = server.Serve(listener)
	}
	stopBackups()
	if err != http.ErrServerClosed {
		return err
	}
	if err = game.Close(); err != nil {
		return err
	}
	if opts.Mode == "temporary" {
		if err := os.Remove(marker); err != nil {
			return err
		}
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if err := os.Remove(opts.DB() + suffix); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

func newHandler() http.Handler { return handler(roomName) }
func handler(name string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/room", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]string{"name": name})
	})
	web.Register(mux)
	return mux
}
