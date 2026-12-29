package ssh

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/danmartuszewski/hop/internal/config"
)

func BenchmarkExecuteCanceled(b *testing.B) {
	conns := make([]config.Connection, 1000)
	ctx, cancel := context.WithCancel(b.Context())
	cancel()
	for b.Loop() {
		ExecuteContext(ctx, conns, &ExecOptions{Parallel: 10})
	}
}

func BenchmarkPrefixWriter(b *testing.B) {
	p := []byte(strings.Repeat("some output from a server\n", 1000))
	pw := newPrefixWriter("[web-001] ", io.Discard)
	for b.Loop() {
		if _, err := pw.Write(p); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGroupedOutput(b *testing.B) {
	results := make([]ExecResult, 50)
	for i := range results {
		results[i] = ExecResult{Connection: &config.Connection{ID: "web-001"}, Stdout: strings.Repeat("x", 64<<10)}
	}
	for b.Loop() {
		if err := WriteGroupedOutput(io.Discard, results); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBuildCommandString(b *testing.B) {
	conn := &config.Connection{Host: "web.example.com", Port: 2222, User: "deploy", IdentityFile: "/example/key", Options: map[string]string{"ConnectTimeout": "5"}}
	opts := &ConnectOptions{Command: "echo hello"}
	for b.Loop() {
		BuildCommandString(conn, opts)
	}
}
