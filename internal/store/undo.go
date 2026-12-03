package store

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/jaack4/tasker/internal/model"
)

// StatusUndo is what a status change overwrote, so UndoStatusChange can put the
// task back exactly as it was.
type StatusUndo struct {
	TaskID          int64
	From, To        model.Status
	FromStartedAt   *time.Time
	FromCompletedAt *time.Time
	// Timer is the task's timer, paused at the moment the change stopped it
	// (finishing a task stops its timer), or nil if the change left no timer to
	// bring back. TimerRunning says whether it was running rather than paused.
	Timer        *model.Timer
	TimerRunning bool
}

// ChangeTaskStatus is SetTaskStatus that also returns what UndoStatusChange
// needs to revert it. The undo is nil when the status did not change.
func (s *Store) ChangeTaskStatus(id int64, to model.Status) (*model.Task, *StatusUndo, error) {
	existing, err := s.GetTask(id)
	if err != nil {
		return nil, nil, err
	}
	undo := &StatusUndo{
		TaskID:          id,
		From:            existing.Status,
		To:              to,
		FromStartedAt:   existing.StartedAt,
		FromCompletedAt: existing.CompletedAt,
	}
	if tm, err := s.loadTimer(); err == nil && tm != nil && tm.TaskID == id {
		// Snapshot the timer as the change will stop it: caught up and paused,
		// so the pomodoro phase and progress survive an undo.
		now := s.now()
		tm.Advance(now)
		undo.TimerRunning = tm.Running
		tm.Pause(now)
		undo.Timer = tm
	}

	updated, err := s.UpdateTask(id, existing.Title, existing.Notes, existing.WorkspaceID, existing.Priority, to)
	if err != nil {
		return nil, nil, err
	}
	if existing.Status == updated.Status {
		return updated, nil, nil
	}
	if undo.Timer != nil {
		if cur, err := s.loadTimer(); err != nil || cur != nil {
			undo.Timer = nil // the change did not stop it, so there is nothing to restore
		}
	}
	return updated, undo, nil
}

// UndoStatusChange reverts a change made by ChangeTaskStatus: the task gets its
// old status and timestamps back, the change's history event is removed (so the
// day's activity reads as if it never happened), and a timer the change stopped
// is restored where it left off, unless another timer has been started since.
// Focus time logged when the timer stopped is kept: that time was really
// worked. It returns ErrNotFound if the task is gone or its status has since
// changed again.
func (s *Store) UndoStatusChange(u StatusUndo) (*model.Task, error) {
	completedAt := nullableTS(u.FromCompletedAt)
	var completedDate sql.NullString
	if u.From == model.StatusDone && completedAt.Valid {
		completedDate = sql.NullString{String: localDateOf(*u.FromCompletedAt), Valid: true}
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(`
		UPDATE tasks
		SET status = ?, started_at = ?, completed_at = ?, completed_date = ?, updated_at = ?
		WHERE id = ? AND status = ? AND deleted_at IS NULL
	`, string(u.From), nullableTS(u.FromStartedAt), completedAt, completedDate, formatTS(s.now()), u.TaskID, string(u.To))
	if err != nil {
		return nil, fmt.Errorf("undo status change on task %d: %w", u.TaskID, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	if _, err := tx.Exec(`
		DELETE FROM task_events WHERE id = (
			SELECT MAX(id) FROM task_events
			WHERE task_id = ? AND event_type = ? AND from_value = ? AND to_value = ?
		)
	`, u.TaskID, string(classifyStatusTransition(u.From, u.To)), string(u.From), string(u.To)); err != nil {
		return nil, fmt.Errorf("undo status event on task %d: %w", u.TaskID, err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	task, err := s.GetTask(u.TaskID)
	if err != nil {
		return nil, err
	}
	if u.Timer != nil {
		if err := s.restoreTimer(*u.Timer, u.TimerRunning, task); err != nil {
			return nil, err
		}
	}
	return task, nil
}

// restoreTimer brings back a paused timer snapshot (resuming it if it was
// running) as long as no other timer is active.
func (s *Store) restoreTimer(t model.Timer, running bool, task *model.Task) error {
	if cur, err := s.loadTimer(); err != nil || cur != nil {
		return err
	}
	t.TaskTitle = task.Title
	t.TaskTracked = task.Tracked()
	if running {
		t.Resume(s.now())
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := saveTimerTx(tx, &t); err != nil {
		return err
	}
	return tx.Commit()
}
