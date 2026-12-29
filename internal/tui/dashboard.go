package tui

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/danmartuszewski/hop/internal/config"
	"github.com/danmartuszewski/hop/internal/export"
	"github.com/danmartuszewski/hop/internal/fuzzy"
	"github.com/danmartuszewski/hop/internal/health"
	"github.com/danmartuszewski/hop/internal/ssh"
)

type viewState int

const (
	viewList viewState = iota
	viewHelp
	viewForm
	viewConfirmDelete
	viewPaste
	viewTagPicker
	viewImport
	viewExport
	viewThemePicker
)

type sshFinishedMsg struct {
	err error
}

type listItem struct {
	connection *config.Connection
	row        int // Display row, including any preceding group headings.
}

type rowKind int

const (
	connectionRow rowKind = iota
	projectRow
	envRow
)

type displayRow struct {
	kind        rowKind
	filterIndex int
}

type Model struct {
	config       *config.Config
	configPath   string
	version      string
	grouped      []*config.Connection
	filtered     []listItem
	rows         []displayRow
	maxIDWidth   int
	cursor       int
	filter       textinput.Model
	filtering    bool
	width        int
	height       int
	quitting     bool
	view         viewState
	form         FormModel
	help         HelpModel
	pasteInput   *textinput.Model
	statusMsg    string
	deleteTarget *config.Connection
	// Tag filtering
	activeTags map[string]bool
	allTags    []string
	tagCursor  int
	// Recent connections
	history      *config.History
	lastUsed     map[string]time.Time
	sortByRecent bool
	// Import modal
	importModel ImportModel
	// Export modal
	exportModel *ExportModel
	// Theme picker modal
	themePickerModel ThemePickerModel
	// Health checks
	healthEnabled    bool
	healthStatus     map[healthTarget]health.Status
	healthTargets    []healthTarget
	nextCheck        int
	healthGeneration uint64
	healthView       string
}

func NewModel(cfg *config.Config, version, configPath string) Model {
	if configPath == "" {
		configPath = config.DefaultConfigPath()
	}
	ti := textinput.New()
	ti.Placeholder = "Type to filter..."
	ti.CharLimit = 50
	ti.Width = 30

	InitTheme(cfg)

	m := Model{
		config:        cfg,
		configPath:    configPath,
		version:       version,
		filter:        ti,
		view:          viewList,
		help:          NewHelpModel(),
		activeTags:    make(map[string]bool),
		healthEnabled: cfg.Defaults.HealthCheckEnabled(),
	}

	m.refresh()
	return m
}

// Browsing and searching do not need a history file. Load it on the first
// recent sort or connection, and skip recording if the file is unreadable.
func (m *Model) loadHistory() *config.History {
	if m.history == nil {
		m.history, _ = config.LoadHistory()
	}
	return m.history
}

func (m *Model) collectTags() {
	tagSet := make(map[string]bool)
	for i := range m.config.Connections {
		for _, tag := range m.config.Connections[i].Tags {
			tagSet[tag] = true
		}
	}
	for tag := range m.activeTags {
		if !tagSet[tag] {
			delete(m.activeTags, tag)
		}
	}
	m.allTags = make([]string, 0, len(tagSet))
	for tag := range tagSet {
		m.allTags = append(m.allTags, tag)
	}
	slices.Sort(m.allTags)
}

func (m *Model) matchesTags(conn *config.Connection) bool {
	for tag, active := range m.activeTags {
		if !active {
			continue
		}
		found := false
		for _, connTag := range conn.Tags {
			if strings.EqualFold(connTag, tag) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (m *Model) resetFilter() {
	m.filtered = make([]listItem, 0, len(m.grouped))
	for _, conn := range m.grouped {
		if m.matchesTags(conn) {
			m.filtered = append(m.filtered, listItem{connection: conn})
		}
	}
	m.layoutList(true)
	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
	}
}

func (m *Model) applyFilter(query string) {
	if query == "" {
		m.resetFilter()
		if len(m.activeTags) != 0 {
			m.cursor = 0
		}
		return
	}

	matches := fuzzy.FindMatches(query, m.config.Connections)
	m.filtered = make([]listItem, 0, len(matches))
	for _, match := range matches {
		if m.matchesTags(match.Connection) {
			m.filtered = append(m.filtered, listItem{connection: match.Connection})
		}
	}
	m.layoutList(false)
	m.cursor = 0
}

func (m *Model) sortByLastUsed() {
	// Build on demand and share across keystrokes until usage changes.
	if m.lastUsed == nil {
		m.lastUsed = make(map[string]time.Time, len(m.history.Entries))
		for _, entry := range m.history.Entries {
			if _, ok := m.lastUsed[entry.ID]; !ok {
				m.lastUsed[entry.ID] = entry.LastUsed
			}
		}
	}
	slices.SortStableFunc(m.filtered, func(a, b listItem) int {
		ta, hasA := m.lastUsed[a.connection.ID]
		tb, hasB := m.lastUsed[b.connection.ID]
		switch {
		case hasA && !hasB:
			return -1
		case !hasA && hasB:
			return 1
		default:
			return tb.Compare(ta)
		}
	})
}

// Compute positions and alignment only when the filter, order or data change.
// Navigation, clicks and health updates then only visit the visible rows.
func (m *Model) layoutList(grouped bool) {
	m.healthView = ""
	if m.sortByRecent && len(m.filtered) > 1 && m.loadHistory() != nil {
		m.sortByLastUsed()
	}

	m.maxIDWidth = 0
	capacity := len(m.filtered)
	if grouped {
		// At most two additional heading rows per connection.
		capacity *= 3
	}
	m.rows = make([]displayRow, 0, capacity)
	var project, env string
	for i, item := range m.filtered {
		conn := item.connection
		m.maxIDWidth = max(m.maxIDWidth, len(conn.ID))
		if grouped {
			if conn.Project != "" && conn.Project != project {
				m.rows = append(m.rows, displayRow{projectRow, i})
			}
			if conn.Env != "" && (conn.Env != env || conn.Project != project) {
				m.rows = append(m.rows, displayRow{envRow, i})
			}
			project, env = conn.Project, conn.Env
		}
		m.filtered[i].row = len(m.rows)
		m.rows = append(m.rows, displayRow{connectionRow, i})
	}
}

func (m *Model) visibleRows() []displayRow {
	if len(m.filtered) == 0 {
		return nil
	}
	height := m.visibleListHeight()
	start := max(0, m.filtered[m.cursor].row-height+1)
	return m.rows[start:min(start+height, len(m.rows))]
}

func (m *Model) selectedConnection() *config.Connection {
	if len(m.filtered) == 0 || m.cursor >= len(m.filtered) {
		return nil
	}
	return m.filtered[m.cursor].connection
}

func (m *Model) refresh() {
	m.grouped = config.GroupedConnections(m.config.Connections)
	m.collectTags()
	m.applyFilter(m.filter.Value())
	m.prepareHealthChecks()
}

func (m Model) Init() tea.Cmd {
	return m.buildHealthCheckCmd()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if result, ok := msg.(healthCheckResultMsg); ok {
		return m.updateHealth(result)
	}
	m.healthView = ""
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	}

	switch m.view {
	case viewHelp:
		return m.updateHelp(msg)
	case viewForm:
		return m.updateForm(msg)
	case viewConfirmDelete:
		return m.updateConfirmDelete(msg)
	case viewPaste:
		return m.updatePaste(msg)
	case viewTagPicker:
		return m.updateTagPicker(msg)
	case viewImport:
		return m.updateImport(msg)
	case viewExport:
		return m.updateExport(msg)
	case viewThemePicker:
		return m.updateThemePicker(msg)
	default:
		return m.updateList(msg)
	}
}

func (m Model) updateList(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case sshFinishedMsg:
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("SSH session ended with error: %v", msg.err)
		}
		return m, nil
	case tea.MouseMsg:
		return m.handleMouse(msg)
	case tea.KeyMsg:
		// Clear status message on any key
		m.statusMsg = ""

		if m.filtering {
			switch msg.String() {
			case "enter":
				m.filtering = false
				m.applyFilter(m.filter.Value())
				return m, nil
			case "esc":
				m.filtering = false
				m.filter.SetValue("")
				m.resetFilter()
				return m, nil
			}
			var cmd tea.Cmd
			previous := m.filter.Value()
			m.filter, cmd = m.filter.Update(msg)
			if value := m.filter.Value(); value != previous {
				m.applyFilter(value)
			}
			return m, cmd
		}

		switch msg.String() {
		case "q", "ctrl+c":
			m.quitting = true
			return m, tea.Quit
		case "?":
			m.view = viewHelp
			return m, nil
		case "/":
			m.filtering = true
			m.filter.Focus()
			return m, textinput.Blink
		case "esc":
			if m.filter.Value() != "" {
				m.filter.SetValue("")
				m.resetFilter()
			}
			return m, nil
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.filtered)-1 {
				m.cursor++
			}
		case "pgup":
			if len(m.filtered) > 0 {
				m.cursor -= m.visibleListHeight()
				if m.cursor < 0 {
					m.cursor = 0
				}
			}
		case "pgdown":
			if len(m.filtered) > 0 {
				m.cursor += m.visibleListHeight()
				if m.cursor > len(m.filtered)-1 {
					m.cursor = len(m.filtered) - 1
				}
			}
		case "home", "g":
			m.cursor = 0
		case "end", "G":
			if len(m.filtered) > 0 {
				m.cursor = len(m.filtered) - 1
			}
		case "enter":
			if conn := m.selectedConnection(); conn != nil {
				// Record history before connecting
				if history := m.loadHistory(); history != nil {
					history.RecordUsage(conn.ID)
					m.lastUsed = nil
					_ = history.Save()
				}
				var binary string
				var args []string
				if conn.Mosh() {
					binary, args = ssh.BuildMoshCommand(conn, &ssh.ConnectOptions{})
				} else {
					binary = "ssh"
					args = ssh.BuildCommand(conn, &ssh.ConnectOptions{})
				}
				c := exec.Command(binary, args...)
				return m, tea.ExecProcess(c, func(err error) tea.Msg {
					return sshFinishedMsg{err: err}
				})
			}
		case "a":
			m.form = NewFormModel("Add Connection", nil)
			m.view = viewForm
			return m, textinput.Blink
		case "e":
			if conn := m.selectedConnection(); conn != nil {
				m.form = NewFormModel("Edit Connection", conn)
				m.view = viewForm
				return m, textinput.Blink
			}
		case "d":
			if conn := m.selectedConnection(); conn != nil {
				m.deleteTarget = conn
				m.view = viewConfirmDelete
			}
			return m, nil
		case "c":
			if conn := m.selectedConnection(); conn != nil {
				// Duplicate as a new connection with a collision-free ID
				// pre-filled so it can be saved immediately.
				suggestedID := m.config.SuggestDuplicateID(conn.ID)
				m.form = NewDuplicateFormModel(conn, suggestedID)
				m.view = viewForm
				return m, textinput.Blink
			}
		case "p":
			paste := textinput.New()
			paste.Placeholder = "user@host:port or ssh user@host -p 22"
			paste.CharLimit = 200
			paste.Width = 50
			paste.Focus()
			m.pasteInput = &paste
			m.view = viewPaste
			return m, textinput.Blink
		case "y":
			if conn := m.selectedConnection(); conn != nil {
				user := conn.EffectiveUser()
				var sshCmd string
				if user != "" {
					sshCmd = fmt.Sprintf("ssh %s@%s", user, conn.Host)
				} else {
					sshCmd = fmt.Sprintf("ssh %s", conn.Host)
				}
				if conn.Port != 0 && conn.Port != 22 {
					sshCmd += fmt.Sprintf(" -p %d", conn.Port)
				}
				m.statusMsg = fmt.Sprintf("Copied: %s", sshCmd)
			}
			return m, nil
		case "t":
			if len(m.allTags) > 0 {
				m.tagCursor = 0
				m.view = viewTagPicker
			} else {
				m.statusMsg = "No tags defined"
			}
			return m, nil
		case "r":
			m.sortByRecent = !m.sortByRecent
			if m.sortByRecent {
				m.statusMsg = "Sorted by recent"
			} else {
				m.statusMsg = "Sorted by name"
			}
			m.applyFilter(m.filter.Value())
			return m, nil
		case "R":
			if m.healthEnabled {
				m.healthStatus = nil
				m.prepareHealthChecks()
				return m, m.buildHealthCheckCmd()
			}
			return m, nil
		case "x":
			if len(m.filtered) == 0 {
				m.statusMsg = "No connections to export"
				return m, nil
			}
			items := make([]ExportItem, len(m.filtered))
			for i, item := range m.filtered {
				items[i] = ExportItem{Connection: *item.connection, Selected: true}
			}
			modal := newExportModel(items, m.width, m.height)
			m.exportModel = &modal
			m.view = viewExport
			return m, nil
		case "i":
			// Build set of existing IDs
			existingIDs := make(map[string]bool, len(m.grouped))
			for _, conn := range m.grouped {
				existingIDs[conn.ID] = true
			}
			m.importModel = NewImportModel(existingIDs, "", m.configPath, m.width, m.height)
			m.view = viewImport
			return m, nil
		case "T":
			m.themePickerModel = NewThemePickerModel(m.config, m.width, m.height)
			m.view = viewThemePicker
			return m, nil
		}
	}

	return m, nil
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		// Scroll up
		if m.cursor > 0 {
			m.cursor--
		}
		return m, nil
	case tea.MouseButtonWheelDown:
		// Scroll down
		if m.cursor < len(m.filtered)-1 {
			m.cursor++
		}
		return m, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionRelease {
			return m, nil
		}
		// Calculate which item was clicked.
		// We derive list start from rendered component heights so hit testing stays
		// aligned if styles add borders/padding.
		listStartY := m.listStartY()
		clickedLine := msg.Y - listStartY

		rows := m.visibleRows()
		if clickedLine >= 0 && clickedLine < len(rows) && rows[clickedLine].kind == connectionRow {
			m.cursor = rows[clickedLine].filterIndex
		}
	}
	return m, nil
}

func (m Model) listStartY() int {
	return lipgloss.Height(m.renderHeader()) + lipgloss.Height(m.renderFilterBar())
}

func (m Model) visibleListHeight() int {
	listHeight := m.height - 7
	if listHeight < 5 {
		listHeight = 5
	}
	return listHeight
}

func (m Model) updateHelp(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.KeyMsg:
		m.view = viewList
		return m, nil
	}

	var cmd tea.Cmd
	m.help, cmd = m.help.Update(msg)
	return m, cmd
}

func (m Model) updateForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.form, cmd = m.form.Update(msg)

	if m.form.Cancelled() {
		m.view = viewList
		return m, nil
	}

	if m.form.Submitted() {
		conn, err := m.form.GetConnection()
		if err != nil {
			m.statusMsg = "Error: " + err.Error()
			m.view = viewList
			return m, nil
		}

		// Keep both add and edit forms open on an ID collision, preserving input.
		if (!m.form.IsEditing() || conn.ID != m.form.OriginalID()) && m.config.FindConnection(conn.ID) != nil {
			m.form.errMsg = fmt.Sprintf("Connection %q already exists — choose a different ID", conn.ID)
			m.form.submitted = false
			return m, nil
		}

		if m.form.IsEditing() {
			// Update existing
			m.config.UpdateConnection(m.form.OriginalID(), *conn)
			m.statusMsg = fmt.Sprintf("Updated: %s", conn.ID)
		} else {
			m.config.AddConnection(*conn)
			m.statusMsg = fmt.Sprintf("Added: %s", conn.ID)
		}

		// Save config
		if err := m.config.Save(m.configPath); err != nil {
			m.statusMsg = "Error saving: " + err.Error()
		}

		m.refresh()
		m.view = viewList
		return m, m.buildHealthCheckCmd()
	}

	return m, cmd
}

func (m Model) updateConfirmDelete(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "y", "Y":
			if m.deleteTarget != nil {
				id := m.deleteTarget.ID
				m.config.DeleteConnection(id)
				if err := m.config.Save(m.configPath); err != nil {
					m.statusMsg = "Error saving: " + err.Error()
				} else {
					m.statusMsg = fmt.Sprintf("Deleted: %s", id)
				}
				m.refresh()
			}
			m.deleteTarget = nil
			m.view = viewList
			return m, m.buildHealthCheckCmd()
		case "n", "N", "esc":
			m.deleteTarget = nil
			m.view = viewList
			return m, nil
		}
	}
	return m, nil
}

func (m Model) updatePaste(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			m.pasteInput = nil
			m.view = viewList
			return m, nil
		case "enter":
			input := m.pasteInput.Value()
			m.pasteInput = nil
			conn := ParseSSHString(input)
			if conn == nil {
				m.statusMsg = "Could not parse SSH string"
				m.view = viewList
				return m, nil
			}
			m.form = NewFormModel("Add Connection", conn)
			m.form.editing = false
			m.view = viewForm
			return m, textinput.Blink
		}
	}

	paste, cmd := m.pasteInput.Update(msg)
	m.pasteInput = &paste
	return m, cmd
}

func (m Model) updateTagPicker(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "t":
			m.view = viewList
			return m, nil
		case "enter", " ":
			// Toggle selected tag
			if m.tagCursor < len(m.allTags) {
				tag := m.allTags[m.tagCursor]
				if m.activeTags[tag] {
					delete(m.activeTags, tag)
				} else {
					m.activeTags[tag] = true
				}
				m.applyFilter(m.filter.Value())
			}
			return m, nil
		case "up", "k":
			if m.tagCursor > 0 {
				m.tagCursor--
			}
			return m, nil
		case "down", "j":
			if m.tagCursor < len(m.allTags)-1 {
				m.tagCursor++
			}
			return m, nil
		case "c":
			// Clear all tag filters
			m.activeTags = make(map[string]bool)
			m.applyFilter(m.filter.Value())
			return m, nil
		}
	}
	return m, nil
}

func (m Model) updateImport(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.importModel, cmd = m.importModel.Update(msg)

	if m.importModel.Cancelled() {
		m.importModel = ImportModel{}
		m.view = viewList
		return m, nil
	}

	if m.importModel.Confirmed() {
		selected := m.importModel.SelectedConnections()
		m.importModel = ImportModel{}
		if len(selected) == 0 {
			m.statusMsg = "No connections selected"
			m.view = viewList
			return m, nil
		}

		// Add selected connections
		m.config.Connections = append(m.config.Connections, selected...)

		// Save config
		if err := m.config.Save(m.configPath); err != nil {
			m.statusMsg = "Error saving: " + err.Error()
		} else {
			m.statusMsg = fmt.Sprintf("Imported %d connection(s)", len(selected))
		}

		m.refresh()
		m.view = viewList
		return m, m.buildHealthCheckCmd()
	}

	return m, cmd
}

func (m Model) updateExport(msg tea.Msg) (tea.Model, tea.Cmd) {
	modal, cmd := m.exportModel.Update(msg)
	m.exportModel = nil
	if modal.Cancelled() {
		m.view = viewList
		return m, nil
	}

	if modal.Confirmed() {
		selected := modal.SelectedConnections()
		if len(selected) == 0 {
			m.statusMsg = "No connections selected"
			m.view = viewList
			return m, nil
		}

		outputPath := modal.OutputPath()
		exportCfg := export.BuildExportConfig(selected)

		f, err := os.Create(outputPath)
		if err != nil {
			m.statusMsg = "Export error: " + err.Error()
			m.view = viewList
			return m, nil
		}
		defer f.Close()

		if err := export.WriteYAML(f, exportCfg); err != nil {
			m.statusMsg = "Export error: " + err.Error()
		} else {
			m.statusMsg = fmt.Sprintf("Exported %d connection(s) to %s", len(selected), outputPath)
		}

		m.view = viewList
		return m, nil
	}

	m.exportModel = &modal
	return m, cmd
}

func (m Model) updateThemePicker(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.themePickerModel, cmd = m.themePickerModel.Update(msg)

	if m.themePickerModel.Cancelled() {
		m.view = viewList
		return m, nil
	}

	if m.themePickerModel.Confirmed() {
		preset := m.themePickerModel.SelectedPreset()
		previous := m.config.ThemePreset
		m.config.ThemePreset = preset
		if err := m.config.Save(m.configPath); err != nil {
			// Revert config + theme on save failure so the on-disk state and
			// the in-memory state stay in sync.
			m.config.ThemePreset = previous
			restoreTheme(m.themePickerModel.Original())
			m.statusMsg = "Failed to save theme: " + err.Error()
		} else {
			m.statusMsg = fmt.Sprintf("Theme set to %s", preset)
		}
		m.view = viewList
		return m, nil
	}

	return m, cmd
}

func (m Model) View() string {
	if m.quitting {
		return ""
	}

	switch m.view {
	case viewHelp:
		return m.renderHelp()
	case viewForm:
		return m.renderForm()
	case viewConfirmDelete:
		return m.renderConfirmDelete()
	case viewPaste:
		return m.renderPaste()
	case viewTagPicker:
		return m.renderTagPicker()
	case viewImport:
		return m.importModel.View()
	case viewExport:
		return m.exportModel.View()
	case viewThemePicker:
		return m.themePickerModel.View()
	default:
		if m.healthView != "" {
			return m.healthView
		}
		return m.renderList()
	}
}

func (m Model) renderList() string {
	var b strings.Builder

	// Header
	header := m.renderHeader()
	b.WriteString(header)
	b.WriteString("\n")

	// Filter bar
	filterBar := m.renderFilterBar()
	b.WriteString(filterBar)
	b.WriteString("\n")

	// List
	list := m.renderListContent()
	b.WriteString(list)

	// Status message
	if m.statusMsg != "" {
		b.WriteString(statusStyle.Render(m.statusMsg))
		b.WriteString("\n")
	}

	// Footer
	footer := m.renderFooter()
	b.WriteString("\n")
	b.WriteString(footer)

	return b.String()
}

func (m Model) renderHeader() string {
	title := titleStyle.Render("hop")
	subtitle := " - SSH Connection Manager"
	version := versionStyle.Render("v" + m.version)

	left := title + subtitle
	right := version

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 4
	if gap < 1 {
		gap = 1
	}

	return headerStyle.Width(m.width).Render(left + strings.Repeat(" ", gap) + right)
}

func (m Model) renderFilterBar() string {
	var filterView string
	if m.filtering {
		filterView = filterPromptStyle.Render(" / ") + m.filter.View()
	} else if m.filter.Value() != "" {
		filterView = filterPromptStyle.Render(" / ") + filterInputStyle.Render(m.filter.Value())
	} else {
		filterView = statusStyle.Render(fmt.Sprintf(" %d connections", len(m.filtered)))
	}

	if len(m.activeTags) == 0 {
		return filterView
	}
	var b strings.Builder
	b.WriteString(filterView)
	b.WriteByte(' ')
	for _, tag := range m.allTags {
		if m.activeTags[tag] {
			b.WriteByte(' ')
			b.WriteString(panelTagStyle.Render(tag))
		}
	}
	return b.String()
}

func (m Model) renderListContent() string {
	if len(m.config.Connections) == 0 {
		return emptyStyle.Render("No connections configured.\n\nPress 'a' to add a connection, or '?' for help.")
	}

	if len(m.filtered) == 0 {
		return emptyStyle.Render("No connections match your filter.")
	}

	var b strings.Builder
	for _, row := range m.visibleRows() {
		conn := m.filtered[row.filterIndex].connection
		switch row.kind {
		case projectRow:
			b.WriteString(projectStyle.Render(conn.Project))
		case envRow:
			if conn.Project != "" {
				b.WriteString("  ")
			}
			b.WriteString(envStyle.Render(conn.Env))
		case connectionRow:
			m.writeConnection(&b, conn, row.filterIndex == m.cursor)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (m *Model) writeConnection(b *strings.Builder, conn *config.Connection, selected bool) {
	if conn.Project != "" {
		b.WriteString("  ")
		if conn.Env != "" {
			b.WriteString("  ")
		}
	}
	padded := conn.ID + strings.Repeat(" ", m.maxIDWidth-len(conn.ID))
	if selected {
		b.WriteString(selectedItemStyle.Render(">"))
		b.WriteByte(' ')
		b.WriteString(selectedItemStyle.Render(padded))
	} else {
		b.WriteString("  ")
		b.WriteString(itemStyle.Render(padded))
	}

	b.WriteString("  ")
	if user := conn.EffectiveUser(); user != "" {
		b.WriteString(userStyle.Render(user))
		b.WriteByte('@')
	}
	b.WriteString(hostStyle.Render(conn.Host))
	if conn.Port != 0 && conn.Port != 22 {
		b.WriteString(portStyle.Render(":" + strconv.Itoa(conn.Port)))
	}
	b.WriteByte(' ')

	if m.healthEnabled {
		switch m.healthStatus[targetFor(conn)] {
		case health.StatusReachable:
			b.WriteString(healthReachableStyle.Render("●"))
		case health.StatusUnreachable:
			b.WriteString(healthUnreachableStyle.Render("●"))
		default:
			b.WriteString(healthCheckingStyle.Render("○"))
		}
		b.WriteByte(' ')
	}
}

func (m Model) renderFooter() string {
	key := func(k, label string) string {
		return helpKeyStyle.Render(k) + " " + helpDescStyle.Render(label)
	}

	recentLabel := "recent"
	if m.sortByRecent {
		recentLabel = "recent*"
	}

	browse := []string{
		key("↑/↓", "nav"),
		key("/", "filter"),
		key("t", "tags"),
		key("r", recentLabel),
	}
	primary := []string{
		key("enter", "connect"),
		key("?", "help"),
	}
	manage := []string{
		key("a", "add"),
		key("e", "edit"),
		key("c", "dup"),
		key("d", "del"),
		key("i", "import"),
		key("x", "export"),
	}
	app := []string{
		key("T", "theme"),
	}

	sep := helpDescStyle.Render("  │  ")
	line1 := strings.Join(browse, "  ") + sep + strings.Join(primary, "  ")
	line2 := strings.Join(manage, "  ") + sep + strings.Join(app, "  ")

	return footerStyle.Width(m.width).Render(line1 + "\n" + line2)
}

func (m Model) renderHelp() string {
	return m.help.View()
}

func (m Model) renderForm() string {
	return m.form.View()
}

func (m Model) renderConfirmDelete() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Delete Connection"))
	b.WriteString("\n\n")

	if m.deleteTarget != nil {
		b.WriteString(fmt.Sprintf("Are you sure you want to delete '%s'?\n", m.deleteTarget.ID))
		b.WriteString(helpDescStyle.Render(fmt.Sprintf("Host: %s", m.deleteTarget.Host)))
		b.WriteString("\n\n")
	}

	b.WriteString(helpKeyStyle.Render("y") + " " + helpDescStyle.Render("Yes, delete"))
	b.WriteString("  ")
	b.WriteString(helpKeyStyle.Render("n") + " " + helpDescStyle.Render("No, cancel"))

	return b.String()
}

func (m Model) renderPaste() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Quick Add - Paste SSH String"))
	b.WriteString("\n\n")

	b.WriteString(helpDescStyle.Render("Paste or type an SSH connection string:"))
	b.WriteString("\n\n")

	b.WriteString("  ")
	b.WriteString(m.pasteInput.View())
	b.WriteString("\n\n")

	b.WriteString(helpDescStyle.Render("Supported formats:"))
	b.WriteString("\n")
	b.WriteString(helpDescStyle.Render("  user@host"))
	b.WriteString("\n")
	b.WriteString(helpDescStyle.Render("  user@host:port"))
	b.WriteString("\n")
	b.WriteString(helpDescStyle.Render("  ssh user@host -p 22"))
	b.WriteString("\n\n")

	b.WriteString(helpKeyStyle.Render("enter") + " " + helpDescStyle.Render("parse & continue"))
	b.WriteString("  ")
	b.WriteString(helpKeyStyle.Render("esc") + " " + helpDescStyle.Render("cancel"))

	return b.String()
}

func (m Model) renderTagPicker() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Filter by Tags"))
	b.WriteString("\n\n")

	if len(m.allTags) == 0 {
		b.WriteString(emptyStyle.Render("No tags defined in your connections."))
		b.WriteString("\n\n")
	} else {
		b.WriteString(helpDescStyle.Render("Select tags to filter connections (AND logic):"))
		b.WriteString("\n\n")

		// Reserve space for the heading, instructions, scroll hints and footer.
		visible := max(3, m.height-8)
		start := max(0, m.tagCursor-visible+1)
		end := min(len(m.allTags), start+visible)
		if start > 0 {
			b.WriteString(helpDescStyle.Render("  ↑ more above"))
			b.WriteByte('\n')
		}
		for i := start; i < end; i++ {
			tag := m.allTags[i]
			isSelected := m.tagCursor == i
			isActive := m.activeTags[tag]

			// Checkbox
			checkbox := "[ ]"
			if isActive {
				checkbox = "[✓]"
			}

			if isSelected {
				b.WriteString(selectedItemStyle.Render("> " + checkbox + " " + tag))
			} else if isActive {
				b.WriteString("  " + panelTagStyle.Render(checkbox+" "+tag))
			} else {
				b.WriteString("  " + helpDescStyle.Render(checkbox+" "+tag))
			}
			b.WriteString("\n")
		}
		if end < len(m.allTags) {
			b.WriteString(helpDescStyle.Render(fmt.Sprintf("  ↓ %d more below", len(m.allTags)-end)))
			b.WriteByte('\n')
		}
	}

	b.WriteString("\n")
	b.WriteString(helpKeyStyle.Render("space/enter") + " " + helpDescStyle.Render("toggle"))
	b.WriteString("  ")
	b.WriteString(helpKeyStyle.Render("c") + " " + helpDescStyle.Render("clear all"))
	b.WriteString("  ")
	b.WriteString(helpKeyStyle.Render("esc/t") + " " + helpDescStyle.Render("close"))

	return b.String()
}

func Run(cfg *config.Config, version, configPath string) error {
	m := NewModel(cfg, version, configPath)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())

	_, err := p.Run()
	if err != nil {
		return fmt.Errorf("TUI error: %w", err)
	}

	return nil
}
