package ssh

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/danmartuszewski/hop/internal/config"
)

func TestPrefixWriter(t *testing.T) {
	tests := []struct {
		name     string
		prefix   string
		input    string
		expected string
	}{
		{
			name:     "single line without newline",
			prefix:   "[host] ",
			input:    "hello world",
			expected: "[host] hello world",
		},
		{
			name:     "single line with newline",
			prefix:   "[host] ",
			input:    "hello world\n",
			expected: "[host] hello world\n",
		},
		{
			name:     "multiple lines",
			prefix:   "[host] ",
			input:    "line1\nline2\nline3\n",
			expected: "[host] line1\n[host] line2\n[host] line3\n",
		},
		{
			name:     "empty input",
			prefix:   "[host] ",
			input:    "",
			expected: "",
		},
		{
			name:     "only newlines",
			prefix:   "[host] ",
			input:    "\n\n",
			expected: "[host] \n[host] \n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			pw := newPrefixWriter(tt.prefix, &buf)

			_, err := pw.Write([]byte(tt.input))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if buf.String() != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, buf.String())
			}
		})
	}
}

func TestPrefixWriterMultipleWrites(t *testing.T) {
	var buf bytes.Buffer
	pw := newPrefixWriter("[host] ", &buf)

	// Write partial line
	pw.Write([]byte("hello "))
	// Write rest of line with newline
	pw.Write([]byte("world\n"))
	// Write another line
	pw.Write([]byte("next line\n"))

	expected := "[host] hello world\n[host] next line\n"
	if buf.String() != expected {
		t.Errorf("expected %q, got %q", expected, buf.String())
	}
}

func TestFormatGroupedOutput(t *testing.T) {
	results := []ExecResult{
		{
			Connection: &config.Connection{ID: "server1"},
			Stdout:     "hello from server1\n",
			ExitCode:   0,
		},
		{
			Connection: &config.Connection{ID: "server2"},
			Stdout:     "hello from server2\n",
			ExitCode:   0,
		},
	}

	var out strings.Builder
	if err := WriteGroupedOutput(&out, results); err != nil {
		t.Fatal(err)
	}
	output := out.String()

	if !strings.Contains(output, "═══ server1 ═══") {
		t.Error("expected server1 header in output")
	}
	if !strings.Contains(output, "═══ server2 ═══") {
		t.Error("expected server2 header in output")
	}
	if !strings.Contains(output, "hello from server1") {
		t.Error("expected server1 output")
	}
	if !strings.Contains(output, "hello from server2") {
		t.Error("expected server2 output")
	}
}

func TestFormatGroupedOutputWithErrors(t *testing.T) {
	results := []ExecResult{
		{
			Connection: &config.Connection{ID: "server1"},
			Stdout:     "partial output\n",
			Error:      &mockError{msg: "connection timeout"},
			ExitCode:   1,
		},
	}

	var out strings.Builder
	if err := WriteGroupedOutput(&out, results); err != nil {
		t.Fatal(err)
	}
	output := out.String()

	if !strings.Contains(output, "═══ server1 ═══") {
		t.Error("expected server1 header in output")
	}
	if !strings.Contains(output, "partial output") {
		t.Error("expected partial output")
	}
	if !strings.Contains(output, "Error:") {
		t.Error("expected error message")
	}
}

func TestHasErrors(t *testing.T) {
	tests := []struct {
		name     string
		results  []ExecResult
		expected bool
	}{
		{
			name: "no errors",
			results: []ExecResult{
				{Connection: &config.Connection{ID: "s1"}, ExitCode: 0},
				{Connection: &config.Connection{ID: "s2"}, ExitCode: 0},
			},
			expected: false,
		},
		{
			name: "one error",
			results: []ExecResult{
				{Connection: &config.Connection{ID: "s1"}, ExitCode: 0},
				{Connection: &config.Connection{ID: "s2"}, Error: &mockError{msg: "failed"}, ExitCode: 1},
			},
			expected: true,
		},
		{
			name:     "empty results",
			results:  []ExecResult{},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HasErrors(tt.results); got != tt.expected {
				t.Errorf("HasErrors() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestCountErrors(t *testing.T) {
	results := []ExecResult{
		{Connection: &config.Connection{ID: "s1"}, ExitCode: 0},
		{Connection: &config.Connection{ID: "s2"}, Error: &mockError{msg: "failed"}, ExitCode: 1},
		{Connection: &config.Connection{ID: "s3"}, Error: &mockError{msg: "timeout"}, ExitCode: -1},
		{Connection: &config.Connection{ID: "s4"}, ExitCode: 0},
	}

	if got := CountErrors(results); got != 2 {
		t.Errorf("CountErrors() = %d, want 2", got)
	}
}

func TestExecOptionsDefaults(t *testing.T) {
	// Test that nil options don't panic
	connections := []config.Connection{}
	results := Execute(connections, nil)
	if len(results) != 0 {
		t.Errorf("expected empty results for empty connections")
	}
}

func TestExecResultDuration(t *testing.T) {
	// Verify that duration is a reasonable type
	result := ExecResult{
		Duration: 100 * time.Millisecond,
	}
	if result.Duration != 100*time.Millisecond {
		t.Error("duration not set correctly")
	}
}

// mockError is a simple error implementation for testing
type mockError struct {
	msg string
}

func (e *mockError) Error() string {
	return e.msg
}

func TestExecuteContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	connections := []config.Connection{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	results := ExecuteContext(ctx, connections, &ExecOptions{Parallel: 2})
	for i, c := range connections {
		r := results[i]
		if r.Connection == nil || r.Connection.ID != c.ID || r.Error != context.Canceled || r.ExitCode != -1 {
			t.Errorf("unexpected canceled result %d: %+v", i, r)
		}
	}
}

func TestExecuteContextFailFastAndOrdering(t *testing.T) {
	fakeSSH(t)
	connections := []config.Connection{{ID: "a", Host: "a.example.com"}, {ID: "b", Host: "b.example.com"}, {ID: "c", Host: "c.example.com"}}
	for _, parallel := range []int{1, 2, 100} {
		failFast := parallel == 1
		results := Execute(connections, &ExecOptions{Parallel: parallel, FailFast: failFast})
		for i, c := range connections {
			r := results[i]
			if r.Connection == nil || r.Connection.ID != c.ID {
				t.Fatalf("result out of order: %+v", r)
			}
			if i > 0 && failFast {
				if r.Error != errFailFast || r.ExitCode != -1 || r.Stdout != "" {
					t.Errorf("host was not skipped: %+v", r)
				}
			} else if r.ExitCode != 7 || r.Stdout != "first\nsecond\n" {
				t.Errorf("unexpected result: %+v", r)
			}
		}
	}
}

func TestStreamAndGroupedOutputErrors(t *testing.T) {
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	if _, err := newPrefixWriter("prefix", w).Write([]byte("test")); err != io.ErrClosedPipe {
		t.Fatalf("stream error: %v", err)
	}
	results := []ExecResult{{Connection: &config.Connection{ID: "web"}, Stdout: "output"}}
	if err := WriteGroupedOutput(w, results); err != io.ErrClosedPipe {
		t.Fatalf("grouped output error: %v", err)
	}
}
