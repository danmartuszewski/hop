package config

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"gopkg.in/yaml.v3"
)

// History tracks connection usage for recent connections feature
type History struct {
	Entries []HistoryEntry `yaml:"entries"`
}

// HistoryEntry represents a single connection usage record
type HistoryEntry struct {
	ID       string    `yaml:"id" json:"id"`
	LastUsed time.Time `yaml:"last_used" json:"last_used"`
	UseCount int       `yaml:"use_count" json:"use_count"`
}

// DefaultHistoryPath returns the default path for the history file
func DefaultHistoryPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "hop", "history.yaml")
}

// LoadHistory loads the history from the default path
func LoadHistory() (*History, error) {
	return LoadHistoryFromPath(DefaultHistoryPath())
}

// LoadHistoryFromPath loads history from a specific path
func LoadHistoryFromPath(path string) (*History, error) {
	return loadHistory(path, nil)
}

func loadHistory(path string, cache *snapshot[History]) (*History, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &History{Entries: []HistoryEntry{}}, nil
		}
		return nil, err
	}

	return cache.decode(data, parseHistory)
}

func parseHistory(data []byte) (*History, error) {
	var history History
	if err := yaml.Unmarshal(data, &history); err != nil {
		return nil, err
	}

	return &history, nil
}

// Save saves the history to the default path
func (h *History) Save() error {
	return h.SaveToPath(DefaultHistoryPath())
}

// SaveToPath saves history to a specific path
func (h *History) SaveToPath(path string) error {
	dir := filepath.Dir(path)
	// 0700/0600: history reveals which hosts are used and when; keep it private to
	// the owner, consistent with the config file.
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	data, err := yaml.Marshal(h)
	if err != nil {
		return err
	}

	return writePrivateFile(path, data)
}

// RecordUsage records a connection usage
func (h *History) RecordUsage(id string) {
	now := time.Now()

	for i := range h.Entries {
		if h.Entries[i].ID == id {
			h.Entries[i].LastUsed = now
			h.Entries[i].UseCount++
			return
		}
	}

	// New entry
	h.Entries = append(h.Entries, HistoryEntry{
		ID:       id,
		LastUsed: now,
		UseCount: 1,
	})
}

// RecentEntries returns the most recently used connections first.
func (h *History) RecentEntries(limit int) []HistoryEntry {
	return h.top(limit, func(a, b HistoryEntry) int {
		return b.LastUsed.Compare(a.LastUsed)
	})
}

// FrequentEntries returns the most frequently used connections first.
func (h *History) FrequentEntries(limit int) []HistoryEntry {
	return h.top(limit, func(a, b HistoryEntry) int {
		return cmp.Compare(b.UseCount, a.UseCount)
	})
}

func (h *History) top(limit int, compare func(a, b HistoryEntry) int) []HistoryEntry {
	limit = min(limit, len(h.Entries))
	if limit <= 0 {
		return []HistoryEntry{}
	}

	// Keep just the requested rows for short lists (MCP asks for ten by
	// default). For longer lists, sort a copy to bound the cost of shifting.
	if limit > 32 {
		entries := slices.Clone(h.Entries)
		slices.SortStableFunc(entries, compare)
		return entries[:limit]
	}
	entries := make([]HistoryEntry, 0, limit)
	for _, entry := range h.Entries {
		if len(entries) == limit && compare(entry, entries[limit-1]) >= 0 {
			continue
		}
		i := sort.Search(len(entries), func(i int) bool {
			return compare(entry, entries[i]) < 0
		})
		if len(entries) < limit {
			entries = entries[:len(entries)+1]
		}
		copy(entries[i+1:], entries[i:])
		entries[i] = entry
	}
	return entries
}

// GetRecent returns the most recently used connection IDs.
func (h *History) GetRecent(limit int) []string {
	return historyIDs(h.RecentEntries(limit))
}

// GetMostUsed returns the most frequently used connection IDs.
func (h *History) GetMostUsed(limit int) []string {
	return historyIDs(h.FrequentEntries(limit))
}

func historyIDs(entries []HistoryEntry) []string {
	ids := make([]string, len(entries))
	for i := range entries {
		ids[i] = entries[i].ID
	}
	return ids
}

// GetLastUsed returns the last used time for a connection
func (h *History) GetLastUsed(id string) (time.Time, bool) {
	for _, e := range h.Entries {
		if e.ID == id {
			return e.LastUsed, true
		}
	}
	return time.Time{}, false
}

// GetUseCount returns the use count for a connection
func (h *History) GetUseCount(id string) int {
	for _, e := range h.Entries {
		if e.ID == id {
			return e.UseCount
		}
	}
	return 0
}

// RemoveEntry removes an entry from history (for when connection is deleted)
func (h *History) RemoveEntry(id string) {
	for i, e := range h.Entries {
		if e.ID == id {
			h.Entries = slices.Delete(h.Entries, i, i+1)
			return
		}
	}
}
