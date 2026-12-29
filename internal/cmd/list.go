package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/danmartuszewski/hop/internal/config"
	"github.com/spf13/cobra"
)

var (
	listJSON bool
	listFlat bool
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all connections",
	Long:  "Display all configured SSH connections, grouped by project and environment.",
	RunE:  runList,
}

func init() {
	rootCmd.AddCommand(listCmd)

	listCmd.Flags().BoolVar(&listJSON, "json", false, "output as JSON")
	listCmd.Flags().BoolVar(&listFlat, "flat", false, "flat list without grouping")
}

func runList(cmd *cobra.Command, args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	if listJSON {
		return printJSON(cfg.Connections)
	}

	return writeConnectionTable(os.Stdout, cfg.Connections, !listFlat)
}

func printJSON(connections []config.Connection) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(connections)
}

// Buffer the tabwriter's many small column and padding writes before sending
// them to the terminal. Reuse a single row across the entire table.
func writeConnectionTable(out io.Writer, connections []config.Connection, grouped bool) error {
	buf := bufio.NewWriter(out)
	w := tabwriter.NewWriter(buf, 0, 0, 2, ' ', 0)
	const header = "ID\tHOST\tPORT\tTAGS\n"
	row := make([]byte, 0, 128)
	if !grouped {
		fmt.Fprint(w, header)
		for i := range connections {
			row = appendConnectionRow(row[:0], connections[i].ID, &connections[i])
			w.Write(row)
		}
	} else {
		var project, env, prefix string
		for i, conn := range config.GroupedConnections(connections) {
			if i == 0 || conn.Project != project {
				project, env, prefix = conn.Project, "", ""
				if project != "" {
					if i > 0 {
						fmt.Fprintln(w)
					}
					fmt.Fprintf(w, "%s\t\t\t\n", project)
					prefix = "  "
				}
				fmt.Fprint(w, header)
			}
			if project != "" && conn.Env != env {
				env = conn.Env
				fmt.Fprintf(w, "  [%s]\t\t\t\n", env)
				prefix = "    "
			}
			name := conn.ID
			if project != "" {
				name = strings.TrimPrefix(name, project+"-")
			}
			if conn.Env != "" {
				name = strings.TrimPrefix(name, conn.Env+"-")
			}
			row = appendConnectionRow(append(row[:0], prefix...), name, conn)
			w.Write(row)
		}
	}
	if err := w.Flush(); err != nil {
		return err
	}
	return buf.Flush()
}

func appendConnectionRow(row []byte, name string, conn *config.Connection) []byte {
	row = append(row, name...)
	row = append(row, '\t')
	if user := conn.EffectiveUser(); user != "" {
		row = append(row, user...)
		row = append(row, '@')
	}
	row = append(row, conn.Host...)
	row = append(row, '\t')
	row = strconv.AppendInt(row, int64(conn.Port), 10)
	row = append(row, '\t')
	for i, tag := range conn.Tags {
		if i > 0 {
			row = append(row, ", "...)
		}
		row = append(row, tag...)
	}
	return append(row, '\n')
}
