package model

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// TimerMode selects how the active task timer behaves.
type TimerMode string

const (
	// TimerStopwatch counts up indefinitely until paused or stopped.
	TimerStopwatch TimerMode = "stopwatch"
	// TimerPomodoro alternates fixed-length focus sessions and breaks.
	TimerPomodoro TimerMode = "pomodoro"
)

// TimerPhase is the current segment of a pomodoro cycle. Stopwatch timers are always in PhaseFocus.
type TimerPhase string

const (
	PhaseFocus      TimerPhase = "focus"
	PhaseShortBreak TimerPhase = "short_break"
	PhaseLongBreak  TimerPhase = "long_break"
)

func (p TimerPhase) Label() string {
	switch p {
	case PhaseFocus:
		return "Focus"
	case PhaseShortBreak:
		return "Short break"
	case PhaseLongBreak:
		return "Long break"
	default:
		return string(p)
	}
}

// IsBreak reports whether the phase is a pomodoro break (time on breaks is not tracked against the task).
func (p TimerPhase) IsBreak() bool {
	return p == PhaseShortBreak || p == PhaseLongBreak
}

// PomodoroConfig holds pomodoro session lengths.
type PomodoroConfig struct {
	Focus      time.Duration `json:"focus"`
	ShortBreak time.Duration `json:"short_break"`
	LongBreak  time.Duration `json:"long_break"`
	LongEvery  int           `json:"long_every"` // take a long break after every N focus sessions
}

// DefaultPomodoroConfig returns the classic 25/5/15 cadence with a long break every 4 sessions.
func DefaultPomodoroConfig() PomodoroConfig {
	return PomodoroConfig{
		Focus:      25 * time.Minute,
		ShortBreak: 5 * time.Minute,
		LongBreak:  15 * time.Minute,
		LongEvery:  4,
	}
}

// Normalized fills zero / invalid values with defaults.
func (c PomodoroConfig) Normalized() PomodoroConfig {
	d := DefaultPomodoroConfig()
	if c.Focus <= 0 {
		c.Focus = d.Focus
	}
	if c.ShortBreak <= 0 {
		c.ShortBreak = d.ShortBreak
	}
	if c.LongBreak <= 0 {
		c.LongBreak = d.LongBreak
	}
	if c.LongEvery <= 0 {
		c.LongEvery = d.LongEvery
	}
	return c
}

// ParseMinutes parses durations like "25", "25m", "1h30m", or "90s". Bare numbers are minutes.
func ParseMinutes(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, fmt.Errorf("empty duration")
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		if n <= 0 {
			return 0, fmt.Errorf("duration must be positive: %q", s)
		}
		return time.Duration(n * float64(time.Minute)).Round(time.Second), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q (try 25, 25m, or 1h)", s)
	}
	if d <= 0 {
		return 0, fmt.Errorf("duration must be positive: %q", s)
	}
	return d, nil
}

// Timer is the single active timer attached to a task. It is persisted, so it
// keeps "running" while tasker is closed: elapsed time is always derived from
// timestamps rather than from a live process.
type Timer struct {
	TaskID    int64      `json:"task_id"`
	TaskTitle string     `json:"task_title"`
	Mode      TimerMode  `json:"mode"`
	Phase     TimerPhase `json:"phase"`
	Running   bool       `json:"running"`
	StartedAt time.Time  `json:"started_at"`
	// SegmentStart is when the current uninterrupted running stretch began (only meaningful while Running).
	SegmentStart time.Time `json:"segment_start"`
	// Accumulated is phase time elapsed before SegmentStart (from earlier stretches, before a pause).
	Accumulated time.Duration `json:"accumulated"`
	Pomodoros   int           `json:"pomodoros"` // focus sessions completed in this run
	// TaskTracked is the focus time already logged on the task across all runs
	// (excluding the current unlogged stretch), so stopwatch displays match the task total.
	TaskTracked time.Duration  `json:"task_tracked"`
	Config      PomodoroConfig `json:"config"`
}

// TimeSegment is a stretch of focused time on a task to be logged.
type TimeSegment struct {
	TaskID int64
	Mode   TimerMode
	Start  time.Time
	End    time.Time
}

func (s TimeSegment) Duration() time.Duration {
	if s.End.Before(s.Start) {
		return 0
	}
	return s.End.Sub(s.Start)
}

// Waiting reports whether a pomodoro break has finished and the next focus session awaits the user.
func (t Timer) Waiting() bool {
	return t.Mode == TimerPomodoro && !t.Running && t.Phase == PhaseFocus && t.Accumulated == 0 && t.Pomodoros > 0
}

// Paused reports whether the timer has been paused mid-phase by the user.
func (t Timer) Paused() bool {
	return !t.Running && !t.Waiting()
}

// PhaseElapsed is the time spent in the current phase.
func (t Timer) PhaseElapsed(now time.Time) time.Duration {
	el := t.Accumulated
	if t.Running && now.After(t.SegmentStart) {
		el += now.Sub(t.SegmentStart)
	}
	return el
}

// PhaseLength is the configured length of the current pomodoro phase (0 for a stopwatch).
func (t Timer) PhaseLength() time.Duration {
	if t.Mode != TimerPomodoro {
		return 0
	}
	cfg := t.Config.Normalized()
	switch t.Phase {
	case PhaseShortBreak:
		return cfg.ShortBreak
	case PhaseLongBreak:
		return cfg.LongBreak
	default:
		return cfg.Focus
	}
}

// Remaining is the time left in the current pomodoro phase (0 for a stopwatch).
func (t Timer) Remaining(now time.Time) time.Duration {
	if t.Mode != TimerPomodoro {
		return 0
	}
	r := t.PhaseLength() - t.PhaseElapsed(now)
	if r < 0 {
		return 0
	}
	return r
}

// Tracking reports whether time is currently being credited to the task.
func (t Timer) Tracking() bool {
	return t.Running && !t.Phase.IsBreak()
}

// LiveSegment is the focus time accrued in the current running stretch that has not been logged yet.
func (t Timer) LiveSegment(now time.Time) time.Duration {
	if !t.Tracking() || !now.After(t.SegmentStart) {
		return 0
	}
	return now.Sub(t.SegmentStart)
}

// TotalTracked is all focus time on the task, including the current unlogged stretch.
func (t Timer) TotalTracked(now time.Time) time.Duration {
	return t.TaskTracked + t.LiveSegment(now)
}

// Clock renders the primary display value: remaining time for a pomodoro phase,
// or the task's total tracked time for a stopwatch.
func (t Timer) Clock(now time.Time) string {
	if t.Mode == TimerPomodoro {
		// Round countdowns up so a fresh 25m session reads 25:00, not 24:59.
		return FormatClock((t.Remaining(now) + time.Second - 1).Truncate(time.Second))
	}
	return FormatClock(t.TotalTracked(now))
}

// FormatClock renders a duration as MM:SS, or H:MM:SS past an hour.
func FormatClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	secs := int(d / time.Second)
	h, m, s := secs/3600, (secs/60)%60, secs%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func (t *Timer) closeStretch(end time.Time) *TimeSegment {
	if !t.Running {
		return nil
	}
	if end.Before(t.SegmentStart) {
		end = t.SegmentStart
	}
	var seg *TimeSegment
	if !t.Phase.IsBreak() && end.After(t.SegmentStart) {
		seg = &TimeSegment{TaskID: t.TaskID, Mode: t.Mode, Start: t.SegmentStart, End: end}
		t.TaskTracked += seg.Duration()
	}
	t.Accumulated += end.Sub(t.SegmentStart)
	t.Running = false
	return seg
}

// Advance applies any pomodoro phase transitions that have elapsed by now and
// returns the focus segments that completed. A finished focus session rolls
// straight into its break; a finished break stops and waits for the user, so
// an unattended timer never logs phantom focus time.
func (t *Timer) Advance(now time.Time) []TimeSegment {
	var segs []TimeSegment
	for t.Mode == TimerPomodoro && t.Running {
		length := t.PhaseLength()
		if t.PhaseElapsed(now) < length {
			break
		}
		phaseEnd := t.SegmentStart.Add(length - t.Accumulated)
		if seg := t.closeStretch(phaseEnd); seg != nil {
			segs = append(segs, *seg)
		}
		if t.Phase == PhaseFocus {
			t.Pomodoros++
			t.Phase = t.nextBreak()
			t.Accumulated = 0
			t.Running = true
			t.SegmentStart = phaseEnd
		} else {
			t.Phase = PhaseFocus
			t.Accumulated = 0
			t.Running = false
		}
	}
	return segs
}

func (t Timer) nextBreak() TimerPhase {
	if every := t.Config.Normalized().LongEvery; t.Pomodoros > 0 && t.Pomodoros%every == 0 {
		return PhaseLongBreak
	}
	return PhaseShortBreak
}

// Pause stops the clock mid-phase and returns the focus segment to log, if any.
func (t *Timer) Pause(now time.Time) *TimeSegment {
	return t.closeStretch(now)
}

// Resume restarts a paused timer, or begins the next focus session when waiting after a break.
func (t *Timer) Resume(now time.Time) {
	if t.Running {
		return
	}
	t.Running = true
	t.SegmentStart = now
}

// Stop ends the timer and returns the final focus segment to log, if any.
func (t *Timer) Stop(now time.Time) *TimeSegment {
	return t.closeStretch(now)
}

// Skip ends the current pomodoro phase early: a focus session counts as done
// and its break begins; a break ends and the next focus session starts immediately.
func (t *Timer) Skip(now time.Time) *TimeSegment {
	if t.Mode != TimerPomodoro {
		return nil
	}
	seg := t.closeStretch(now)
	if t.Phase == PhaseFocus {
		t.Pomodoros++
		t.Phase = t.nextBreak()
	} else {
		t.Phase = PhaseFocus
	}
	t.Accumulated = 0
	t.Running = true
	t.SegmentStart = now
	return seg
}

// StatusLabel describes the timer state, e.g. "Focus 2/4", "Short break", "Paused", "Break over".
func (t Timer) StatusLabel() string {
	switch {
	case t.Waiting():
		return "Break over"
	case t.Paused():
		return "Paused"
	case t.Mode == TimerStopwatch:
		return "Tracking"
	case t.Phase == PhaseFocus:
		every := t.Config.Normalized().LongEvery
		return fmt.Sprintf("Focus %d/%d", t.Pomodoros%every+1, every)
	default:
		return t.Phase.Label()
	}
}
