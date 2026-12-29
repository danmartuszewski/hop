package cmd

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/danmartuszewski/hop/internal/config"
	"github.com/danmartuszewski/hop/internal/sshconfig"
	"github.com/spf13/cobra"
)

var (
	importFile   string
	importDryRun bool
	importYes    bool
)

var importCmd = &cobra.Command{
	Use:   "import",
	Short: "Import connections from SSH config",
	Long: `Import SSH connections from ~/.ssh/config into hop.

By default, imports from ~/.ssh/config. Use --file to specify a different path.

Wildcard host patterns (*, ?) are automatically skipped.
Existing connections with the same ID are renamed with -imported suffix.`,
	RunE: runImport,
}

func init() {
	rootCmd.AddCommand(importCmd)

	importCmd.Flags().StringVarP(&importFile, "file", "f", "", "SSH config file path (default: ~/.ssh/config)")
	importCmd.Flags().BoolVar(&importDryRun, "dry-run", false, "Preview imports without saving")
	importCmd.Flags().BoolVarP(&importYes, "yes", "y", false, "Skip confirmation prompt")
}

func runImport(cmd *cobra.Command, args []string) error {
	// Parse SSH config
	hosts, err := sshconfig.Parse(importFile)
	if err != nil {
		return fmt.Errorf("failed to parse SSH config: %w", err)
	}

	if len(hosts) == 0 {
		fmt.Println("No importable connections found in SSH config.")
		fmt.Println("(Wildcard patterns like Host * are automatically skipped)")
		return nil
	}

	// Load current hop config
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	// Build a set of existing IDs
	existingIDs := make(map[string]bool, len(cfg.Connections)+len(hosts))
	for i := range cfg.Connections {
		existingIDs[cfg.Connections[i].ID] = true
	}

	// Convert to connections and handle conflicts
	type importItem struct {
		original   string
		connection config.Connection
		renamed    bool
	}

	imports := make([]importItem, 0, len(hosts))
	out := bufio.NewWriter(os.Stdout)
	for i := range hosts {
		conn := hosts[i].ToConnection()
		originalID := conn.ID

		// Skip entries whose host/user/proxy-jump could be interpreted as an ssh
		// option — an SSH config (or an Include'd file) is an untrusted source and
		// such a value would enable local command execution (CWE-88).
		if err := conn.CheckSafety(); err != nil {
			fmt.Fprintf(out, "  Skipping %q: %v\n", originalID, err)
			continue
		}

		// Handle ID conflicts
		if existingIDs[conn.ID] {
			conn.ID = sshconfig.ResolveConflict(conn.ID, existingIDs)
		}

		// Mark the new ID as taken
		existingIDs[conn.ID] = true

		imports = append(imports, importItem{
			original:   originalID,
			connection: conn,
			renamed:    originalID != conn.ID,
		})
	}

	// Display preview
	fmt.Fprintf(out, "Found %d connection(s) to import:\n\n", len(imports))

	for i := range imports {
		item := &imports[i]
		conn := &item.connection
		if item.renamed {
			fmt.Fprintf(out, "  %s -> %s (renamed, original ID exists)\n", item.original, conn.ID)
		} else {
			fmt.Fprintf(out, "  %s\n", conn.ID)
		}
		fmt.Fprintf(out, "    Host: %s", conn.Host)
		if conn.User != "" {
			fmt.Fprintf(out, ", User: %s", conn.User)
		}
		if conn.Port != 0 && conn.Port != 22 {
			fmt.Fprintf(out, ", Port: %d", conn.Port)
		}
		if conn.ProxyJump != "" {
			fmt.Fprintf(out, ", ProxyJump: %s", conn.ProxyJump)
		}
		if conn.ForwardAgent {
			fmt.Fprintf(out, ", ForwardAgent: yes")
		}
		fmt.Fprintln(out)
	}
	fmt.Fprintln(out)

	if err := out.Flush(); err != nil {
		return err
	}

	if importDryRun {
		fmt.Println("(dry-run: no changes made)")
		return nil
	}

	// Confirm unless --yes flag is set
	if !importYes {
		fmt.Print("Import these connections? [y/N] ")
		reader := bufio.NewReader(os.Stdin)
		response, err := reader.ReadString('\n')
		if err != nil {
			return err
		}
		response = strings.ToLower(strings.TrimSpace(response))
		if response != "y" && response != "yes" {
			fmt.Println("Import cancelled.")
			return nil
		}
	}

	// Add connections
	cfg.Connections = slices.Grow(cfg.Connections, len(imports))
	for i := range imports {
		cfg.AddConnection(imports[i].connection)
	}

	// Save config
	if err := cfg.Save(cfgFile); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	fmt.Printf("Successfully imported %d connection(s).\n", len(imports))
	return nil
}
