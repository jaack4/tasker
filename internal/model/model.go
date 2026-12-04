package model

import (
	"fmt"
	"strings"
	"time"
)

// Status represents the lifecycle state of a task.
type Status string

const (
	StatusTodo       Status = "todo"
	StatusInProgress Status = "in_progress"
	StatusBlocked    Status = "blocked"
	StatusDone       Status = "done"
	StatusCancelled  Status = "cancelled"
)

var AllStatuses = []Status{
	StatusTodo,
	StatusInProgress,
	StatusBlocked,
	StatusDone,
	StatusCancelled,
}

// ParseStatus parses user-supplied status strings flexibly.
func ParseStatus(s string) (Status, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "todo", "t", "open", "backlog":
		return StatusTodo, nil
	case "in_progress", "in-progress", "inprogress", "progress", "started", "start", "doing", "wip", "p":
		return StatusInProgress, nil
	case "blocked", "block", "hold", "waiting", "b":
		return StatusBlocked, nil
	case "done", "complete", "completed", "finished", "x", "d":
		return StatusDone, nil
	case "cancelled", "canceled", "cancel", "drop", "dropped", "c":
		return StatusCancelled, nil
	default:
		return "", fmt.Errorf("unknown status %q (valid: todo, in_progress, blocked, done, cancelled)", s)
	}
}

func (s Status) Label() string {
	switch s {
	case StatusTodo:
		return "Todo"
	case StatusInProgress:
		return "In Progress"
	case StatusBlocked:
		return "Blocked"
	case StatusDone:
		return "Done"
	case StatusCancelled:
		return "Cancelled"
	default:
		return string(s)
	}
}

func (s Status) Icon() string {
	switch s {
	case StatusTodo:
		return "○"
	case StatusInProgress:
		return "▶"
	case StatusBlocked:
		return "⊘"
	case StatusDone:
		return "✓"
	case StatusCancelled:
		return "×"
	default:
		return "•"
	}
}

func (s Status) IsActive() bool {
	return s == StatusTodo || s == StatusInProgress || s == StatusBlocked
}

func (s Status) SortOrder() int {
	switch s {
	case StatusInProgress:
		return 0
	case StatusTodo:
		return 1
	case StatusBlocked:
		return 2
	case StatusDone:
		return 3
	case StatusCancelled:
		return 4
	default:
		return 5
	}
}

// Priority represents task urgency from P1 (Urgent) to P4 (Low).
type Priority int

const (
	PriorityUrgent Priority = 1
	PriorityHigh   Priority = 2
	PriorityMedium Priority = 3
	PriorityLow    Priority = 4
)

var AllPriorities = []Priority{
	PriorityUrgent,
	PriorityHigh,
	PriorityMedium,
	PriorityLow,
}

// ParsePriority parses user-supplied priority strings or numbers.
func ParsePriority(s string) (Priority, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "p1", "urgent", "u", "critical":
		return PriorityUrgent, nil
	case "2", "p2", "high", "h":
		return PriorityHigh, nil
	case "3", "p3", "med", "medium", "m", "normal", "":
		return PriorityMedium, nil
	case "4", "p4", "low", "l":
		return PriorityLow, nil
	default:
		return 0, fmt.Errorf("unknown priority %q (valid: urgent/p1/1, high/p2/2, med/p3/3, low/p4/4)", s)
	}
}

func (p Priority) Short() string {
	switch p {
	case PriorityUrgent:
		return "P1"
	case PriorityHigh:
		return "P2"
	case PriorityMedium:
		return "P3"
	case PriorityLow:
		return "P4"
	default:
		return "P3"
	}
}

func (p Priority) Label() string {
	switch p {
	case PriorityUrgent:
		return "Urgent"
	case PriorityHigh:
		return "High"
	case PriorityMedium:
		return "Medium"
	case PriorityLow:
		return "Low"
	default:
		return "Medium"
	}
}

// Workspace groups related tasks (like a folder or project).
type Workspace struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Color       string    `json:"color"`
	SortOrder   int       `json:"sort_order"`
	ActiveCount int       `json:"active_count"`
	DoneCount   int       `json:"done_count"`
	NoteCount   int       `json:"note_count"`
	CreatedAt   time.Time `json:"created_at"`
}

// Task represents a single todo item.
type Task struct {
	ID             int64      `json:"id"`
	WorkspaceID    int64      `json:"workspace_id"`
	WorkspaceName  string     `json:"workspace_name"`
	WorkspaceColor string     `json:"workspace_color,omitempty"`
	Title          string     `json:"title"`
	Notes          string     `json:"notes"`
	Status         Status     `json:"status"`
	Priority       Priority   `json:"priority"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	// TrackedSeconds is the total focus time logged against the task by its timer.
	TrackedSeconds int64 `json:"tracked_seconds,omitempty"`
}

// Tracked returns the logged timer total as a duration.
func (t Task) Tracked() time.Duration {
	return time.Duration(t.TrackedSeconds) * time.Second
}

// EventType identifies an entry in the append-only task history log.
type EventType string

const (
	EventCreated         EventType = "created"
	EventStarted         EventType = "started"
	EventCompleted       EventType = "completed"
	EventReopened        EventType = "reopened"
	EventStatusChanged   EventType = "status_changed"
	EventPriorityChanged EventType = "priority_changed"
	EventMoved           EventType = "moved"
	EventEdited          EventType = "edited"
)

func (e EventType) Label() string {
	switch e {
	case EventCreated:
		return "Created"
	case EventStarted:
		return "Started"
	case EventCompleted:
		return "Completed"
	case EventReopened:
		return "Reopened"
	case EventStatusChanged:
		return "Status"
	case EventPriorityChanged:
		return "Priority"
	case EventMoved:
		return "Moved"
	case EventEdited:
		return "Edited"
	default:
		return string(e)
	}
}

func (e EventType) Icon() string {
	switch e {
	case EventCreated:
		return "+"
	case EventStarted:
		return "▶"
	case EventCompleted:
		return "✓"
	case EventReopened:
		return "↺"
	case EventStatusChanged:
		return "⇄"
	case EventPriorityChanged:
		return "!"
	case EventMoved:
		return "→"
	case EventEdited:
		return "✎"
	default:
		return "•"
	}
}

// TaskEvent records a historical transition on a task.
type TaskEvent struct {
	ID         int64     `json:"id"`
	TaskID     int64     `json:"task_id"`
	EventType  EventType `json:"event_type"`
	FromValue  string    `json:"from_value,omitempty"`
	ToValue    string    `json:"to_value,omitempty"`
	OccurredAt time.Time `json:"occurred_at"`
	LocalDate  string    `json:"local_date"` // YYYY-MM-DD
}

// DayActivityItem joins a task with the event(s) that happened on a given day.
type DayActivityItem struct {
	Task        Task        `json:"task"`
	Events      []TaskEvent `json:"events"`
	CompletedOn bool        `json:"completed_on"`
	StartedOn   bool        `json:"started_on"`
	CreatedOn   bool        `json:"created_on"`
	LastEventAt time.Time   `json:"last_event_at"`
}

// DayCount summarizes activity for a single calendar date (for the day strip).
type DayCount struct {
	Date           string `json:"date"` // YYYY-MM-DD
	CompletedCount int    `json:"completed_count"`
	StartedCount   int    `json:"started_count"`
	CreatedCount   int    `json:"created_count"`
	TotalEvents    int    `json:"total_events"`
}

// DayHistory holds the full history view payload for one calendar day.
type DayHistory struct {
	Date           string            `json:"date"`
	CompletedCount int               `json:"completed_count"`
	StartedCount   int               `json:"started_count"`
	CreatedCount   int               `json:"created_count"`
	TrackedSeconds int64             `json:"tracked_seconds,omitempty"`
	Items          []DayActivityItem `json:"items"`
}

// TaskFilter controls querying tasks.
type TaskFilter struct {
	WorkspaceID      int64    // 0 means all workspaces
	IncludeCompleted bool     // include done & cancelled
	Statuses         []Status // optional explicit status filter
	Priority         Priority // 0 means all
	Search           string
}

// FormatRelativeTime returns a compact human-friendly relative timestamp.
func FormatRelativeTime(t time.Time, now time.Time) string {
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		if t.Year() == now.Year() {
			return t.Local().Format("Jan 2")
		}
		return t.Local().Format("Jan 2, 2006")
	}
}

// FormatDuration returns a compact elapsed duration like "2h 15m" or "3d 4h".
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	hours := int(d.Hours())
	mins := int(d.Minutes()) % 60
	if hours < 24 {
		if mins == 0 {
			return fmt.Sprintf("%dh", hours)
		}
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	days := hours / 24
	remHours := hours % 24
	if remHours == 0 {
		return fmt.Sprintf("%dd", days)
	}
	return fmt.Sprintf("%dd %dh", days, remHours)
}
