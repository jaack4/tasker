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
}
