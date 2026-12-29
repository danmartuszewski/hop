package tui

import (
	"fmt"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/danmartuszewski/hop/internal/config"
	"github.com/danmartuszewski/hop/internal/health"
)

func dashboardConfig(n int) *config.Config {
	cfg := emptyConfig()
	for i := range n {
		cfg.Connections = append(cfg.Connections, config.Connection{
			ID: fmt.Sprintf("web-%05d", i), Host: fmt.Sprintf("web-%05d.example.org", i),
			User: "deploy", Port: 2222, Project: fmt.Sprintf("app-%04d", i/10),
			Env: []string{"dev", "prod"}[i%2], Tags: []string{"web", fmt.Sprintf("rack-%04d", i/4)},
		})
	}
	return cfg
}

func BenchmarkDashboard(b *testing.B) {
	b.Setenv("HOME", b.TempDir())
	for _, n := range []int{20, 1000, 10000} {
		cfg := dashboardConfig(n)
		m := NewModel(cfg, "test", "")
		m.width, m.height = 100, 30
		m.cursor = n - 1
		b.Run(fmt.Sprintf("Navigate/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			key := tea.KeyUp
			for b.Loop() {
				next, _ := m.Update(tea.KeyMsg{Type: key})
				m = next.(Model)
				m.View()
				if key == tea.KeyUp {
					key = tea.KeyDown
				} else {
					key = tea.KeyUp
				}
			}
		})
		b.Run(fmt.Sprintf("Health/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				status := health.StatusReachable
				if (i/n)%2 != 0 {
					status = health.StatusUnreachable
				}
				next, _ := m.Update(healthCheckResultMsg{target: targetFor(&cfg.Connections[i%n]), status: status, generation: m.healthGeneration})
				m = next.(Model)
				m.View()
				i++
			}
		})
		if n == 1000 {
			b.Run("Refresh", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					m.refresh()
				}
			})
			b.Run("Filter", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					m.applyFilter("prod")
				}
			})
			b.Run("Recent", func(b *testing.B) {
				m.sortByRecent = true
				m.history = &config.History{}
				for i, c := range cfg.Connections {
					m.history.Entries = append(m.history.Entries, config.HistoryEntry{
						ID: c.ID, LastUsed: time.Unix(int64((i*73)%n), 0),
					})
				}
				b.ReportAllocs()
				for b.Loop() {
					m.resetFilter()
				}
			})
		}
	}
}

func BenchmarkDashboardModals(b *testing.B) {
	b.Setenv("HOME", b.TempDir())
	cfg := dashboardConfig(10000)
	m := NewModel(cfg, "test", "")
	m.width, m.height = 100, 30
	m.tagCursor = len(m.allTags) - 1
	b.Run("Tags", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			m.renderTagPicker()
		}
	})
	export := NewExportModel(cfg.Connections, m.width, m.height)
	b.Run("ExportView", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			export.View()
		}
	})
	b.Run("ExportSelection", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			export.SelectedConnections()
		}
	})
}

// Measure model creation with an existing user history, after config loading.
func BenchmarkDashboardStartup(b *testing.B) {
	b.Setenv("HOME", b.TempDir())
	cfg := &config.Config{Version: 1, ThemePreset: "default-dark"}
	history := &config.History{}
	for i := range 1000 {
		id := fmt.Sprintf("web-%04d", i)
		cfg.AddConnection(config.Connection{ID: id, Host: id + ".example.com", Project: "app", Env: "prod"})
		history.Entries = append(history.Entries, config.HistoryEntry{ID: id, UseCount: 1})
	}
	if err := history.Save(); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		NewModel(cfg, "test", "")
	}
}
