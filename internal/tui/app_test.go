package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jaack4/tasker/internal/model"
	"github.com/jaack4/tasker/internal/store"
)

func keyMsg(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

func pressKey(m *Model, k string) {
	m.Update(keyMsg(k))
}

func typeString(m *Model, text string) {
	for _, r := range text {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func TestTUIWorkflowsAndHistory(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	now := time.Date(2026, 12, 1, 15, 30, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })

	m := NewModel(s)
	m.nowFn = func() time.Time { return now }
	m.historyDate = localMidnight(now)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})

	// 1. Add a new workspace via W modal.
	m.Update(keyMsg("W"))
	if m.mode != ModeWorkspaceForm {
		t.Fatalf("expected ModeWorkspaceForm, got %v", m.mode)
	}
	typeString(m, "Work")
	m.Update(keyMsg("enter"))
	if m.mode != ModeNormal {
		t.Fatalf("expected ModeNormal after creating workspace, got %v", m.mode)
	}
	if len(m.workspaces) != 2 || m.currentWorkspaceName() != "Work" {
		t.Fatalf("expected Work workspace selected, got %q (len=%d)", m.currentWorkspaceName(), len(m.workspaces))
	}

	// 2. Add a task via 'a' modal and save immediately with Enter.
	m.Update(keyMsg("a"))
	if m.mode != ModeTaskForm {
		t.Fatalf("expected ModeTaskForm, got %v", m.mode)
	}
	typeString(m, "Build Go TUI")
	m.Update(keyMsg("enter"))
	if m.mode != ModeNormal {
		t.Fatalf("expected ModeNormal after saving task, got %v", m.mode)
	}
	if len(m.tasks) != 1 || m.tasks[0].Title != "Build Go TUI" {
		t.Fatalf("expected task created, got %+v", m.tasks)
	}

	// 3. Set priority P1 via '1', start via 's', then complete via 'x'.
	m.Update(keyMsg("1"))
	if m.tasks[0].Priority != model.PriorityUrgent {
		t.Fatalf("expected P1 priority, got %v", m.tasks[0].Priority)
	}
	m.Update(keyMsg("s"))
	if m.tasks[0].Status != model.StatusInProgress {
		t.Fatalf("expected In Progress status, got %v", m.tasks[0].Status)
	}
	m.Update(keyMsg("x"))
	if len(m.tasks) != 0 {
		t.Fatalf("expected completed task hidden in active view, got %d", len(m.tasks))
	}

	// 4. Switch to History view with 'H' and verify today's accomplishment appears!
	m.Update(keyMsg("H"))
	if m.view != ViewHistory {
		t.Fatalf("expected ViewHistory, got %v", m.view)
	}
	if m.historyData == nil || m.historyData.CompletedCount != 1 || len(m.historyData.Items) != 1 {
		t.Fatalf("expected 1 completed item in today's history, got %+v", m.historyData)
	}
	viewStr := m.View()
	if !strings.Contains(viewStr, "Build Go TUI") {
		t.Fatalf("expected history view to render completed task title")
	}

	// 5. Step backward a day with 'h', then back to today with 't'.
	m.Update(keyMsg("h"))
	if m.historyDate.Format("2006-01-02") != "2026-11-30" {
		t.Fatalf("expected 2026-11-30 after h, got %s", m.historyDate.Format("2006-01-02"))
	}
	m.Update(keyMsg("t"))
	if m.historyDate.Format("2006-01-02") != "2026-12-01" {
		t.Fatalf("expected 2026-12-01 after t, got %s", m.historyDate.Format("2006-01-02"))
	}

	// 6. Command bar ':add Ship docs' creates a task and switches to Tasks view.
	m.Update(keyMsg(":"))
	typeString(m, "add Ship docs")
	m.Update(keyMsg("enter"))
	if m.view != ViewTasks {
		t.Fatalf("expected ViewTasks after :add, got %v", m.view)
	}
	if len(m.tasks) != 1 || m.tasks[0].Title != "Ship docs" {
		t.Fatalf("expected 'Ship docs' created via :add, got %+v", m.tasks)
	}

	// 7. Vim 'dd' deletes right away; 'u' brings it back. (Forget the status
	// changes above so the undo stack starts empty.)
	m.undoStack = nil
	m.Update(keyMsg("d"))
	m.Update(keyMsg("d"))
	if m.mode != ModeNormal || len(m.tasks) != 0 {
		t.Fatalf("expected task deleted without confirmation, got len=%d mode=%v", len(m.tasks), m.mode)
	}
	m.Update(keyMsg("u"))
	if len(m.tasks) != 1 || m.tasks[0].Title != "Ship docs" || m.selectedTask().Title != "Ship docs" {
		t.Fatalf("expected u to restore and select 'Ship docs', got %+v", m.tasks)
	}
	m.Update(keyMsg("u"))
	if m.toast != "Nothing to undo" {
		t.Fatalf("expected empty undo stack, got toast %q", m.toast)
	}

	// :undo works too, and undoes deletes most recent first.
	m.Update(keyMsg(":"))
	typeString(m, "add Second")
	m.Update(keyMsg("enter"))
	if len(m.tasks) != 2 {
		t.Fatalf("expected 2 tasks, got %+v", m.tasks)
	}
	m.Update(keyMsg("d"))
	m.Update(keyMsg("d"))
	m.Update(keyMsg("d"))
	m.Update(keyMsg("d"))
	if len(m.tasks) != 0 {
		t.Fatalf("expected both tasks deleted, got %+v", m.tasks)
	}
	m.Update(keyMsg(":"))
	typeString(m, "undo")
	m.Update(keyMsg("enter"))
	if len(m.tasks) != 1 {
		t.Fatalf("expected :undo to restore one task, got %+v", m.tasks)
	}
	m.Update(keyMsg("u"))
	if len(m.tasks) != 2 {
		t.Fatalf("expected u to restore the other task, got %+v", m.tasks)
	}

	// Completing a task hides it; u brings it back with its old status, and
	// undoes changes newest first alongside deletes.
	m.Update(keyMsg("s"))
	started := m.selectedTask().Title
	m.Update(keyMsg("x"))
	if len(m.tasks) != 1 || !strings.Contains(m.toast, "u to undo") {
		t.Fatalf("expected completed task hidden with an undo hint, got %+v toast %q", m.tasks, m.toast)
	}
	m.Update(keyMsg("d"))
	m.Update(keyMsg("d"))
	if len(m.tasks) != 0 {
		t.Fatalf("expected remaining task deleted, got %+v", m.tasks)
	}
	m.Update(keyMsg("u")) // undoes the delete
	m.Update(keyMsg("u")) // undoes the completion
	if len(m.tasks) != 2 {
		t.Fatalf("expected both tasks back, got %+v", m.tasks)
	}
	if sel := m.selectedTask(); sel.Title != started || sel.Status != model.StatusInProgress {
		t.Fatalf("expected %q selected and In Progress again, got %+v", started, sel)
	}
	if m.stats.DoneToday != 1 { // only "Build Go TUI" from step 3
		t.Fatalf("DoneToday = %d, want 1", m.stats.DoneToday)
	}
}

func TestTUIRenderDimensionsFit(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	work, _ := s.CreateWorkspace("Work", "")
	t1, _ := s.CreateTask(work.ID, "Refactor authentication middleware", "Check JWT refresh edge cases", model.PriorityUrgent, model.StatusInProgress)
	_, _ = s.CreateTask(work.ID, "Write integration tests", "", model.PriorityHigh, model.StatusTodo)
	t3, _ := s.CreateTask(0, "Ship v1 release", "", model.PriorityMedium, model.StatusDone)
	_ = t3
	// Render with an active timer so the header timer segment is exercised too.
	if _, err := s.StartTimer(t1.ID, model.TimerPomodoro, model.PomodoroConfig{}); err != nil {
		t.Fatalf("start timer: %v", err)
	}

	m := NewModel(s)

	sizes := [][2]int{
		{80, 24},
		{120, 34},
	}
	for _, sz := range sizes {
		w, h := sz[0], sz[1]
		m.Update(tea.WindowSizeMsg{Width: w, Height: h})

		// Tasks view
		m.view = ViewTasks
		out := m.View()
		if gotH := lipgloss.Height(out); gotH > h {
			t.Errorf("Tasks view at %dx%d overflowed height: got %d", w, h, gotH)
		}
		if gotW := lipgloss.Width(out); gotW > w {
			t.Errorf("Tasks view at %dx%d overflowed width: got %d", w, h, gotW)
		}
		if !strings.Contains(out, "Focus 1/4") && !strings.Contains(out, "◉") {
			t.Errorf("Tasks view at %dx%d missing timer", w, h)
		}

		// History view
		m.view = ViewHistory
		m.reloadHistory()
		outH := m.View()
		if gotH := lipgloss.Height(outH); gotH > h {
			t.Errorf("History view at %dx%d overflowed height: got %d", w, h, gotH)
		}

		// All modals fit within terminal dimensions
		for _, mode := range []InputMode{
			ModeHelp,
			ModeTaskForm,
			ModeWorkspaceForm,
			ModeStatusPicker,
			ModeMovePicker,
			ModeThemePicker,
			ModeConfirmDelete,
		} {
			m.mode = mode
			outM := m.View()
			if gotH := lipgloss.Height(outM); gotH > h {
				t.Errorf("Modal %d at %dx%d overflowed height: got %d", mode, w, h, gotH)
			}
			if gotW := lipgloss.Width(outM); gotW > w {
				t.Errorf("Modal %d at %dx%d overflowed width: got %d", mode, w, h, gotW)
			}
		}
		m.mode = ModeNormal
	}
}

func TestThemePickerPreviewRevertAndSave(t *testing.T) {
	ApplyTheme(DefaultThemeName)
	t.Cleanup(func() { ApplyTheme(DefaultThemeName) })

	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	m := NewModel(s)
	if ActiveTheme().Name != DefaultThemeName {
		t.Fatalf("expected default theme %q, got %q", DefaultThemeName, ActiveTheme().Name)
	}

	// Open picker with T, move down to preview next theme, then Esc reverts.
	m.Update(keyMsg("T"))
	if m.mode != ModeThemePicker {
		t.Fatalf("expected ModeThemePicker, got %v", m.mode)
	}
	m.Update(keyMsg("j"))
	if ActiveTheme().Name == DefaultThemeName {
		t.Fatalf("expected live preview to switch theme on j")
	}
	m.Update(keyMsg("esc"))
	if m.mode != ModeNormal || ActiveTheme().Name != DefaultThemeName {
		t.Fatalf("expected Esc to revert to %q, got %q", DefaultThemeName, ActiveTheme().Name)
	}

	// Open picker again, pick second theme, Enter saves to DB.
	m.Update(keyMsg("T"))
	m.Update(keyMsg("j"))
	expected := ActiveTheme().Name
	m.Update(keyMsg("enter"))
	if m.mode != ModeNormal {
		t.Fatalf("expected ModeNormal after saving theme, got %v", m.mode)
	}
	saved, err := s.GetSetting("theme")
	if err != nil || saved != expected {
		t.Fatalf("expected saved theme %q, got %q (err=%v)", expected, saved, err)
	}

	// Command bar ':theme glacier' applies and persists immediately.
	m.Update(keyMsg(":"))
	typeString(m, "theme glacier")
	m.Update(keyMsg("enter"))
	if ActiveTheme().Name != "glacier" {
		t.Fatalf("expected glacier theme, got %q", ActiveTheme().Name)
	}
	saved, _ = s.GetSetting("theme")
	if saved != "glacier" {
		t.Fatalf("expected persisted glacier theme, got %q", saved)
	}
}

func TestReopenTaskFromHistoryUpdatesCompletedView(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	now := time.Date(2026, 12, 1, 16, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })

	task, err := s.CreateTask(0, "Fix reopen bug", "", model.PriorityHigh, model.StatusTodo)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	_, _ = s.SetTaskStatus(task.ID, model.StatusDone)

	m := NewModel(s)
	m.nowFn = func() time.Time { return now }
	m.historyDate = localMidnight(now)
	m.Update(keyMsg("H"))

	if m.historyData == nil || m.historyData.CompletedCount != 1 || len(m.historyData.Items) != 1 {
		t.Fatalf("expected 1 completed item in history, got %+v", m.historyData)
	}

	// Reopen directly from History with 'x'
	m.Update(keyMsg("x"))
	if m.historyData.CompletedCount != 0 || len(m.historyData.Items) != 0 {
		t.Fatalf("expected reopened task removed from completed history, got %+v", m.historyData)
	}
	if m.stats.DoneToday != 0 {
		t.Fatalf("expected DoneToday=0 after reopen, got %d", m.stats.DoneToday)
	}

	// Switch back to Tasks view: task is active again!
	m.Update(keyMsg("H"))
	if len(m.tasks) != 1 || m.tasks[0].Status != model.StatusTodo {
		t.Fatalf("expected task back in active list as Todo, got %+v", m.tasks)
	}
}

func TestWorkspaceBadgeLeftRightOption(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	work, _ := s.CreateWorkspace("Work", "")
	_, _ = s.CreateTask(work.ID, "Aligned task title", "", model.PriorityHigh, model.StatusTodo)

	m := NewModel(s)
	m.wsIndex = 0 // "All" view
	m.reloadTasks(0)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})

	// Default: right side (title appears before [Work])
	rightOut := m.renderTaskRow(m.tasks[0], false, true, 70)
	if strings.Index(rightOut, "Aligned task title") > strings.Index(rightOut, "[Work]") {
		t.Fatalf("expected title before [Work] by default, got: %q", rightOut)
	}

	// :ws-pos left moves the workspace badge to the left and persists the setting
	m.Update(keyMsg(":"))
	typeString(m, "ws-pos left")
	m.Update(keyMsg("enter"))
	if !m.workspaceBadgeLeft {
		t.Fatalf("expected workspaceBadgeLeft=true after :ws-pos left")
	}
	saved, err := s.GetSetting("workspace_badge_pos")
	if err != nil || saved != "left" {
		t.Fatalf("expected saved workspace_badge_pos=left, got %q (err=%v)", saved, err)
	}

	leftOut := m.renderTaskRow(m.tasks[0], false, true, 70)
	if strings.Index(leftOut, "[Work]") > strings.Index(leftOut, "Aligned task title") {
		t.Fatalf("expected [Work] before title when workspaceBadgeLeft=true, got: %q", leftOut)
	}

	// NewModel reloads persisted preference
	m2 := NewModel(s)
	if !m2.workspaceBadgeLeft {
		t.Fatalf("expected NewModel to restore workspaceBadgeLeft=true")
	}
}

func TestSidebarCollapseToggle(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	_, _ = s.CreateWorkspace("Sidequests", "")

	m := NewModel(s)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})

	if !strings.Contains(m.View(), "WORKSPACES") {
		t.Fatalf("expected sidebar visible by default")
	}

	// B collapses and persists.
	m.Update(keyMsg("B"))
	if !m.sidebarCollapsed {
		t.Fatalf("expected sidebarCollapsed=true after B")
	}
	if v, _ := s.GetSetting("sidebar_collapsed"); v != "1" {
		t.Fatalf("expected saved sidebar_collapsed=1, got %q", v)
	}
	out := m.View()
	if strings.Contains(out, "WORKSPACES") {
		t.Fatalf("expected sidebar hidden after B")
	}
	if gotW := lipgloss.Width(out); gotW > 120 {
		t.Fatalf("collapsed view overflowed width: %d", gotW)
	}

	// h peeks the sidebar open without changing the saved preference.
	m.Update(keyMsg("h"))
	if !strings.Contains(m.View(), "WORKSPACES") {
		t.Fatalf("expected sidebar to peek open while focused")
	}
	m.Update(keyMsg("l"))
	if strings.Contains(m.View(), "WORKSPACES") {
		t.Fatalf("expected sidebar to hide again after leaving it")
	}

	// Collapsed state is restored on startup.
	m2 := NewModel(s)
	if !m2.sidebarCollapsed {
		t.Fatalf("expected NewModel to restore sidebarCollapsed=true")
	}

	// :sidebar show expands it again.
	m.Update(keyMsg(":"))
	typeString(m, "sidebar show")
	m.Update(keyMsg("enter"))
	if m.sidebarCollapsed {
		t.Fatalf("expected :sidebar show to expand the sidebar")
	}
	if v, _ := s.GetSetting("sidebar_collapsed"); v != "0" {
		t.Fatalf("expected saved sidebar_collapsed=0, got %q", v)
	}
}

func TestEditAndDeleteTaskFromHistory(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	now := time.Date(2026, 12, 1, 16, 0, 0, 0, time.Local)
	s.SetClock(func() time.Time { return now })

	for _, title := range []string{"test task", "real task"} {
		task, err := s.CreateTask(0, title, "", model.PriorityMedium, model.StatusTodo)
		if err != nil {
			t.Fatalf("create task: %v", err)
		}
		_, _ = s.SetTaskStatus(task.ID, model.StatusDone)
	}

	m := NewModel(s)
	m.nowFn = func() time.Time { return now }
	m.historyDate = localMidnight(now)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	m.Update(keyMsg("H"))

	if m.historyData == nil || len(m.historyData.Items) != 2 {
		t.Fatalf("expected 2 items in history, got %+v", m.historyData)
	}
	if !strings.Contains(m.View(), "dd") {
		t.Fatalf("expected History footer to advertise dd delete")
	}

	// Edit the selected task's title from History.
	m.historyIndex = 0
	target := m.selectedTask()
	m.Update(keyMsg("e"))
	if m.mode != ModeTaskForm || m.editingTaskID != target.ID {
		t.Fatalf("expected edit form for task %d, got mode=%v editing=%d", target.ID, m.mode, m.editingTaskID)
	}
	m.titleInput.SetValue("renamed task")
	m.Update(keyMsg("enter"))
	if m.mode != ModeNormal || m.view != ViewHistory {
		t.Fatalf("expected back in History normal mode, got mode=%v view=%v", m.mode, m.view)
	}
	if got, _ := s.GetTask(target.ID); got == nil || got.Title != "renamed task" {
		t.Fatalf("expected task renamed, got %+v", got)
	}

	// Delete it from History with dd.
	m.historyIndex = 0
	victim := m.selectedTask()
	m.Update(keyMsg("d"))
	m.Update(keyMsg("d"))
	if len(m.historyData.Items) != 1 || m.historyData.Items[0].Task.ID == victim.ID {
		t.Fatalf("expected deleted task gone from history, got %+v", m.historyData.Items)
	}
	if m.historyData.CompletedCount != 1 || m.stats.DoneToday != 1 {
		t.Fatalf("expected counts to drop to 1, got completed=%d doneToday=%d", m.historyData.CompletedCount, m.stats.DoneToday)
	}
	if _, err := s.GetTask(victim.ID); err == nil {
		t.Fatalf("expected task %d deleted from store", victim.ID)
	}

	// u puts it back in History with the counts restored.
	m.Update(keyMsg("u"))
	if len(m.historyData.Items) != 2 || m.historyData.CompletedCount != 2 || m.stats.DoneToday != 2 {
		t.Fatalf("expected task restored to history, got items=%d completed=%d doneToday=%d",
			len(m.historyData.Items), m.historyData.CompletedCount, m.stats.DoneToday)
	}
}

func TestProModeHidesKeyHints(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	m := NewModel(s)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})

	hints := []string{"s start", "a:add", "W new workspace", "History [H]", "Press a to add"}
	out := m.View()
	for _, h := range hints {
		if !strings.Contains(out, h) {
			t.Fatalf("expected %q visible by default", h)
		}
	}

	// P enables pro mode and persists it.
	m.Update(keyMsg("P"))
	if !m.proMode {
		t.Fatalf("expected proMode=true after P")
	}
	if v, _ := s.GetSetting("pro_mode"); v != "1" {
		t.Fatalf("expected saved pro_mode=1, got %q", v)
	}
	m.toast = "" // ignore the confirmation toast
	out = m.View()
	for _, h := range hints {
		if strings.Contains(out, h) {
			t.Fatalf("expected %q hidden in pro mode", h)
		}
	}

	// ? still opens the cheat sheet.
	m.Update(keyMsg("?"))
	if m.mode != ModeHelp || !strings.Contains(m.View(), "Vim Keybindings") {
		t.Fatalf("expected help modal to open in pro mode")
	}
	m.Update(keyMsg("?"))

	// Setting is restored on a fresh model.
	if !NewModel(s).proMode {
		t.Fatalf("expected pro mode to be restored from settings")
	}

	// :pro off disables it.
	m.executeCommand("pro off")
	if m.proMode {
		t.Fatalf("expected proMode=false after :pro off")
	}
}

func TestTUITimerAndPomodoro(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local)
	clock := func() time.Time { return now }
	s.SetClock(clock)
	if _, err := s.CreateTask(0, "Write proposal", "", model.PriorityHigh, model.StatusTodo); err != nil {
		t.Fatalf("create task: %v", err)
	}

	m := NewModel(s)
	m.nowFn = clock
	var notified []string
	m.notifyFn = func(title, body string) { notified = append(notified, title) }
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	tick := func() {
		_, cmd := m.Update(timerTickMsg{gen: m.timerTickGen})
		runImmediateCmds(cmd)
	}

	// t starts a stopwatch; the task becomes In Progress and the header shows the clock.
	pressKey(m, "t")
	if m.timer == nil || m.timer.Mode != model.TimerStopwatch || !m.timer.Running {
		t.Fatalf("expected running stopwatch, got %+v", m.timer)
	}
	if m.tasks[0].Status != model.StatusInProgress {
		t.Fatalf("expected In Progress, got %s", m.tasks[0].Status)
	}
	now = now.Add(12*time.Minute + 34*time.Second)
	tick()
	if view := m.View(); !strings.Contains(view, "12:34") || !strings.Contains(view, "Tracking") {
		t.Fatalf("expected live timer in header")
	}

	// t and p on the timed task both pause and resume (never stop). The list clock
	// and the details "Tracked" total stay equal throughout, including while paused.
	rowClock := func() string { return m.timer.Clock(m.nowFn()) }
	tracked := func() string { return model.FormatClock(m.trackedWithLive(&m.tasks[0])) }
	for _, key := range []string{"t", "p"} {
		pressKey(m, key)
		if m.timer == nil || m.timer.Running {
			t.Fatalf("%s: expected paused timer, got %+v", key, m.timer)
		}
		now = now.Add(10 * time.Minute) // paused time must not count
		tick()
		if rowClock() != "12:34" || tracked() != "12:34" {
			t.Fatalf("%s: paused clock %s / tracked %s, want 12:34", key, rowClock(), tracked())
		}
		pressKey(m, key)
		if m.timer == nil || !m.timer.Running {
			t.Fatalf("%s: expected resumed timer", key)
		}
	}
	now = now.Add(time.Minute)
	tick()
	if rowClock() != "13:34" || tracked() != "13:34" {
		t.Fatalf("resumed clock %s / tracked %s, want 13:34", rowClock(), tracked())
	}

	// :timer stop ends it and logs the time; the row then shows the logged total.
	m.Update(keyMsg(":"))
	typeString(m, "timer stop")
	m.Update(keyMsg("enter"))
	if m.timer != nil {
		t.Fatalf("expected timer stopped, got %+v", m.timer)
	}
	if got := m.tasks[0].Tracked(); got != 13*time.Minute+34*time.Second {
		t.Fatalf("tracked = %v", got)
	}
	if view := m.View(); !strings.Contains(view, "◷ 13m") {
		t.Fatalf("expected stopped task row to show its tracked total")
	}

	// Restarting continues from the task's total instead of 00:00.
	pressKey(m, "t")
	if got := m.timer.Clock(m.nowFn()); got != "13:34" {
		t.Fatalf("restarted stopwatch clock = %s, want 13:34", got)
	}
	m.Update(keyMsg(":"))
	typeString(m, "timer stop")
	m.Update(keyMsg("enter"))

	// :timer discard ends a timer without adding its time to the task.
	m.Update(keyMsg("p"))
	now = now.Add(5 * time.Minute)
	tick()
	m.Update(keyMsg(":"))
	typeString(m, "timer discard")
	m.Update(keyMsg("enter"))
	if m.timer != nil {
		t.Fatalf("expected timer discarded, got %+v", m.timer)
	}
	if got := m.tasks[0].Tracked(); got != 13*time.Minute+34*time.Second {
		t.Fatalf("tracked after discard = %v, want unchanged 13m34s", got)
	}

	// :pomo 1/1 starts a short pomodoro; ticking past the focus session notifies.
	m.Update(keyMsg(":"))
	typeString(m, "pomo 1/1")
	m.Update(keyMsg("enter"))
	if m.timer == nil || m.timer.Mode != model.TimerPomodoro || m.timer.Config.Focus != time.Minute {
		t.Fatalf("expected 1m pomodoro, got %+v", m.timer)
	}
	now = now.Add(61 * time.Second)
	tick()
	if m.timer.Phase != model.PhaseShortBreak {
		t.Fatalf("expected short break, got %s", m.timer.Phase)
	}
	now = now.Add(61 * time.Second)
	tick()
	if !m.timer.Waiting() {
		t.Fatalf("expected waiting after break, got %+v", m.timer)
	}
	if len(notified) != 2 || notified[0] != "Pomodoro 1 done" || notified[1] != "Break over" {
		t.Fatalf("unexpected notifications: %v", notified)
	}

	// x completes the task, which also stops its timer.
	m.Update(keyMsg("x"))
	if m.timer != nil {
		t.Fatalf("expected completing the task to stop its timer, got %+v", m.timer)
	}
}

// runImmediateCmds executes a command tree so side effects like notifications
// fire, abandoning delayed commands (tea.Tick) instead of waiting on them.
func runImmediateCmds(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case msg := <-done:
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				runImmediateCmds(c)
			}
		}
	case <-time.After(20 * time.Millisecond):
	}
}

func TestTUITimerChordsAndWorkspaceCycling(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local)
	clock := func() time.Time { return now }
	s.SetClock(clock)
	work, err := s.CreateWorkspace("Work", "")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	inboxTask, _ := s.CreateTask(0, "Inbox task", "", model.PriorityMedium, model.StatusTodo)
	workTask, _ := s.CreateTask(work.ID, "Work task", "", model.PriorityMedium, model.StatusTodo)

	m := NewModel(s)
	m.nowFn = clock
	m.notifyFn = func(string, string) {}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})

	// ] / [ cycle workspaces (All -> Inbox -> Work -> All) and wrap.
	if m.wsIndex != 0 {
		t.Fatalf("expected All selected at start, got %d", m.wsIndex)
	}
	m.Update(keyMsg("]"))
	m.Update(keyMsg("]"))
	if m.currentWorkspaceName() != "Work" || len(m.tasks) != 1 || m.tasks[0].ID != workTask.ID {
		t.Fatalf("expected Work workspace with its task, got %q %+v", m.currentWorkspaceName(), m.tasks)
	}
	m.Update(keyMsg("]"))
	if m.wsIndex != 0 {
		t.Fatalf("expected ] to wrap to All, got %d", m.wsIndex)
	}
	m.Update(keyMsg("["))
	if m.currentWorkspaceName() != "Work" {
		t.Fatalf("expected [ to wrap back to Work, got %q", m.currentWorkspaceName())
	}

	// t starts the stopwatch immediately.
	m.Update(keyMsg("t"))
	if m.timer == nil || m.timer.TaskID != workTask.ID || !m.timer.Running {
		t.Fatalf("expected stopwatch on Work task, got %+v", m.timer)
	}

	// gt jumps back to the timed task from another workspace.
	m.Update(keyMsg("["))
	if m.currentWorkspaceName() != "Inbox" {
		t.Fatalf("expected Inbox, got %q", m.currentWorkspaceName())
	}
	m.Update(keyMsg("g"))
	m.Update(keyMsg("t"))
	if m.currentWorkspaceName() != "Work" || m.selectedTask() == nil || m.selectedTask().ID != workTask.ID {
		t.Fatalf("expected gt to select the timed Work task, got ws=%q sel=%+v", m.currentWorkspaceName(), m.selectedTask())
	}

	// :timer stop stops and logs the time.
	now = now.Add(10 * time.Minute)
	m.Update(keyMsg(":"))
	typeString(m, "timer stop")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.timer != nil {
		t.Fatalf("expected :timer stop to stop the timer, got %+v", m.timer)
	}
	if got := m.tasks[0].Tracked(); got != 10*time.Minute {
		t.Fatalf("tracked after stop = %v, want 10m", got)
	}

	// X discards the session: tracked time is unchanged.
	m.Update(keyMsg("t"))
	now = now.Add(5 * time.Minute)
	m.Update(keyMsg("X"))
	if m.timer != nil {
		t.Fatalf("expected X to discard the timer, got %+v", m.timer)
	}
	if got := m.tasks[0].Tracked(); got != 10*time.Minute {
		t.Fatalf("tracked after X = %v, want 10m", got)
	}
	if m.tasks[0].Status != model.StatusInProgress {
		t.Fatalf("X must not toggle Done, got %s", m.tasks[0].Status)
	}
	_ = inboxTask

	// L no longer toggles the workspace badge position.
	before := m.workspaceBadgeLeft
	m.Update(keyMsg("L"))
	if m.workspaceBadgeLeft != before {
		t.Fatalf("expected L to be unbound")
	}
}

func TestNotesView(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.Local)
	clock := func() time.Time { return now }
	s.SetClock(clock)
	work, _ := s.CreateWorkspace("Work", "")
	task, _ := s.CreateTask(0, "A task", "", model.PriorityMedium, model.StatusTodo)

	m := NewModel(s)
	m.nowFn = clock
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})

	// N opens the Notes view; it starts empty.
	m.Update(keyMsg("N"))
	if m.view != ViewNotes || len(m.notes) != 0 {
		t.Fatalf("expected empty Notes view, got view=%v notes=%+v", m.view, m.notes)
	}
	if out := m.View(); !strings.Contains(out, "No notes yet") {
		t.Fatalf("expected empty-state hint, got:\n%s", out)
	}

	// a opens the note form; Enter adds a line, Ctrl+S saves.
	m.Update(keyMsg("a"))
	if m.mode != ModeNoteForm {
		t.Fatalf("expected ModeNoteForm, got %v", m.mode)
	}
	typeString(m, "Gift ideas")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	typeString(m, "a book")
	if m.mode != ModeNoteForm {
		t.Fatalf("Enter must not save a note, got mode %v", m.mode)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.mode != ModeNormal || len(m.notes) != 1 || m.notes[0].Body != "Gift ideas\na book" {
		t.Fatalf("expected note saved, got mode=%v notes=%+v", m.mode, m.notes)
	}
	if out := m.View(); !strings.Contains(out, "Gift ideas") || !strings.Contains(out, "a book") {
		t.Fatalf("expected note in list and detail pane, got:\n%s", out)
	}

	// Task keys do nothing to tasks from the Notes view.
	m.Update(keyMsg("x"))
	if got, _ := s.GetTask(task.ID); got.Status != model.StatusTodo {
		t.Fatalf("x in Notes view changed a task: %s", got.Status)
	}

	// :note quick-adds into the current workspace.
	now = now.Add(time.Minute)
	m.Update(keyMsg(":"))
	typeString(m, "note Deploy URL")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.notes) != 2 || m.selectedNote().Headline() != "Deploy URL" {
		t.Fatalf("expected :note to add and select a note, got %+v", m.notes)
	}

	// e edits the selected note.
	m.Update(keyMsg("e"))
	typeString(m, "!")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.selectedNote().Body != "Deploy URL!" {
		t.Fatalf("expected edited note, got %q", m.selectedNote().Body)
	}

	// m moves it to Work; the sidebar then filters notes by workspace.
	m.Update(keyMsg("m"))
	if m.mode != ModeMovePicker {
		t.Fatalf("expected move picker, got %v", m.mode)
	}
	m.Update(keyMsg("j"))
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if n, _ := s.GetNote(m.notes[0].ID); n.WorkspaceID != work.ID {
		t.Fatalf("expected note moved to Work, got %+v", n)
	}
	m.Update(keyMsg("]"))
	m.Update(keyMsg("]"))
	if m.currentWorkspaceName() != "Work" || len(m.notes) != 1 || m.notes[0].Headline() != "Deploy URL!" {
		t.Fatalf("expected only the Work note, got %q %+v", m.currentWorkspaceName(), m.notes)
	}

	// dd deletes right away; u brings it back.
	m.Update(keyMsg("d"))
	m.Update(keyMsg("d"))
	if len(m.notes) != 0 {
		t.Fatalf("expected note deleted, got %+v", m.notes)
	}
	m.Update(keyMsg("u"))
	if len(m.notes) != 1 {
		t.Fatalf("expected u to restore the note, got %+v", m.notes)
	}

	// The tasks are untouched, and N returns to them.
	m.Update(keyMsg("N"))
	if m.view != ViewTasks {
		t.Fatalf("expected N to return to Tasks, got %v", m.view)
	}
	if got, _ := s.ListTasks(model.TaskFilter{}); len(got) != 1 {
		t.Fatalf("expected the task untouched, got %+v", got)
	}

	// Notes view and note form fit small and large terminals.
	m.Update(keyMsg("N"))
	for _, sz := range [][2]int{{80, 24}, {120, 34}, {90, 18}} {
		m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		for _, mode := range []InputMode{ModeNormal, ModeNoteForm} {
			m.mode = mode
			out := m.View()
			if h := lipgloss.Height(out); h > sz[1] {
				t.Errorf("notes mode %v at %dx%d overflowed height: %d", mode, sz[0], sz[1], h)
			}
			if w := lipgloss.Width(out); w > sz[0] {
				t.Errorf("notes mode %v at %dx%d overflowed width: %d", mode, sz[0], sz[1], w)
			}
		}
	}
	m.mode = ModeNormal
}
