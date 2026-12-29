package ssh

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/danmartuszewski/hop/internal/config"
)

// ExecOptions configures the behavior of parallel execution.
type ExecOptions struct {
	// Command is the command to execute on remote hosts.
	Command string
	// Parallel is the maximum number of concurrent connections (default: 10).
	Parallel int
	// Timeout is the maximum duration for each command (0 means no timeout).
	Timeout time.Duration
	// FailFast stops execution on the first error if true.
	FailFast bool
	// Stream enables real-time output streaming with host prefixes.
	Stream bool
	// DryRun prints commands without executing if true.
	DryRun bool
	// MaxOutputBytes caps each captured output stream per host (0 means unlimited).
	// Excess output is drained and discarded so the remote process can finish.
	MaxOutputBytes int
}

// ExecResult holds the result of executing a command on a single host.
type ExecResult struct {
	Connection      *config.Connection
	Stdout          string
	Stderr          string
	ExitCode        int
	Error           error
	Duration        time.Duration
	StdoutTruncated bool
	StderrTruncated bool
}

// Execute runs a command on multiple connections in parallel.
func Execute(connections []config.Connection, opts *ExecOptions) []ExecResult {
	return ExecuteContext(context.Background(), connections, opts)
}

// ExecuteContext runs a command on multiple connections in parallel,
// using the provided context for cancellation.
func ExecuteContext(parentCtx context.Context, connections []config.Connection, opts *ExecOptions) []ExecResult {
	if opts == nil {
		opts = &ExecOptions{}
	}

	// Set defaults
	parallel := opts.Parallel
	if parallel <= 0 {
		parallel = 10
	}

	results := make([]ExecResult, len(connections))
	if len(connections) == 0 {
		return results
	}
	// Keep result connections independent of any later edits to the caller's slice.
	connections = slices.Clone(connections)
	ctx, cancel := context.WithCancelCause(parentCtx)
	defer cancel(nil)

	// Each worker owns a distinct result slot. Claim another host only after
	// the previous command finishes, so queued hosts need no goroutines.
	var next atomic.Int64
	worker := func() {
		for ctx.Err() == nil {
			i := int(next.Add(1) - 1)
			if i >= len(connections) {
				return
			}
			results[i] = executeOnHost(ctx, &connections[i], opts)
			if opts.FailFast && results[i].Error != nil {
				cancel(errFailFast)
				return
			}
		}
	}
	var wg sync.WaitGroup
	for range min(parallel, len(connections)) - 1 {
		if ctx.Err() != nil {
			break
		}
		wg.Go(worker)
	}
	worker()
	wg.Wait()

	// Cancellation leaves a contiguous suffix of unclaimed hosts.
	if err := ctx.Err(); err != nil {
		if context.Cause(ctx) == errFailFast {
			err = errFailFast
		}
		for i := int(next.Load()); i < len(connections); i++ {
			results[i] = ExecResult{Connection: &connections[i], Error: err, ExitCode: -1}
		}
	}
	return results
}

var errFailFast = errors.New("skipped due to fail-fast")

// executeOnHost runs the command on a single host.
func executeOnHost(ctx context.Context, conn *config.Connection, opts *ExecOptions) ExecResult {
	start := time.Now()

	result := ExecResult{
		Connection: conn,
	}

	// Refuse hosts/users/proxy-jumps that could be parsed as ssh options before
	// spawning ssh, so a crafted connection fails loudly instead of injecting
	// command-line options (CWE-88).
	if err := conn.CheckSafety(); err != nil {
		result.Error = err
		result.ExitCode = -1
		result.Duration = time.Since(start)
		return result
	}

	// Build SSH command args
	args := BuildCommand(conn, &ConnectOptions{
		Command: opts.Command,
	})

	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, "ssh", args...)

	stdout := captureBuffer{limit: opts.MaxOutputBytes}
	stderr := captureBuffer{limit: opts.MaxOutputBytes}

	if opts.Stream {
		// In stream mode, we write to stdout/stderr with prefixes
		prefix := "[" + conn.ID + "] "
		cmd.Stdout = newPrefixWriter(prefix, os.Stdout)
		cmd.Stderr = newPrefixWriter(prefix, os.Stderr)
	} else {
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
	}

	err := cmd.Run()
	result.Duration = time.Since(start)

	if !opts.Stream {
		result.Stdout = stdout.String()
		result.Stderr = stderr.String()
		result.StdoutTruncated = stdout.truncated
		result.StderrTruncated = stderr.truncated
	}

	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.ExitCode = -1
		}
		result.Error = err
	}

	return result
}

// captureBuffer retains a bounded prefix while accepting the entire stream.
type captureBuffer struct {
	buf       strings.Builder
	limit     int
	truncated bool
}

func (b *captureBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if b.limit > 0 && len(p) > b.limit-b.buf.Len() {
		p = p[:b.limit-b.buf.Len()]
		b.truncated = true
	}
	_, _ = b.buf.Write(p)
	return n, nil
}

func (b *captureBuffer) String() string {
	return b.buf.String()
}

// prefixWriter adds a prefix to each line written.
type prefixWriter struct {
	prefix      string
	writer      *bufio.Writer
	mu          sync.Mutex
	atLineStart bool
}

func newPrefixWriter(prefix string, writer io.Writer) *prefixWriter {
	return &prefixWriter{
		prefix:      prefix,
		writer:      bufio.NewWriter(writer),
		atLineStart: true,
	}
}

func (pw *prefixWriter) Write(p []byte) (n int, err error) {
	pw.mu.Lock()
	defer pw.mu.Unlock()

	for len(p) > 0 {
		end := bytes.IndexByte(p, '\n')
		size := end + 1
		if end < 0 {
			size = len(p)
		}
		if pw.atLineStart {
			// Don't split a prefixed line across batches when multiple hosts
			// are writing to the same terminal.
			if size+len(pw.prefix) > pw.writer.Available() {
				if err := pw.writer.Flush(); err != nil {
					return n, err
				}
			}
			if _, err := pw.writer.WriteString(pw.prefix); err != nil {
				return n, err
			}
		}
		pw.atLineStart = end >= 0
		written, err := pw.writer.Write(p[:size])
		n += written
		if err != nil {
			return n, err
		}
		p = p[size:]
	}
	// Batch small writes within a chunk, but never wait for the next chunk.
	return n, pw.writer.Flush()
}

// WriteGroupedOutput prints captured streams in target order without building
// another copy of the complete output in memory.
func WriteGroupedOutput(out io.Writer, results []ExecResult) error {
	buf := bufio.NewWriter(out)
	for i, result := range results {
		if i > 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString("═══ ")
		buf.WriteString(result.Connection.ID)
		buf.WriteString(" ═══\n")
		buf.WriteString(result.Stdout)
		buf.WriteString(result.Stderr)
		if result.Error != nil {
			fmt.Fprintf(buf, "Error: %v (exit code: %d)\n", result.Error, result.ExitCode)
		}
	}
	return buf.Flush()
}

// HasErrors returns true if any result has an error.
func HasErrors(results []ExecResult) bool {
	for _, r := range results {
		if r.Error != nil {
			return true
		}
	}
	return false
}

// CountErrors returns the number of failed executions.
func CountErrors(results []ExecResult) int {
	count := 0
	for _, r := range results {
		if r.Error != nil {
			count++
		}
	}
	return count
}
