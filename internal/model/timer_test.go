package model

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

func newPomo(cfg PomodoroConfig) *Timer {
	return &Timer{TaskID: 1, Mode: TimerPomodoro, Phase: PhaseFocus, Running: true, StartedAt: t0, SegmentStart: t0, Config: cfg}
}

func sumSegs(segs []TimeSegment) time.Duration {
	var d time.Duration
	for _, s := range segs {
		d += s.Duration()
	}
	return d
}

func TestStopwatchPauseResume(t *testing.T) {
	tm := &Timer{TaskID: 1, Mode: TimerStopwatch, Phase: PhaseFocus, Running: true, StartedAt: t0, SegmentStart: t0}

	if segs := tm.Advance(t0.Add(3 * time.Hour)); len(segs) != 0 {
		t.Fatalf("stopwatch must never auto-advance, got %v", segs)
	}
	seg := tm.Pause(t0.Add(10 * time.Minute))
	if seg == nil || seg.Duration() != 10*time.Minute {
		t.Fatalf("expected 10m segment on pause, got %+v", seg)
	}
	if !tm.Paused() || tm.Waiting() {
		t.Fatalf("expected paused state")
	}
	// Time while paused does not count.
	if got := tm.PhaseElapsed(t0.Add(time.Hour)); got != 10*time.Minute {
		t.Fatalf("elapsed while paused = %v, want 10m", got)
	}
	tm.Resume(t0.Add(time.Hour))
	if got := tm.PhaseElapsed(t0.Add(time.Hour + 5*time.Minute)); got != 15*time.Minute {
		t.Fatalf("elapsed after resume = %v, want 15m", got)
	}
	if got := tm.Clock(t0.Add(time.Hour + 5*time.Minute)); got != "15:00" {
		t.Fatalf("clock = %q", got)
	}
	seg = tm.Stop(t0.Add(time.Hour + 5*time.Minute))
	if seg == nil || seg.Duration() != 5*time.Minute {
		t.Fatalf("expected 5m final segment, got %+v", seg)
	}
}

func TestPomodoroAdvanceWaitsAfterBreak(t *testing.T) {
	tm := newPomo(PomodoroConfig{Focus: 25 * time.Minute, ShortBreak: 5 * time.Minute, LongBreak: 15 * time.Minute, LongEvery: 4})

	if got := tm.Remaining(t0.Add(5 * time.Minute)); got != 20*time.Minute {
		t.Fatalf("remaining = %v, want 20m", got)
	}

	// Come back 2 hours later: focus (25m) -> short break (5m) -> waiting. Only 25m is logged.
	segs := tm.Advance(t0.Add(2 * time.Hour))
	if sumSegs(segs) != 25*time.Minute || len(segs) != 1 {
		t.Fatalf("expected exactly one 25m focus segment, got %+v", segs)
	}
	if !tm.Waiting() || tm.Running || tm.Phase != PhaseFocus || tm.Pomodoros != 1 {
		t.Fatalf("expected waiting for next focus, got %+v", tm)
	}
	if tm.StatusLabel() != "Break over" {
		t.Fatalf("label = %q", tm.StatusLabel())
	}

	// Mid-break check: after resuming, a focus session ends and the break is running.
	tm.Resume(t0.Add(3 * time.Hour))
	segs = tm.Advance(t0.Add(3*time.Hour + 27*time.Minute))
	if sumSegs(segs) != 25*time.Minute {
		t.Fatalf("expected second 25m focus, got %+v", segs)
	}
	if tm.Phase != PhaseShortBreak || !tm.Running || tm.Pomodoros != 2 {
		t.Fatalf("expected running short break, got %+v", tm)
	}
	if got := tm.Remaining(t0.Add(3*time.Hour + 27*time.Minute)); got != 3*time.Minute {
		t.Fatalf("break remaining = %v, want 3m", got)
	}
	if tm.LiveSegment(t0.Add(3*time.Hour+27*time.Minute)) != 0 {
		t.Fatalf("breaks must not accrue tracked time")
	}
}

func TestPomodoroPauseKeepsPhaseProgress(t *testing.T) {
	tm := newPomo(PomodoroConfig{Focus: 25 * time.Minute})
	tm.Pause(t0.Add(10 * time.Minute))
	// Paused timers don't advance however long they sit.
	if segs := tm.Advance(t0.Add(5 * time.Hour)); len(segs) != 0 || tm.Phase != PhaseFocus {
		t.Fatalf("paused timer advanced: %+v", tm)
	}
	tm.Resume(t0.Add(5 * time.Hour))
	// 15m left of focus after resuming.
	segs := tm.Advance(t0.Add(5*time.Hour + 15*time.Minute))
	if len(segs) != 1 || segs[0].Duration() != 15*time.Minute || tm.Phase != PhaseShortBreak {
		t.Fatalf("expected focus to finish 15m after resume, got segs=%+v timer=%+v", segs, tm)
	}
}

func TestPomodoroLongBreakAndSkip(t *testing.T) {
	tm := newPomo(PomodoroConfig{Focus: 10 * time.Minute, ShortBreak: 2 * time.Minute, LongBreak: 7 * time.Minute, LongEvery: 2})
	now := t0

	// Session 1 ends naturally -> short break.
	now = now.Add(10 * time.Minute)
	tm.Advance(now)
	if tm.Phase != PhaseShortBreak {
		t.Fatalf("expected short break, got %s", tm.Phase)
	}
	// Skip the break -> focus starts immediately.
	if seg := tm.Skip(now); seg != nil {
		t.Fatalf("skipping a break must not log time, got %+v", seg)
	}
	if tm.Phase != PhaseFocus || !tm.Running {
		t.Fatalf("expected running focus after skip, got %+v", tm)
	}
	// Skip focus early after 4m -> counts, logs 4m, and session 2 earns the long break.
	now = now.Add(4 * time.Minute)
	seg := tm.Skip(now)
	if seg == nil || seg.Duration() != 4*time.Minute {
		t.Fatalf("expected 4m logged on focus skip, got %+v", seg)
	}
	if tm.Phase != PhaseLongBreak || tm.Pomodoros != 2 {
		t.Fatalf("expected long break after 2 sessions, got %+v", tm)
	}
	if tm.PhaseLength() != 7*time.Minute {
		t.Fatalf("long break length = %v", tm.PhaseLength())
	}
}

func TestParseMinutesAndFormatClock(t *testing.T) {
	cases := map[string]time.Duration{
		"25":    25 * time.Minute,
		"50m":   50 * time.Minute,
		"1h30m": 90 * time.Minute,
		"0.5":   30 * time.Second,
		"90s":   90 * time.Second,
	}
	for in, want := range cases {
		got, err := ParseMinutes(in)
		if err != nil || got != want {
			t.Errorf("ParseMinutes(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "0", "-5", "abc"} {
		if _, err := ParseMinutes(bad); err == nil {
			t.Errorf("ParseMinutes(%q) should fail", bad)
		}
	}

	if got := FormatClock(4*time.Minute + 5*time.Second); got != "04:05" {
		t.Errorf("FormatClock = %q", got)
	}
	if got := FormatClock(time.Hour + 2*time.Minute + 3*time.Second); got != "1:02:03" {
		t.Errorf("FormatClock = %q", got)
	}
}
