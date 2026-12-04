package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jaack4/tasker/internal/store"
	"github.com/jaack4/tasker/internal/tui"
)

// DefaultDBPath returns the standard user data location for tasker's SQLite database.
func DefaultDBPath() (string, error) {
	if env := strings.TrimSpace(os.Getenv("TASKER_DB")); env != "" {
		return env, nil
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", fmt.Errorf("resolve user home dir: %w", herr)
		}
		return filepath.Join(home, ".tasker", "tasker.db"), nil
	}
	return filepath.Join(cfgDir, "tasker", "tasker.db"), nil
}

// NewRootCmd builds the root Cobra command tree.
func NewRootCmd() *cobra.Command {
	var dbPath string
	var themeName string

	openStore := func() (*store.Store, error) {
		p := dbPath
		if p == "" {
			var err error
			p, err = DefaultDBPath()
			if err != nil {
				return nil, err
			}
		}
		return store.Open(p)
	}

	root := &cobra.Command{
		Use:   "tasker",
		Short: "A keyboard-first, vim-style CLI & TUI todo tracker with day-by-day history",
		Long: `tasker is a fast, keyboard-focused productivity tool.
Run 'tasker' with no arguments to launch the interactive TUI,
or use subcommands for instant CLI task capture and day-by-day history.`,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()
			selectedTheme := strings.TrimSpace(themeName)
			if selectedTheme == "" {
				selectedTheme = strings.TrimSpace(os.Getenv("TASKER_THEME"))
			}
			return tui.RunWithTheme(s, selectedTheme)
		},
	}

	root.PersistentFlags().StringVar(&dbPath, "db", "", "Path to SQLite database (defaults to TASKER_DB or OS data dir)")
	root.PersistentFlags().StringVar(&themeName, "theme", "", "TUI color theme ("+strings.Join(tui.BuiltinThemeNames(), ", ")+")")

	root.AddCommand(
		newAddCmd(openStore),
		newLsCmd(openStore),
		newShowCmd(openStore),
		newStartCmd(openStore),
		newDoneCmd(openStore),
		newStatusCmd(openStore),
		newPrioCmd(openStore),
		newMoveCmd(openStore),
		newEditCmd(openStore),
		newRmCmd(openStore),
		newRestoreCmd(openStore),
		newHistoryCmd(openStore),
		newWsCmd(openStore),
		newTimerCmd(openStore),
		newNoteCmd(openStore),
	)

	return root
}

// Execute runs the CLI application.
func Execute() error {
	return NewRootCmd().Execute()
}

func parseID(arg string) (int64, error) {
	arg = strings.TrimPrefix(strings.TrimSpace(arg), "#")
	id, err := strconv.ParseInt(arg, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid task id %q", arg)
	}
	return id, nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
