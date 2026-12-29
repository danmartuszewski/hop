package config

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func benchmarkConfig(n int) *Config {
	cfg := &Config{Version: 1, Connections: make([]Connection, n)}
	for i := range cfg.Connections {
		cfg.Connections[i] = Connection{
			ID: fmt.Sprintf("web-%04d", i), Host: fmt.Sprintf("web%d.example.com", i),
			Project: "app", Env: "prod", Tags: []string{"web", "production"},
		}
	}
	return cfg
}

func BenchmarkLoadAndValidate(b *testing.B) {
	path := filepath.Join(b.TempDir(), "config.yaml")
	if err := benchmarkConfig(1000).Save(path); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		cfg, err := Load(path)
		if err != nil {
			b.Fatal(err)
		}
		if err := cfg.Validate(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkValidate(b *testing.B) {
	cfg := benchmarkConfig(1000)
	for b.Loop() {
		if err := cfg.Validate(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHistoryRecent(b *testing.B) {
	h := &History{Entries: make([]HistoryEntry, 10000)}
	for i := range h.Entries {
		h.Entries[i] = HistoryEntry{ID: fmt.Sprintf("web-%d", i), LastUsed: time.Unix(int64((i*7919)%10000), 0)}
	}
	for b.Loop() {
		h.GetRecent(10)
	}
}
