package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/jaack4/tasker/internal/model"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open test store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestWorkspacesLifecycle(t *testing.T) {
	s := openTestStore(t)

	// Inbox is seeded automatically.
	wsList, err := s.ListWorkspaces()
	if err != nil {
		t.Fatalf("list workspaces: %v", err)
	}
	if len(wsList) != 1 || wsList[0].Name != DefaultWorkspaceName {
		t.Fatalf("expected Inbox seeded, got %+v", wsList)
	}

	// Create custom workspace.
	work, err := s.CreateWorkspace("Work", "")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if work.Name != "Work" || work.Color == "" {
		t.Fatalf("unexpected workspace: %+v", work)
	}

	// Duplicate name fails case-insensitively.
	if _, err := s.CreateWorkspace("work", ""); err == nil {
		t.Fatalf("expected duplicate workspace error")
	}

	// Rename workspace.
	renamed, err := s.RenameWorkspace(work.ID, "Engineering", "#34D399")
	if err != nil {
		t.Fatalf("rename workspace: %v", err)
	}
	if renamed.Name != "Engineering" || renamed.Color != "#34D399" {
		t.Fatalf("unexpected renamed workspace: %+v", renamed)
	}

	// Cannot delete Inbox.
	inboxID, _ := s.InboxID()
	if err := s.DeleteWorkspace(inboxID); err == nil {
		t.Fatalf("expected error deleting Inbox")
	}

	// Tasks in deleted workspace are moved to Inbox, not lost.
	task, err := s.CreateTask(renamed.ID, "Ship API", "notes", model.PriorityHigh, model.StatusTodo)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := s.DeleteWorkspace(renamed.ID); err != nil {
		t.Fatalf("delete workspace: %v", err)
	}

	got, err := s.GetTask(task.ID)
	if err != nil {
		t.Fatalf("get task after workspace delete: %v", err)
	}
	if got.WorkspaceID != inboxID {
		t.Fatalf("expected task moved to Inbox (%d), got %d", inboxID, got.WorkspaceID)
	}
}

func TestTaskCRUDAndOrdering(t *testing.T) {
	s := openTestStore(t)

	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })

	tLow, err := s.CreateTask(0, "Low prio todo", "", model.PriorityLow, model.StatusTodo)
	if err != nil {
		t.Fatalf("create low task: %v", err)
	}
	now = now.Add(time.Minute)
	tUrgent, err := s.CreateTask(0, "Urgent todo", "important note", model.PriorityUrgent, model.StatusTodo)
	if err != nil {
		t.Fatalf("create urgent task: %v", err)
	}
	now = now.Add(time.Minute)
	tInProg, err := s.CreateTask(0, "Started task", "", model.PriorityMedium, model.StatusInProgress)
	if err != nil {
		t.Fatalf("create in-progress task: %v", err)
	}
	now = now.Add(time.Minute)
	tDone, err := s.CreateTask(0, "Finished task", "", model.PriorityUrgent, model.StatusDone)
	if err != nil {
		t.Fatalf("create done task: %v", err)
	}

	// Active tasks exclude Done and sort In Progress before Todo, then by Priority.
	active, err := s.ListTasks(model.TaskFilter{})
	if err != nil {
		t.Fatalf("list active tasks: %v", err)
	}
	if len(active) != 3 {
		t.Fatalf("expected 3 active tasks, got %d", len(active))
	}
	if active[0].ID != tInProg.ID || active[1].ID != tUrgent.ID || active[2].ID != tLow.ID {
		t.Fatalf("unexpected task sort order: %+v", active)
	}

	// IncludeCompleted returns Done at the bottom.
	all, err := s.ListTasks(model.TaskFilter{IncludeCompleted: true})
	if err != nil {
		t.Fatalf("list all tasks: %v", err)
	}
	if len(all) != 4 || all[3].ID != tDone.ID {
		t.Fatalf("expected done task last, got %+v", all)
	}

	// Search matches title and notes.
	found, err := s.ListTasks(model.TaskFilter{Search: "important"})
	if err != nil {
		t.Fatalf("search tasks: %v", err)
	}
	if len(found) != 1 || found[0].ID != tUrgent.ID {
		t.Fatalf("expected search hit tUrgent, got %+v", found)
	}

	// Toggle done sets completed_at, toggling again reopens.
	completed, err := s.ToggleTaskDone(tUrgent.ID)
	if err != nil {
		t.Fatalf("toggle done: %v", err)
	}
	if completed.Status != model.StatusDone || completed.CompletedAt == nil {
		t.Fatalf("expected done with completed_at, got %+v", completed)
	}
	reopened, err := s.ToggleTaskDone(tUrgent.ID)
	if err != nil {
		t.Fatalf("toggle reopen: %v", err)
	}
	if reopened.Status != model.StatusTodo || reopened.CompletedAt != nil {
		t.Fatalf("expected reopened todo with nil completed_at, got %+v", reopened)
	}
}

func TestHistoryByDayAndStreak(t *testing.T) {
	s := openTestStore(t)

	day1 := time.Date(2026, 11, 29, 9, 0, 0, 0, time.Local)
	day2 := time.Date(2026, 11, 30, 11, 0, 0, 0, time.Local)
	day3 := time.Date(2026, 12, 1, 14, 0, 0, 0, time.Local)

	current := day1
	s.SetClock(func() time.Time { return current })

	work, err := s.CreateWorkspace("Work", "")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}

	// Day 1: create two tasks, complete one.
	t1, _ := s.CreateTask(work.ID, "Write spec", "", model.PriorityHigh, model.StatusTodo)
	current = current.Add(30 * time.Minute)
	_, _ = s.SetTaskStatus(t1.ID, model.StatusInProgress)
	current = current.Add(time.Hour)
	_, _ = s.SetTaskStatus(t1.ID, model.StatusDone)

	t2, _ := s.CreateTask(0, "Refactor parser", "", model.PriorityMedium, model.StatusTodo)

	// Day 2: start and complete t2.
	current = day2
	_, _ = s.SetTaskStatus(t2.ID, model.StatusInProgress)
	current = current.Add(2 * time.Hour)
	_, _ = s.SetTaskStatus(t2.ID, model.StatusDone)

	// Day 3: create and complete t3, plus create and reopen a task on Day 3.
	current = day3
	t3, _ := s.CreateTask(work.ID, "Release v1", "", model.PriorityUrgent, model.StatusTodo)
	current = current.Add(15 * time.Minute)
	_, _ = s.SetTaskStatus(t3.ID, model.StatusDone)

	tReopen, _ := s.CreateTask(work.ID, "Accidental done", "", model.PriorityLow, model.StatusTodo)
	current = current.Add(5 * time.Minute)
	_, _ = s.SetTaskStatus(tReopen.ID, model.StatusDone)
	current = current.Add(5 * time.Minute)
	_, _ = s.ToggleTaskDone(tReopen.ID) // reopen — should no longer count as done!

	// Day 1 shows t1 completed.
	h1, err := s.GetDayHistory("2026-11-29", 0, true)
	if err != nil {
		t.Fatalf("day1 history: %v", err)
	}
	if h1.CompletedCount != 1 || len(h1.Items) != 1 || h1.Items[0].Task.ID != t1.ID {
		t.Fatalf("expected t1 completed on day1, got %+v", h1)
	}

	// Day 3 completed history includes only t3 (tReopen was reopened!).
	h3, err := s.GetDayHistory("2026-12-01", 0, true)
	if err != nil {
		t.Fatalf("day3 history: %v", err)
	}
	if h3.CompletedCount != 1 || len(h3.Items) != 1 || h3.Items[0].Task.ID != t3.ID {
		t.Fatalf("expected only t3 completed on day3 after reopening tReopen, got %+v", h3)
	}

	// Day 3 all activity still includes tReopen, with CompletedOn == false.
	h3All, err := s.GetDayHistory("2026-12-01", 0, false)
	if err != nil {
		t.Fatalf("day3 all history: %v", err)
	}
	if len(h3All.Items) != 2 {
		t.Fatalf("expected 2 activity items on day3, got %+v", h3All)
	}
	for _, it := range h3All.Items {
		if it.Task.ID == tReopen.ID && it.CompletedOn {
			t.Fatalf("expected reopened task to have CompletedOn=false")
		}
	}

	// Day 1 all activity includes both t1 and t2 (t2 was created on Day 1).
	h1All, err := s.GetDayHistory("2026-11-29", 0, false)
	if err != nil {
		t.Fatalf("day1 all history: %v", err)
	}
	if len(h1All.Items) != 2 || h1All.CreatedCount != 2 {
		t.Fatalf("expected 2 items created on day1, got %+v", h1All)
	}

	// Workspace filtering on Day 2 (t2 is in Inbox, not Work).
	h2Work, err := s.GetDayHistory("2026-11-30", work.ID, true)
	if err != nil {
		t.Fatalf("day2 work history: %v", err)
	}
	if len(h2Work.Items) != 0 {
		t.Fatalf("expected 0 Work completions on day2, got %+v", h2Work)
	}

	// Day counts across the 3-day range.
	counts, err := s.GetDayCounts("2026-11-29", "2026-12-01", 0)
	if err != nil {
		t.Fatalf("day counts: %v", err)
	}
	if counts["2026-11-29"].CompletedCount != 1 || counts["2026-11-30"].CompletedCount != 1 || counts["2026-12-01"].CompletedCount != 1 {
		t.Fatalf("unexpected day counts: %+v", counts)
	}

	// Adjacent active date jumping (for Work workspace: Day 1 and Day 3 only, skips Day 2!).
	prevWork, err := s.FindAdjacentActiveDate("2026-12-01", work.ID, true, false)
	if err != nil {
		t.Fatalf("find prev active date: %v", err)
	}
	if prevWork != "2026-11-29" {
		t.Fatalf("expected 2026-11-29, got %s", prevWork)
	}

	// Stats & streak = 3 consecutive days!
	stats, err := s.GetStats("2026-12-01")
	if err != nil {
		t.Fatalf("get stats: %v", err)
	}
	if stats.DoneToday != 1 || stats.StreakDays != 3 {
		t.Fatalf("expected DoneToday=1 StreakDays=3, got %+v", stats)
	}
}

func TestMigrateLegacySchema(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")

	// Seed a database with the legacy Rust prototype schema (no color/sort_order, event_kind).
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	_, err = raw.Exec(`
		CREATE TABLE workspaces (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE COLLATE NOCASE,
			created_at TEXT NOT NULL
		);
		CREATE TABLE tasks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			workspace_id INTEGER NOT NULL REFERENCES workspaces(id),
			title TEXT NOT NULL,
			notes TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'todo',
			priority INTEGER NOT NULL DEFAULT 3,
			created_at TEXT NOT NULL,
			started_at TEXT,
			completed_at TEXT,
			completed_date TEXT,
			updated_at TEXT NOT NULL
		);
		CREATE TABLE task_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			event_kind TEXT NOT NULL,
			old_value TEXT,
			new_value TEXT,
			occurred_at TEXT NOT NULL,
			local_date TEXT NOT NULL
		);
		INSERT INTO workspaces (name, created_at) VALUES ('Inbox', '2026-12-01T10:00:00Z');
		INSERT INTO workspaces (name, created_at) VALUES ('Work', '2026-12-01T10:00:00Z');
		INSERT INTO tasks (workspace_id, title, notes, status, priority, created_at, completed_at, completed_date, updated_at)
		VALUES (2, 'Legacy task', 'kept intact', 'done', 1, '2026-12-01T10:00:00Z', '2026-12-01T11:00:00Z', '2026-12-01', '2026-12-01T11:00:00Z');
		INSERT INTO task_events (task_id, event_kind, old_value, new_value, occurred_at, local_date)
		VALUES (1, 'completed', 'in_progress', 'done', '2026-12-01T11:00:00Z', '2026-12-01');
	`)
	if err != nil {
		t.Fatalf("seed legacy schema: %v", err)
	}
	_ = raw.Close()

	// Opening with store.Open should migrate seamlessly and preserve all data.
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open on legacy db failed: %v", err)
	}
	defer s.Close()

	ws, err := s.ListWorkspaces()
	if err != nil || len(ws) != 2 || ws[1].Color == "" {
		t.Fatalf("expected 2 migrated workspaces with color, got %+v (err=%v)", ws, err)
	}

	hist, err := s.GetDayHistory("2026-12-01", 0, true)
	if err != nil || hist.CompletedCount != 1 || len(hist.Items) != 1 || hist.Items[0].Task.Title != "Legacy task" {
		t.Fatalf("expected migrated day history, got %+v (err=%v)", hist, err)
	}
}

func TestTimerPersistsAndLogsFocusTime(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })

	task, err := s.CreateTask(0, "Write report", "", model.PriorityHigh, model.StatusTodo)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}

	// Starting a timer moves the task to In Progress.
	if _, err := s.StartTimer(task.ID, model.TimerPomodoro, model.PomodoroConfig{Focus: 25 * time.Minute, ShortBreak: 5 * time.Minute}); err != nil {
		t.Fatalf("start timer: %v", err)
	}
	got, _ := s.GetTask(task.ID)
	if got.Status != model.StatusInProgress {
		t.Fatalf("expected In Progress after starting timer, got %s", got.Status)
	}

	// Nobody looks for an hour: reading the timer catches up and logs exactly one focus session.
	now = now.Add(time.Hour)
	tm, err := s.GetTimer()
	if err != nil || tm == nil {
		t.Fatalf("get timer: %v %+v", err, tm)
	}
	if !tm.Waiting() || tm.Pomodoros != 1 {
		t.Fatalf("expected waiting after one pomodoro, got %+v", tm)
	}
	got, _ = s.GetTask(task.ID)
	if got.Tracked() != 25*time.Minute {
		t.Fatalf("expected 25m tracked, got %v", got.Tracked())
	}
	// Re-reading is idempotent.
	if _, err := s.GetTimer(); err != nil {
		t.Fatalf("get timer: %v", err)
	}
	got, _ = s.GetTask(task.ID)
	if got.Tracked() != 25*time.Minute {
		t.Fatalf("re-read double-logged time: %v", got.Tracked())
	}

	// Resume, work 10m, pause, sit 30m, stop: only the 10m counts.
	if _, err := s.ResumeTimer(); err != nil {
		t.Fatalf("resume: %v", err)
	}
	now = now.Add(10 * time.Minute)
	if _, err := s.PauseTimer(); err != nil {
		t.Fatalf("pause: %v", err)
	}
	now = now.Add(30 * time.Minute)
	stopped, err := s.StopTimer()
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	if session, _ := s.TrackedSince(task.ID, stopped.StartedAt); session != 35*time.Minute {
		t.Fatalf("session tracked = %v, want 35m", session)
	}
	if tm, _ := s.GetTimer(); tm != nil {
		t.Fatalf("expected no timer after stop, got %+v", tm)
	}
	if _, err := s.StopTimer(); !errors.Is(err, ErrNoTimer) {
		t.Fatalf("expected ErrNoTimer, got %v", err)
	}

	today := now.Format("2006-01-02")
	hist, err := s.GetDayHistory(today, 0, false)
	if err != nil {
		t.Fatalf("day history: %v", err)
	}
	if hist.TrackedSeconds != int64((35 * time.Minute).Seconds()) {
		t.Fatalf("day focused seconds = %d", hist.TrackedSeconds)
	}
}

func TestTimerSwitchCompleteAndDelete(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })

	a, _ := s.CreateTask(0, "Task A", "", model.PriorityMedium, model.StatusTodo)
	b, _ := s.CreateTask(0, "Task B", "", model.PriorityMedium, model.StatusTodo)

	if _, err := s.StartTimer(a.ID, model.TimerStopwatch, model.PomodoroConfig{}); err != nil {
		t.Fatalf("start A: %v", err)
	}
	now = now.Add(15 * time.Minute)
	// Switching to B logs A's time.
	if _, err := s.StartTimer(b.ID, model.TimerStopwatch, model.PomodoroConfig{}); err != nil {
		t.Fatalf("start B: %v", err)
	}
	if got, _ := s.GetTask(a.ID); got.Tracked() != 15*time.Minute {
		t.Fatalf("A tracked = %v, want 15m", got.Tracked())
	}

	// Completing B stops its timer and logs its time.
	now = now.Add(20 * time.Minute)
	if _, err := s.SetTaskStatus(b.ID, model.StatusDone); err != nil {
		t.Fatalf("done B: %v", err)
	}
	if tm, _ := s.GetTimer(); tm != nil {
		t.Fatalf("expected timer stopped when task completed, got %+v", tm)
	}
	if got, _ := s.GetTask(b.ID); got.Tracked() != 20*time.Minute {
		t.Fatalf("B tracked = %v, want 20m", got.Tracked())
	}

	// Deleting a timed task stops its timer.
	if _, err := s.StartTimer(a.ID, model.TimerStopwatch, model.PomodoroConfig{}); err != nil {
		t.Fatalf("restart A: %v", err)
	}
	if err := s.DeleteTask(a.ID); err != nil {
		t.Fatalf("delete A: %v", err)
	}
	if tm, err := s.GetTimer(); err != nil || tm != nil {
		t.Fatalf("expected timer gone with its task, got %+v (%v)", tm, err)
	}
}

func TestDeleteRestoreAndPurge(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })
	today := localDateOf(now)

	task, _ := s.CreateTask(0, "Doomed", "", model.PriorityMedium, model.StatusTodo)
	if _, err := s.StartTimer(task.ID, model.TimerStopwatch, model.PomodoroConfig{}); err != nil {
		t.Fatalf("start: %v", err)
	}
	now = now.Add(15 * time.Minute)
	if _, err := s.SetTaskStatus(task.ID, model.StatusDone); err != nil {
		t.Fatalf("done: %v", err)
	}

	if err := s.DeleteTask(task.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := s.DeleteTask(task.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete err = %v, want ErrNotFound", err)
	}
	if _, err := s.GetTask(task.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetTask after delete err = %v, want ErrNotFound", err)
	}
	if tasks, _ := s.ListTasks(model.TaskFilter{IncludeCompleted: true}); len(tasks) != 0 {
		t.Fatalf("expected deleted task hidden from lists, got %+v", tasks)
	}
	if st, _ := s.GetStats(today); st.TotalDone != 0 || st.DoneToday != 0 {
		t.Fatalf("expected deleted task out of stats, got %+v", st)
	}
	if h, _ := s.GetDayHistory(today, 0, false); len(h.Items) != 0 {
		t.Fatalf("expected deleted task out of history, got %+v", h.Items)
	}
	if secs, _ := s.TrackedOnDate(today, 0); secs != 0 {
		t.Fatalf("expected deleted task's time out of daily total, got %ds", secs)
	}
	if ws, _ := s.ListWorkspaces(); ws[0].DoneCount != 0 {
		t.Fatalf("expected deleted task out of workspace counts, got %+v", ws[0])
	}

	restored, err := s.RestoreTask(task.ID)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if restored.Status != model.StatusDone || restored.Tracked() != 15*time.Minute {
		t.Fatalf("expected status and tracked time intact, got %s / %v", restored.Status, restored.Tracked())
	}
	if h, _ := s.GetDayHistory(today, 0, false); len(h.Items) != 1 {
		t.Fatalf("expected restored task back in history, got %+v", h.Items)
	}
	if _, err := s.RestoreTask(task.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("restoring an active task err = %v, want ErrNotFound", err)
	}

	// Purging only removes tasks deleted before the cutoff.
	if err := s.DeleteTask(task.ID); err != nil {
		t.Fatalf("delete again: %v", err)
	}
	if err := s.purgeDeletedTasks(now.Add(-time.Minute)); err != nil {
		t.Fatalf("purge: %v", err)
	}
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE id = ?`, task.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("expected recently deleted task kept, got %d rows", n)
	}
	if err := s.purgeDeletedTasks(now.Add(DeletedTaskRetention + time.Minute)); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if _, err := s.RestoreTask(task.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("restore after purge err = %v, want ErrNotFound", err)
	}
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM time_entries WHERE task_id = ?`, task.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("expected purge to drop logged time, got %d entries", n)
	}
}

func TestDiscardTimerDropsOnlyThisSession(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })
	task, _ := s.CreateTask(0, "Focus", "", model.PriorityMedium, model.StatusTodo)

	// An earlier session that was kept.
	if _, err := s.StartTimer(task.ID, model.TimerStopwatch, model.PomodoroConfig{}); err != nil {
		t.Fatalf("start: %v", err)
	}
	now = now.Add(10 * time.Minute)
	if _, err := s.StopTimer(); err != nil {
		t.Fatalf("stop: %v", err)
	}

	// A pomodoro that logs one session, then is resumed and discarded mid-focus.
	now = now.Add(time.Minute)
	if _, err := s.StartTimer(task.ID, model.TimerPomodoro, model.PomodoroConfig{Focus: 25 * time.Minute, ShortBreak: 5 * time.Minute}); err != nil {
		t.Fatalf("start pomo: %v", err)
	}
	now = now.Add(time.Hour)
	if _, err := s.ResumeTimer(); err != nil {
		t.Fatalf("resume: %v", err)
	}
	now = now.Add(7 * time.Minute)
	tm, discarded, err := s.DiscardTimer()
	if err != nil {
		t.Fatalf("discard: %v", err)
	}
	if discarded != 32*time.Minute {
		t.Fatalf("discarded = %v, want 32m", discarded)
	}
	if tm.TaskTracked != 10*time.Minute {
		t.Fatalf("returned task tracked = %v, want 10m", tm.TaskTracked)
	}
	if got, _ := s.GetTask(task.ID); got.Tracked() != 10*time.Minute {
		t.Fatalf("tracked after discard = %v, want 10m", got.Tracked())
	}
	if hist, _ := s.GetDayHistory(now.Format("2006-01-02"), 0, false); hist.TrackedSeconds != 600 {
		t.Fatalf("day focused seconds = %d, want 600", hist.TrackedSeconds)
	}
	if tm, _ := s.GetTimer(); tm != nil {
		t.Fatalf("expected no timer after discard, got %+v", tm)
	}
	if _, _, err := s.DiscardTimer(); !errors.Is(err, ErrNoTimer) {
		t.Fatalf("expected ErrNoTimer, got %v", err)
	}
}

func TestPomodoroConfigRoundTrip(t *testing.T) {
	s := openTestStore(t)
	cfg, err := s.PomodoroConfig()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if cfg != model.DefaultPomodoroConfig() {
		t.Fatalf("expected defaults, got %+v", cfg)
	}
	want := model.PomodoroConfig{Focus: 50 * time.Minute, ShortBreak: 10 * time.Minute, LongBreak: 30 * time.Minute, LongEvery: 3}
	if err := s.SetPomodoroConfig(want); err != nil {
		t.Fatalf("set config: %v", err)
	}
	if got, _ := s.PomodoroConfig(); got != want {
		t.Fatalf("config = %+v, want %+v", got, want)
	}
}
