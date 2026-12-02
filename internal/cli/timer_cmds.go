package cli

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/jaack4/tasker/internal/model"
	"github.com/jaack4/tasker/internal/store"
)

// timerJSON is the machine-readable timer status.
type timerJSON struct {
	Active           bool             `json:"active"`
	TaskID           int64            `json:"task_id,omitempty"`
	TaskTitle        string           `json:"task_title,omitempty"`
	Mode             model.TimerMode  `json:"mode,omitempty"`
	Phase            model.TimerPhase `json:"phase,omitempty"`
	State            string           `json:"state,omitempty"` // running | paused | waiting
	Label            string           `json:"label,omitempty"`
	ElapsedSeconds   int64            `json:"elapsed_seconds,omitempty"`
	RemainingSeconds int64            `json:"remaining_seconds,omitempty"`
	Pomodoros        int              `json:"pomodoros,omitempty"`
	StartedAt        *time.Time       `json:"started_at,omitempty"`
}

func timerState(t *model.Timer) string {
	switch {
	case t.Running:
		return "running"
	case t.Waiting():
		return "waiting"
	default:
		return "paused"
	}
}

func timerIcon(t *model.Timer) string {
	switch {
	case !t.Running:
		return "‖"
	case t.Phase.IsBreak():
		return "◌"
	case t.Mode == model.TimerPomodoro:
		return "◉"
	default:
		return "◷"
	}
}

// timerLine renders a compact one-line status, e.g. "◉ 18:22 Focus 1/4 · #3 Ship v1".
func timerLine(t *model.Timer, now time.Time) string {
	return fmt.Sprintf("%s %s %s · #%d %s", timerIcon(t), t.Clock(now), t.StatusLabel(), t.TaskID, t.TaskTitle)
}

func printTimer(out io.Writer, s *store.Store, t *model.Timer, now time.Time) {
	style := cliSky
	if !t.Running {
		style = cliWarn
	} else if t.Phase.IsBreak() {
		style = cliSuccess
	}
	fmt.Fprintf(out, "%s %s  %s\n", style.Render(timerIcon(t)+" "+t.Clock(now)), style.Render(t.StatusLabel()),
		cliMuted.Render(fmt.Sprintf("#%d", t.TaskID))+" "+cliBold.Render(t.TaskTitle))
	if t.Mode == model.TimerPomodoro {
		cfg := t.Config.Normalized()
		fmt.Fprintf(out, "  %s\n", cliMuted.Render(fmt.Sprintf("Pomodoro %s/%s/%s · %d done this run",
			model.FormatDuration(cfg.Focus), model.FormatDuration(cfg.ShortBreak), model.FormatDuration(cfg.LongBreak), t.Pomodoros)))
	}
	if t.Waiting() {
		fmt.Fprintf(out, "  %s\n", cliMuted.Render("Break's over — run `tasker timer resume` to start the next focus session."))
	}
	if task, err := s.GetTask(t.TaskID); err == nil {
		total := task.Tracked() + t.LiveSegment(now)
		fmt.Fprintf(out, "  %s\n", cliMuted.Render("Tracked on task: "+model.FormatDuration(total)))
	}
}

func newTimerCmd(openStore func() (*store.Store, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "timer",
		Aliases: []string{"t"},
		Short:   "Track time on a task with a background stopwatch or pomodoro timer",
		Long: `Start a timer on a task and leave it running in the background.
The timer is stored in the database, so it keeps counting while tasker is closed,
and any open TUI picks it up. Only one timer runs at a time.`,
	}
	cmd.AddCommand(
		newTimerStartCmd(openStore),
		newTimerStatusCmd(openStore),
		newTimerSimpleCmd(openStore, "pause", "Pause the running timer", nil, func(s *store.Store) (*model.Timer, error) { return s.PauseTimer() }),
		newTimerSimpleCmd(openStore, "resume", "Resume a paused timer (or start the next pomodoro after a break)", nil, func(s *store.Store) (*model.Timer, error) { return s.ResumeTimer() }),
		newTimerSimpleCmd(openStore, "skip", "Skip to the next pomodoro phase", nil, func(s *store.Store) (*model.Timer, error) { return s.SkipTimerPhase() }),
		newTimerStopCmd(openStore),
		newTimerConfigCmd(openStore),
	)
	return cmd
}

func newTimerStartCmd(openStore func() (*store.Store, error)) *cobra.Command {
	var pomo bool
	var focusStr, shortStr, longStr string
	var every int

	cmd := &cobra.Command{
		Use:   "start <id>",
		Short: "Start a timer on a task (stopwatch by default, --pomo for pomodoro)",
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

			mode := model.TimerStopwatch
			if pomo || cmd.Flags().Changed("focus") || cmd.Flags().Changed("break") || cmd.Flags().Changed("long-break") || cmd.Flags().Changed("every") {
				mode = model.TimerPomodoro
			}
			cfg, err := s.PomodoroConfig()
			if err != nil {
				return err
			}
			if err := applyPomoFlags(&cfg, focusStr, shortStr, longStr, every); err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if cur, err := s.GetTimer(); err == nil && cur != nil && cur.TaskID == id && cur.Mode == mode {
				if !cur.Running {
					if cur, err = s.ResumeTimer(); err != nil {
						return err
					}
					fmt.Fprintln(out, cliSuccess.Render("▶ Resumed timer"))
				} else {
					fmt.Fprintln(out, cliMuted.Render("Timer already running on this task."))
				}
				printTimer(out, s, cur, time.Now())
				return nil
			}

			t, err := s.StartTimer(id, mode, cfg)
			if err != nil {
				return err
			}
			fmt.Fprintln(out, cliSuccess.Render("▶ Timer started"))
			printTimer(out, s, t, time.Now())
			return nil
		},
	}
	cmd.Flags().BoolVarP(&pomo, "pomo", "p", false, "Use a pomodoro timer (focus sessions with breaks)")
	cmd.Flags().StringVar(&focusStr, "focus", "", "Pomodoro focus length for this run, e.g. 25 or 50m (implies --pomo)")
	cmd.Flags().StringVar(&shortStr, "break", "", "Pomodoro short break length for this run (implies --pomo)")
	cmd.Flags().StringVar(&longStr, "long-break", "", "Pomodoro long break length for this run (implies --pomo)")
	cmd.Flags().IntVar(&every, "every", 0, "Take a long break after every N focus sessions (implies --pomo)")
	return cmd
}

func applyPomoFlags(cfg *model.PomodoroConfig, focusStr, shortStr, longStr string, every int) error {
	set := func(dst *time.Duration, raw, name string) error {
		if raw == "" {
			return nil
		}
		d, err := model.ParseMinutes(raw)
		if err != nil {
			return fmt.Errorf("--%s: %w", name, err)
		}
		*dst = d
		return nil
	}
	if err := set(&cfg.Focus, focusStr, "focus"); err != nil {
		return err
	}
	if err := set(&cfg.ShortBreak, shortStr, "break"); err != nil {
		return err
	}
	if err := set(&cfg.LongBreak, longStr, "long-break"); err != nil {
		return err
	}
	if every < 0 {
		return errors.New("--every must be positive")
	}
	if every > 0 {
		cfg.LongEvery = every
	}
	return nil
}

func newTimerStatusCmd(openStore func() (*store.Store, error)) *cobra.Command {
	var asJSON, short bool
	cmd := &cobra.Command{
		Use:     "status",
		Aliases: []string{"st"},
		Short:   "Show the active timer (--short for shell prompts and status bars)",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			t, err := s.GetTimer()
			if err != nil {
				return err
			}
			now := time.Now()
			out := cmd.OutOrStdout()

			if asJSON {
				if t == nil {
					return writeJSON(out, timerJSON{Active: false})
				}
				started := t.StartedAt
				return writeJSON(out, timerJSON{
					Active:           true,
					TaskID:           t.TaskID,
					TaskTitle:        t.TaskTitle,
					Mode:             t.Mode,
					Phase:            t.Phase,
					State:            timerState(t),
					Label:            t.StatusLabel(),
					ElapsedSeconds:   int64(t.PhaseElapsed(now) / time.Second),
					RemainingSeconds: int64(t.Remaining(now) / time.Second),
					Pomodoros:        t.Pomodoros,
					StartedAt:        &started,
				})
			}
			if short {
				// Plain, uncolored, and silent when idle so it drops into tmux/starship/etc.
				if t != nil {
					fmt.Fprintln(out, timerLine(t, now))
				}
				return nil
			}
			if t == nil {
				fmt.Fprintln(out, cliMuted.Render("No timer running. Start one with: tasker timer start <id> [--pomo]"))
				return nil
			}
			printTimer(out, s, t, now)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output JSON")
	cmd.Flags().BoolVar(&short, "short", false, "One plain line (empty when idle), for prompts and status bars")
	return cmd
}

func newTimerSimpleCmd(openStore func() (*store.Store, error), use, short string, aliases []string, op func(*store.Store) (*model.Timer, error)) *cobra.Command {
	return &cobra.Command{
		Use:     use,
		Aliases: aliases,
		Short:   short,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()
			t, err := op(s)
			if errors.Is(err, store.ErrNoTimer) {
				return errors.New("no timer is running (start one with: tasker timer start <id>)")
			}
			if err != nil {
				return err
			}
			printTimer(cmd.OutOrStdout(), s, t, time.Now())
			return nil
		},
	}
}

func newTimerStopCmd(openStore func() (*store.Store, error)) *cobra.Command {
	var markDone, discard bool
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop the timer and log the tracked time (--discard to throw it away)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()
			var t *model.Timer
			var discarded time.Duration
			if discard {
				t, discarded, err = s.DiscardTimer()
			} else {
				t, err = s.StopTimer()
			}
			if errors.Is(err, store.ErrNoTimer) {
				return errors.New("no timer is running")
			}
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			var msg string
			if discard {
				msg = fmt.Sprintf("✕ Discarded timer on #%d %s — %s not logged", t.TaskID, t.TaskTitle, model.FormatDuration(discarded))
			} else {
				session, _ := s.TrackedSince(t.TaskID, t.StartedAt)
				msg = fmt.Sprintf("■ Stopped timer on #%d %s — %s tracked this session", t.TaskID, t.TaskTitle, model.FormatDuration(session))
				if t.Mode == model.TimerPomodoro && t.Pomodoros > 0 {
					msg += fmt.Sprintf(", %d pomodoro", t.Pomodoros)
					if t.Pomodoros > 1 {
						msg += "s"
					}
				}
			}
			fmt.Fprintln(out, msg)
			if markDone {
				updated, err := s.SetTaskStatus(t.TaskID, model.StatusDone)
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "%s #%d %s\n", cliStatusBadge(updated.Status), updated.ID, updated.Title)
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&markDone, "done", "d", false, "Also mark the timed task as Done")
	cmd.Flags().BoolVar(&discard, "discard", false, "Throw away the time tracked this session instead of logging it")
	return cmd
}

func newTimerConfigCmd(openStore func() (*store.Store, error)) *cobra.Command {
	var focusStr, shortStr, longStr string
	var every int
	var reset bool
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show or set the default pomodoro lengths",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()
			cfg, err := s.PomodoroConfig()
			if err != nil {
				return err
			}
			if reset {
				cfg = model.DefaultPomodoroConfig()
			}
			if err := applyPomoFlags(&cfg, focusStr, shortStr, longStr, every); err != nil {
				return err
			}
			changed := reset || focusStr != "" || shortStr != "" || longStr != "" || every != 0
			if changed {
				if err := s.SetPomodoroConfig(cfg); err != nil {
					return err
				}
			}
			cfg = cfg.Normalized()
			out := cmd.OutOrStdout()
			if changed {
				fmt.Fprintln(out, cliSuccess.Render("✓ Saved pomodoro defaults"))
			}
			fmt.Fprintf(out, "  Focus:       %s\n", model.FormatDuration(cfg.Focus))
			fmt.Fprintf(out, "  Short break: %s\n", model.FormatDuration(cfg.ShortBreak))
			fmt.Fprintf(out, "  Long break:  %s (every %d sessions)\n", model.FormatDuration(cfg.LongBreak), cfg.LongEvery)
			return nil
		},
	}
	cmd.Flags().StringVar(&focusStr, "focus", "", "Focus session length, e.g. 25 or 50m")
	cmd.Flags().StringVar(&shortStr, "break", "", "Short break length")
	cmd.Flags().StringVar(&longStr, "long-break", "", "Long break length")
	cmd.Flags().IntVar(&every, "every", 0, "Long break after every N focus sessions")
	cmd.Flags().BoolVar(&reset, "reset", false, "Reset to 25/5/15, long break every 4")
	return cmd
}
