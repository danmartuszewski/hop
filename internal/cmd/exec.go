package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/danmartuszewski/hop/internal/fuzzy"
	"github.com/danmartuszewski/hop/internal/resolve"
	"github.com/danmartuszewski/hop/internal/ssh"
	"github.com/spf13/cobra"
)

var (
	execParallel int
	execTimeout  string
	execFailFast bool
	execStream   bool
	execDryRun   bool
	execTag      string
)

var execCmd = &cobra.Command{
	Use:   "exec <target> <command>",
	Short: "Execute a command on multiple servers",
	Long: `Execute a command on multiple servers in parallel.

Target is resolved in this order:
  1. Named group from config (e.g. "production")
  2. Project-env pattern (e.g. "myapp-prod" matches project=myapp, env=prod)
  3. Glob pattern on connection IDs (e.g. "web*")
  4. Fuzzy match on a single connection ID

Examples:
  hop exec production "uptime"              # Named group from config
  hop exec myapp-prod "df -h" --parallel=2  # Project-env pattern
  hop exec prod "hostname" --stream         # Stream output in real-time
  hop exec "web*" "systemctl restart nginx" # Glob pattern
  hop exec --tag=database "psql -c 'SELECT 1'" # Filter by tag`,
	Args: cobra.MinimumNArgs(2),
	RunE: runExec,
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) >= 1 {
			// After the first arg (target), no more completions
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return getConnectionCompletions(toComplete)
	},
}

func init() {
	rootCmd.AddCommand(execCmd)

	execCmd.Flags().IntVar(&execParallel, "parallel", 10, "maximum parallel connections")
	execCmd.Flags().StringVar(&execTimeout, "timeout", "", "command timeout (e.g., 30s, 5m)")
	execCmd.Flags().BoolVar(&execFailFast, "fail-fast", false, "stop on first error")
	execCmd.Flags().BoolVar(&execStream, "stream", false, "stream output in real-time with host prefixes")
	execCmd.Flags().BoolVar(&execDryRun, "dry-run", false, "print SSH commands without executing")
	execCmd.Flags().StringVar(&execTag, "tag", "", "filter connections by tag")
}

func runExec(cmd *cobra.Command, args []string) error {
	groupOrPattern := args[0]
	command := strings.Join(args[1:], " ")

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	// Resolve connections
	result, err := resolve.ResolveTarget(groupOrPattern, cfg)
	if err != nil {
		return err
	}
	connections := result.Connections

	// Filter by tag if specified
	if execTag != "" {
		connections = fuzzy.MatchByTag(execTag, connections)
		if len(connections) == 0 {
			return fmt.Errorf("no connections found with tag '%s'", execTag)
		}
	}

	if len(connections) == 0 {
		return fmt.Errorf("no connections matching '%s'", groupOrPattern)
	}

	// Parse timeout
	var timeout time.Duration
	if execTimeout != "" {
		timeout, err = time.ParseDuration(execTimeout)
		if err != nil {
			return fmt.Errorf("invalid timeout: %w", err)
		}
	}

	// Handle dry-run
	if execDryRun {
		fmt.Fprintf(os.Stderr, "Would execute on %d server(s):\n\n", len(connections))
		out := bufio.NewWriter(os.Stdout)
		opts := &ssh.ConnectOptions{Command: command}
		for i := range connections {
			conn := &connections[i]
			fmt.Fprintf(out, "  %s: %s\n", conn.ID, ssh.BuildCommandString(conn, opts))
		}
		return out.Flush()
	}

	// Print header
	if !quiet {
		fmt.Fprintf(os.Stderr, "Executing on %d server(s)...\n", len(connections))
		if execStream {
			fmt.Fprintf(os.Stderr, "\n")
		}
	}

	// Execute
	opts := &ssh.ExecOptions{
		Command:  command,
		Parallel: execParallel,
		Timeout:  timeout,
		FailFast: execFailFast,
		Stream:   execStream,
	}

	results := ssh.Execute(connections, opts)

	// Output results
	if !execStream {
		if err := ssh.WriteGroupedOutput(os.Stdout, results); err != nil {
			return err
		}
	}

	// Print summary
	errCount := ssh.CountErrors(results)
	if !quiet {
		if errCount > 0 {
			fmt.Fprintf(os.Stderr, "\n%d of %d server(s) failed\n", errCount, len(results))
		} else {
			fmt.Fprintf(os.Stderr, "\nCompleted on %d server(s)\n", len(results))
		}
	}

	// Return error if any failed
	if errCount > 0 {
		return fmt.Errorf("command failed on %d server(s)", errCount)
	}

	return nil
}
