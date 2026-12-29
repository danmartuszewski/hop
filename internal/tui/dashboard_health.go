package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/danmartuszewski/hop/internal/config"
	"github.com/danmartuszewski/hop/internal/health"
)

// Bound the number of open sockets per refresh. Each result starts one
// replacement so a slow host doesn't hold up the rest of the checks.
const maxHealthChecks = 64

type healthTarget struct {
	host string
	port int
}

func targetFor(conn *config.Connection) healthTarget {
	return healthTarget{host: conn.Host, port: conn.Port}
}

type healthCheckResultMsg struct {
	target     healthTarget
	status     health.Status
	generation uint64
}

func (target healthTarget) check(generation uint64) tea.Cmd {
	return func() tea.Msg {
		return healthCheckResultMsg{
			target:     target,
			status:     health.CheckTCP(target.host, target.port),
			generation: generation,
		}
	}
}

// Snapshot endpoints so commands never read the live config while it is being
// edited. Connections to the same host and port share one TCP check.
func (m *Model) prepareHealthChecks() {
	if !m.healthEnabled {
		return
	}
	m.healthGeneration++
	previous := m.healthStatus
	m.healthStatus = make(map[healthTarget]health.Status, len(m.grouped))
	m.healthTargets = make([]healthTarget, 0, len(m.grouped))
	enqueue := func(conn *config.Connection) {
		target := targetFor(conn)
		if _, ok := m.healthStatus[target]; ok {
			return
		}
		status, ok := previous[target]
		if !ok {
			status = health.StatusChecking
		}
		m.healthStatus[target] = status
		m.healthTargets = append(m.healthTargets, target)
	}
	for _, row := range m.visibleRows() {
		if row.kind == connectionRow {
			enqueue(m.filtered[row.filterIndex].connection)
		}
	}
	for _, conn := range m.grouped {
		enqueue(conn)
	}
	m.nextCheck = min(len(m.healthTargets), maxHealthChecks)
}

func (m Model) buildHealthCheckCmd() tea.Cmd {
	cmds := make([]tea.Cmd, 0, m.nextCheck)
	for _, target := range m.healthTargets[:m.nextCheck] {
		cmds = append(cmds, target.check(m.healthGeneration))
	}
	return tea.Batch(cmds...)
}

func (m Model) updateHealth(result healthCheckResultMsg) (tea.Model, tea.Cmd) {
	if !m.healthEnabled || result.generation != m.healthGeneration {
		return m, nil
	}
	m.healthStatus[result.target] = result.status
	// Bubble Tea requests View after every message. Reuse a single frame
	// across bursts of off-screen results. Any other input invalidates it.
	if m.view == viewList && (m.healthView == "" || m.targetVisible(result.target)) {
		m.healthView = m.renderList()
	}
	if m.nextCheck >= len(m.healthTargets) {
		return m, nil
	}
	target := m.healthTargets[m.nextCheck]
	m.nextCheck++
	return m, target.check(m.healthGeneration)
}

func (m *Model) targetVisible(target healthTarget) bool {
	for _, row := range m.visibleRows() {
		if row.kind == connectionRow && targetFor(m.filtered[row.filterIndex].connection) == target {
			return true
		}
	}
	return false
}
