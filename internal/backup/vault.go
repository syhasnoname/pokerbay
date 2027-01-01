// Package backup stores authenticated, independently encrypted room images.
package backup

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"pokerbay/internal/config"
	"pokerbay/internal/store"
)

const (
	Manual    = "manual"
	Scheduled = "scheduled"
	Session   = "session"
	Upgrade   = "upgrade"
)

type Meta struct {
	ID, Kind, Room, KeyID string
	At                    time.Time
	Version               int
	Valid                 bool
}
type Vault struct {
	mu      sync.Mutex
	key     []byte
	id      string
	policy  config.Values
	path    string
	last    int
	warning string
}
type envelope struct {
	Format int
	Meta   Meta
	Image  store.Image
}

func Open(cfg config.Values) (*Vault, error) {
	path := filepath.Join(cfg.Data, "recovery.key")
	k, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		k = make([]byte, 32)
		rand.Read(k)
		if err = config.Write(path, k); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if len(k) != 32 {
		return nil, errors.New("本机恢复密钥格式错误")
	}
	hash := sha256.Sum256(k)
	v := &Vault{key: k, id: fmt.Sprintf("%x", hash[:8])}
	v.Configure(cfg)
	return v, nil
}

func (v *Vault) Configure(cfg config.Values) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if cfg.Directory == "" {
		cfg.Directory = filepath.Join(cfg.Data, "backups")
	}
	if v.path != cfg.Directory {
		v.last = 0
		v.path = cfg.Directory
	}
	v.policy = cfg
	if err := os.MkdirAll(v.path, 0700); err != nil {
		v.warning = err.Error()
		return
	}
	list, err := v.list()
	if err != nil {
		v.warning = err.Error()
		return
	}
	for _, m := range list {
		if m.Valid && m.KeyID == v.id && m.Kind == Scheduled {
			v.last = m.Version
			break
		}
	}
}
func (v *Vault) KeyID() string   { return v.id }
func (v *Vault) Export() string  { return base64.RawURLEncoding.EncodeToString(v.key) }
func (v *Vault) Warning() string { v.mu.Lock(); defer v.mu.Unlock(); return v.warning }

func box(k []byte) (cipher.AEAD, error) {
	if len(k) != 32 {
		return nil, errors.New("恢复密钥格式错误")
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

var invalid = errors.New("备份校验失败，文件损坏或密钥不匹配")
var magic = []byte("PokerBay/2")

func (v *Vault) decode(data []byte, secret string) (envelope, error) {
	k := v.key
	if secret != "" {
		var err error
		k, err = base64.RawURLEncoding.DecodeString(strings.TrimSpace(secret))
		if err != nil {
			return envelope{}, invalid
		}
	}
	a, err := box(k)
	if err != nil {
		return envelope{}, err
	}
	plain, err := a.Open(nil, nil, data, magic)
	if err != nil {
		return envelope{}, invalid
	}
	var e envelope
	if json.Unmarshal(plain, &e) != nil || e.Format != 2 || e.Meta.Version != len(e.Image.Events) || e.Meta.Version == 0 {
		return envelope{}, invalid
	}
	e.Meta.Valid = true
	return e, nil
}
func (v *Vault) raw(id string) ([]byte, error) {
	if filepath.Base(id) != id || !strings.HasSuffix(id, ".pbb") {
		return nil, invalid
	}
	path := filepath.Join(v.path, id)
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, invalid
	}
	return os.ReadFile(path)
}
func (v *Vault) Download(id string) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	b, err := v.raw(id)
	if err == nil {
		_, err = v.decode(b, "")
	}
	if err != nil {
		return nil, err
	}
	return b, nil
}
func (v *Vault) Read(id, secret string, upload []byte) (Meta, store.Image, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	var err error
	if len(upload) == 0 {
		upload, err = v.raw(id)
		if err != nil {
			return Meta{}, store.Image{}, err
		}
	}
	e, err := v.decode(upload, secret)
	return e.Meta, e.Image, err
}
func (v *Vault) list() ([]Meta, error) {
	entries, err := os.ReadDir(v.path)
	if err != nil {
		return nil, err
	}
	out := []Meta{}
	for _, f := range entries {
		if !strings.HasSuffix(f.Name(), ".pbb") || !f.Type().IsRegular() {
			continue
		}
		m := Meta{ID: f.Name()}
		if data, err := v.raw(f.Name()); err == nil {
			if e, err := v.decode(data, ""); err == nil && e.Meta.ID == f.Name() {
				m = e.Meta
			}
		}
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b Meta) int { return b.At.Compare(a.At) })
	return out, nil
}
func (v *Vault) List() ([]Meta, error) { v.mu.Lock(); defer v.mu.Unlock(); return v.list() }

func (v *Vault) Save(kind string, b store.Image, now time.Time) (meta Meta, err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	defer func() {
		if err != nil {
			v.warning = err.Error()
		} else {
			v.warning = ""
		}
	}()
	if kind != Manual && kind != Scheduled && kind != Session && kind != Upgrade {
		return meta, invalid
	}
	if _, err = os.Stat(v.path); err != nil {
		return meta, err
	}
	if kind == Scheduled && v.policy.Skip && len(b.Events) == v.last {
		// If the baseline was lost or tampered with, replace it on the next pass.
		if copies, e := v.list(); e == nil {
			for _, m := range copies {
				if m.Kind == Scheduled && m.Valid && m.Version == v.last {
					return meta, nil
				}
			}
		}
	}
	meta = Meta{ID: rand.Text() + ".pbb", Kind: kind, Room: v.policy.Name, KeyID: v.id, At: now.UTC(), Version: len(b.Events)}
	plain, err := json.Marshal(envelope{2, meta, b})
	if err != nil {
		return meta, err
	}
	a, err := box(v.key)
	if err != nil {
		return meta, err
	}
	data := a.Seal(nil, nil, plain, magic)
	if err = config.Write(filepath.Join(v.path, meta.ID), data); err != nil {
		return meta, err
	}
	saved, err := v.raw(meta.ID)
	if err != nil {
		return meta, err
	}
	if _, err = v.decode(saved, ""); err != nil {
		return meta, err
	}
	meta.Valid = true
	if kind == Scheduled {
		v.last = meta.Version
	}
	if kind == Manual {
		return meta, nil
	}
	list, err := v.list()
	if err != nil {
		return meta, err
	}
	for _, name := range prune(list, meta, v.policy) {
		if err = os.Remove(filepath.Join(v.path, name)); err != nil {
			return meta, err
		}
	}
	return meta, nil
}

// The newest copy in each UTC bucket is retained once, even if selected
// by several tiers. Only verified siblings of the new copy can expire.
func prune(list []Meta, newest Meta, c config.Values) []string {
	var remove []string
	seen := map[string]bool{}
	count := 0
	for _, m := range list {
		if !m.Valid || m.KeyID != newest.KeyID || m.Kind != newest.Kind || m.Kind == Manual {
			continue
		}
		count++
		keep := m.ID == newest.ID
		switch m.Kind {
		case Session:
			keep = keep || count <= c.End
		case Upgrade:
			keep = keep || count <= c.Upgrade
		case Scheduled:
			for i, tier := range []struct {
				span  int64
				limit int
			}{{3600, c.Hourly}, {86400, c.Daily}, {604800, c.Weekly}} {
				offset := int64(0)
				if i == 2 {
					offset = 3 * 86400
				}
				bucket := (m.At.Unix() + offset) / tier.span
				key := fmt.Sprintf("%d-%d", i, bucket)
				if (newest.At.Unix()+offset)/tier.span-bucket < int64(tier.limit) && !seen[key] {
					seen[key] = true
					keep = true
				}
			}
		}
		if !keep {
			remove = append(remove, m.ID)
		}
	}
	return remove
}
