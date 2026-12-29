package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/danmartuszewski/hop/internal/health"
)

func TestHealthChecksBoundAndDeduplicateTargets(t *testing.T) {
	cfg := dashboardConfig(maxHealthChecks)
	alias := cfg.Connections[0]
	alias.ID, alias.User = "alias", "someone"
	cfg.AddConnection(alias)
	alias.ID, alias.Port = "other-port", alias.Port+1
	cfg.AddConnection(alias)

	m := NewModel(cfg, "test", "")
	if len(m.healthTargets) != maxHealthChecks+1 {
		t.Fatalf("got %d distinct targets", len(m.healthTargets))
	}
	// Inspect the batch without running its TCP checks.
	batch := m.Init()().(tea.BatchMsg)
	if len(batch) != maxHealthChecks {
		t.Fatalf("scheduled %d initial checks", len(batch))
	}
	result := healthCheckResultMsg{
		target: targetFor(&cfg.Connections[0]), status: health.StatusReachable, generation: m.healthGeneration,
	}
	next, cmd := m.Update(result)
	m = next.(Model)
	if cmd == nil || m.nextCheck != len(m.healthTargets) {
		t.Fatal("expected a replacement check for the last pending endpoint")
	}
	if m.healthStatus[targetFor(&cfg.Connections[maxHealthChecks])] != health.StatusReachable ||
		m.healthStatus[targetFor(&alias)] != health.StatusChecking {
		t.Fatal("aliases should share results only when both host and port match")
	}
	result.target = m.healthTargets[1]
	if _, cmd = m.Update(result); cmd != nil {
		t.Fatal("queue is empty, unexpected check scheduled")
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'R'}})
	m = next.(Model)
	next, cmd = m.Update(result)
	m = next.(Model)
	if cmd != nil || m.healthStatus[result.target] != health.StatusChecking {
		t.Fatal("stale result changed the new refresh")
	}
}

func TestHealthUpdatesRefreshVisibleRows(t *testing.T) {
	m := NewModel(dashboardConfig(20), "test", "")
	m.width, m.height = 100, 12
	m.cursor = len(m.filtered) - 1
	visible := targetFor(m.selectedConnection())
	offscreen := targetFor(m.filtered[0].connection)
	before := m.View()
	apply := func(msg tea.Msg) {
		next, _ := m.Update(msg)
		m = next.(Model)
		if m.view == viewList && m.View() != m.renderList() {
			t.Fatalf("stale view after %T", msg)
		}
	}

	apply(healthCheckResultMsg{offscreen, health.StatusReachable, m.healthGeneration})
	apply(healthCheckResultMsg{offscreen, health.StatusUnreachable, m.healthGeneration})
	if m.View() != before {
		t.Fatal("offscreen result changed list")
	}
	apply(healthCheckResultMsg{visible, health.StatusReachable, m.healthGeneration})
	if m.View() == before || !strings.Contains(m.View(), "●") {
		t.Fatal("visible result did not change indicator")
	}
	apply(tea.KeyMsg{Type: tea.KeyUp})
	apply(tea.WindowSizeMsg{Width: 90, Height: 25})
	apply(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	apply(healthCheckResultMsg{offscreen, health.StatusReachable, m.healthGeneration})
	apply(tea.KeyMsg{Type: tea.KeyEscape})
	if m.healthStatus[offscreen] != health.StatusReachable {
		t.Fatal("health update lost while help was open")
	}
}

func TestDisabledHealthChecks(t *testing.T) {
	cfg := testConfig()
	enabled := false
	cfg.Defaults.HealthCheck = &enabled
	m := NewModel(cfg, "test", "")
	if m.Init() != nil || len(m.healthTargets) != 0 {
		t.Fatal("disabled health checks should not schedule commands")
	}
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'R'}}); cmd != nil {
		t.Fatal("manual refresh should respect disabled checks")
	}
}
