package cli

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/jaack4/tasker/internal/model"
	"github.com/jaack4/tasker/internal/store"
)

var (
	cliMuted   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#9CA3AF"})
	cliBold    = lipgloss.NewStyle().Bold(true)
	cliSuccess = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#059669", Dark: "#34D399"})
	cliSky     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#0284C7", Dark: "#38BDF8"})
	cliWarn    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FBBF24"})
	cliDanger  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F07178"})
	cliPrimary = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#111827", Dark: "#ECEEF2"})
)

func cliPriorityBadge(p model.Priority) string {
	switch p {
	case model.PriorityUrgent:
		return cliDanger.Render(p.Short())
	case model.PriorityHigh:
		return cliWarn.Render(p.Short())
	case model.PriorityMedium:
		return cliSky.Render(p.Short())
	default:
		return cliMuted.Render(p.Short())
	}
}

func cliStatusBadge(s model.Status) string {
	switch s {
	case model.StatusInProgress:
		return cliSky.Render(s.Icon() + " " + s.Label())
	case model.StatusBlocked:
		return cliDanger.Render(s.Icon() + " " + s.Label())
	case model.StatusDone:
		return cliSuccess.Render(s.Icon() + " " + s.Label())
	case model.StatusCancelled:
		return cliMuted.Render(s.Icon() + " " + s.Label())
	default:
		return cliMuted.Render(s.Icon() + " " + s.Label())
	}
}

func resolveWorkspaceID(s *store.Store, name string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, "all") {
		return 0, nil
	}
	ws, err := s.GetWorkspaceByName(name)
	if errors.Is(err, store.ErrNotFound) {
		return 0, fmt.Errorf("workspace %q not found (create it with: tasker ws add %q)", name, name)
	}
	if err != nil {
		return 0, err
	}
	return ws.ID, nil
}

func newAddCmd(openStore func() (*store.Store, error)) *cobra.Command {
	var workspaceName string
	var priorityStr string
	var statusStr string
	var notes string
	var createWs bool
	var startNow bool

	cmd := &cobra.Command{
		Use:     "add <title>",
		Aliases: []string{"new", "a"},
		Short:   "Create a new task",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			title := strings.Join(args, " ")
			prio, err := model.ParsePriority(priorityStr)
			if err != nil {
				return err
			}
			st := model.StatusTodo
			if startNow {
				st = model.StatusInProgress
			} else if statusStr != "" {
				st, err = model.ParseStatus(statusStr)
				if err != nil {
					return err
				}
			}

			var wsID int64
			if workspaceName != "" {
				ws, err := s.GetWorkspaceByName(workspaceName)
				if errors.Is(err, store.ErrNotFound) && createWs {
					ws, err = s.CreateWorkspace(workspaceName, "")
				}
				if errors.Is(err, store.ErrNotFound) {
					return fmt.Errorf("workspace %q not found (pass --create-ws or run: tasker ws add %q)", workspaceName, workspaceName)
				}
				if err != nil {
					return err
				}
				wsID = ws.ID
			}

			task, err := s.CreateTask(wsID, title, notes, prio, st)
			if err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "%s Created #%d %s %s %s\n",
				cliSuccess.Render("+"),
				task.ID,
				cliPriorityBadge(task.Priority),
				cliBold.Render(task.Title),
				cliMuted.Render("["+task.WorkspaceName+"]"),
			)
			return nil
		},
	}

	cmd.Flags().StringVarP(&workspaceName, "workspace", "w", "", "Workspace name (defaults to Inbox)")
	cmd.Flags().StringVarP(&priorityStr, "priority", "p", "med", "Priority: urgent|high|med|low (or 1-4)")
	cmd.Flags().StringVarP(&statusStr, "status", "s", "todo", "Initial status: todo|in_progress|blocked|done|cancelled")
	cmd.Flags().StringVarP(&notes, "notes", "n", "", "Optional notes for the task")
	cmd.Flags().BoolVar(&createWs, "create-ws", false, "Create workspace automatically if it does not exist")
	cmd.Flags().BoolVar(&startNow, "start", false, "Start the task immediately (sets status to In Progress)")
	return cmd
}

func newLsCmd(openStore func() (*store.Store, error)) *cobra.Command {
	var workspaceName string
	var statusStr string
	var priorityStr string
	var search string
	var includeAll bool
	var asJSON bool

	cmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List tasks",
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			wsID, err := resolveWorkspaceID(s, workspaceName)
			if err != nil {
				return err
			}

			filter := model.TaskFilter{
				WorkspaceID:      wsID,
				IncludeCompleted: includeAll,
				Search:           search,
			}
			if statusStr != "" {
				st, err := model.ParseStatus(statusStr)
				if err != nil {
					return err
				}
				filter.Statuses = []model.Status{st}
			}
			if priorityStr != "" {
				p, err := model.ParsePriority(priorityStr)
				if err != nil {
					return err
				}
				filter.Priority = p
			}

			tasks, err := s.ListTasks(filter)
			if err != nil {
				return err
			}

			if asJSON {
				return writeJSON(cmd.OutOrStdout(), tasks)
			}

			out := cmd.OutOrStdout()
			if len(tasks) == 0 {
				fmt.Fprintln(out, cliMuted.Render("No matching tasks."))
				return nil
			}

			for _, t := range tasks {
				wsTag := lipgloss.NewStyle().Foreground(lipgloss.Color(t.WorkspaceColor)).Render("[" + t.WorkspaceName + "]")
				title := t.Title
				if t.Status == model.StatusDone || t.Status == model.StatusCancelled {
					title = cliMuted.Render(title)
				}
				fmt.Fprintf(out, "%4s  %-13s  %s  %s  %s\n",
					cliMuted.Render(fmt.Sprintf("#%d", t.ID)),
					cliStatusBadge(t.Status),
					cliPriorityBadge(t.Priority),
					title,
					wsTag,
				)
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&workspaceName, "workspace", "w", "", "Filter by workspace")
	cmd.Flags().StringVarP(&statusStr, "status", "s", "", "Filter by status")
	cmd.Flags().StringVarP(&priorityStr, "priority", "p", "", "Filter by priority")
	cmd.Flags().StringVar(&search, "search", "", "Filter by search query")
	cmd.Flags().BoolVarP(&includeAll, "all", "a", false, "Include completed and cancelled tasks")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output JSON")
	return cmd
}

func newShowCmd(openStore func() (*store.Store, error)) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show <id>",
		Short: "Show full task details and history timeline",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			t, err := s.GetTask(id)
			if err != nil {
				return err
			}
			events, err := s.ListTaskEvents(id)
			if err != nil {
				return err
			}

			if asJSON {
				return writeJSON(cmd.OutOrStdout(), map[string]any{
					"task":   t,
					"events": events,
				})
			}

			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s %s\n", cliMuted.Render(fmt.Sprintf("#%d", t.ID)), cliBold.Render(t.Title))
			fmt.Fprintf(out, "  Status:    %s\n", cliStatusBadge(t.Status))
			fmt.Fprintf(out, "  Priority:  %s (%s)\n", cliPriorityBadge(t.Priority), t.Priority.Label())
			fmt.Fprintf(out, "  Workspace: %s\n", t.WorkspaceName)
			fmt.Fprintf(out, "  Created:   %s\n", t.CreatedAt.Local().Format("Mon, Jan 2, 2006 15:04"))
			if t.StartedAt != nil {
				fmt.Fprintf(out, "  Started:   %s\n", t.StartedAt.Local().Format("Mon, Jan 2, 2006 15:04"))
			}
			if t.CompletedAt != nil {
				fmt.Fprintf(out, "  Completed: %s\n", cliSuccess.Render(t.CompletedAt.Local().Format("Mon, Jan 2, 2006 15:04")))
			}
			tracked := t.Tracked()
			timerNote := ""
			if timer, err := s.GetTimer(); err == nil && timer != nil && timer.TaskID == t.ID {
				now := time.Now()
				tracked += timer.LiveSegment(now)
				timerNote = "  " + cliSky.Render(timerIcon(timer)+" "+timer.Clock(now)+" "+timer.StatusLabel())
			}
			if tracked > 0 || timerNote != "" {
				fmt.Fprintf(out, "  Tracked:   %s%s\n", model.FormatDuration(tracked), timerNote)
			}
			if strings.TrimSpace(t.Notes) != "" {
				fmt.Fprintf(out, "\n%s\n%s\n", cliPrimary.Render("Notes:"), t.Notes)
			}
			if len(events) > 0 {
				fmt.Fprintf(out, "\n%s\n", cliPrimary.Render("Timeline:"))
				for _, ev := range events {
					extra := ""
					if ev.ToValue != "" {
						extra = " → " + ev.ToValue
					}
					fmt.Fprintf(out, "  %s  %s %s%s\n",
						cliMuted.Render(ev.OccurredAt.Local().Format("2006-01-02 15:04")),
						ev.EventType.Icon(),
						ev.EventType.Label(),
						cliMuted.Render(extra),
					)
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output JSON")
	return cmd
}

func newStartCmd(openStore func() (*store.Store, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "start <id>",
		Short: "Mark a task as In Progress",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStatusUpdate(cmd, openStore, args[0], model.StatusInProgress)
		},
	}
}

func newDoneCmd(openStore func() (*store.Store, error)) *cobra.Command {
	return &cobra.Command{
		Use:     "done <id>",
		Aliases: []string{"complete", "finish"},
		Short:   "Mark a task as Done",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStatusUpdate(cmd, openStore, args[0], model.StatusDone)
		},
	}
}

func newStatusCmd(openStore func() (*store.Store, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "status <id> <todo|in_progress|blocked|done|cancelled>",
		Short: "Change a task's status",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := model.ParseStatus(args[1])
			if err != nil {
				return err
			}
			return runStatusUpdate(cmd, openStore, args[0], st)
		},
	}
}

func runStatusUpdate(cmd *cobra.Command, openStore func() (*store.Store, error), idArg string, st model.Status) error {
	id, err := parseID(idArg)
	if err != nil {
		return err
	}
	s, err := openStore()
	if err != nil {
		return err
	}
	defer s.Close()

	updated, err := s.SetTaskStatus(id, st)
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s #%d %s\n", cliStatusBadge(updated.Status), updated.ID, updated.Title)
	return nil
}

func newPrioCmd(openStore func() (*store.Store, error)) *cobra.Command {
	return &cobra.Command{
		Use:     "prio <id> <urgent|high|med|low|1-4>",
		Aliases: []string{"priority"},
		Short:   "Set a task's priority",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			p, err := model.ParsePriority(args[1])
			if err != nil {
				return err
			}
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			updated, err := s.SetTaskPriority(id, p)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s (%s) #%d %s\n", cliPriorityBadge(updated.Priority), updated.Priority.Label(), updated.ID, updated.Title)
			return nil
		},
	}
}

func newMoveCmd(openStore func() (*store.Store, error)) *cobra.Command {
	return &cobra.Command{
		Use:     "mv <id> <workspace>",
		Aliases: []string{"move"},
		Short:   "Move a task to another workspace",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			s, err := openStore()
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
			updated, err := s.MoveTask(id, wsID)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "→ Moved #%d %q to %s\n", updated.ID, updated.Title, updated.WorkspaceName)
			return nil
		},
	}
}

func newRmCmd(openStore func() (*store.Store, error)) *cobra.Command {
	return &cobra.Command{
		Use:     "rm <id>",
		Aliases: []string{"delete", "del"},
		Short:   "Delete a task (restore it within 7 days with tasker restore)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			if err := s.DeleteTask(id); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Deleted task #%d (undo: tasker restore %d)\n", id, id)
			return nil
		},
	}
}

func newRestoreCmd(openStore func() (*store.Store, error)) *cobra.Command {
	return &cobra.Command{
		Use:     "restore <id>",
		Aliases: []string{"undelete"},
		Short:   "Restore a deleted task",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			t, err := s.RestoreTask(id)
			if errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("no deleted task #%d (it may be active, or deleted over 7 days ago)", id)
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Restored #%d %q\n", t.ID, t.Title)
			return nil
		},
	}
}

func newEditCmd(openStore func() (*store.Store, error)) *cobra.Command {
	var title, notes string
	cmd := &cobra.Command{
		Use:   "edit <id>",
		Short: "Edit a task's title or notes",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			titleSet := cmd.Flags().Changed("title")
			notesSet := cmd.Flags().Changed("notes")
			if !titleSet && !notesSet {
				return errors.New("nothing to change: pass --title and/or --notes")
			}
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			t, err := s.GetTask(id)
			if err != nil {
				return err
			}
			if titleSet {
				t.Title = strings.TrimSpace(title)
				if t.Title == "" {
					return errors.New("title cannot be empty")
				}
			}
			if notesSet {
				t.Notes = notes
			}
			updated, err := s.UpdateTask(t.ID, t.Title, t.Notes, t.WorkspaceID, t.Priority, t.Status)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "✎ Updated #%d %s\n", updated.ID, updated.Title)
			return nil
		},
	}
	cmd.Flags().StringVarP(&title, "title", "t", "", "New task title")
	cmd.Flags().StringVarP(&notes, "notes", "n", "", "New task notes (pass \"\" to clear)")
	return cmd
}
