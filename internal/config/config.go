// Package config resolves explicit values per field. Only administrative edits
// are saved. Room rules are copied into the snapshot at session creation.
package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/BurntSushi/toml"
	"github.com/gofrs/flock"
	"os"
	"path/filepath"
	"strings"
)

type Values struct {
	Name         string `json:"server.name"`
	Host         string `json:"server.host"`
	Port         int    `json:"server.port"`
	Data         string `json:"server.data_dir"`
	Mode         string `json:"room.mode"`
	Management   string `json:"room.management"`
	Access       string `json:"room.access"`
	Chat         bool   `json:"room.chat_enabled"`
	Spectate     bool   `json:"spectating.enabled"`
	Delay        int    `json:"spectating.delay_seconds"`
	DisplayDelay int    `json:"spectating.display_delay_seconds"`
	Seats        int    `json:"table.seats"`
	Small        int    `json:"table.small_blind"`
	Big          int    `json:"table.big_blind"`
	Initial      int    `json:"table.initial_chips"`
	Min          int    `json:"table.min_buy_in"`
	Max          int    `json:"table.max_buy_in"`
	Rebuy        bool   `json:"rebuy.enabled"`
	Limit        int    `json:"rebuy.limit"`
	Approval     bool   `json:"rebuy.approval_required"`
	Timer        bool   `json:"timing.action_timer_enabled"`
	Seconds      int    `json:"timing.action_seconds"`
	Disconnect   int    `json:"timing.disconnect_seconds"`
	Timeouts     int    `json:"timing.sit_out_after_timeouts"`
	Offer        int    `json:"timing.seat_offer_seconds"`
	Warning      int    `json:"timing.warning_seconds"`
	Bank         int    `json:"time_bank.initial_seconds"`
	Cap          int    `json:"time_bank.max_seconds"`
	Every        int    `json:"time_bank.refill_every_hands"`
	Refill       int    `json:"time_bank.refill_seconds"`
	Directory    string `json:"backup.directory"`
	Interval     int    `json:"backup.interval_minutes"`
	Skip         bool   `json:"backup.skip_unchanged"`
	Hourly       int    `json:"backup.keep_hourly"`
	Daily        int    `json:"backup.keep_daily"`
	Weekly       int    `json:"backup.keep_weekly"`
	End          int    `json:"backup.keep_session_end"`
	Upgrade      int    `json:"backup.keep_pre_upgrade"`
}

func Defaults() Values {
	return Values{Name: "PokerBay", Port: 8080, Mode: "temporary", Management: "auto", Access: "invite", Chat: true, Spectate: true, Seats: 6, Small: 5, Big: 10, Initial: 1000, Min: 400, Max: 2000, Rebuy: true, Limit: -1, Timer: true, Seconds: 30, Disconnect: 30, Timeouts: 2, Offer: 30, Warning: 5, Bank: 60, Cap: 60, Every: 10, Refill: 10, Interval: 60, Skip: true, Hourly: 24, Daily: 7, Weekly: 4, End: 10, Upgrade: 3}
}
func (v Values) Validate() error {
	switch {
	case strings.TrimSpace(v.Name) == "" || strings.ContainsAny(v.Name, "\r\n") || v.Port < 0 || v.Port > 65535:
		return errors.New("server.name 或 server.port 无效")
	case v.Mode != "temporary" && v.Mode != "persistent":
		return errors.New("room.mode 无效")
	case v.Management != "manual" && v.Management != "auto":
		return errors.New("room.management 无效")
	case v.Access != "invite" && v.Access != "public" && v.Access != "approval" && v.Access != "password":
		return errors.New("room.access 无效")
	case v.Seats < 2 || v.Seats > 10 || v.Small < 1 || v.Small >= v.Big || v.Big > v.Min || v.Min > v.Initial || v.Initial > v.Max || v.Max > 1000000:
		return errors.New("table 座位、盲注或带入范围无效")
	case v.Limit != -1 && v.Limit < 1:
		return errors.New("rebuy.limit 无效")
	case v.Bank < 0 || v.Cap < v.Bank || v.Refill < 0 || v.Warning < 0 || v.Delay < 0 || v.DisplayDelay < 0:
		return errors.New("计时或延迟无效")
	}
	for _, x := range []int{v.Seconds, v.Disconnect, v.Timeouts, v.Offer, v.Every, v.Interval, v.Hourly, v.Daily, v.Weekly, v.End, v.Upgrade, v.Cap + 1, v.Refill + 1} {
		if x < 1 || x > 1000000 {
			return errors.New("计时、补充或备份策略超出范围")
		}
	}
	return nil
}

type Fields map[string]json.RawMessage
type Options struct {
	Values
	Sources                       map[string]string
	Saved                         Fields
	file, cli                     Fields
	base                          string
	lock                          *flock.Flock
	OpenBrowser, Reset, Supervise bool
}

func (o *Options) resolve(saved Fields) error {
	v := Defaults()
	v.Data = filepath.Join(o.base, "data")
	data, _ := json.Marshal(v)
	fields := Fields{}
	json.Unmarshal(data, &fields)
	src := map[string]string{}
	for k := range fields {
		src[k] = "默认"
	}
	for i, layer := range []Fields{saved, o.file, o.cli} {
		for k, val := range layer {
			if _, ok := fields[k]; !ok || string(val) == "null" {
				return fmt.Errorf("未知或空配置项 %s", k)
			}
			fields[k] = val
			src[k] = []string{"后台", "TOML", "命令行"}[i]
		}
	}
	data, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &v); err != nil {
		return err
	}
	if err = v.Validate(); err != nil {
		return err
	}
	if v.Data == "" {
		return errors.New("数据目录不能为空")
	}
	v.Data, err = filepath.Abs(v.Data)
	if err != nil {
		return err
	}
	if v.Directory == "" {
		v.Directory = filepath.Join(v.Data, "backups")
	}
	o.Values = v
	o.Saved = saved
	o.Sources = src
	return nil
}

func Load(base string, args []string) (*Options, error) {
	o := &Options{base: base, file: Fields{}, cli: Fields{}}
	f := flag.NewFlagSet("pokerbay", flag.ContinueOnError)
	path := f.String("config", "", "TOML 路径")
	f.BoolVar(&o.OpenBrowser, "open", false, "打开后台")
	f.BoolVar(&o.Reset, "reset-admin", false, "本机重置管理员密码")
	f.BoolVar(&o.Supervise, "supervise", false, "异常退出时自动重启")
	var fields Fields
	b, _ := json.Marshal(Defaults())
	json.Unmarshal(b, &fields)
	flags := map[string]string{}
	for k, v := range fields {
		name := strings.ReplaceAll(strings.SplitN(k, ".", 2)[1], "_", "-")
		if strings.HasSuffix(k, ".enabled") {
			name = strings.Split(k, ".")[0] + "-enabled"
		}
		flags[name] = k
		switch v[0] {
		case '"':
			f.String(name, "", k)
		case 't', 'f':
			f.Bool(name, false, k)
		default:
			f.Int(name, 0, k)
		}
	}
	if err := f.Parse(args); err != nil {
		return nil, err
	}
	if f.NArg() != 0 {
		return nil, errors.New("多余的启动参数")
	}
	explicit := false
	f.Visit(func(x *flag.Flag) {
		if x.Name == "config" {
			explicit = true
		}
		if k := flags[x.Name]; k != "" {
			o.cli[k], _ = json.Marshal(x.Value.(flag.Getter).Get())
		}
	})
	if !explicit {
		*path = filepath.Join(base, "pokerbay.toml")
	}
	var file map[string]map[string]any
	if _, err := toml.DecodeFile(*path, &file); err != nil {
		if explicit || !os.IsNotExist(err) {
			return nil, fmt.Errorf("%s: %w", *path, err)
		}
	}
	for section, row := range file {
		for name, value := range row {
			k := section + "." + name
			if _, ok := fields[k]; !ok {
				return nil, fmt.Errorf("%s: 未知项 %s", *path, k)
			}
			o.file[k], _ = json.Marshal(value)
		}
	}
	// Locate and lock the directory before consulting any room-local settings.
	data := filepath.Join(base, "data")
	for _, m := range []Fields{o.file, o.cli} {
		if v, ok := m["server.data_dir"]; ok {
			if json.Unmarshal(v, &data) != nil || data == "" {
				return nil, errors.New("server.data_dir 无效")
			}
		}
	}
	if err := os.MkdirAll(data, 0700); err != nil {
		return nil, err
	}
	o.lock = flock.New(filepath.Join(data, ".pokerbay.lock"))
	ok, err := o.lock.TryLock()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("数据目录已占用 %s", data)
	}
	saved := Fields{}
	b, err = os.ReadFile(filepath.Join(data, "settings.json"))
	if err == nil {
		err = json.Unmarshal(b, &saved)
	} else if os.IsNotExist(err) {
		err = nil
	}
	if err == nil {
		err = o.resolve(saved)
	}
	if err != nil {
		o.Close()
		return nil, fmt.Errorf("%s: %w", *path, err)
	}
	return o, nil
}

func (o *Options) DB() string {
	if o.Mode == "temporary" {
		return filepath.Join(o.Data, "temporary.db")
	}
	return filepath.Join(o.Data, "room.db")
}
func (o *Options) Close() error { return o.lock.Unlock() }
func (o *Options) Save(changes Fields) (*Options, error) {
	saved := Fields{}
	for k, v := range o.Saved {
		saved[k] = v
	}
	for k, v := range changes {
		if k == "server.data_dir" {
			return nil, errors.New("数据目录仅在启动时指定")
		}
		if string(v) == "null" {
			delete(saved, k)
		} else {
			saved[k] = v
		}
	}
	next := *o
	if err := next.resolve(saved); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(saved)
	if err := Write(filepath.Join(o.Data, "settings.json"), raw); err != nil {
		return nil, err
	}
	return &next, nil
}
func Write(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
