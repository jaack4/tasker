package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/jaack4/tasker/internal/model"
	"github.com/jaack4/tasker/internal/store"
)

func newNoteCmd(openStore func() (*store.Store, error)) *cobra.Command {
	var lsWorkspace, lsSearch string
	var lsJSON bool
	runList := func(cmd *cobra.Command, _ []string) error {
		s, err := openStore()
		if err != nil {
			return err
		}
		defer s.Close()
		wsID, err := resolveWorkspaceID(s, lsWorkspace)
		if err != nil {
			return err
		}
		notes, err := s.ListNotes(wsID, lsSearch)
		if err != nil {
			return err
		}
		if lsJSON {
			if notes == nil {
				notes = []model.Note{}
			}
			return writeJSON(cmd.OutOrStdout(), notes)
		}
		out := cmd.OutOrStdout()
		if len(notes) == 0 {
			fmt.Fprintln(out, cliMuted.Render("No notes."))
			return nil
		}
		now := time.Now()
		for _, n := range notes {
			wsTag := lipgloss.NewStyle().Foreground(lipgloss.Color(n.WorkspaceColor)).Render("[" + n.WorkspaceName + "]")
			more := ""
			if n.HasMore() {
				more = cliMuted.Render(" ≡")
			}
			fmt.Fprintf(out, "%4s  %s%s  %s  %s\n",
				cliMuted.Render(fmt.Sprintf("#%d", n.ID)),
				n.Headline(), more, wsTag,
				cliMuted.Render(model.FormatRelativeTime(n.UpdatedAt, now)),
			)
		}
		return nil
	}

	noteCmd := &cobra.Command{
		Use:     "note",
		Aliases: []string{"notes"},
		Short:   "Keep sticky notes: things to remember, not things to do",
		RunE:    runList,
	}

	lsCmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List notes, most recently edited first",
		Args:    cobra.NoArgs,
		RunE:    runList,
	}
	for _, c := range []*cobra.Command{noteCmd, lsCmd} {
		c.Flags().StringVarP(&lsWorkspace, "workspace", "w", "", "Only notes in this workspace")
		c.Flags().StringVar(&lsSearch, "search", "", "Only notes containing this text")
		c.Flags().BoolVar(&lsJSON, "json", false, "Output JSON")
	}

	var addWorkspace string
	var addCreateWs bool
	addCmd := &cobra.Command{
		Use:     "add [text]",
		Aliases: []string{"new", "a"},
		Short:   "Add a note (reads stdin when no text is given or text is \"-\")",
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := noteBodyFromArgs(cmd.InOrStdin(), args)
			if err != nil {
				return err
			}
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			var wsID int64
			if addWorkspace != "" {
				ws, err := s.GetWorkspaceByName(addWorkspace)
				if errors.Is(err, store.ErrNotFound) && addCreateWs {
					ws, err = s.CreateWorkspace(addWorkspace, "")
				}
				if errors.Is(err, store.ErrNotFound) {
					return fmt.Errorf("workspace %q not found (pass --create-ws or run: tasker ws add %q)", addWorkspace, addWorkspace)
				}
				if err != nil {
					return err
				}
				wsID = ws.ID
			}
			n, err := s.CreateNote(wsID, body)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s Noted #%d %s %s\n",
				cliSuccess.Render("+"), n.ID, cliBold.Render(n.Headline()), cliMuted.Render("["+n.WorkspaceName+"]"))
			return nil
		},
	}
	addCmd.Flags().StringVarP(&addWorkspace, "workspace", "w", "", "Workspace name (defaults to Inbox)")
	addCmd.Flags().BoolVar(&addCreateWs, "create-ws", false, "Create workspace automatically if it does not exist")

	var showJSON bool
	showCmd := &cobra.Command{
		Use:   "show <id>",
		Short: "Print a note in full",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, s, err := loadNote(openStore, args[0])
			if err != nil {
				return err
			}
			defer s.Close()
			if showJSON {
				return writeJSON(cmd.OutOrStdout(), n)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s  %s  %s\n\n", cliMuted.Render(fmt.Sprintf("#%d", n.ID)),
				lipgloss.NewStyle().Foreground(lipgloss.Color(n.WorkspaceColor)).Render("["+n.WorkspaceName+"]"),
				cliMuted.Render("updated "+n.UpdatedAt.Local().Format("Mon, Jan 2, 2006 15:04")))
			fmt.Fprintln(out, n.Body)
			return nil
		},
	}
	showCmd.Flags().BoolVar(&showJSON, "json", false, "Output JSON")

	editCmd := &cobra.Command{
		Use:   "edit <id> [text]",
		Short: "Replace a note's text (reads stdin when no text is given or text is \"-\")",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := noteBodyFromArgs(cmd.InOrStdin(), args[1:])
			if err != nil {
				return err
			}
			n, s, err := loadNote(openStore, args[0])
			if err != nil {
				return err
			}
			defer s.Close()
			updated, err := s.UpdateNote(n.ID, body, 0)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "✎ Updated note #%d %s\n", updated.ID, updated.Headline())
			return nil
		},
	}

	mvCmd := &cobra.Command{
		Use:     "mv <id> <workspace>",
		Aliases: []string{"move"},
		Short:   "Move a note to another workspace",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, s, err := loadNote(openStore, args[0])
			if err != nil {
				return err
			}
			defer s.Close()
			wsID, err := resolveWorkspaceID(s, args[1])
			if err != nil {
				return err
			}
			if wsID == 0 {
				return errors.New("please specify a destination workspace name")
			}
			updated, err := s.MoveNote(n.ID, wsID)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "→ Moved note #%d to %s\n", updated.ID, updated.WorkspaceName)
			return nil
		},
	}

	rmCmd := &cobra.Command{
		Use:     "rm <id>",
		Aliases: []string{"delete", "del"},
		Short:   "Delete a note (restore it within 7 days with tasker note restore)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseNoteID(args[0])
			if err != nil {
				return err
			}
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()
			if err := s.DeleteNote(id); errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("no note #%d", id)
			} else if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Deleted note #%d (undo: tasker note restore %d)\n", id, id)
			return nil
		},
	}

	restoreCmd := &cobra.Command{
		Use:     "restore <id>",
		Aliases: []string{"undelete"},
		Short:   "Restore a deleted note",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseNoteID(args[0])
			if err != nil {
				return err
			}
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()
			n, err := s.RestoreNote(id)
			if errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("no deleted note #%d (it may still exist, or was deleted over 7 days ago)", id)
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Restored note #%d %s\n", n.ID, n.Headline())
			return nil
		},
	}

	noteCmd.AddCommand(lsCmd, addCmd, showCmd, editCmd, mvCmd, rmCmd, restoreCmd)
	return noteCmd
}

func parseNoteID(arg string) (int64, error) {
	id, err := parseID(arg)
	if err != nil {
		return 0, fmt.Errorf("invalid note id %q", arg)
	}
	return id, nil
}

// loadNote opens the store and fetches a note; the caller closes the store.
func loadNote(openStore func() (*store.Store, error), arg string) (*model.Note, *store.Store, error) {
	id, err := parseNoteID(arg)
	if err != nil {
		return nil, nil, err
	}
	s, err := openStore()
	if err != nil {
		return nil, nil, err
	}
	n, err := s.GetNote(id)
	if errors.Is(err, store.ErrNotFound) {
		s.Close()
		return nil, nil, fmt.Errorf("no note #%d", id)
	}
	if err != nil {
		s.Close()
		return nil, nil, err
	}
	return n, s, nil
}

// noteBodyFromArgs joins args into the note text, or reads it from stdin when
// there are none (or the only one is "-"), so multi-line notes can be piped in.
func noteBodyFromArgs(stdin io.Reader, args []string) (string, error) {
	if len(args) > 0 && !(len(args) == 1 && args[0] == "-") {
		return strings.Join(args, " "), nil
	}
	if f, ok := stdin.(*os.File); ok {
		if fi, err := f.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			return "", errors.New("no note text: pass it as an argument or pipe it on stdin")
		}
	}
	data, err := io.ReadAll(stdin)
	if err != nil {
		return "", fmt.Errorf("read note from stdin: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", errors.New("note cannot be empty")
	}
	return string(data), nil
}
