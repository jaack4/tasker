package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jaack4/tasker/internal/model"
)

const (
	DefaultWorkspaceName  = "Inbox"
	DefaultWorkspaceColor = "#60A5FA"
)

var (
	ErrNotFound = errors.New("not found")
)

// Store manages SQLite persistence for workspaces, tasks, and historical events.
type Store struct {
	db    *sql.DB
	nowFn func() time.Time
}

// Open opens (or creates) the SQLite database at path and runs migrations.
func Open(path string) (*Store, error) {
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create db directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Single connection prevents SQLITE_BUSY under concurrent TUI ticks / commands.
	db.SetMaxOpenConns(1)

	s := &Store{
		db:    db,
		nowFn: time.Now,
	}

	if err := s.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

// SetClock overrides the clock used for timestamps (intended for tests).
func (s *Store) SetClock(fn func() time.Time) {
	if fn == nil {
		s.nowFn = time.Now
		return
	}
	s.nowFn = fn
}

func (s *Store) now() time.Time {
	return s.nowFn()
}

func formatTS(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTS(raw string) time.Time {
	if raw == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	return time.Time{}
}

func localDateOf(t time.Time) string {
	return t.Local().Format("2006-01-02")
}

func (s *Store) init() error {
	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA journal_mode = WAL;",
		"PRAGMA busy_timeout = 5000;",
	}
	for _, p := range pragmas {
		if _, err := s.db.Exec(p); err != nil {
			return fmt.Errorf("exec pragma %q: %w", p, err)
		}
	}

	schemaTables := `
CREATE TABLE IF NOT EXISTS workspaces (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE COLLATE NOCASE,
	color TEXT NOT NULL DEFAULT '',
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tasks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE RESTRICT,
	title TEXT NOT NULL,
	notes TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'todo',
	priority INTEGER NOT NULL DEFAULT 3,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	started_at TEXT,
	completed_at TEXT,
	completed_date TEXT,
	deleted_at TEXT
);

CREATE TABLE IF NOT EXISTS task_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
	event_type TEXT NOT NULL,
	from_value TEXT NOT NULL DEFAULT '',
	to_value TEXT NOT NULL DEFAULT '',
	occurred_at TEXT NOT NULL,
	local_date TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS time_entries (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
	mode TEXT NOT NULL,
	started_at TEXT NOT NULL,
	ended_at TEXT NOT NULL,
	seconds INTEGER NOT NULL,
	local_date TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS active_timer (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
	mode TEXT NOT NULL,
	phase TEXT NOT NULL,
	running INTEGER NOT NULL,
	started_at TEXT NOT NULL,
	segment_start TEXT NOT NULL,
	accumulated_ms INTEGER NOT NULL DEFAULT 0,
	pomodoros INTEGER NOT NULL DEFAULT 0,
	focus_sec INTEGER NOT NULL,
	short_break_sec INTEGER NOT NULL,
	long_break_sec INTEGER NOT NULL,
	long_every INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS notes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE RESTRICT,
	body TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	deleted_at TEXT
);
`
	if _, err := s.db.Exec(schemaTables); err != nil {
		return fmt.Errorf("init schema: %w", err)
	}

	if err := s.migrateLegacySchema(); err != nil {
		return fmt.Errorf("migrate legacy schema: %w", err)
	}

	schemaIndexes := `
CREATE INDEX IF NOT EXISTS idx_tasks_workspace ON tasks(workspace_id);
CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status);
CREATE INDEX IF NOT EXISTS idx_tasks_completed_date ON tasks(completed_date);
CREATE INDEX IF NOT EXISTS idx_events_local_date ON task_events(local_date);
CREATE INDEX IF NOT EXISTS idx_events_task_id ON task_events(task_id);
CREATE INDEX IF NOT EXISTS idx_events_date_type ON task_events(local_date, event_type);
CREATE INDEX IF NOT EXISTS idx_time_entries_task ON time_entries(task_id);
CREATE INDEX IF NOT EXISTS idx_time_entries_date ON time_entries(local_date);
CREATE INDEX IF NOT EXISTS idx_notes_workspace ON notes(workspace_id);
`
	if _, err := s.db.Exec(schemaIndexes); err != nil {
		return fmt.Errorf("init indexes: %w", err)
	}

	if err := s.purgeDeletedTasks(s.now().Add(-DeletedTaskRetention)); err != nil {
		return fmt.Errorf("purge deleted tasks: %w", err)
	}
	if err := s.purgeDeletedNotes(s.now().Add(-DeletedTaskRetention)); err != nil {
		return fmt.Errorf("purge deleted notes: %w", err)
	}

	// Ensure default Inbox workspace exists.
	var inboxID int64
	err := s.db.QueryRow(`SELECT id FROM workspaces WHERE name = ? COLLATE NOCASE`, DefaultWorkspaceName).Scan(&inboxID)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = s.db.Exec(
			`INSERT INTO workspaces (name, color, sort_order, created_at) VALUES (?, ?, 0, ?)`,
			DefaultWorkspaceName, DefaultWorkspaceColor, formatTS(s.now()),
		)
		if err != nil {
			return fmt.Errorf("seed default workspace: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("check default workspace: %w", err)
	}

	return nil
}

func (s *Store) tableColumns(table string) (map[string]bool, error) {
	rows, err := s.db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[strings.ToLower(name)] = true
	}
	return cols, rows.Err()
}

// migrateLegacySchema seamlessly upgrades databases created by earlier prototypes.
func (s *Store) migrateLegacySchema() error {
	// 1. Ensure workspaces has color & sort_order columns.
	wsCols, err := s.tableColumns("workspaces")
	if err != nil {
		return err
	}
	if !wsCols["color"] {
		if _, err := s.db.Exec(`ALTER TABLE workspaces ADD COLUMN color TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
		rows, err := s.db.Query(`SELECT id, name FROM workspaces WHERE color = ''`)
		if err == nil {
			type wsRow struct {
				id   int64
				name string
			}
			var updates []wsRow
			for rows.Next() {
				var r wsRow
				if scanErr := rows.Scan(&r.id, &r.name); scanErr == nil {
					updates = append(updates, r)
				}
			}
			_ = rows.Close()
			for _, u := range updates {
				c := pickDefaultWorkspaceColor(u.name)
				if strings.EqualFold(u.name, DefaultWorkspaceName) {
					c = DefaultWorkspaceColor
				}
				_, _ = s.db.Exec(`UPDATE workspaces SET color = ? WHERE id = ?`, c, u.id)
			}
		}
	}
	if !wsCols["sort_order"] {
		if _, err := s.db.Exec(`ALTER TABLE workspaces ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}

	// 2. Migrate legacy task_events (event_kind/old_value/new_value -> event_type/from_value/to_value).
	evCols, err := s.tableColumns("task_events")
	if err != nil {
		return err
	}
	if !evCols["event_type"] && evCols["event_kind"] {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()

		_, err = tx.Exec(`
CREATE TABLE task_events_migrated (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
	event_type TEXT NOT NULL,
	from_value TEXT NOT NULL DEFAULT '',
	to_value TEXT NOT NULL DEFAULT '',
	occurred_at TEXT NOT NULL,
	local_date TEXT NOT NULL
);
INSERT INTO task_events_migrated (id, task_id, event_type, from_value, to_value, occurred_at, local_date)
SELECT id, task_id, event_kind, COALESCE(old_value, ''), COALESCE(new_value, ''), occurred_at, local_date
FROM task_events;
DROP TABLE task_events;
ALTER TABLE task_events_migrated RENAME TO task_events;
`)
		if err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}

	// 3. Ensure tasks has completed_date and backfill existing done tasks.
	taskCols, err := s.tableColumns("tasks")
	if err != nil {
		return err
	}
	if !taskCols["completed_date"] {
		if _, err := s.db.Exec(`ALTER TABLE tasks ADD COLUMN completed_date TEXT`); err != nil {
			return err
		}
	}
	// 4. Ensure tasks has deleted_at (soft delete, so deletions can be undone).
	if !taskCols["deleted_at"] {
		if _, err := s.db.Exec(`ALTER TABLE tasks ADD COLUMN deleted_at TEXT`); err != nil {
			return err
		}
	}
	rows, err := s.db.Query(`SELECT id, completed_at FROM tasks WHERE status = 'done' AND completed_at IS NOT NULL AND (completed_date IS NULL OR completed_date = '')`)
	if err == nil {
		type doneRow struct {
			id          int64
			completedAt string
		}
		var toBackfill []doneRow
		for rows.Next() {
			var r doneRow
			if scanErr := rows.Scan(&r.id, &r.completedAt); scanErr == nil {
				toBackfill = append(toBackfill, r)
			}
		}
		_ = rows.Close()
		for _, r := range toBackfill {
			if ts := parseTS(r.completedAt); !ts.IsZero() {
				_, _ = s.db.Exec(`UPDATE tasks SET completed_date = ? WHERE id = ?`, localDateOf(ts), r.id)
			}
		}
	}
	// Ensure reopened / non-done tasks never carry a stale completed_date.
	_, _ = s.db.Exec(`UPDATE tasks SET completed_date = NULL WHERE status != 'done' AND completed_date IS NOT NULL`)

	return nil
}

// --- Settings ---

func (s *Store) GetSetting(key string) (string, error) {
	var val string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get setting %q: %w", key, err)
	}
	return val, nil
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	if err != nil {
		return fmt.Errorf("set setting %q: %w", key, err)
	}
	return nil
}

// --- Workspaces ---

func (s *Store) InboxID() (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM workspaces WHERE name = ? COLLATE NOCASE`, DefaultWorkspaceName).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("find inbox: %w", err)
	}
	return id, nil
}

func (s *Store) ListWorkspaces() ([]model.Workspace, error) {
	rows, err := s.db.Query(`
		SELECT
			w.id,
			w.name,
			w.color,
			w.sort_order,
			w.created_at,
			COALESCE(SUM(CASE WHEN t.status IN ('todo', 'in_progress', 'blocked') THEN 1 ELSE 0 END), 0) AS active_count,
			COALESCE(SUM(CASE WHEN t.status = 'done' THEN 1 ELSE 0 END), 0) AS done_count,
			(SELECT COUNT(*) FROM notes n WHERE n.workspace_id = w.id AND n.deleted_at IS NULL) AS note_count
		FROM workspaces w
		LEFT JOIN tasks t ON t.workspace_id = w.id AND t.deleted_at IS NULL
		GROUP BY w.id
		ORDER BY w.sort_order ASC, w.id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	defer rows.Close()

	var result []model.Workspace
	for rows.Next() {
		var w model.Workspace
		var createdRaw string
		if err := rows.Scan(&w.ID, &w.Name, &w.Color, &w.SortOrder, &createdRaw, &w.ActiveCount, &w.DoneCount, &w.NoteCount); err != nil {
			return nil, fmt.Errorf("scan workspace: %w", err)
		}
		w.CreatedAt = parseTS(createdRaw)
		result = append(result, w)
	}
	return result, rows.Err()
}

func (s *Store) GetWorkspaceByID(id int64) (*model.Workspace, error) {
	var w model.Workspace
	var createdRaw string
	err := s.db.QueryRow(`
		SELECT
			w.id, w.name, w.color, w.sort_order, w.created_at,
			COALESCE(SUM(CASE WHEN t.status IN ('todo', 'in_progress', 'blocked') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN t.status = 'done' THEN 1 ELSE 0 END), 0)
		FROM workspaces w
		LEFT JOIN tasks t ON t.workspace_id = w.id AND t.deleted_at IS NULL
		WHERE w.id = ?
		GROUP BY w.id
	`, id).Scan(&w.ID, &w.Name, &w.Color, &w.SortOrder, &createdRaw, &w.ActiveCount, &w.DoneCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get workspace %d: %w", id, err)
	}
	w.CreatedAt = parseTS(createdRaw)
	return &w, nil
}

func (s *Store) GetWorkspaceByName(name string) (*model.Workspace, error) {
	name = strings.TrimSpace(name)
	var w model.Workspace
	var createdRaw string
	err := s.db.QueryRow(`
		SELECT
			w.id, w.name, w.color, w.sort_order, w.created_at,
			COALESCE(SUM(CASE WHEN t.status IN ('todo', 'in_progress', 'blocked') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN t.status = 'done' THEN 1 ELSE 0 END), 0)
		FROM workspaces w
		LEFT JOIN tasks t ON t.workspace_id = w.id AND t.deleted_at IS NULL
		WHERE w.name = ? COLLATE NOCASE
		GROUP BY w.id
	`, name).Scan(&w.ID, &w.Name, &w.Color, &w.SortOrder, &createdRaw, &w.ActiveCount, &w.DoneCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get workspace %q: %w", name, err)
	}
	w.CreatedAt = parseTS(createdRaw)
	return &w, nil
}

func (s *Store) CreateWorkspace(name, color string) (*model.Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("workspace name cannot be empty")
	}
	if strings.EqualFold(name, "all") {
		return nil, errors.New(`"All" is a reserved view name`)
	}
	if color == "" {
		color = pickDefaultWorkspaceColor(name)
	}

	var maxOrder int
	_ = s.db.QueryRow(`SELECT COALESCE(MAX(sort_order), 0) FROM workspaces`).Scan(&maxOrder)

	res, err := s.db.Exec(
		`INSERT INTO workspaces (name, color, sort_order, created_at) VALUES (?, ?, ?, ?)`,
		name, color, maxOrder+1, formatTS(s.now()),
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, fmt.Errorf("workspace %q already exists", name)
		}
		return nil, fmt.Errorf("create workspace: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetWorkspaceByID(id)
}

func (s *Store) RenameWorkspace(id int64, newName, newColor string) (*model.Workspace, error) {
	ws, err := s.GetWorkspaceByID(id)
	if err != nil {
		return nil, err
	}
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return nil, errors.New("workspace name cannot be empty")
	}
	if strings.EqualFold(ws.Name, DefaultWorkspaceName) && !strings.EqualFold(newName, DefaultWorkspaceName) {
		return nil, errors.New("the default Inbox workspace cannot be renamed")
	}
	if strings.EqualFold(newName, "all") {
		return nil, errors.New(`"All" is a reserved view name`)
	}
	if newColor == "" {
		newColor = ws.Color
	}

	_, err = s.db.Exec(`UPDATE workspaces SET name = ?, color = ? WHERE id = ?`, newName, newColor, id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, fmt.Errorf("workspace %q already exists", newName)
		}
		return nil, fmt.Errorf("rename workspace: %w", err)
	}
	return s.GetWorkspaceByID(id)
}

// DeleteWorkspace deletes a workspace and moves any tasks and notes inside it to Inbox.
func (s *Store) DeleteWorkspace(id int64) error {
	ws, err := s.GetWorkspaceByID(id)
	if err != nil {
		return err
	}
	if strings.EqualFold(ws.Name, DefaultWorkspaceName) {
		return errors.New("the default Inbox workspace cannot be deleted")
	}
	inboxID, err := s.InboxID()
	if err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := s.now()
	nowStr := formatTS(now)
	dateStr := localDateOf(now)

	// Notes (deleted ones too, so they stay restorable) move to Inbox as well.
	if _, err := tx.Exec(`UPDATE notes SET workspace_id = ? WHERE workspace_id = ?`, inboxID, id); err != nil {
		return err
	}

	rows, err := tx.Query(`SELECT id FROM tasks WHERE workspace_id = ?`, id)
	if err != nil {
		return err
	}
	var taskIDs []int64
	for rows.Next() {
		var tid int64
		if err := rows.Scan(&tid); err != nil {
			_ = rows.Close()
			return err
		}
		taskIDs = append(taskIDs, tid)
	}
	_ = rows.Close()

	for _, tid := range taskIDs {
		if _, err := tx.Exec(`UPDATE tasks SET workspace_id = ?, updated_at = ? WHERE id = ?`, inboxID, nowStr, tid); err != nil {
			return err
		}
		if err := recordEventTx(tx, tid, model.EventMoved, ws.Name, DefaultWorkspaceName, nowStr, dateStr); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`DELETE FROM workspaces WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete workspace: %w", err)
	}
	return tx.Commit()
}

var workspacePalette = []string{
	"#A78BFA", // violet
	"#34D399", // emerald
	"#FBBF24", // amber
	"#F472B6", // pink
	"#38BDF8", // sky
	"#FB923C", // orange
	"#2DD4BF", // teal
	"#818CF8", // indigo
}

func WorkspacePalette() []string {
	return workspacePalette
}

func pickDefaultWorkspaceColor(name string) string {
	var sum int
	for _, r := range strings.ToLower(name) {
		sum += int(r)
	}
	return workspacePalette[sum%len(workspacePalette)]
}

// --- Tasks ---

func recordEventTx(tx *sql.Tx, taskID int64, eventType model.EventType, fromVal, toVal, occurredAt, localDate string) error {
	_, err := tx.Exec(
		`INSERT INTO task_events (task_id, event_type, from_value, to_value, occurred_at, local_date) VALUES (?, ?, ?, ?, ?, ?)`,
		taskID, string(eventType), fromVal, toVal, occurredAt, localDate,
	)
	return err
}

func (s *Store) CreateTask(workspaceID int64, title, notes string, priority model.Priority, status model.Status) (*model.Task, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("task title cannot be empty")
	}
	if workspaceID == 0 {
		var err error
		workspaceID, err = s.InboxID()
		if err != nil {
			return nil, err
		}
	}
	if priority < model.PriorityUrgent || priority > model.PriorityLow {
		priority = model.PriorityMedium
	}
	if status == "" {
		status = model.StatusTodo
	}

	now := s.now()
	nowStr := formatTS(now)
	dateStr := localDateOf(now)

	var startedAt, completedAt, completedDate sql.NullString
	if status == model.StatusInProgress {
		startedAt = sql.NullString{String: nowStr, Valid: true}
	}
	if status == model.StatusDone {
		completedAt = sql.NullString{String: nowStr, Valid: true}
		completedDate = sql.NullString{String: dateStr, Valid: true}
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(`
		INSERT INTO tasks (workspace_id, title, notes, status, priority, created_at, updated_at, started_at, completed_at, completed_date)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, workspaceID, title, notes, string(status), int(priority), nowStr, nowStr, startedAt, completedAt, completedDate)
	if err != nil {
		return nil, fmt.Errorf("insert task: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	if err := recordEventTx(tx, id, model.EventCreated, "", string(status), nowStr, dateStr); err != nil {
		return nil, err
	}
	if status == model.StatusInProgress {
		if err := recordEventTx(tx, id, model.EventStarted, "", string(status), nowStr, dateStr); err != nil {
			return nil, err
		}
	}
	if status == model.StatusDone {
		if err := recordEventTx(tx, id, model.EventCompleted, "", string(status), nowStr, dateStr); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetTask(id)
}

func scanTask(scanner interface{ Scan(...any) error }) (model.Task, error) {
	var t model.Task
	var statusRaw string
	var prioRaw int
	var createdRaw, updatedRaw string
	var startedRaw, completedRaw sql.NullString

	err := scanner.Scan(
		&t.ID,
		&t.WorkspaceID,
		&t.WorkspaceName,
		&t.WorkspaceColor,
		&t.Title,
		&t.Notes,
		&statusRaw,
		&prioRaw,
		&createdRaw,
		&updatedRaw,
		&startedRaw,
		&completedRaw,
		&t.TrackedSeconds,
	)
	if err != nil {
		return model.Task{}, err
	}
	t.Status = model.Status(statusRaw)
	t.Priority = model.Priority(prioRaw)
	t.CreatedAt = parseTS(createdRaw)
	t.UpdatedAt = parseTS(updatedRaw)
	if startedRaw.Valid && startedRaw.String != "" {
		ts := parseTS(startedRaw.String)
		t.StartedAt = &ts
	}
	if completedRaw.Valid && completedRaw.String != "" {
		ts := parseTS(completedRaw.String)
		t.CompletedAt = &ts
	}
	return t, nil
}

// trackedSecondsSQL sums logged timer time for the task aliased as t.
const trackedSecondsSQL = `(SELECT COALESCE(SUM(te.seconds), 0) FROM time_entries te WHERE te.task_id = t.id)`

const taskSelectSQL = `
SELECT
	t.id,
	t.workspace_id,
	w.name,
	w.color,
	t.title,
	t.notes,
	t.status,
	t.priority,
	t.created_at,
	t.updated_at,
	t.started_at,
	t.completed_at,
	` + trackedSecondsSQL + `
FROM tasks t
JOIN workspaces w ON w.id = t.workspace_id
WHERE t.deleted_at IS NULL
`

func (s *Store) GetTask(id int64) (*model.Task, error) {
	row := s.db.QueryRow(taskSelectSQL+` AND t.id = ?`, id)
	t, err := scanTask(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get task %d: %w", id, err)
	}
	return &t, nil
}

func (s *Store) ListTasks(filter model.TaskFilter) ([]model.Task, error) {
	var conds []string
	var args []any

	if filter.WorkspaceID > 0 {
		conds = append(conds, "t.workspace_id = ?")
		args = append(args, filter.WorkspaceID)
	}

	if len(filter.Statuses) > 0 {
		placeholders := make([]string, len(filter.Statuses))
		for i, st := range filter.Statuses {
			placeholders[i] = "?"
			args = append(args, string(st))
		}
		conds = append(conds, fmt.Sprintf("t.status IN (%s)", strings.Join(placeholders, ",")))
	} else if !filter.IncludeCompleted {
		conds = append(conds, "t.status IN ('todo', 'in_progress', 'blocked')")
	}

	if filter.Priority > 0 {
		conds = append(conds, "t.priority = ?")
		args = append(args, int(filter.Priority))
	}

	if q := strings.TrimSpace(filter.Search); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		conds = append(conds, "(LOWER(t.title) LIKE ? OR LOWER(t.notes) LIKE ? OR LOWER(w.name) LIKE ?)")
		args = append(args, like, like, like)
	}

	query := taskSelectSQL
	for _, c := range conds {
		query += " AND " + c
	}

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer rows.Close()

	var tasks []model.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sort.Slice(tasks, func(i, j int) bool {
		a, b := tasks[i], tasks[j]
		if a.Status.SortOrder() != b.Status.SortOrder() {
			return a.Status.SortOrder() < b.Status.SortOrder()
		}
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if !a.UpdatedAt.Equal(b.UpdatedAt) {
			return a.UpdatedAt.After(b.UpdatedAt)
		}
		return a.ID > b.ID
	})

	return tasks, nil
}

func (s *Store) UpdateTask(id int64, title, notes string, workspaceID int64, priority model.Priority, status model.Status) (*model.Task, error) {
	existing, err := s.GetTask(id)
	if err != nil {
		return nil, err
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("task title cannot be empty")
	}
	if workspaceID == 0 {
		workspaceID = existing.WorkspaceID
	}
	if priority < model.PriorityUrgent || priority > model.PriorityLow {
		priority = existing.Priority
	}
	if status == "" {
		status = existing.Status
	}

	// A finished task should not keep accruing time: stop its timer (logging the
	// final stretch) before opening the transaction, since the store uses a single connection.
	if status != existing.Status && (status == model.StatusDone || status == model.StatusCancelled) {
		if err := s.stopTimerForTask(id); err != nil {
			return nil, err
		}
	}

	var newWorkspaceName string
	if workspaceID != existing.WorkspaceID {
		ws, err := s.GetWorkspaceByID(workspaceID)
		if err != nil {
			return nil, fmt.Errorf("target workspace: %w", err)
		}
		newWorkspaceName = ws.Name
	}

	now := s.now()
	nowStr := formatTS(now)
	dateStr := localDateOf(now)

	startedAt := nullableTS(existing.StartedAt)
	completedAt := nullableTS(existing.CompletedAt)
	var completedDate sql.NullString
	if existing.Status == model.StatusDone && existing.CompletedAt != nil && !existing.CompletedAt.IsZero() {
		completedDate = sql.NullString{String: localDateOf(*existing.CompletedAt), Valid: true}
	}

	if status != existing.Status {
		if status == model.StatusInProgress && !startedAt.Valid {
			startedAt = sql.NullString{String: nowStr, Valid: true}
		}
		if status == model.StatusDone {
			completedAt = sql.NullString{String: nowStr, Valid: true}
			completedDate = sql.NullString{String: dateStr, Valid: true}
		} else if existing.Status == model.StatusDone {
			completedAt = sql.NullString{Valid: false}
			completedDate = sql.NullString{Valid: false}
		}
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.Exec(`
		UPDATE tasks
		SET workspace_id = ?, title = ?, notes = ?, status = ?, priority = ?, updated_at = ?, started_at = ?, completed_at = ?, completed_date = ?
		WHERE id = ?
	`, workspaceID, title, notes, string(status), int(priority), nowStr, startedAt, completedAt, completedDate, id)
	if err != nil {
		return nil, fmt.Errorf("update task: %w", err)
	}

	if title != existing.Title || notes != existing.Notes {
		if err := recordEventTx(tx, id, model.EventEdited, existing.Title, title, nowStr, dateStr); err != nil {
			return nil, err
		}
	}
	if workspaceID != existing.WorkspaceID {
		if err := recordEventTx(tx, id, model.EventMoved, existing.WorkspaceName, newWorkspaceName, nowStr, dateStr); err != nil {
			return nil, err
		}
	}
	if priority != existing.Priority {
		if err := recordEventTx(tx, id, model.EventPriorityChanged, existing.Priority.Short(), priority.Short(), nowStr, dateStr); err != nil {
			return nil, err
		}
	}
	if status != existing.Status {
		evType := classifyStatusTransition(existing.Status, status)
		if err := recordEventTx(tx, id, evType, string(existing.Status), string(status), nowStr, dateStr); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetTask(id)
}

func (s *Store) SetTaskStatus(id int64, newStatus model.Status) (*model.Task, error) {
	existing, err := s.GetTask(id)
	if err != nil {
		return nil, err
	}
	return s.UpdateTask(id, existing.Title, existing.Notes, existing.WorkspaceID, existing.Priority, newStatus)
}

func (s *Store) ToggleTaskDone(id int64) (*model.Task, error) {
	existing, err := s.GetTask(id)
	if err != nil {
		return nil, err
	}
	if existing.Status == model.StatusDone {
		return s.SetTaskStatus(id, model.StatusTodo)
	}
	return s.SetTaskStatus(id, model.StatusDone)
}

func (s *Store) SetTaskPriority(id int64, priority model.Priority) (*model.Task, error) {
	existing, err := s.GetTask(id)
	if err != nil {
		return nil, err
	}
	return s.UpdateTask(id, existing.Title, existing.Notes, existing.WorkspaceID, priority, existing.Status)
}

func (s *Store) MoveTask(id int64, workspaceID int64) (*model.Task, error) {
	existing, err := s.GetTask(id)
	if err != nil {
		return nil, err
	}
	return s.UpdateTask(id, existing.Title, existing.Notes, workspaceID, existing.Priority, existing.Status)
}

// DeletedTaskRetention is how long a deleted task can still be restored before
// it (with its events and logged time) is purged for good on a later open.
const DeletedTaskRetention = 7 * 24 * time.Hour

// DeleteTask soft-deletes a task: it disappears everywhere but keeps its events
// and logged time so RestoreTask can bring it back. A timer running on it is
// stopped (and its time logged) first.
func (s *Store) DeleteTask(id int64) error {
	if _, err := s.GetTask(id); err != nil {
		return err
	}
	if err := s.stopTimerForTask(id); err != nil {
		return err
	}
	res, err := s.db.Exec(`UPDATE tasks SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, formatTS(s.now()), id)
	if err != nil {
		return fmt.Errorf("delete task %d: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// RestoreTask undoes DeleteTask, as long as the task has not been purged yet.
func (s *Store) RestoreTask(id int64) (*model.Task, error) {
	res, err := s.db.Exec(`UPDATE tasks SET deleted_at = NULL WHERE id = ? AND deleted_at IS NOT NULL`, id)
	if err != nil {
		return nil, fmt.Errorf("restore task %d: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.GetTask(id)
}

// purgeDeletedTasks permanently removes tasks soft-deleted before cutoff.
func (s *Store) purgeDeletedTasks(cutoff time.Time) error {
	_, err := s.db.Exec(`DELETE FROM tasks WHERE deleted_at IS NOT NULL AND deleted_at < ?`, formatTS(cutoff))
	return err
}

func (s *Store) ListTaskEvents(taskID int64) ([]model.TaskEvent, error) {
	rows, err := s.db.Query(`
		SELECT id, task_id, event_type, from_value, to_value, occurred_at, local_date
		FROM task_events
		WHERE task_id = ?
		ORDER BY occurred_at DESC, id DESC
	`, taskID)
	if err != nil {
		return nil, fmt.Errorf("list task events: %w", err)
	}
	defer rows.Close()

	var events []model.TaskEvent
	for rows.Next() {
		var e model.TaskEvent
		var evType, occurredRaw string
		if err := rows.Scan(&e.ID, &e.TaskID, &evType, &e.FromValue, &e.ToValue, &occurredRaw, &e.LocalDate); err != nil {
			return nil, err
		}
		e.EventType = model.EventType(evType)
		e.OccurredAt = parseTS(occurredRaw)
		events = append(events, e)
	}
	return events, rows.Err()
}

func classifyStatusTransition(from, to model.Status) model.EventType {
	switch {
	case to == model.StatusDone:
		return model.EventCompleted
	case to == model.StatusInProgress:
		return model.EventStarted
	case from == model.StatusDone || from == model.StatusCancelled:
		return model.EventReopened
	default:
		return model.EventStatusChanged
	}
}

func nullableTS(t *time.Time) sql.NullString {
	if t == nil || t.IsZero() {
		return sql.NullString{Valid: false}
	}
	return sql.NullString{String: formatTS(*t), Valid: true}
}

// --- History / Day-by-Day Queries ---

func (s *Store) GetDayHistory(localDate string, workspaceID int64, completedOnly bool) (*model.DayHistory, error) {
	query := `
SELECT
	e.id, e.task_id, e.event_type, e.from_value, e.to_value, e.occurred_at, e.local_date,
	t.id, t.workspace_id, w.name, w.color, t.title, t.notes, t.status, t.priority,
	t.created_at, t.updated_at, t.started_at, t.completed_at, ` + trackedSecondsSQL + `
FROM task_events e
JOIN tasks t ON t.id = e.task_id
JOIN workspaces w ON w.id = t.workspace_id
WHERE e.local_date = ? AND t.deleted_at IS NULL
`
	args := []any{localDate}
	if workspaceID > 0 {
		query += " AND t.workspace_id = ?"
		args = append(args, workspaceID)
	}
	query += " ORDER BY e.occurred_at ASC, e.id ASC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("get day history %s: %w", localDate, err)
	}
	defer rows.Close()

	byTask := make(map[int64]*model.DayActivityItem)
	var order []int64

	for rows.Next() {
		var e model.TaskEvent
		var evType, evOccurredRaw string
		var t model.Task
		var statusRaw string
		var prioRaw int
		var createdRaw, updatedRaw string
		var startedRaw, completedRaw sql.NullString

		if err := rows.Scan(
			&e.ID, &e.TaskID, &evType, &e.FromValue, &e.ToValue, &evOccurredRaw, &e.LocalDate,
			&t.ID, &t.WorkspaceID, &t.WorkspaceName, &t.WorkspaceColor, &t.Title, &t.Notes,
			&statusRaw, &prioRaw, &createdRaw, &updatedRaw, &startedRaw, &completedRaw, &t.TrackedSeconds,
		); err != nil {
			return nil, fmt.Errorf("scan day history: %w", err)
		}
		e.EventType = model.EventType(evType)
		e.OccurredAt = parseTS(evOccurredRaw)

		t.Status = model.Status(statusRaw)
		t.Priority = model.Priority(prioRaw)
		t.CreatedAt = parseTS(createdRaw)
		t.UpdatedAt = parseTS(updatedRaw)
		if startedRaw.Valid && startedRaw.String != "" {
			ts := parseTS(startedRaw.String)
			t.StartedAt = &ts
		}
		if completedRaw.Valid && completedRaw.String != "" {
			ts := parseTS(completedRaw.String)
			t.CompletedAt = &ts
		}

		item, ok := byTask[t.ID]
		if !ok {
			item = &model.DayActivityItem{Task: t}
			byTask[t.ID] = item
			order = append(order, t.ID)
		}
		item.Events = append(item.Events, e)
		if e.OccurredAt.After(item.LastEventAt) {
			item.LastEventAt = e.OccurredAt
		}
		switch e.EventType {
		case model.EventStarted:
			item.StartedOn = true
		case model.EventCreated:
			item.CreatedOn = true
		}
		if t.Status == model.StatusDone && t.CompletedAt != nil && localDateOf(*t.CompletedAt) == localDate {
			item.CompletedOn = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	hist := &model.DayHistory{Date: localDate}
	if secs, err := s.TrackedOnDate(localDate, workspaceID); err == nil {
		hist.TrackedSeconds = secs
	}
	for _, tid := range order {
		item := byTask[tid]
		if item.CompletedOn {
			hist.CompletedCount++
		}
		if item.StartedOn {
			hist.StartedCount++
		}
		if item.CreatedOn {
			hist.CreatedCount++
		}
		if completedOnly && !item.CompletedOn {
			continue
		}
		hist.Items = append(hist.Items, *item)
	}

	sort.Slice(hist.Items, func(i, j int) bool {
		a, b := hist.Items[i], hist.Items[j]
		if a.CompletedOn != b.CompletedOn {
			return a.CompletedOn
		}
		if !a.LastEventAt.Equal(b.LastEventAt) {
			return a.LastEventAt.After(b.LastEventAt)
		}
		return a.Task.ID > b.Task.ID
	})

	return hist, nil
}

// GetDayCounts returns aggregated per-day counts for [startDate, endDate] inclusive.
func (s *Store) GetDayCounts(startDate, endDate string, workspaceID int64) (map[string]model.DayCount, error) {
	query := `
SELECT
	e.local_date,
	COUNT(DISTINCT CASE WHEN e.event_type = 'started' THEN e.task_id END) AS started_cnt,
	COUNT(DISTINCT CASE WHEN e.event_type = 'created' THEN e.task_id END) AS created_cnt,
	COUNT(*) AS total_events
FROM task_events e
JOIN tasks t ON t.id = e.task_id
WHERE e.local_date >= ? AND e.local_date <= ? AND t.deleted_at IS NULL
`
	args := []any{startDate, endDate}
	if workspaceID > 0 {
		query += " AND t.workspace_id = ?"
		args = append(args, workspaceID)
	}
	query += " GROUP BY e.local_date"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("get day counts: %w", err)
	}
	defer rows.Close()

	counts := make(map[string]model.DayCount)
	for rows.Next() {
		var dc model.DayCount
		if err := rows.Scan(&dc.Date, &dc.StartedCount, &dc.CreatedCount, &dc.TotalEvents); err != nil {
			return nil, err
		}
		counts[dc.Date] = dc
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Count currently-completed tasks by completed_date so reopened tasks are never counted as done.
	doneQuery := `
SELECT completed_date, COUNT(*)
FROM tasks
WHERE status = 'done'
  AND deleted_at IS NULL
  AND completed_date >= ?
  AND completed_date <= ?
`
	doneArgs := []any{startDate, endDate}
	if workspaceID > 0 {
		doneQuery += " AND workspace_id = ?"
		doneArgs = append(doneArgs, workspaceID)
	}
	doneQuery += " GROUP BY completed_date"

	doneRows, err := s.db.Query(doneQuery, doneArgs...)
	if err != nil {
		return nil, fmt.Errorf("get day completed counts: %w", err)
	}
	defer doneRows.Close()

	for doneRows.Next() {
		var d string
		var cnt int
		if err := doneRows.Scan(&d, &cnt); err != nil {
			return nil, err
		}
		dc := counts[d]
		dc.Date = d
		dc.CompletedCount = cnt
		counts[d] = dc
	}
	return counts, doneRows.Err()
}

// FindAdjacentActiveDate returns the nearest date before or after localDate that has events.
func (s *Store) FindAdjacentActiveDate(localDate string, workspaceID int64, completedOnly bool, forward bool) (string, error) {
	op := "<"
	aggFn := "MAX"
	if forward {
		op = ">"
		aggFn = "MIN"
	}

	var query string
	args := []any{localDate}
	if completedOnly {
		query = fmt.Sprintf(`
SELECT %s(completed_date)
FROM tasks
WHERE status = 'done'
  AND deleted_at IS NULL
  AND completed_date IS NOT NULL
  AND completed_date %s ?
`, aggFn, op)
		if workspaceID > 0 {
			query += " AND workspace_id = ?"
			args = append(args, workspaceID)
		}
	} else {
		query = fmt.Sprintf(`
SELECT %s(e.local_date)
FROM task_events e
JOIN tasks t ON t.id = e.task_id
WHERE e.local_date %s ? AND t.deleted_at IS NULL
`, aggFn, op)
		if workspaceID > 0 {
			query += " AND t.workspace_id = ?"
			args = append(args, workspaceID)
		}
	}

	var found sql.NullString
	if err := s.db.QueryRow(query, args...).Scan(&found); err != nil {
		return "", err
	}
	if !found.Valid || found.String == "" {
		return "", ErrNotFound
	}
	return found.String, nil
}

// Stats holds global summary numbers for the header and history views.
type Stats struct {
	ActiveCount   int
	InProgressCnt int
	DoneToday     int
	TotalDone     int
	StreakDays    int
}

// GetStats computes active counts, today's completions, total completions, and completion streak.
func (s *Store) GetStats(today string) (Stats, error) {
	var st Stats

	err := s.db.QueryRow(`
		SELECT
			COALESCE(SUM(CASE WHEN status IN ('todo', 'in_progress', 'blocked') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'in_progress' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'done' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'done' AND completed_date = ? THEN 1 ELSE 0 END), 0)
		FROM tasks
		WHERE deleted_at IS NULL
	`, today).Scan(&st.ActiveCount, &st.InProgressCnt, &st.TotalDone, &st.DoneToday)
	if err != nil {
		return st, err
	}

	// Calculate consecutive-day completion streak ending today (or yesterday if none today yet).
	rows, err := s.db.Query(`
		SELECT DISTINCT completed_date
		FROM tasks
		WHERE status = 'done' AND deleted_at IS NULL AND completed_date IS NOT NULL AND completed_date <= ?
		ORDER BY completed_date DESC
		LIMIT 365
	`, today)
	if err != nil {
		return st, err
	}
	defer rows.Close()

	var dates []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return st, err
		}
		dates = append(dates, d)
	}

	todayTime, err := time.ParseInLocation("2006-01-02", today, time.Local)
	if err == nil && len(dates) > 0 {
		expected := todayTime
		if dates[0] != today {
			yesterday := todayTime.AddDate(0, 0, -1).Format("2006-01-02")
			if dates[0] != yesterday {
				return st, nil
			}
			expected = todayTime.AddDate(0, 0, -1)
		}
		for _, d := range dates {
			if d == expected.Format("2006-01-02") {
				st.StreakDays++
				expected = expected.AddDate(0, 0, -1)
			} else {
				break
			}
		}
	}

	return st, nil
}
