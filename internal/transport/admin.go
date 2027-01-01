package transport

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"
	"golang.org/x/crypto/bcrypt"
	"pokerbay/internal/backup"
	"pokerbay/internal/config"
	"pokerbay/internal/room"
)

type principal struct {
	Admin   bool
	Expires time.Time
}
type Admin struct {
	vault       *backup.Vault
	export      challenge
	restore     staged
	refresh     chan struct{}
	mu          sync.Mutex
	game        *room.Room
	opts        *config.Options
	once, owner string
	pass        []byte
	sessions    map[string]principal
	last        time.Time
	failures    int
	retry       time.Time
}
type request struct {
	Secret                         string
	Upload                         []byte
	Confirm                        bool
	Action, Value, Password, Token string
	Changes                        config.Fields
}

func Management(mux *http.ServeMux, game *room.Room, o *config.Options) (*Admin, string, error) {
	a := &Admin{refresh: make(chan struct{}, 1), game: game, opts: o, once: rand.Text(), sessions: map[string]principal{}}
	path := filepath.Join(o.Data, "administrator")
	if o.Reset {
		if e := os.Remove(path); e != nil && !os.IsNotExist(e) {
			return nil, "", e
		}
	}
	hash, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, "", err
	}
	a.pass = hash
	if pass := os.Getenv("POKERBAY_ADMIN_PASSWORD"); pass != "" && len(hash) == 0 && !o.Reset {
		if err = a.setPassword(pass); err != nil {
			return nil, "", err
		}
	}
	mux.HandleFunc("POST /api/manage", a.handle)
	return a, a.once, nil
}
func (a *Admin) setPassword(p string) error {
	if len(p) < 10 {
		return errors.New("管理员密码至少 10 字节")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err = config.Write(filepath.Join(a.opts.Data, "administrator"), hash); err != nil {
		return err
	}
	a.pass = hash
	return nil
}
func local(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	name := r.Host
	if h, _, e := net.SplitHostPort(name); e == nil {
		name = h
	}
	return net.ParseIP(host).IsLoopback() && (name == "localhost" || net.ParseIP(strings.Trim(name, "[]")).IsLoopback()) && r.Header.Get("Forwarded") == "" && r.Header.Get("X-Forwarded-For") == ""
}
func match(a, b string) bool { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func (a *Admin) login(q request) (map[string]any, error) {
	admin := match(a.once, q.Token)
	owner := match(a.owner, q.Token)
	if !admin && !owner && q.Password != "" && len(a.pass) > 0 && time.Now().After(a.retry) {
		admin = bcrypt.CompareHashAndPassword(a.pass, []byte(q.Password)) == nil
		if !admin {
			a.failures++
			if a.failures >= 5 {
				a.retry = time.Now().Add(time.Minute)
				a.failures = 0
			}
		}
	}
	if !admin && !owner {
		return nil, errors.New("入口无效、已使用或密码错误")
	}
	if admin {
		if match(a.once, q.Token) {
			a.once = ""
		}
		a.failures = 0
	} else {
		a.owner = ""
	}
	token := rand.Text()
	a.sessions[token] = principal{admin, time.Now().Add(12 * time.Hour)}
	return map[string]any{"Token": token, "Admin": admin}, nil
}
func (a *Admin) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	var q request
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<20)).Decode(&q) != nil {
		http.Error(w, "invalid", 400)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	result, err := a.perform(w, r, q)
	if err != nil {
		result = map[string]any{"Error": err.Error()}
	}
	if result != nil {
		json.NewEncoder(w).Encode(result)
	}
}
func (a *Admin) perform(w http.ResponseWriter, r *http.Request, q request) (map[string]any, error) {
	if q.Action == "login" {
		return a.login(q)
	}
	id := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	who, ok := a.sessions[id]
	if (q.Action == "key" || q.Action == "collect") && a.vault != nil {
		return a.exportKey(r, id, q)
	}
	if !ok || time.Now().After(who.Expires) {
		return nil, errors.New("请重新登录")
	}
	a.game.Manager(id, q.Action != "logout")
	result := map[string]any{"Admin": who.Admin}
	switch q.Action {
	case "status":
	case "screen-link", "screen-approve", "screen-revoke", "watch-approve":
		value, e := a.game.Display(q.Action, q.Value, q.Confirm)
		if e != nil {
			return nil, e
		}
		result["Screen"] = value
	case "qr":
		if len(q.Value) > 512 || !strings.HasPrefix(q.Value, "http") {
			return nil, errors.New("请设置可访问的地址")
		}
		data, err := qrcode.Encode(q.Value, qrcode.Medium, 256)
		if err != nil {
			return nil, err
		}
		result["QR"] = base64.StdEncoding.EncodeToString(data)

	case "logout":
		delete(a.sessions, id)
		return result, nil
	case "pause", "resume", "lock", "spectate", "access", "approve", "deny", "end", "new", "grant", "reject":
		if err := a.game.Manage(q.Action, q.Value, q.Password, a.opts.Values); err != nil {
			return nil, err
		}
	case "settings":
		for k := range q.Changes {
			if !who.Admin && !strings.HasPrefix(k, "table.") && !strings.HasPrefix(k, "spectating.") && !strings.HasPrefix(k, "rebuy.") && !strings.HasPrefix(k, "time_bank.") && !strings.HasPrefix(k, "timing.") {
				return nil, errors.New("需要服务器管理员权限")
			}
		}
		next, e := a.opts.Save(q.Changes)
		if e != nil {
			return nil, e
		}
		a.opts = next
		if a.vault != nil {
			a.vault.Configure(next.Values)
			select {
			case a.refresh <- struct{}{}:
			default:
			}
		}
	default:
		if !who.Admin {
			return nil, errors.New("需要服务器管理员权限")
		}
		switch q.Action {
		case "save", "list", "verify", "preview", "download", "restore":
			return a.backupAction(w, r, id, q)
		case "recheck":
			if e := a.game.Recheck(); e != nil {
				return nil, e
			}
		case "owner":
			a.owner = rand.Text()
			result["Owner"] = a.owner
		case "password":
			if err := a.setPassword(q.Password); err != nil {
				return nil, err
			}
			a.sessions = map[string]principal{id: who}
			a.once = ""
			a.owner = ""
		default:
			return nil, errors.New("未知操作")
		}
	}
	info := a.game.Info()
	if q.Action != "status" {
		log.Printf("management action=%q admin=%t", q.Action, who.Admin)
	}
	result["Room"] = info
	if !who.Admin {
		raw, _ := json.Marshal(a.opts.Values)
		var permitted config.Fields
		json.Unmarshal(raw, &permitted)
		sources := map[string]string{}
		saved := config.Fields{}
		for k := range permitted {
			if !strings.HasPrefix(k, "table.") && !strings.HasPrefix(k, "timing.") && !strings.HasPrefix(k, "time_bank.") && !strings.HasPrefix(k, "spectating.") && !strings.HasPrefix(k, "rebuy.") {
				delete(permitted, k)
				continue
			}
			sources[k] = a.opts.Sources[k]
			if val, ok := a.opts.Saved[k]; ok {
				saved[k] = val
			}
		}
		result["Settings"] = permitted
		result["Sources"] = sources
		result["Saved"] = saved
	}
	if who.Admin {
		result["Settings"] = a.opts.Values
		result["Sources"] = a.opts.Sources
		result["Saved"] = a.opts.Saved
		result["HasPassword"] = len(a.pass) > 0
		result["Local"] = local(r)
		if a.vault != nil {
			result["KeyID"] = a.vault.KeyID()
			result["Warning"] = a.vault.Warning()
		}
	}
	return result, nil
}
