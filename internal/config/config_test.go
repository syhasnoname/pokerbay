package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPriority(t *testing.T) {
	root := t.TempDir()
	sample, err := os.ReadFile("../../pokerbay.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "pokerbay.toml")
	os.WriteFile(file, sample, 0600)
	o, err := Load(root, []string{"--port", "0", "--enabled=false"})
	if err == nil {
		o.Close()
		t.Fatal("unknown option")
	}
	o, err = Load(root, []string{"--port", "0", "--chat-enabled=false"})
	if err != nil {
		t.Fatal(err)
	}
	if o.Port != 0 || o.Chat || o.Sources["server.port"] != "命令行" {
		t.Fatal(o)
	}
	if _, err = Load(root, nil); err == nil {
		t.Fatal("second writer")
	}
	if _, err = o.Save(Fields{"server.port": json.RawMessage("8888")}); err != nil {
		t.Fatal(err)
	}
	o.Close()
	o, err = Load(root, nil)
	if err != nil || o.Port != 8080 {
		t.Fatal(o, err)
	}
	o.Close()
	os.Remove(file)
	o, err = Load(root, nil)
	if err != nil || o.Port != 8888 {
		t.Fatal(o, err)
	}
	o.Close()
	if _, err = Load(root, []string{"--config", file}); err == nil {
		t.Fatal("missing config")
	}
	if _, err = Load(root, []string{"--seats", "1"}); err == nil {
		t.Fatal("seats")
	}
}
