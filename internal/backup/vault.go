// Package backup stores authenticated, independently encrypted room images.
package backup

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	mu       sync.Mutex
	key      []byte
	id       string
	policy   config.Values
	path     string
	last     int
	verified map[string]verifiedFile
	warning  string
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
		v.verified = make(map[string]verifiedFile)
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

// Version 2 contains one JSON image. Version 3 compresses a header and
// consecutive batches inside the same authenticated encryption boundary.
type header struct {
	Format int
	Meta   Meta
}
type verifiedFile struct {
	digest [32]byte
	meta   Meta
}

type decodeMode uint8

const (
	verifyFile decodeMode = iota
	verifyDownload
	readFile
	readUpload
)

func (v *Vault) decode(data []byte, secret string, mode decodeMode) (envelope, error) {
	metadataOnly := mode == verifyFile || mode == verifyDownload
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
	var dst []byte
	// Preserve caller-owned uploads and ciphertext served for download.
	if mode == verifyFile || mode == readFile {
		dst = data[:0]
	}
	plain, err := a.Open(dst, nil, data, magic)
	if err != nil {
		return envelope{}, invalid
	}
	var e envelope
	if bytes.HasPrefix(plain, []byte{0x1f, 0x8b}) {
		z, err := gzip.NewReader(bytes.NewReader(plain))
		if err != nil {
			return envelope{}, invalid
		}
		defer z.Close()
		var src io.Reader = z
		// Apply the admin request budget to expanded uploads as well. Local
		// backups can grow past that budget as the room history grows.
		limit := &io.LimitedReader{R: z, N: (128 << 20) + 1}
		if mode == readUpload {
			src = limit
		}
		dec := json.NewDecoder(src)
		var h header
		if dec.Decode(&h) != nil || h.Format != 3 || h.Meta.Version <= 0 {
			return envelope{}, invalid
		}
		e.Format, e.Meta = h.Format, h.Meta
		count := 0
		for {
			var part store.Image
			err = dec.Decode(&part)
			if err == io.EOF {
				break
			}
			if err != nil {
				return envelope{}, invalid
			}
			count += len(part.Events)
			if !metadataOnly {
				e.Image.Append(part)
			}
		}
		if limit.N == 0 || count != e.Meta.Version {
			return envelope{}, invalid
		}
	} else if metadataOnly {
		var legacy struct {
			header
			Image struct{ Events []ignoredEvent }
		}
		if json.Unmarshal(plain, &legacy) != nil || legacy.Format != 2 || legacy.Meta.Version == 0 || legacy.Meta.Version != len(legacy.Image.Events) {
			return envelope{}, invalid
		}
		e.Format, e.Meta = legacy.Format, legacy.Meta
	} else if json.Unmarshal(plain, &e) != nil || e.Format != 2 || e.Meta.Version != len(e.Image.Events) || e.Meta.Version == 0 {
		return envelope{}, invalid
	}
	e.Meta.Valid = true
	return e, nil
}

type ignoredEvent struct{}

func (*ignoredEvent) UnmarshalJSON([]byte) error { return nil }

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
		_, err = v.decode(b, "", verifyDownload)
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
	mode := readUpload
	if len(upload) == 0 {
		mode = readFile
		upload, err = v.raw(id)
		if err != nil {
			return Meta{}, store.Image{}, err
		}
	}
	e, err := v.decode(upload, secret, mode)
	return e.Meta, e.Image, err
}
func (v *Vault) list() ([]Meta, error) {
	entries, err := os.ReadDir(v.path)
	if err != nil {
		return nil, err
	}
	out := []Meta{}
	// Keep just authenticated metadata, never images or plaintext. Hash each
	// file again even if its size and modification time have not changed.
	next := make(map[string]verifiedFile)
	for _, f := range entries {
		name := f.Name()
		if !strings.HasSuffix(name, ".pbb") || !f.Type().IsRegular() {
			continue
		}
		m := Meta{ID: name}
		if old, ok := v.verified[name]; ok && v.unchanged(name, old.digest) {
			next[name] = old
			m = old.meta
		} else if data, err := v.raw(name); err == nil {
			digest := sha256.Sum256(data)
			if e, err := v.decode(data, "", verifyFile); err == nil && e.Meta.ID == name {
				m = e.Meta
				next[name] = verifiedFile{digest, m}
			}
		}
		out = append(out, m)
	}
	v.verified = next
	slices.SortFunc(out, func(a, b Meta) int { return b.At.Compare(a.At) })
	return out, nil
}
func (v *Vault) List() ([]Meta, error) { v.mu.Lock(); defer v.mu.Unlock(); return v.list() }

func (v *Vault) unchanged(name string, digest [32]byte) bool {
	f, err := os.Open(filepath.Join(v.path, name))
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && bytes.Equal(h.Sum(nil), digest[:])
}

// Save retains the legacy format for pre-upgrade images so the previous
// release can read the rollback copy.
func (v *Vault) Save(kind string, b store.Image, now time.Time) (Meta, error) {
	return v.save(kind, len(b.Events), now, func(m Meta) ([]byte, error) { return json.Marshal(envelope{2, m, b}) })
}

// SaveSnapshot takes ownership of the pinned transaction on every path,
// including an unchanged scheduled backup and failures before encoding.
func (v *Vault) SaveSnapshot(kind string, s *store.Snapshot, now time.Time) (Meta, error) {
	defer s.Close()
	return v.save(kind, s.Version(), now, func(m Meta) ([]byte, error) {
		var buf bytes.Buffer
		z, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
		enc := json.NewEncoder(z)
		if err := enc.Encode(header{3, m}); err != nil {
			return nil, err
		}
		if err := s.Walk(func(part store.Image) error { return enc.Encode(part) }); err != nil {
			return nil, err
		}
		if err := z.Close(); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	})
}

func (v *Vault) save(kind string, version int, now time.Time, encode func(Meta) ([]byte, error)) (meta Meta, err error) {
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
	if kind == Scheduled && v.policy.Skip && version == v.last {
		// If the baseline was lost or tampered with, replace it on the next pass.
		if copies, e := v.list(); e == nil {
			for _, m := range copies {
				if m.Kind == Scheduled && m.Valid && m.Version == v.last {
					return meta, nil
				}
			}
		}
	}
	meta = Meta{ID: rand.Text() + ".pbb", Kind: kind, Room: v.policy.Name, KeyID: v.id, At: now.UTC(), Version: version}
	plain, err := encode(meta)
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
	if !bytes.Equal(saved, data) {
		return meta, invalid
	}
	if _, err = v.decode(saved, "", verifyFile); err != nil {
		return meta, err
	}
	meta.Valid = true
	v.verified[meta.ID] = verifiedFile{sha256.Sum256(data), meta}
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
