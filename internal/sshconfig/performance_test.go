package sshconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkParseAndConvert(b *testing.B) {
	path := filepath.Join(b.TempDir(), "config")
	var cfg strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&cfg, "Host web-%d\n  HostName web-%d.example.com\n  User deploy\n  Port 2222\n", i, i)
		if i%10 == 0 {
			cfg.WriteString("  ServerAliveInterval 60\n")
		}
	}
	if err := os.WriteFile(path, []byte(cfg.String()), 0600); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		hosts, err := Parse(path)
		if err != nil {
			b.Fatal(err)
		}
		ToConnections(hosts)
	}
}
