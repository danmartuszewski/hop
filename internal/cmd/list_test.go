package cmd

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/danmartuszewski/hop/internal/config"
)

func TestWriteConnectionTable(t *testing.T) {
	conns := []config.Connection{
		{ID: "app-prod-b", Host: "web", User: "alice", Port: 2222, Project: "app", Env: "prod", Tags: []string{"one", "two"}},
		{ID: "dev-db", Host: "db", User: "alice", Port: 22, Env: "dev"},
		{ID: "app-prod-a", Host: "api", User: "alice", Port: 22, Project: "app", Env: "prod"},
		{ID: "app-proxy", Host: "proxy", User: "alice", Port: 22, Project: "app"},
		{ID: "raw", Host: "raw", User: "alice", Port: 22},
		{ID: "other", Host: "other", User: "alice", Port: 22, Project: "zz", Env: "prod"},
	}
	for _, tt := range []struct {
		grouped bool
		want    string
	}{
		{true, "ID   HOST       PORT  TAGS\nraw  alice@raw  22    \ndb   alice@db   22    \n\n" +
			"app                          \nID        HOST         PORT  TAGS\n  proxy   alice@proxy  22    \n  [prod]                     \n    b     alice@web    2222  one, two\n    a     alice@api    22    \n\n" +
			"zz                            \nID         HOST         PORT  TAGS\n  [prod]                      \n    other  alice@other  22    \n"},
		{false, "ID          HOST         PORT  TAGS\napp-prod-b  alice@web    2222  one, two\ndev-db      alice@db     22    \napp-prod-a  alice@api    22    \napp-proxy   alice@proxy  22    \nraw         alice@raw    22    \nother       alice@other  22    \n"},
	} {
		var buf bytes.Buffer
		if err := writeConnectionTable(&buf, conns, tt.grouped); err != nil {
			t.Fatal(err)
		}
		if buf.String() != tt.want {
			t.Errorf("grouped=%v got %q, want %q", tt.grouped, buf.String(), tt.want)
		}
	}
}

func TestConnectionTableWriteError(t *testing.T) {
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	if err := writeConnectionTable(w, []config.Connection{{ID: strings.Repeat("x", 8192)}}, false); err != io.ErrClosedPipe {
		t.Fatalf("write error: %v", err)
	}
}

func BenchmarkConnectionTable(b *testing.B) {
	conns := make([]config.Connection, 1000)
	for i := range conns {
		conns[i] = config.Connection{ID: fmt.Sprintf("web-%d", i), Project: fmt.Sprintf("app-%d", i%10), Env: "prod", Host: "test.example.com", User: "deploy", Port: 22, Tags: []string{"web", "prod"}}
	}
	for b.Loop() {
		if err := writeConnectionTable(io.Discard, conns, true); err != nil {
			b.Fatal(err)
		}
	}
}
