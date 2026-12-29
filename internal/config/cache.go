package config

import (
	"bytes"
	"sync"
)

// ReadCache shares immutable snapshots across requests to a long-running
// server. Callers that edit the returned data must use Load or LoadHistory
// instead. The zero value is ready for use.
type ReadCache struct {
	config  snapshot[Config]
	history snapshot[History]
}

func (c *ReadCache) Load(path string) (*Config, error) {
	return loadConfig(path, &c.config)
}

func (c *ReadCache) LoadHistory() (*History, error) {
	return loadHistory(DefaultHistoryPath(), &c.history)
}

type snapshot[T any] struct {
	mu    sync.Mutex
	data  []byte
	value *T
}

// Read the file on every request. A timestamp and size alone can miss edits,
// and a missing or unreadable file must never return the previous inventory.
func (s *snapshot[T]) decode(data []byte, parse func([]byte) (*T, error)) (*T, error) {
	if s == nil {
		return parse(data)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.value != nil && bytes.Equal(s.data, data) {
		return s.value, nil
	}
	value, err := parse(data)
	if err != nil {
		return nil, err
	}
	s.data, s.value = data, value
	return value, nil
}
