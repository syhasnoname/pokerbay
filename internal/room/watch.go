package room

import (
	"crypto/rand"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"pokerbay/internal/engine"
	"slices"
	"strings"
	"time"
)

// Only Public leaves the room for an audience. The device and playback
// clocks are durable, and a client cannot select its own role or cutoff.
type entry struct {
	Deal   *dealRecord    `json:",omitempty"`
	Moves  []Move         `json:",omitempty"`
	Layers []engine.Layer `json:",omitempty"`
	archive
	Detail any
	Public View
}
type playback struct {
	Start, End   int
	Delay, Until int64
}
type DeviceInfo struct {
	ID, Name, Kind string
	Long           bool
}
type device struct {
	DeviceInfo
	Hash, Code string
	Expires    int64
	Tracks     []playback
}
type WatchRequest struct{ Action, Token, Value, Invite, Password, Name string }
type Audience struct {
	Token, Code, Status string
	Expires             int64
	Table               *View
}

var errDisplay = errors.New("观战已关闭或授权无效")

func (d device) valid(now int64) bool {
	if d.Expires > 0 {
		return now < d.Expires
	}
	if d.Long {
		return true
	}
	if len(d.Tracks) == 0 {
		return false
	}
	t := d.Tracks[len(d.Tracks)-1]
	return t.End == 0 || now < t.Until
}
func (s *state) devices(now int64) (out []DeviceInfo) {
	for _, d := range s.Devices {
		if d.valid(now) && d.Kind != "link" && d.Kind != "pair" {
			out = append(out, d.DeviceInfo)
		}
	}
	return
}
func (s *state) playback(end bool) {
	if s.Start == 0 {
		s.Start = s.Version
	}
	for i := range s.Devices {
		d := &s.Devices[i]
		if d.Expires > 0 {
			if end && !(d.Kind == "link" && d.Long) {
				d.Expires = s.Saved
			}
			continue
		}
		if s.Phase == Ended && !end {
			continue
		}
		if len(d.Tracks) == 0 || d.Long && d.Tracks[len(d.Tracks)-1].End != 0 {
			delay := s.Rules.DisplayDelay
			if d.Kind == "watch" {
				delay = s.Rules.Delay
			}
			t := playback{Start: s.Start, Delay: int64(delay) * 1000}
			if len(d.Tracks) > 0 {
				t.Delay = max(t.Delay, d.Tracks[len(d.Tracks)-1].Until-s.Saved)
			}
			d.Tracks = append(slices.Clone(d.Tracks), t)
		}
		if end {
			d.Tracks = slices.Clone(d.Tracks)
			t := &d.Tracks[len(d.Tracks)-1]
			t.End = s.Version
			t.Until = s.Saved + t.Delay + 3000
		}
	}
}
func (s *state) clean(now int64) {
	s.Devices = slices.DeleteFunc(s.Devices, func(d device) bool { return !d.valid(now) })
	for i := range s.Devices {
		d := &s.Devices[i]
		for len(d.Tracks) > 0 && d.Tracks[0].End != 0 && d.Tracks[0].Until <= now {
			d.Tracks = d.Tracks[1:]
		}
	}
}
func (r *Room) Display(action, value string, long bool) (secret string, err error) {
	r.sync(func() {
		s := r.s.clone()
		now := time.Now().UnixMilli()
		s.clean(now)
		err = errDisplay
		if !s.Rules.Spectate || s.Phase == Ended && action != "screen-revoke" {
			return
		}
		if action == "screen-link" && len(s.Devices) < 256 {
			secret = rand.Text()
			s.Devices = append(s.Devices, device{DeviceInfo: DeviceInfo{ID: rand.Text(), Kind: "link", Long: long}, Code: key(secret), Expires: now + 600000})
			err = r.commit(s, action, nil)
			return
		}
		for i, d := range s.Devices {
			switch {
			case action == "screen-revoke" && d.ID == value:
				s.Devices = slices.Delete(s.Devices, i, i+1)
			case action == "screen-approve" && d.Kind == "pair" && d.Code == strings.ToUpper(strings.TrimSpace(value)):
				d.Kind = "screen"
				d.Long = long
				d.Code = ""
				d.Expires = 0
				s.Devices[i] = d
			case action == "watch-approve" && d.Kind == "pending" && d.ID == value:
				d.Kind = "watch"
				d.Expires = 0
				s.Devices[i] = d
			default:
				continue
			}
			err = r.commit(s, action, nil)
			return
		}
	})
	return
}
func (r *Room) Watch(q WatchRequest) (a Audience, err error) {
	r.sync(func() {
		s := r.s.clone()
		now := time.Now().UnixMilli()
		s.clean(now)
		err = errDisplay
		if !s.Rules.Spectate {
			return
		}
		if q.Action == "poll" && q.Token != "" {
			for _, d := range s.Devices {
				if d.Hash != key(q.Token) {
					continue
				}
				a, err = r.audience(d, now)
				return
			}
			return
		}
		if s.Phase == Ended || len(s.Devices) >= 256 {
			return
		}
		token := rand.Text()
		d := device{DeviceInfo: DeviceInfo{ID: rand.Text()}, Hash: key(token)}
		switch q.Action {
		case "pair":
			d.Kind = "pair"
			d.Expires = now + 300000
			d.Code = rand.Text()[:8]
		case "link":
			i := slices.IndexFunc(s.Devices, func(d device) bool { return d.Kind == "link" && d.Code == key(q.Value) })
			if i < 0 {
				return
			}
			d.Long = s.Devices[i].Long
			d.Kind = "screen"
			s.Devices = slices.Delete(s.Devices, i, i+1)
		case "watch":
			if s.Locked || !s.validInvite(q.Invite) {
				return
			}
			if s.Rules.Access == "password" && bcrypt.CompareHashAndPassword(s.Password, []byte(q.Password)) != nil {
				return
			}
			d.Kind = "watch"
			if s.Rules.Access == "approval" {
				d.Name = strings.TrimSpace(q.Name)
				if d.Name == "" || len([]rune(d.Name)) > 12 {
					return
				}
				d.Kind = "pending"
				d.Expires = now + 300000
			}
		default:
			return
		}
		s.Devices = append(s.Devices, d)
		if err = r.commit(s, "audience", nil); err == nil {
			a = Audience{Token: token, Status: d.Kind, Code: d.Code, Expires: d.Expires}
		}
	})
	return
}
func (r *Room) audience(d device, now int64) (Audience, error) {
	a := Audience{Status: d.Kind, Code: d.Code, Expires: d.Expires}
	if d.Expires > 0 || len(d.Tracks) == 0 {
		return a, nil
	}
	t := d.Tracks[0]
	cutoff := now - t.Delay
	lo, hi := t.Start, t.End
	if hi == 0 {
		hi = r.s.Version
	}
	// Search monotonically committed times, never the client's clock.
	for lo <= hi {
		mid := lo + (hi-lo)/2
		var raw struct{ Public View }
		if e := r.db.Event(mid, &raw); e != nil {
			return Audience{}, e
		}
		v := raw.Public
		if v.Now > cutoff {
			hi = mid - 1
			continue
		}
		if v.Now > 0 {
			v.Now = cutoff
			a.Table = &v
		}
		lo = mid + 1
	}
	return a, nil
}
