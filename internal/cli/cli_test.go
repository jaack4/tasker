package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jaack4/tasker/internal/model"
)

func runCLI(t *testing.T, dbPath string, args ...string) string {
	t.Helper()
	cmd := NewRootCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	fullArgs := append([]string{"--db", dbPath}, args...)
	cmd.SetArgs(fullArgs)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("cli %v failed: %v\noutput: %s", args, err, buf.String())
	}
	return buf.String()
}

func TestCLIEndToEnd(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tasker.db")

	// Create workspace
	out := runCLI(t, dbPath, "ws", "add", "Work")
	if !strings.Contains(out, "Work") {
		t.Fatalf("expected workspace created output, got %q", out)
	}

	// Add task
	out = runCLI(t, dbPath, "add", "Ship Go CLI", "-w", "Work", "-p", "urgent", "--notes", "Add tests too")
	if !strings.Contains(out, "Ship Go CLI") {
		t.Fatalf("expected task created output, got %q", out)
	}

	// Start task #1
	out = runCLI(t, dbPath, "start", "1")
	if !strings.Contains(out, "In Progress") {
		t.Fatalf("expected In Progress output, got %q", out)
	}

	// List as JSON
	jsonOut := runCLI(t, dbPath, "ls", "-w", "Work", "--json")
	var tasks []model.Task
	if err := json.Unmarshal([]byte(jsonOut), &tasks); err != nil {
		t.Fatalf("unmarshal ls json: %v\nraw: %s", err, jsonOut)
	}
	if len(tasks) != 1 || tasks[0].Status != model.StatusInProgress || tasks[0].Priority != model.PriorityUrgent {
		t.Fatalf("unexpected tasks from ls: %+v", tasks)
	}

	// Mark done
	out = runCLI(t, dbPath, "done", "1")
	if !strings.Contains(out, "Done") {
		t.Fatalf("expected Done output, got %q", out)
	}

	// History today should show the completed task!
	histJSON := runCLI(t, dbPath, "history", "today", "--json")
	var hist model.DayHistory
	if err := json.Unmarshal([]byte(histJSON), &hist); err != nil {
		t.Fatalf("unmarshal history json: %v\nraw: %s", err, histJSON)
	}
	if hist.CompletedCount != 1 || len(hist.Items) != 1 || hist.Items[0].Task.Title != "Ship Go CLI" {
		t.Fatalf("unexpected today history: %+v", hist)
	}

	// Show task #1 includes notes and timeline
	showOut := runCLI(t, dbPath, "show", "1")
	if !strings.Contains(showOut, "Add tests too") || !strings.Contains(showOut, "Timeline:") {
		t.Fatalf("expected notes & timeline in show output, got:\n%s", showOut)
	}
}

func TestCLIEditAndRemoveFromHistory(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tasker.db")

	runCLI(t, dbPath, "add", "test task")
	runCLI(t, dbPath, "add", "keep me")
	runCLI(t, dbPath, "done", "1")
	runCLI(t, dbPath, "done", "2")

	out := runCLI(t, dbPath, "edit", "2", "--title", "kept task", "--notes", "edited")
	if !strings.Contains(out, "kept task") {
		t.Fatalf("expected edit output, got %q", out)
	}
	show := runCLI(t, dbPath, "show", "2")
	if !strings.Contains(show, "kept task") || !strings.Contains(show, "edited") {
		t.Fatalf("expected edited title & notes in show, got:\n%s", show)
	}

	runCLI(t, dbPath, "rm", "1")
	histJSON := runCLI(t, dbPath, "history", "today", "--json")
	var hist model.DayHistory
	if err := json.Unmarshal([]byte(histJSON), &hist); err != nil {
		t.Fatalf("unmarshal history json: %v\nraw: %s", err, histJSON)
	}
	if hist.CompletedCount != 1 || len(hist.Items) != 1 || hist.Items[0].Task.Title != "kept task" {
		t.Fatalf("expected only the kept task in history, got %+v", hist)
	}

	if out := runCLI(t, dbPath, "restore", "1"); !strings.Contains(out, "Restored #1") {
		t.Fatalf("expected restore output, got %q", out)
	}
	if show := runCLI(t, dbPath, "show", "1"); !strings.Contains(show, "#1") {
		t.Fatalf("expected restored task to show, got:\n%s", show)
	}
}

func TestCLITimer(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tasker.db")
	runCLI(t, dbPath, "add", "Deep work")

	if out := runCLI(t, dbPath, "timer", "status", "--short"); strings.TrimSpace(out) != "" {
		t.Fatalf("expected empty short status when idle, got %q", out)
	}

	out := runCLI(t, dbPath, "timer", "start", "1", "--pomo", "--focus", "50", "--break", "10m")
	if !strings.Contains(out, "Timer started") || !strings.Contains(out, "Focus 1/4") {
		t.Fatalf("unexpected start output: %q", out)
	}

	var st timerJSON
	if err := json.Unmarshal([]byte(runCLI(t, dbPath, "timer", "status", "--json")), &st); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if !st.Active || st.TaskID != 1 || st.Mode != model.TimerPomodoro || st.State != "running" || st.RemainingSeconds > 50*60 || st.RemainingSeconds < 49*60 {
		t.Fatalf("unexpected status: %+v", st)
	}
	if short := runCLI(t, dbPath, "timer", "status", "--short"); !strings.Contains(short, "Deep work") {
		t.Fatalf("expected task title in short status, got %q", short)
	}

	// Starting a timer moves the task to In Progress.
	if show := runCLI(t, dbPath, "show", "1"); !strings.Contains(show, "In Progress") || !strings.Contains(show, "Tracked:") {
		t.Fatalf("expected in-progress task with timer in show, got:\n%s", show)
	}

	if out := runCLI(t, dbPath, "timer", "pause"); !strings.Contains(out, "Paused") {
		t.Fatalf("expected paused, got %q", out)
	}
	if out := runCLI(t, dbPath, "timer", "resume"); !strings.Contains(out, "Focus") {
		t.Fatalf("expected resumed focus, got %q", out)
	}
	if out := runCLI(t, dbPath, "timer", "stop", "--done"); !strings.Contains(out, "Stopped timer") || !strings.Contains(out, "Done") {
		t.Fatalf("expected stop + done, got %q", out)
	}
	if out := runCLI(t, dbPath, "timer", "status"); !strings.Contains(out, "No timer running") {
		t.Fatalf("expected idle status, got %q", out)
	}

	runCLI(t, dbPath, "add", "Oops")
	runCLI(t, dbPath, "timer", "start", "2", "--pomo")
	if out := runCLI(t, dbPath, "timer", "stop", "--discard"); !strings.Contains(out, "Discarded timer") || !strings.Contains(out, "not logged") {
		t.Fatalf("expected discard output, got %q", out)
	}
	if out := runCLI(t, dbPath, "timer", "status"); !strings.Contains(out, "No timer running") {
		t.Fatalf("expected idle status after discard, got %q", out)
	}

	out = runCLI(t, dbPath, "timer", "config", "--focus", "45", "--every", "3")
	if !strings.Contains(out, "45m") || !strings.Contains(out, "every 3") {
		t.Fatalf("unexpected config output: %q", out)
	}
}

func TestCLINotes(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tasker.db")
	runCLI(t, dbPath, "ws", "add", "Work")

	out := runCLI(t, dbPath, "note", "add", "Remember", "the", "milk")
	if !strings.Contains(out, "Noted #1") || !strings.Contains(out, "Inbox") {
		t.Fatalf("unexpected add output: %q", out)
	}

	// Multi-line note piped on stdin.
	cmd := NewRootCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetIn(strings.NewReader("Deploy notes\nrun migrations first\n"))
	cmd.SetArgs([]string{"--db", dbPath, "note", "add", "-w", "Work"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("note add from stdin: %v (%s)", err, buf.String())
	}

	var notes []model.Note
	if err := json.Unmarshal([]byte(runCLI(t, dbPath, "note", "ls", "--json")), &notes); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(notes) != 2 || notes[0].Body != "Deploy notes\nrun migrations first" || notes[0].WorkspaceName != "Work" {
		t.Fatalf("unexpected notes: %+v", notes)
	}
	if out := runCLI(t, dbPath, "notes", "-w", "Work"); !strings.Contains(out, "Deploy notes") || strings.Contains(out, "milk") {
		t.Fatalf("workspace filter wrong: %q", out)
	}
	if out := runCLI(t, dbPath, "note", "show", "2"); !strings.Contains(out, "run migrations first") {
		t.Fatalf("show missing body: %q", out)
	}

	runCLI(t, dbPath, "note", "edit", "1", "Remember the oat milk")
	runCLI(t, dbPath, "note", "mv", "1", "Work")
	if out := runCLI(t, dbPath, "note", "show", "1"); !strings.Contains(out, "oat milk") || !strings.Contains(out, "[Work]") {
		t.Fatalf("edit/mv not applied: %q", out)
	}

	runCLI(t, dbPath, "note", "rm", "1")
	if out := runCLI(t, dbPath, "note", "ls"); strings.Contains(out, "oat milk") {
		t.Fatalf("expected deleted note hidden: %q", out)
	}
	runCLI(t, dbPath, "note", "restore", "1")
	if out := runCLI(t, dbPath, "note", "ls"); !strings.Contains(out, "oat milk") {
		t.Fatalf("expected restored note listed: %q", out)
	}
}
