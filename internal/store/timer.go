package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jaack4/tasker/internal/model"
)

// ErrNoTimer is returned by timer operations when no timer is active.
var ErrNoTimer = errors.New("no timer is running")

const (
	settingPomoFocus     = "pomodoro_focus_sec"
	settingPomoShort     = "pomodoro_short_break_sec"
	settingPomoLong      = "pomodoro_long_break_sec"
	settingPomoLongEvery = "pomodoro_long_every"
)

// PomodoroConfig returns the saved default pomodoro lengths (falling back to 25/5/15, long break every 4).
func (s *Store) PomodoroConfig() (model.PomodoroConfig, error) {
	var cfg model.PomodoroConfig
	readInt := func(key string) (int, error) {
		v, err := s.GetSetting(key)
		if err != nil || v == "" {
			return 0, err
		}
		n, convErr := strconv.Atoi(v)
		if convErr != nil {
			return 0, nil
		}
		return n, nil
	}
	focus, err := readInt(settingPomoFocus)
	if err != nil {
		return cfg, err
	}
	short, err := readInt(settingPomoShort)
	if err != nil {
		return cfg, err
	}
	long, err := readInt(settingPomoLong)
	if err != nil {
		return cfg, err
	}
	every, err := readInt(settingPomoLongEvery)
	if err != nil {
		return cfg, err
	}
	cfg = model.PomodoroConfig{
		Focus:      time.Duration(focus) * time.Second,
		ShortBreak: time.Duration(short) * time.Second,
		LongBreak:  time.Duration(long) * time.Second,
		LongEvery:  every,
	}
	return cfg.Normalized(), nil
}

// SetPomodoroConfig saves default pomodoro lengths used for new pomodoro timers.
func (s *Store) SetPomodoroConfig(cfg model.PomodoroConfig) error {
	cfg = cfg.Normalized()
	pairs := [][2]string{
		{settingPomoFocus, strconv.Itoa(int(cfg.Focus / time.Second))},
		{settingPomoShort, strconv.Itoa(int(cfg.ShortBreak / time.Second))},
		{settingPomoLong, strconv.Itoa(int(cfg.LongBreak / time.Second))},
		{settingPomoLongEvery, strconv.Itoa(cfg.LongEvery)},
	}
	for _, p := range pairs {
		if err := s.SetSetting(p[0], p[1]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) loadTimer() (*model.Timer, error) {
	var t model.Timer
	var mode, phase, startedRaw, segRaw string
	var running int
	var accMS int64
	var focusSec, shortSec, longSec, trackedSec int64
	err := s.db.QueryRow(`
		SELECT a.task_id, t.title, a.mode, a.phase, a.running, a.started_at, a.segment_start,
		       a.accumulated_ms, a.pomodoros, a.focus_sec, a.short_break_sec, a.long_break_sec, a.long_every,
		       `+trackedSecondsSQL+`
		FROM active_timer a
		JOIN tasks t ON t.id = a.task_id
		WHERE a.id = 1
	`).Scan(&t.TaskID, &t.TaskTitle, &mode, &phase, &running, &startedRaw, &segRaw,
		&accMS, &t.Pomodoros, &focusSec, &shortSec, &longSec, &t.Config.LongEvery, &trackedSec)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load timer: %w", err)
	}
	t.Mode = model.TimerMode(mode)
	t.Phase = model.TimerPhase(phase)
	t.Running = running != 0
	t.StartedAt = parseTS(startedRaw)
	t.SegmentStart = parseTS(segRaw)
	t.Accumulated = time.Duration(accMS) * time.Millisecond
	t.Config.Focus = time.Duration(focusSec) * time.Second
	t.Config.ShortBreak = time.Duration(shortSec) * time.Second
	t.Config.LongBreak = time.Duration(longSec) * time.Second
	t.TaskTracked = time.Duration(trackedSec) * time.Second
	return &t, nil
}

func saveTimerTx(tx *sql.Tx, t *model.Timer) error {
	running := 0
	if t.Running {
		running = 1
	}
	cfg := t.Config.Normalized()
	_, err := tx.Exec(`
		INSERT INTO active_timer (id, task_id, mode, phase, running, started_at, segment_start,
			accumulated_ms, pomodoros, focus_sec, short_break_sec, long_break_sec, long_every)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			task_id = excluded.task_id, mode = excluded.mode, phase = excluded.phase,
			running = excluded.running, started_at = excluded.started_at,
			segment_start = excluded.segment_start, accumulated_ms = excluded.accumulated_ms,
			pomodoros = excluded.pomodoros, focus_sec = excluded.focus_sec,
			short_break_sec = excluded.short_break_sec, long_break_sec = excluded.long_break_sec,
			long_every = excluded.long_every
	`, t.TaskID, string(t.Mode), string(t.Phase), running, formatTS(t.StartedAt), formatTS(t.SegmentStart),
		t.Accumulated.Milliseconds(), t.Pomodoros,
		int64(cfg.Focus/time.Second), int64(cfg.ShortBreak/time.Second), int64(cfg.LongBreak/time.Second), cfg.LongEvery)
	if err != nil {
		return fmt.Errorf("save timer: %w", err)
	}
	return nil
}

func logSegmentsTx(tx *sql.Tx, segs []model.TimeSegment) error {
	for _, seg := range segs {
		secs := int64(seg.Duration().Round(time.Second) / time.Second)
		if secs <= 0 {
			continue
		}
		_, err := tx.Exec(`
			INSERT INTO time_entries (task_id, mode, started_at, ended_at, seconds, local_date)
			VALUES (?, ?, ?, ?, ?, ?)
		`, seg.TaskID, string(seg.Mode), formatTS(seg.Start), formatTS(seg.End), secs, localDateOf(seg.Start))
		if err != nil {
			return fmt.Errorf("log time entry: %w", err)
		}
	}
	return nil
}

// withTimer loads the active timer, applies elapsed pomodoro transitions, runs op,
// and persists the result together with any focus time to log. op may set
// remove to clear the timer. Returns ErrNoTimer when nothing is active.
func (s *Store) withTimer(op func(t *model.Timer, now time.Time) (logs []model.TimeSegment, remove bool, err error)) (*model.Timer, error) {
	t, err := s.loadTimer()
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, ErrNoTimer
	}
	now := s.now()
	before := *t
	segs := t.Advance(now)
	remove := false
	if op != nil {
		more, rm, err := op(t, now)
		if err != nil {
			return nil, err
		}
		segs = append(segs, more...)
		remove = rm
	}
	if !remove && len(segs) == 0 && *t == before {
		return t, nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := logSegmentsTx(tx, segs); err != nil {
		return nil, err
	}
	if remove {
		if _, err := tx.Exec(`DELETE FROM active_timer WHERE id = 1`); err != nil {
			return nil, fmt.Errorf("clear timer: %w", err)
		}
	} else if err := saveTimerTx(tx, t); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return t, nil
}

func segList(seg *model.TimeSegment) []model.TimeSegment {
	if seg == nil {
		return nil
	}
	return []model.TimeSegment{*seg}
}

// GetTimer returns the active timer (after applying any pomodoro phase changes
// that happened while nobody was looking), or nil when no timer is active.
func (s *Store) GetTimer() (*model.Timer, error) {
	t, err := s.withTimer(nil)
	if errors.Is(err, ErrNoTimer) {
		return nil, nil
	}
	return t, err
}

// StartTimer starts a timer on a task, replacing (and logging) any active timer.
// The task is moved to In Progress if it is not already.
func (s *Store) StartTimer(taskID int64, mode model.TimerMode, cfg model.PomodoroConfig) (*model.Timer, error) {
	if mode != model.TimerStopwatch && mode != model.TimerPomodoro {
		return nil, fmt.Errorf("unknown timer mode %q", mode)
	}
	task, err := s.GetTask(taskID)
	if err != nil {
		return nil, err
	}
	if _, err := s.StopTimer(); err != nil && !errors.Is(err, ErrNoTimer) {
		return nil, err
	}
	if task.Status != model.StatusInProgress {
		if _, err = s.SetTaskStatus(taskID, model.StatusInProgress); err != nil {
			return nil, err
		}
	}
	// Re-read so the tracked total includes anything the stopped timer just logged.
	if task, err = s.GetTask(taskID); err != nil {
		return nil, err
	}

	now := s.now()
	t := &model.Timer{
		TaskID:       task.ID,
		TaskTitle:    task.Title,
		Mode:         mode,
		Phase:        model.PhaseFocus,
		Running:      true,
		StartedAt:    now,
		SegmentStart: now,
		Config:       cfg.Normalized(),
		TaskTracked:  task.Tracked(),
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := saveTimerTx(tx, t); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return t, nil
}

// PauseTimer pauses the active timer, logging the focus time accrued so far. Pausing a paused timer is a no-op.
func (s *Store) PauseTimer() (*model.Timer, error) {
	return s.withTimer(func(t *model.Timer, now time.Time) ([]model.TimeSegment, bool, error) {
		return segList(t.Pause(now)), false, nil
	})
}

// ResumeTimer resumes a paused timer, or starts the next focus session after a pomodoro break.
func (s *Store) ResumeTimer() (*model.Timer, error) {
	return s.withTimer(func(t *model.Timer, now time.Time) ([]model.TimeSegment, bool, error) {
		t.Resume(now)
		return nil, false, nil
	})
}

// SkipTimerPhase ends the current pomodoro phase early.
func (s *Store) SkipTimerPhase() (*model.Timer, error) {
	return s.withTimer(func(t *model.Timer, now time.Time) ([]model.TimeSegment, bool, error) {
		if t.Mode != model.TimerPomodoro {
			return nil, false, errors.New("only pomodoro timers have phases to skip")
		}
		return segList(t.Skip(now)), false, nil
	})
}

// StopTimer stops and clears the active timer, logging the final focus stretch.
// It returns the timer's final state.
func (s *Store) StopTimer() (*model.Timer, error) {
	return s.withTimer(func(t *model.Timer, now time.Time) ([]model.TimeSegment, bool, error) {
		return segList(t.Stop(now)), true, nil
	})
}

// DiscardTimer stops and clears the active timer without keeping any of its time:
// focus time already logged during this session (since the timer started) is
// deleted, and the open stretch is never logged. Time tracked on the task by
// earlier sessions is kept. It returns the timer's final state and how much
// focus time was thrown away.
func (s *Store) DiscardTimer() (*model.Timer, time.Duration, error) {
	t, err := s.loadTimer()
	if err != nil {
		return nil, 0, err
	}
	if t == nil {
		return nil, 0, ErrNoTimer
	}
	now := s.now()
	var discarded time.Duration
	for _, seg := range append(t.Advance(now), segList(t.Stop(now))...) {
		discarded += seg.Duration().Round(time.Second)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.Query(`SELECT id, started_at, seconds FROM time_entries WHERE task_id = ?`, t.TaskID)
	if err != nil {
		return nil, 0, fmt.Errorf("discard timer: %w", err)
	}
	var ids []int64
	for rows.Next() {
		var id, secs int64
		var startRaw string
		if err := rows.Scan(&id, &startRaw, &secs); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if !parseTS(startRaw).Before(t.StartedAt) {
			ids = append(ids, id)
			discarded += time.Duration(secs) * time.Second
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for _, id := range ids {
		if _, err := tx.Exec(`DELETE FROM time_entries WHERE id = ?`, id); err != nil {
			return nil, 0, fmt.Errorf("discard time entry: %w", err)
		}
	}
	if _, err := tx.Exec(`DELETE FROM active_timer WHERE id = 1`); err != nil {
		return nil, 0, fmt.Errorf("clear timer: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	t.TaskTracked -= discarded
	if t.TaskTracked < 0 {
		t.TaskTracked = 0
	}
	return t, discarded, nil
}

func (s *Store) stopTimerForTask(taskID int64) error {
	t, err := s.loadTimer()
	if err != nil || t == nil || t.TaskID != taskID {
		return err
	}
	_, err = s.StopTimer()
	if errors.Is(err, ErrNoTimer) {
		return nil
	}
	return err
}

// TrackedSince sums focus time logged for a task in entries starting at or after since.
func (s *Store) TrackedSince(taskID int64, since time.Time) (time.Duration, error) {
	rows, err := s.db.Query(`SELECT started_at, seconds FROM time_entries WHERE task_id = ?`, taskID)
	if err != nil {
		return 0, fmt.Errorf("tracked since: %w", err)
	}
	defer rows.Close()
	var total int64
	for rows.Next() {
		var startRaw string
		var secs int64
		if err := rows.Scan(&startRaw, &secs); err != nil {
			return 0, err
		}
		if !parseTS(startRaw).Before(since) {
			total += secs
		}
	}
	return time.Duration(total) * time.Second, rows.Err()
}

// TrackedOnDate sums focus time logged on a local date, optionally within one workspace.
func (s *Store) TrackedOnDate(localDate string, workspaceID int64) (int64, error) {
	query := `
		SELECT COALESCE(SUM(te.seconds), 0)
		FROM time_entries te
		JOIN tasks t ON t.id = te.task_id
		WHERE te.local_date = ? AND t.deleted_at IS NULL`
	args := []any{localDate}
	if workspaceID > 0 {
		query += " AND t.workspace_id = ?"
		args = append(args, workspaceID)
	}
	var secs int64
	if err := s.db.QueryRow(query, args...).Scan(&secs); err != nil {
		return 0, fmt.Errorf("tracked on date: %w", err)
	}
	return secs, nil
}
