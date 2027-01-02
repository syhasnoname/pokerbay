package transport

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"pokerbay/internal/backup"
	"pokerbay/internal/room"
	"pokerbay/internal/store"
	"strings"
	"sync"
	"time"
)

type challenge struct {
	ID, Owner string
	Until     time.Time
	Approved  bool
}
type staged struct {
	challenge
	Version int
	Image   store.Image
}

func (a *Admin) Backups(v *backup.Vault) func() {
	a.vault = v
	if v == nil {
		return func() {}
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	a.game.OnEnd(func(b *store.Snapshot) {
		wg.Add(1)
		go func() { defer wg.Done(); v.SaveSnapshot(backup.Session, b, time.Now()) }()
	})
	scan := bufio.NewScanner(os.Stdin)
	go func() {
		for scan.Scan() {
			line := strings.TrimSpace(scan.Text())
			a.mu.Lock()
			if a.export.ID != "" && line == "confirm "+a.export.ID && time.Now().Before(a.export.Until) {
				a.export.Approved = true
				fmt.Println("已确认本次密钥导出，请在后台领取")
			}
			a.mu.Unlock()
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			if b, e := a.game.Snapshot(); e == nil {
				v.SaveSnapshot(backup.Scheduled, b, time.Now())
			}
			a.mu.Lock()
			delay := time.Duration(a.opts.Interval) * time.Minute
			a.mu.Unlock()
			select {
			case <-done:
				return
			case <-time.After(delay):
			case <-a.refresh:
			}
		}
	}()
	return func() { a.game.OnEnd(nil); close(done); wg.Wait() }
}

func (a *Admin) backupAction(w http.ResponseWriter, r *http.Request, id string, q request) (map[string]any, error) {
	v := a.vault
	if v == nil {
		return nil, errors.New("仅持久化房间支持备份")
	}
	result := map[string]any{}
	switch q.Action {
	case "list":
		list, e := v.List()
		if e != nil {
			return nil, e
		}
		result["Files"] = list
		result["Warning"] = v.Warning()
	case "save":
		b, e := a.game.Snapshot()
		if e != nil {
			return nil, e
		}
		m, e := v.SaveSnapshot(backup.Manual, b, time.Now())
		if e != nil {
			return nil, e
		}
		result["File"] = m
	case "download":
		raw, e := v.Download(q.Value)
		if e != nil {
			return nil, e
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", q.Value))
		w.Write(raw)
		return nil, nil
	case "verify", "preview":
		meta, b, e := v.Read(q.Value, q.Secret, q.Upload)
		if e != nil {
			return nil, e
		}
		details, e := room.Inspect(b)
		if e != nil {
			return nil, e
		}
		result["File"] = meta
		result["Preview"] = details
		if q.Action == "preview" {
			current := a.game.Info()
			if current.Phase != room.Ended && !current.Paused {
				if e = a.game.Manage("pause", "", "", a.opts.Values); e != nil {
					return nil, e
				}
			}
			current = a.game.Info()
			a.restore = staged{challenge: challenge{ID: rand.Text(), Owner: id, Until: time.Now().Add(2 * time.Minute)}, Version: current.Version, Image: b}
			result["Confirm"] = a.restore.ID
			result["Current"] = current.Version
		}
	case "restore":
		stage := a.restore
		a.restore = staged{}
		if !match(stage.ID, q.Token) || stage.Owner != id || time.Now().After(stage.Until) || !q.Confirm {
			return nil, errors.New("请重新预览和确认恢复")
		}
		if err := a.game.Restore(stage.Image, stage.Version); err != nil {
			return nil, err
		}
		a.sessions = map[string]principal{}
		a.once = rand.Text()
		a.owner = ""
		a.export = challenge{}
		fmt.Println("恢复完成，请重新登录。一次性管理入口片段 /#admin=" + a.once)
		result["Restored"] = true

	default:
		return nil, errors.New("未知操作")
	}
	return result, nil
}
func (a *Admin) exportKey(r *http.Request, id string, q request) (out map[string]any, err error) {
	entry, method := "remote-http", "none"
	if local(r) {
		entry = "local"
	} else if r.TLS != nil {
		entry = "remote-https"
	}
	defer func() {
		verdict := "delivered"
		if err != nil {
			verdict = "rejected"
		} else if out["Challenge"] != nil {
			verdict = "pending"
		}
		event, _ := json.Marshal(map[string]any{"time": time.Now().UTC(), "entry": entry, "key": a.vault.KeyID(), "method": method, "result": verdict})
		f, e := os.OpenFile(filepath.Join(a.opts.Data, "export-audit.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if e == nil {
			_, e = f.Write(append(event, '\n'))
			if e == nil {
				e = f.Sync()
			}
			f.Close()
		}
		if e != nil {
			out = nil
			err = errors.New("审计日志不可写，导出已取消")
		}
		log.Printf("backup export entry=%s method=%s result=%s", entry, method, verdict)
	}()
	who, ok := a.sessions[id]
	if !ok || !who.Admin || time.Now().After(who.Expires) {
		return nil, errors.New("需要服务器管理员权限")
	}
	if entry == "remote-http" || !q.Confirm {
		return nil, errors.New("远程 HTTP 禁止导出，须确认泄露风险")
	}
	if len(a.pass) == 0 {
		method = "console"
		if q.Action == "key" {
			a.export = challenge{ID: rand.Text(), Owner: id, Until: time.Now().Add(2 * time.Minute)}
			return map[string]any{"Challenge": a.export.ID}, nil
		}
		if !match(a.export.ID, q.Token) || a.export.Owner != id || !a.export.Approved || time.Now().After(a.export.Until) {
			return nil, errors.New("控制台尚未确认或已失效")
		}
		a.export = challenge{}
	} else {
		if q.Action != "key" {
			return nil, errors.New("请重新请求")
		}
		method = "local-confirm"
		if entry == "remote-https" {
			method = "reauth"
			if bcrypt.CompareHashAndPassword(a.pass, []byte(q.Password)) != nil {
				return nil, errors.New("管理员密码错误")
			}
		}
	}
	return map[string]any{"Key": a.vault.Export()}, nil
}
