package hopmcp

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/danmartuszewski/hop/internal/config"
)

// Reuse one loader, as the stdio server does across requests.
func BenchmarkMCP(b *testing.B) {
	b.Setenv("HOME", b.TempDir())
	path := filepath.Join(b.TempDir(), "config.yaml")
	cfg := &config.Config{Version: 1}
	h := &config.History{}
	for i := range 1000 {
		id := fmt.Sprintf("web-%04d", i)
		cfg.Connections = append(cfg.Connections, config.Connection{
			ID: id, Host: id + ".example.com", Project: fmt.Sprintf("app-%d", i%10), Env: "prod", Tags: []string{"web", "production"},
		})
		h.Entries = append(h.Entries, config.HistoryEntry{ID: id, LastUsed: time.Unix(int64(i), 0), UseCount: i})
	}
	if err := cfg.Save(path); err != nil {
		b.Fatal(err)
	}
	if err := h.Save(); err != nil {
		b.Fatal(err)
	}
	loader := &configLoader{cfgPath: path}
	b.Run("Get", func(b *testing.B) {
		for b.Loop() {
			r, _, err := loader.handleGetConnection(b.Context(), nil, GetConnectionInput{ID: "web-0999"})
			if err != nil || r.IsError {
				b.Fatalf("get failed: %v, %v", r, err)
			}
		}
	})
	b.Run("FilteredList", func(b *testing.B) {
		for b.Loop() {
			r, _, err := loader.handleListConnections(b.Context(), nil, ListConnectionsInput{Project: "app-8", Env: "prod", Tag: "web"})
			if err != nil || r.IsError {
				b.Fatalf("list failed: %v, %v", r, err)
			}
		}
	})
	b.Run("History", func(b *testing.B) {
		for b.Loop() {
			r, _, err := loader.handleGetHistory(b.Context(), nil, GetHistoryInput{})
			if err != nil || r.IsError {
				b.Fatalf("history failed: %v, %v", r, err)
			}
		}
	})
}
