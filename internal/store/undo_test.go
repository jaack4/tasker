package store

import (
	"errors"
	"testing"
	"time"

	"github.com/jaack4/tasker/internal/model"
)

func TestUndoCompletionRestoresTaskHistoryAndTimer(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })
	today := localDateOf(now)

	task, _ := s.CreateTask(0, "Write report", "", model.PriorityMedium, model.StatusTodo)
	// Starting the pomodoro puts the task In Progress.
	if _, err := s.StartTimer(task.ID, model.TimerPomodoro, model.PomodoroConfig{}); err != nil {
		t.Fatalf("start timer: %v", err)
	}
	before, _ := s.GetTask(task.ID)
	eventsBefore, _ := s.ListTaskEvents(task.ID)

	now = now.Add(10 * time.Minute)
	done, undo, err := s.ChangeTaskStatus(task.ID, model.StatusDone)
	if err != nil || undo == nil || done.Status != model.StatusDone {
		t.Fatalf("complete: task=%+v undo=%+v err=%v", done, undo, err)
	}
	if tm, _ := s.GetTimer(); tm != nil {
		t.Fatalf("completing should stop the timer, got %+v", tm)
	}
	if st, _ := s.GetStats(today); st.DoneToday != 1 {
		t.Fatalf("DoneToday = %d, want 1", st.DoneToday)
	}

	now = now.Add(2 * time.Minute) // time passes before the undo
	got, err := s.UndoStatusChange(*undo)
	if err != nil {
		t.Fatalf("undo: %v", err)
	}
	if got.Status != model.StatusInProgress || got.CompletedAt != nil {
		t.Fatalf("expected In Progress with no completion, got %+v", got)
	}
	if got.StartedAt == nil || !got.StartedAt.Equal(*before.StartedAt) {
		t.Fatalf("StartedAt = %v, want %v", got.StartedAt, before.StartedAt)
	}
	if got.Tracked() != 10*time.Minute {
		t.Fatalf("tracked = %v, want the 10m worked before completing", got.Tracked())
	}
	if events, _ := s.ListTaskEvents(task.ID); len(events) != len(eventsBefore) {
		t.Fatalf("expected the completion event removed, got %+v", events)
	}
	if st, _ := s.GetStats(today); st.DoneToday != 0 {
		t.Fatalf("DoneToday after undo = %d, want 0", st.DoneToday)
	}

	// The pomodoro picks up where it was, without counting the gap.
	tm, _ := s.GetTimer()
	if tm == nil || tm.TaskID != task.ID || tm.Mode != model.TimerPomodoro || !tm.Running {
		t.Fatalf("expected the running pomodoro back, got %+v", tm)
	}
	if el := tm.PhaseElapsed(now); el != 10*time.Minute {
		t.Fatalf("phase elapsed = %v, want 10m", el)
	}

	// An undo no longer applies once the task has moved on.
	if _, err := s.UndoStatusChange(*undo); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second undo err = %v, want ErrNotFound", err)
	}
}

func TestUndoReopenRestoresCompletionTime(t *testing.T) {
	s := openTestStore(t)
	doneAt := time.Date(2026, 12, 1, 17, 0, 0, 0, time.Local)
	now := doneAt
	s.SetClock(func() time.Time { return now })

	task, _ := s.CreateTask(0, "Ship it", "", model.PriorityMedium, model.StatusTodo)
	if _, err := s.SetTaskStatus(task.ID, model.StatusDone); err != nil {
		t.Fatalf("done: %v", err)
	}

	now = now.Add(20 * time.Hour) // reopened by accident the next day
	_, undo, err := s.ChangeTaskStatus(task.ID, model.StatusTodo)
	if err != nil || undo == nil {
		t.Fatalf("reopen: undo=%+v err=%v", undo, err)
	}
	got, err := s.UndoStatusChange(*undo)
	if err != nil {
		t.Fatalf("undo: %v", err)
	}
	if got.Status != model.StatusDone || got.CompletedAt == nil || !got.CompletedAt.Equal(doneAt) {
		t.Fatalf("expected done at %v again, got %+v", doneAt, got)
	}
	if h, _ := s.GetDayHistory(localDateOf(doneAt), 0, true); h.CompletedCount != 1 {
		t.Fatalf("expected the task back in %s's history, got %+v", localDateOf(doneAt), h)
	}
}

func TestChangeTaskStatusNoopHasNoUndo(t *testing.T) {
	s := openTestStore(t)
	task, _ := s.CreateTask(0, "Same", "", model.PriorityMedium, model.StatusBlocked)
	if _, undo, err := s.ChangeTaskStatus(task.ID, model.StatusBlocked); err != nil || undo != nil {
		t.Fatalf("expected no undo for an unchanged status, got undo=%+v err=%v", undo, err)
	}
}

func TestUndoCompletionLeavesNewerTimerAlone(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })

	a, _ := s.CreateTask(0, "A", "", model.PriorityMedium, model.StatusTodo)
	b, _ := s.CreateTask(0, "B", "", model.PriorityMedium, model.StatusTodo)
	if _, err := s.StartTimer(a.ID, model.TimerStopwatch, model.PomodoroConfig{}); err != nil {
		t.Fatalf("start A: %v", err)
	}
	now = now.Add(5 * time.Minute)
	_, undo, err := s.ChangeTaskStatus(a.ID, model.StatusDone)
	if err != nil || undo == nil || undo.Timer == nil {
		t.Fatalf("complete A: undo=%+v err=%v", undo, err)
	}
	if _, err := s.StartTimer(b.ID, model.TimerStopwatch, model.PomodoroConfig{}); err != nil {
		t.Fatalf("start B: %v", err)
	}
	if _, err := s.UndoStatusChange(*undo); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if tm, _ := s.GetTimer(); tm == nil || tm.TaskID != b.ID {
		t.Fatalf("expected B's timer to keep running, got %+v", tm)
	}
}
