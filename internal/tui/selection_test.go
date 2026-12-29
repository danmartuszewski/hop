package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestImportExportSelections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	data := "Host one\n  HostName one.example\nHost two\n  HostName two.example\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	imp := NewImportModel(nil, path, "", 100, 30)
	if err := imp.Error(); err != nil {
		t.Fatal(err)
	}
	exp := NewExportModel(imp.SelectedConnections(), 100, 30)
	for _, step := range []struct {
		key   rune
		count int
	}{{'x', 1}, {'a', 2}, {'n', 0}, {'x', 1}, {'x', 0}} {
		key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{step.key}}
		imp, _ = imp.Update(key)
		exp, _ = exp.Update(key)
		want := fmt.Sprintf("%d/2 selected", step.count)
		if !strings.Contains(imp.View(), want) || len(imp.SelectedConnections()) != step.count {
			t.Fatalf("wrong import selection after %c", step.key)
		}
		if !strings.Contains(exp.View(), want) || len(exp.SelectedConnections()) != step.count {
			t.Fatalf("wrong export selection after %c", step.key)
		}
	}
}

func TestDashboardExportAndPasteModals(t *testing.T) {
	m := NewModel(testConfig(), "test", "")
	m.width, m.height = 100, 30
	key := func(msg tea.KeyMsg) {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if !strings.Contains(m.View(), "2/3 selected") {
		t.Fatal("export selection was not retained")
	}
	key(tea.KeyMsg{Type: tea.KeyEsc})
	if m.view != viewList || m.exportModel != nil {
		t.Fatal("export not dismissed")
	}
	key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("dev@example.org")})
	key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.view != viewForm || m.form.inputs[fieldHost].Value() != "example.org" || m.pasteInput != nil {
		t.Fatal("paste did not transfer to the add form")
	}
}
