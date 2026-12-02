package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/jaack4/tasker/internal/model"
	"github.com/jaack4/tasker/internal/store"
)

func newHistoryCmd(openStore func() (*store.Store, error)) *cobra.Command {
	var workspaceName string
	var showAll bool
	var days int
	var asJSON bool

	cmd := &cobra.Command{
		Use:     "history [today|yesterday|YYYY-MM-DD]",
		Aliases: []string{"hist", "log"},
		Short:   "View completed tasks and daily activity by date",
		Args:    cobra.MaximumNArgs(1),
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

			now := time.Now().Local()
			target := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			if len(args) == 1 {
				target, err = parseCLIDate(args[0], target)
				if err != nil {
					return err
				}
			}

			if days > 1 {
				return runMultiDayHistory(cmd, s, target, days, wsID, !showAll, asJSON)
			}

			dateStr := target.Format("2006-01-02")
			hist, err := s.GetDayHistory(dateStr, wsID, !showAll)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), hist)
			}

			printDayHistory(cmd, target, hist, !showAll)
			return nil
		},
	}

	cmd.Flags().StringVarP(&workspaceName, "workspace", "w", "", "Filter history by workspace")
	cmd.Flags().BoolVarP(&showAll, "all", "a", false, "Include created/started/updated tasks, not only completed")
	cmd.Flags().IntVarP(&days, "days", "d", 1, "Show history for the last N days ending on the target date")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output JSON")
	return cmd
}

func runMultiDayHistory(cmd *cobra.Command, s *store.Store, endDate time.Time, days int, wsID int64, completedOnly bool, asJSON bool) error {
	var all []*model.DayHistory
	for i := 0; i < days; i++ {
		d := endDate.AddDate(0, 0, -i)
		h, err := s.GetDayHistory(d.Format("2006-01-02"), wsID, completedOnly)
		if err != nil {
			return err
		}
		all = append(all, h)
	}
	if asJSON {
		return writeJSON(cmd.OutOrStdout(), all)
	}

	out := cmd.OutOrStdout()
	printed := 0
	for i, h := range all {
		if len(h.Items) == 0 {
			continue
		}
		if printed > 0 {
			fmt.Fprintln(out)
		}
		d := endDate.AddDate(0, 0, -i)
		printDayHistory(cmd, d, h, completedOnly)
		printed++
	}
	if printed == 0 {
		fmt.Fprintf(out, "%s\n", cliMuted.Render(fmt.Sprintf("No matching history in the last %d days.", days)))
	}
	return nil
}

func printDayHistory(cmd *cobra.Command, d time.Time, hist *model.DayHistory, completedOnly bool) {
	out := cmd.OutOrStdout()
	header := cliPrimary.Render(d.Format("Monday, Jan 2, 2006"))
	summary := fmt.Sprintf("%s  ·  %s  ·  %s",
		cliSuccess.Render(fmt.Sprintf("✓ %d completed", hist.CompletedCount)),
		cliSky.Render(fmt.Sprintf("▶ %d started", hist.StartedCount)),
		cliMuted.Render(fmt.Sprintf("+ %d created", hist.CreatedCount)),
	)
	if hist.TrackedSeconds > 0 {
		summary += "  ·  " + cliWarn.Render("◷ "+model.FormatDuration(time.Duration(hist.TrackedSeconds)*time.Second)+" focused")
	}
	fmt.Fprintf(out, "%s   %s\n", header, summary)

	if len(hist.Items) == 0 {
		if completedOnly && (hist.StartedCount > 0 || hist.CreatedCount > 0) {
			fmt.Fprintln(out, cliMuted.Render("  No completions on this day (use --all to see started/created tasks)."))
		} else {
			fmt.Fprintln(out, cliMuted.Render("  No recorded activity on this day."))
		}
		return
	}

	for _, item := range hist.Items {
		ts := cliMuted.Render(item.LastEventAt.Local().Format("15:04"))
		badge := cliSuccess.Render("✓ done")
		if !item.CompletedOn {
			if len(item.Events) > 0 && item.Events[len(item.Events)-1].EventType == model.EventReopened {
				badge = cliWarn.Render("↺ reopened")
			} else if item.StartedOn {
				badge = cliSky.Render("▶ started")
			} else if item.CreatedOn {
				badge = cliPrimary.Render("+ created")
			} else if len(item.Events) > 0 {
				badge = cliMuted.Render(item.Events[len(item.Events)-1].EventType.Label())
			}
		}
		wsTag := lipgloss.NewStyle().Foreground(lipgloss.Color(item.Task.WorkspaceColor)).Render("[" + item.Task.WorkspaceName + "]")
		fmt.Fprintf(out, "  %s  %-9s  %s  %s  %s  %s\n",
			ts,
			badge,
			cliPriorityBadge(item.Task.Priority),
			item.Task.Title,
			wsTag,
			cliMuted.Render(fmt.Sprintf("#%d", item.Task.ID)),
		)
	}
}

func parseCLIDate(arg string, today time.Time) (time.Time, error) {
	trimmed := strings.ToLower(strings.TrimSpace(arg))
	switch trimmed {
	case "today", "now":
		return today, nil
	case "yesterday", "y":
		return today.AddDate(0, 0, -1), nil
	}
	if strings.HasSuffix(trimmed, "d") {
		if n, err := strconv.Atoi(strings.TrimSuffix(trimmed, "d")); err == nil && n >= 0 {
			return today.AddDate(0, 0, -n), nil
		}
	}
	if strings.HasPrefix(trimmed, "-") || strings.HasPrefix(trimmed, "+") {
		if offset, err := strconv.Atoi(trimmed); err == nil {
			return today.AddDate(0, 0, offset), nil
		}
	}
	parsed, err := time.ParseInLocation("2006-01-02", trimmed, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q (expected today, yesterday, 3d, or YYYY-MM-DD)", arg)
	}
	return parsed, nil
}
