package config

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestReadCacheRefreshesOnContentChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	t.Setenv("HOP_CONFIG", path)
	var cache ReadCache
	write := func(contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		fixed := time.Unix(12345, 0)
		if err := os.Chtimes(path, fixed, fixed); err != nil {
			t.Fatal(err)
		}
	}
	load := func() *Config {
		t.Helper()
		cfg, err := cache.Load("")
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	const prefix = "version: 1\nconnections:\n  - id: web\n    host: "
	write(prefix + "one")
	original := load()
	if load() != original || original.Connections[0].Port != 22 {
		t.Fatal("expected to reuse the decoded config with defaults")
	}
	write(prefix + "two")
	changed := load()
	if original.Connections[0].Host != "one" || changed.Connections[0].Host != "two" {
		t.Fatal("same-size edit was missed or changed the previous snapshot")
	}
	write("invalid: [")
	if _, err := cache.Load(""); err == nil {
		t.Fatal("served a cached config for invalid YAML")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if cfg := load(); len(cfg.Connections) != 0 || cfg.Version != 1 {
		t.Fatal("served stale config after removal")
	}
	write(prefix + "new")
	if load().Connections[0].Host != "new" {
		t.Fatal("did not recover after recreation")
	}
}

func TestReadCacheConcurrentSnapshots(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg := &Config{Version: 1, Connections: []Connection{{ID: "web", Host: "test.example.com"}}}
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	h := &History{}
	h.RecordUsage("web")
	if err := h.Save(); err != nil {
		t.Fatal(err)
	}

	var cache ReadCache
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			c, err := cache.Load(path)
			if err != nil || c.FindConnection("web") == nil {
				t.Errorf("config snapshot: %v, %v", c, err)
			}
			history, err := cache.LoadHistory()
			if err != nil || history.GetUseCount("web") != 1 {
				t.Errorf("history snapshot: %v, %v", history, err)
			}
		})
	}
	wg.Wait()
	h.RecordUsage("web")
	if err := h.Save(); err != nil {
		t.Fatal(err)
	}
	history, err := cache.LoadHistory()
	if err != nil || history.GetUseCount("web") != 2 {
		t.Fatalf("history did not refresh: %v, %v", history, err)
	}
}
