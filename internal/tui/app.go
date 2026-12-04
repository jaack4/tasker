package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jaack4/tasker/internal/model"
	"github.com/jaack4/tasker/internal/notify"
	"github.com/jaack4/tasker/internal/store"
)

// ViewMode switches between the main Tasks/Workspaces view, the Notes view, and
// the History day-by-day view.
type ViewMode int

const (
	ViewTasks ViewMode = iota
	ViewHistory
	ViewNotes
)

// PaneFocus tracks which pane is focused in ViewTasks.
type PaneFocus int

const (
	FocusSidebar PaneFocus = iota
	FocusTasks
)

// InputMode tracks modal / overlay / bar input states.
type InputMode int

const (
	ModeNormal InputMode = iota
	ModeSearch
	ModeCommand
	ModeTaskForm
	ModeWorkspaceForm
	ModeStatusPicker
	ModeMovePicker
	ModeThemePicker
	ModeConfirmDelete
	ModeHelp
	ModeNoteForm
)

type toastClearMsg struct {
	id int
}

// Model is the root Bubble Tea application state.
type Model struct {
	store  *store.Store
	width  int
	height int

	view  ViewMode
	focus PaneFocus

	// Workspaces (wsIndex 0 == virtual "All", wsIndex >= 1 == workspaces[wsIndex-1])
	workspaces []model.Workspace
	wsIndex    int

	// Tasks view state
	tasks              []model.Task
	taskIndex          int
	taskScroll         int
	showCompleted      bool
	showDetail         bool
	workspaceBadgeLeft bool
	sidebarCollapsed   bool
	proMode            bool
	searchQuery        string
	selectedEvents     []model.TaskEvent

	// Notes view state (shares the workspace sidebar and search query with Tasks)
	notes      []model.Note
	noteIndex  int
	noteScroll int

	// History view state
	historyDate          time.Time
	historyCompletedOnly bool
	historyWorkspaceID   int64 // 0 = All workspaces
	historyData          *model.DayHistory
	historyCounts        map[string]model.DayCount
	historyIndex         int
	historyScroll        int
	historyEvents        []model.TaskEvent

	// Header summary stats
	stats store.Stats

	// Active task timer (persisted in the store; nil when none is running)
	timer         *model.Timer
	timerTickGen  int
	notifyEnabled bool
	notifyFn      func(title, body string)

	// Vim chord state ("g" for gg/gt, "d" for dd)
	pendingKey string

	// Input / modal state
	mode         InputMode
	searchInput  textinput.Model
	commandInput textinput.Model

	// Task add/edit form
	editingTaskID    int64 // 0 = creating new task
	formFocus        int   // 0=title, 1=priority, 2=status, 3=workspace, 4=notes
	titleInput       textinput.Model
	notesInput       textarea.Model
	formPriority     model.Priority
	formStatus       model.Status
	formWorkspaceIdx int // index into m.workspaces

	// Note add/edit form
	editingNoteID int64 // 0 = creating new note
	noteFormFocus int   // 0=body, 1=workspace
	noteFormWsIdx int   // index into m.workspaces
	noteBodyInput textarea.Model

	// Workspace add/rename form
	editingWsID int64 // 0 = creating new workspace
	wsNameInput textinput.Model
	wsColorIdx  int
	wsFormFocus int // 0=name, 1=color

	// Status / Move / Theme picker
	pickerIdx     int
	prevThemeName string

	// Confirm delete modal
	deleteKind  string // only "workspace": tasks delete right away (u undoes)
	deleteID    int64
	deleteLabel string

	// Undoable task changes made this session, most recent last; u / :undo
	// reverts them one at a time.
	undoStack []undoEntry

	// Toast feedback
	toast     string
	toastKind string // "info", "success", "error"
	toastID   int

	nowFn func() time.Time
}

// NewModel initializes the TUI model backed by s.
func NewModel(s *store.Store) *Model {
	searchIn := textinput.New()
	searchIn.Prompt = "/ "
	searchIn.Placeholder = "search tasks..."
	searchIn.CharLimit = 120

	cmdIn := textinput.New()
	cmdIn.Prompt = ":"
	cmdIn.Placeholder = "command (add, note, ws, pomo 50/10, timer stop, date 3d, theme, q)"
	cmdIn.CharLimit = 200

	titleIn := textinput.New()
	titleIn.Placeholder = "What needs to be done?"
	titleIn.CharLimit = 200

	notesIn := textarea.New()
	notesIn.Placeholder = "Optional notes, links, or context..."
	notesIn.SetHeight(5)
	notesIn.ShowLineNumbers = false

	noteBodyIn := textarea.New()
	noteBodyIn.Placeholder = "Anything worth keeping: an idea, a link, a snippet..."
	noteBodyIn.ShowLineNumbers = false
	noteBodyIn.SetHeight(8)

	wsNameIn := textinput.New()
	wsNameIn.Placeholder = "Workspace name (e.g. Work, Personal, Side Project)"
	wsNameIn.CharLimit = 40

	now := time.Now()
	today := localMidnight(now)

	m := &Model{
		store:                s,
		width:                110,
		height:               32,
		view:                 ViewTasks,
		focus:                FocusTasks,
		showDetail:           true,
		historyDate:          today,
		historyCompletedOnly: true,
		historyCounts:        make(map[string]model.DayCount),
		searchInput:          searchIn,
		commandInput:         cmdIn,
		titleInput:           titleIn,
		notesInput:           notesIn,
		noteBodyInput:        noteBodyIn,
		wsNameInput:          wsNameIn,
		nowFn:                time.Now,
		notifyEnabled:        true,
		notifyFn:             notify.Send,
	}
	m.reloadAll()
	if savedTheme, err := s.GetSetting("theme"); err == nil && savedTheme != "" {
		ApplyTheme(savedTheme)
	}
	if savedPos, err := s.GetSetting("workspace_badge_pos"); err == nil && strings.EqualFold(savedPos, "left") {
		m.workspaceBadgeLeft = true
	}
	if v, err := s.GetSetting("sidebar_collapsed"); err == nil && v == "1" {
		m.sidebarCollapsed = true
	}
	if v, err := s.GetSetting("pro_mode"); err == nil && v == "1" {
		m.proMode = true
	}
	if v, err := s.GetSetting("timer_notify"); err == nil && v == "0" {
		m.notifyEnabled = false
	}
	return m
}

// Run launches the interactive Bubble Tea program.
func Run(s *store.Store) error {
	return RunWithTheme(s, "")
}

// RunWithTheme launches the interactive Bubble Tea program with an optional theme override.
func RunWithTheme(s *store.Store, themeOverride string) error {
	m := NewModel(s)
	if strings.TrimSpace(themeOverride) != "" {
		if _, ok := ApplyTheme(themeOverride); !ok {
			return fmt.Errorf("unknown theme %q (valid: %s)", themeOverride, strings.Join(BuiltinThemeNames(), ", "))
		}
	}
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func (m *Model) Init() tea.Cmd {
	return m.scheduleTimerTick()
}

func localMidnight(t time.Time) time.Time {
	lt := t.Local()
	return time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, lt.Location())
}

func (m *Model) today() time.Time {
	return localMidnight(m.nowFn())
}

func (m *Model) todayStr() string {
	return m.today().Format("2006-01-02")
}

func (m *Model) currentWorkspaceID() int64 {
	if m.wsIndex <= 0 || m.wsIndex > len(m.workspaces) {
		return 0
	}
	return m.workspaces[m.wsIndex-1].ID
}

func (m *Model) currentWorkspaceName() string {
	if m.wsIndex <= 0 || m.wsIndex > len(m.workspaces) {
		return "All"
	}
	return m.workspaces[m.wsIndex-1].Name
}

func (m *Model) selectedTask() *model.Task {
	if m.view == ViewHistory {
		if m.historyData == nil || m.historyIndex < 0 || m.historyIndex >= len(m.historyData.Items) {
			return nil
		}
		t := m.historyData.Items[m.historyIndex].Task
		return &t
	}
	if m.taskIndex < 0 || m.taskIndex >= len(m.tasks) {
		return nil
	}
	t := m.tasks[m.taskIndex]
	return &t
}

func (m *Model) reloadAll() {
	ws, err := m.store.ListWorkspaces()
	if err == nil {
		m.workspaces = ws
		if m.wsIndex > len(m.workspaces) {
			m.wsIndex = len(m.workspaces)
		}
	}
	// Sync the timer first: reading it logs any focus time that elapsed, which the
	// task totals below should include. Pick up a timer that was started, stopped,
	// or switched (e.g. finishing a task stops its timer); phase changes are left
	// to syncTimer so it can notify.
	if t, err := m.store.GetTimer(); err == nil && (t == nil || m.timer == nil || t.TaskID != m.timer.TaskID) {
		m.timer = t
	}
	m.reloadTasks(0)
	m.reloadNotes(0)
	m.reloadHistory()
	m.reloadStats()
}

func (m *Model) reloadStats() {
	if st, err := m.store.GetStats(m.todayStr()); err == nil {
		m.stats = st
	}
}

func (m *Model) reloadTasks(preferTaskID int64) {
	prevID := preferTaskID
	if prevID == 0 && m.taskIndex >= 0 && m.taskIndex < len(m.tasks) {
		prevID = m.tasks[m.taskIndex].ID
	}

	tasks, err := m.store.ListTasks(model.TaskFilter{
		WorkspaceID:      m.currentWorkspaceID(),
		IncludeCompleted: m.showCompleted,
		Search:           m.searchQuery,
	})
	if err != nil {
		m.setToast("error", "Load tasks failed: "+err.Error())
		return
	}
	m.tasks = tasks

	if len(m.tasks) == 0 {
		m.taskIndex = 0
		m.taskScroll = 0
		m.selectedEvents = nil
		return
	}

	if prevID != 0 {
		for i, t := range m.tasks {
			if t.ID == prevID {
				m.taskIndex = i
				break
			}
		}
	}
	if m.taskIndex >= len(m.tasks) {
		m.taskIndex = len(m.tasks) - 1
	}
	if m.taskIndex < 0 {
		m.taskIndex = 0
	}
	m.ensureTaskScroll()
	m.reloadSelectedTaskEvents()
}

func (m *Model) reloadSelectedTaskEvents() {
	t := m.selectedTask()
	if t == nil {
		if m.view == ViewHistory {
			m.historyEvents = nil
		} else {
			m.selectedEvents = nil
		}
		return
	}
	evs, err := m.store.ListTaskEvents(t.ID)
	if err != nil {
		return
	}
	if m.view == ViewHistory {
		m.historyEvents = evs
	} else {
		m.selectedEvents = evs
	}
}

func (m *Model) reloadHistory() {
	dateStr := m.historyDate.Format("2006-01-02")
	hist, err := m.store.GetDayHistory(dateStr, m.historyWorkspaceID, m.historyCompletedOnly)
	if err == nil {
		m.historyData = hist
	}

	// Fetch a generous window of day counts around historyDate for the strip.
	start := m.historyDate.AddDate(0, 0, -14).Format("2006-01-02")
	end := m.historyDate.AddDate(0, 0, 14).Format("2006-01-02")
	if counts, err := m.store.GetDayCounts(start, end, m.historyWorkspaceID); err == nil {
		m.historyCounts = counts
	}

	if m.historyData == nil || len(m.historyData.Items) == 0 {
		m.historyIndex = 0
		m.historyScroll = 0
		m.historyEvents = nil
		return
	}
	if m.historyIndex >= len(m.historyData.Items) {
		m.historyIndex = len(m.historyData.Items) - 1
	}
	if m.historyIndex < 0 {
		m.historyIndex = 0
	}
	m.ensureHistoryScroll()
	if m.view == ViewHistory {
		m.reloadSelectedTaskEvents()
	}
}

func (m *Model) setToast(kind, msg string) tea.Cmd {
	m.toast = msg
	m.toastKind = kind
	m.toastID++
	id := m.toastID
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg {
		return toastClearMsg{id: id}
	})
}

func (m *Model) taskViewportHeight() int {
	h := m.height - 8
	if h < 4 {
		h = 4
	}
	return h
}

func (m *Model) historyViewportHeight() int {
	h := m.height - 14
	if h < 4 {
		h = 4
	}
	return h
}

func (m *Model) ensureTaskScroll() {
	vh := m.taskViewportHeight()
	if m.taskIndex < m.taskScroll {
		m.taskScroll = m.taskIndex
	}
	if m.taskIndex >= m.taskScroll+vh {
		m.taskScroll = m.taskIndex - vh + 1
	}
	if m.taskScroll < 0 {
		m.taskScroll = 0
	}
}

func (m *Model) ensureHistoryScroll() {
	vh := m.historyViewportHeight()
	if m.historyIndex < m.historyScroll {
		m.historyScroll = m.historyIndex
	}
	if m.historyIndex >= m.historyScroll+vh {
		m.historyScroll = m.historyIndex - vh + 1
	}
	if m.historyScroll < 0 {
		m.historyScroll = 0
	}
}

// Update handles Bubble Tea messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ensureTaskScroll()
		m.ensureNoteScroll()
		m.ensureHistoryScroll()
		return m, nil

	case toastClearMsg:
		if msg.id == m.toastID {
			m.toast = ""
		}
		return m, nil

	case timerTickMsg:
		return m.handleTimerTick(msg)

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case ModeSearch:
			return m.updateSearch(msg)
		case ModeCommand:
			return m.updateCommand(msg)
		case ModeTaskForm:
			return m.updateTaskForm(msg)
		case ModeNoteForm:
			return m.updateNoteForm(msg)
		case ModeWorkspaceForm:
			return m.updateWorkspaceForm(msg)
		case ModeStatusPicker:
			return m.updateStatusPicker(msg)
		case ModeMovePicker:
			return m.updateMovePicker(msg)
		case ModeThemePicker:
			return m.updateThemePicker(msg)
		case ModeConfirmDelete:
			return m.updateConfirmDelete(msg)
		case ModeHelp:
			return m.updateHelp(msg)
		default:
			return m.updateNormal(msg)
		}
	}
	return m, nil
}

// --- Normal Mode Keybindings ---

func (m *Model) updateNormal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	// Handle second key of vim two-key chords (gg, gt, dd).
	if m.pendingKey != "" {
		prev := m.pendingKey
		m.pendingKey = ""
		if prev == "g" && k == "g" {
			m.moveTop()
			return m, nil
		}
		if prev == "g" && k == "t" {
			return m.actionJumpToTimedTask()
		}
		if prev == "d" && k == "d" {
			return m.openDeleteConfirm()
		}
		// Not a recognized chord; fall through and process k normally.
	}

	switch k {
	case "q":
		return m, tea.Quit
	case "?":
		m.mode = ModeHelp
		return m, nil
	case "/":
		if m.view == ViewHistory {
			m.view = ViewTasks
		}
		m.mode = ModeSearch
		m.searchInput.Placeholder = "search tasks..."
		if m.view == ViewNotes {
			m.searchInput.Placeholder = "search notes..."
		}
		m.searchInput.SetValue(m.searchQuery)
		m.searchInput.CursorEnd()
		m.searchInput.Focus()
		return m, textinput.Blink
	case ":":
		m.mode = ModeCommand
		m.commandInput.SetValue("")
		m.commandInput.Focus()
		return m, textinput.Blink
	case "H":
		if m.view == ViewHistory {
			m.setView(ViewTasks)
		} else {
			m.setView(ViewHistory)
		}
		return m, nil
	case "N":
		if m.view == ViewNotes {
			m.setView(ViewTasks)
		} else {
			m.setView(ViewNotes)
		}
		return m, nil
	case "i":
		m.showDetail = !m.showDetail
		return m, nil
	case "W":
		m.openWorkspaceForm(nil)
		return m, textinput.Blink
	case "T":
		m.openThemePicker()
		return m, nil
	case "B":
		return m.setSidebarCollapsed(!m.sidebarCollapsed)
	case "P":
		return m.setProMode(!m.proMode)
	case "g":
		m.pendingKey = "g"
		return m, nil
	case "d":
		m.pendingKey = "d"
		return m, nil
	case "G":
		m.moveBottom()
		return m, nil
	case "u":
		return m.actionUndo()
	case "esc":
		if m.searchQuery != "" {
			m.searchQuery = ""
			m.reloadTasks(0)
			m.reloadNotes(0)
			return m, m.setToast("info", "Cleared search filter")
		}
		if m.view != ViewTasks {
			m.setView(ViewTasks)
		}
		return m, nil
	}

	switch m.view {
	case ViewHistory:
		return m.updateHistoryNormal(k)
	case ViewNotes:
		return m.updateNotesNormal(k)
	}
	return m.updateTasksNormal(k)
}

func (m *Model) updateTasksNormal(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "h", "left":
		m.focus = FocusSidebar
		return m, nil
	case "l", "right":
		m.focus = FocusTasks
		return m, nil
	case "tab", "shift+tab":
		if m.focus == FocusSidebar {
			m.focus = FocusTasks
		} else {
			m.focus = FocusSidebar
		}
		return m, nil
	case "j", "down":
		m.moveDown(1)
		return m, nil
	case "k", "up":
		m.moveUp(1)
		return m, nil
	case "ctrl+d":
		m.moveDown(m.taskViewportHeight() / 2)
		return m, nil
	case "ctrl+u":
		m.moveUp(m.taskViewportHeight() / 2)
		return m, nil
	case "[":
		m.cycleWorkspace(-1)
		return m, nil
	case "]":
		m.cycleWorkspace(1)
		return m, nil
	case "c":
		m.showCompleted = !m.showCompleted
		m.reloadTasks(0)
		if m.showCompleted {
			return m, m.setToast("info", "Showing completed & cancelled tasks")
		}
		return m, m.setToast("info", "Showing active tasks only")
	}

	// Sidebar-specific actions
	if m.focus == FocusSidebar {
		switch k {
		case "enter":
			m.focus = FocusTasks
			return m, nil
		case "a", "o", "n":
			m.openWorkspaceForm(nil)
			return m, textinput.Blink
		case "r", "e":
			if m.wsIndex == 0 {
				return m, m.setToast("info", `"All" is a virtual workspace`)
			}
			ws := m.workspaces[m.wsIndex-1]
			m.openWorkspaceForm(&ws)
			return m, textinput.Blink
		}
		return m, nil
	}

	// Task list actions
	switch k {
	case "a", "o":
		m.openTaskForm(nil)
		return m, textinput.Blink
	case "e", "enter":
		if t := m.selectedTask(); t != nil {
			m.openTaskForm(t)
			return m, textinput.Blink
		}
		return m, nil
	case "s":
		return m.actionStartSelected()
	case "x", " ":
		return m.actionToggleDoneSelected()
	case "b":
		return m.actionToggleBlockedSelected()
	case "t":
		return m.actionTimerToggle()
	case "X":
		return m.actionTimerDiscard()
	case "p":
		return m.actionPomodoro()
	case "S":
		if t := m.selectedTask(); t != nil {
			m.mode = ModeStatusPicker
			m.pickerIdx = 0
			for i, st := range model.AllStatuses {
				if st == t.Status {
					m.pickerIdx = i
					break
				}
			}
		}
		return m, nil
	case "m":
		if t := m.selectedTask(); t != nil {
			m.mode = ModeMovePicker
			m.pickerIdx = 0
			for i, w := range m.workspaces {
				if w.ID == t.WorkspaceID {
					m.pickerIdx = i
					break
				}
			}
		}
		return m, nil
	case "1":
		return m.actionSetPriority(model.PriorityUrgent)
	case "2":
		return m.actionSetPriority(model.PriorityHigh)
	case "3":
		return m.actionSetPriority(model.PriorityMedium)
	case "4":
		return m.actionSetPriority(model.PriorityLow)
	}
	return m, nil
}

func (m *Model) updateHistoryNormal(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "h", "left", "[":
		m.historyDate = m.historyDate.AddDate(0, 0, -1)
		m.historyIndex = 0
		m.historyScroll = 0
		m.reloadHistory()
		return m, nil
	case "l", "right", "]":
		m.historyDate = m.historyDate.AddDate(0, 0, 1)
		m.historyIndex = 0
		m.historyScroll = 0
		m.reloadHistory()
		return m, nil
	case "{":
		m.historyDate = m.historyDate.AddDate(0, 0, -7)
		m.historyIndex = 0
		m.historyScroll = 0
		m.reloadHistory()
		return m, nil
	case "}":
		m.historyDate = m.historyDate.AddDate(0, 0, 7)
		m.historyIndex = 0
		m.historyScroll = 0
		m.reloadHistory()
		return m, nil
	case "t":
		m.historyDate = m.today()
		m.historyIndex = 0
		m.historyScroll = 0
		m.reloadHistory()
		return m, m.setToast("info", "Jumped to Today")
	case "p", "<":
		return m.jumpAdjacentHistoryDay(false)
	case "n", ">":
		return m.jumpAdjacentHistoryDay(true)
	case "f", "tab":
		m.historyCompletedOnly = !m.historyCompletedOnly
		m.historyIndex = 0
		m.historyScroll = 0
		m.reloadHistory()
		if m.historyCompletedOnly {
			return m, m.setToast("info", "History: Completed tasks")
		}
		return m, m.setToast("info", "History: All day activity")
	case "w":
		// Cycle workspace filter: All -> each workspace -> All
		if m.historyWorkspaceID == 0 {
			if len(m.workspaces) > 0 {
				m.historyWorkspaceID = m.workspaces[0].ID
			}
		} else {
			next := int64(0)
			for i, ws := range m.workspaces {
				if ws.ID == m.historyWorkspaceID {
					if i+1 < len(m.workspaces) {
						next = m.workspaces[i+1].ID
					}
					break
				}
			}
			m.historyWorkspaceID = next
		}
		m.historyIndex = 0
		m.historyScroll = 0
		m.reloadHistory()
		return m, nil
	case "j", "down":
		m.moveDown(1)
		return m, nil
	case "k", "up":
		m.moveUp(1)
		return m, nil
	case "ctrl+d":
		m.moveDown(m.historyViewportHeight() / 2)
		return m, nil
	case "ctrl+u":
		m.moveUp(m.historyViewportHeight() / 2)
		return m, nil
	case "e", "enter":
		if t := m.selectedTask(); t != nil {
			m.openTaskForm(t)
			return m, textinput.Blink
		}
		return m, nil
	case "x", " ":
		return m.actionToggleDoneSelected()
	case "s":
		return m.actionStartSelected()
	case "1":
		return m.actionSetPriority(model.PriorityUrgent)
	case "2":
		return m.actionSetPriority(model.PriorityHigh)
	case "3":
		return m.actionSetPriority(model.PriorityMedium)
	case "4":
		return m.actionSetPriority(model.PriorityLow)
	}
	return m, nil
}

func (m *Model) jumpAdjacentHistoryDay(forward bool) (tea.Model, tea.Cmd) {
	dateStr := m.historyDate.Format("2006-01-02")
	found, err := m.store.FindAdjacentActiveDate(dateStr, m.historyWorkspaceID, m.historyCompletedOnly, forward)
	if errors.Is(err, store.ErrNotFound) {
		dir := "earlier"
		if forward {
			dir = "later"
		}
		return m, m.setToast("info", "No "+dir+" day with matching activity")
	}
	if err != nil {
		return m, m.setToast("error", err.Error())
	}
	parsed, err := time.ParseInLocation("2006-01-02", found, time.Local)
	if err != nil {
		return m, nil
	}
	m.historyDate = parsed
	m.historyIndex = 0
	m.historyScroll = 0
	m.reloadHistory()
	return m, nil
}

// --- List Movement Helpers ---

func (m *Model) moveDown(delta int) {
	if delta < 1 {
		delta = 1
	}
	if m.view == ViewHistory {
		if m.historyData == nil || len(m.historyData.Items) == 0 {
			return
		}
		m.historyIndex = min(len(m.historyData.Items)-1, m.historyIndex+delta)
		m.ensureHistoryScroll()
		m.reloadSelectedTaskEvents()
		return
	}
	if m.focus == FocusSidebar {
		m.selectWorkspace(min(len(m.workspaces), m.wsIndex+delta))
		return
	}
	if m.view == ViewNotes {
		if len(m.notes) > 0 {
			m.noteIndex = min(len(m.notes)-1, m.noteIndex+delta)
			m.ensureNoteScroll()
		}
		return
	}
	if len(m.tasks) == 0 {
		return
	}
	m.taskIndex = min(len(m.tasks)-1, m.taskIndex+delta)
	m.ensureTaskScroll()
	m.reloadSelectedTaskEvents()
}

func (m *Model) moveUp(delta int) {
	if delta < 1 {
		delta = 1
	}
	if m.view == ViewHistory {
		if m.historyData == nil || len(m.historyData.Items) == 0 {
			return
		}
		m.historyIndex = max(0, m.historyIndex-delta)
		m.ensureHistoryScroll()
		m.reloadSelectedTaskEvents()
		return
	}
	if m.focus == FocusSidebar {
		m.selectWorkspace(max(0, m.wsIndex-delta))
		return
	}
	if m.view == ViewNotes {
		m.noteIndex = max(0, m.noteIndex-delta)
		m.ensureNoteScroll()
		return
	}
	if len(m.tasks) == 0 {
		return
	}
	m.taskIndex = max(0, m.taskIndex-delta)
	m.ensureTaskScroll()
	m.reloadSelectedTaskEvents()
}

// cycleWorkspace selects the previous (-1) or next (+1) workspace, wrapping
// around and including the virtual "All" entry at index 0.
func (m *Model) cycleWorkspace(delta int) {
	n := len(m.workspaces) + 1
	m.selectWorkspace(((m.wsIndex+delta)%n + n) % n)
}

// selectWorkspace switches the sidebar selection (0 == "All") and reloads the
// task and note lists from the top.
func (m *Model) selectWorkspace(idx int) {
	m.wsIndex = idx
	m.taskIndex, m.taskScroll = 0, 0
	m.noteIndex, m.noteScroll = 0, 0
	m.reloadTasks(0)
	m.reloadNotes(0)
}

func (m *Model) moveTop() {
	if m.view == ViewHistory {
		m.historyIndex = 0
		m.historyScroll = 0
		m.reloadSelectedTaskEvents()
		return
	}
	if m.focus == FocusSidebar {
		m.selectWorkspace(0)
		return
	}
	if m.view == ViewNotes {
		m.noteIndex, m.noteScroll = 0, 0
		return
	}
	m.taskIndex = 0
	m.taskScroll = 0
	m.reloadSelectedTaskEvents()
}

func (m *Model) moveBottom() {
	if m.view == ViewHistory {
		if m.historyData != nil && len(m.historyData.Items) > 0 {
			m.historyIndex = len(m.historyData.Items) - 1
			m.ensureHistoryScroll()
			m.reloadSelectedTaskEvents()
		}
		return
	}
	if m.focus == FocusSidebar {
		m.selectWorkspace(len(m.workspaces))
		return
	}
	if m.view == ViewNotes {
		if len(m.notes) > 0 {
			m.noteIndex = len(m.notes) - 1
			m.ensureNoteScroll()
		}
		return
	}
	if len(m.tasks) > 0 {
		m.taskIndex = len(m.tasks) - 1
		m.ensureTaskScroll()
		m.reloadSelectedTaskEvents()
	}
}

// --- Direct Task Actions ---

func (m *Model) actionStartSelected() (tea.Model, tea.Cmd) {
	t := m.selectedTask()
	if t == nil {
		return m, nil
	}
	if t.Status == model.StatusInProgress {
		return m, m.setToast("info", fmt.Sprintf("Already in progress: %s", truncateLine(t.Title, 40)))
	}
	updated, err := m.changeStatus(t.ID, model.StatusInProgress)
	if err != nil {
		return m, m.setToast("error", err.Error())
	}
	m.reloadAll()
	if m.view == ViewTasks {
		m.reloadTasks(updated.ID)
	}
	return m, m.setToast("info", fmt.Sprintf("▶ Started: %s", truncateLine(updated.Title, 42)))
}

func (m *Model) actionToggleDoneSelected() (tea.Model, tea.Cmd) {
	t := m.selectedTask()
	if t == nil {
		return m, nil
	}
	next := model.StatusDone
	if t.Status == model.StatusDone {
		next = model.StatusTodo
	}
	updated, err := m.changeStatus(t.ID, next)
	if err != nil {
		return m, m.setToast("error", err.Error())
	}
	m.reloadAll()
	if updated.Status == model.StatusDone {
		return m, m.setToast("success", fmt.Sprintf("✓ Completed: %s · u to undo", truncateLine(updated.Title, 36)))
	}
	return m, m.setToast("info", fmt.Sprintf("↺ Reopened: %s", truncateLine(updated.Title, 42)))
}

func (m *Model) actionToggleBlockedSelected() (tea.Model, tea.Cmd) {
	t := m.selectedTask()
	if t == nil {
		return m, nil
	}
	next := model.StatusBlocked
	if t.Status == model.StatusBlocked {
		next = model.StatusTodo
	}
	updated, err := m.changeStatus(t.ID, next)
	if err != nil {
		return m, m.setToast("error", err.Error())
	}
	m.reloadAll()
	if m.view == ViewTasks {
		m.reloadTasks(updated.ID)
	}
	return m, m.setToast("info", fmt.Sprintf("%s %s: %s", updated.Status.Icon(), updated.Status.Label(), truncateLine(updated.Title, 38)))
}

func (m *Model) actionSetPriority(p model.Priority) (tea.Model, tea.Cmd) {
	t := m.selectedTask()
	if t == nil {
		return m, nil
	}
	updated, err := m.store.SetTaskPriority(t.ID, p)
	if err != nil {
		return m, m.setToast("error", err.Error())
	}
	m.reloadAll()
	if m.view == ViewTasks {
		m.reloadTasks(updated.ID)
	}
	return m, m.setToast("info", fmt.Sprintf("Priority %s (%s): %s", p.Short(), p.Label(), truncateLine(updated.Title, 34)))
}

// --- Modal Openers & Handlers ---

func (m *Model) openTaskForm(existing *model.Task) {
	m.mode = ModeTaskForm
	m.formFocus = 0
	if existing != nil {
		m.editingTaskID = existing.ID
		m.titleInput.SetValue(existing.Title)
		m.notesInput.SetValue(existing.Notes)
		m.formPriority = existing.Priority
		m.formStatus = existing.Status
		m.formWorkspaceIdx = 0
		for i, w := range m.workspaces {
			if w.ID == existing.WorkspaceID {
				m.formWorkspaceIdx = i
				break
			}
		}
	} else {
		m.editingTaskID = 0
		m.titleInput.SetValue("")
		m.notesInput.SetValue("")
		m.formPriority = model.PriorityMedium
		m.formStatus = model.StatusTodo
		m.formWorkspaceIdx = 0
		if m.wsIndex > 0 && m.wsIndex-1 < len(m.workspaces) {
			m.formWorkspaceIdx = m.wsIndex - 1
		}
	}
	m.titleInput.CursorEnd()
	m.titleInput.Focus()
	m.notesInput.Blur()
}

func (m *Model) openWorkspaceForm(existing *model.Workspace) {
	m.mode = ModeWorkspaceForm
	m.wsFormFocus = 0
	palette := store.WorkspacePalette()
	if existing != nil {
		m.editingWsID = existing.ID
		m.wsNameInput.SetValue(existing.Name)
		m.wsColorIdx = 0
		for i, c := range palette {
			if strings.EqualFold(c, existing.Color) {
				m.wsColorIdx = i
				break
			}
		}
	} else {
		m.editingWsID = 0
		m.wsNameInput.SetValue("")
		m.wsColorIdx = len(m.workspaces) % len(palette)
	}
	m.wsNameInput.CursorEnd()
	m.wsNameInput.Focus()
}

func (m *Model) openDeleteConfirm() (tea.Model, tea.Cmd) {
	if m.view != ViewHistory && m.focus == FocusSidebar {
		if m.wsIndex == 0 {
			return m, m.setToast("info", `"All" cannot be deleted`)
		}
		ws := m.workspaces[m.wsIndex-1]
		if strings.EqualFold(ws.Name, store.DefaultWorkspaceName) {
			return m, m.setToast("info", "Inbox cannot be deleted")
		}
		m.deleteKind = "workspace"
		m.deleteID = ws.ID
		m.deleteLabel = ws.Name
		m.mode = ModeConfirmDelete
		return m, nil
	}
	if m.view == ViewNotes {
		return m.actionDeleteNote()
	}
	return m.actionDeleteSelected()
}

// actionDeleteSelected (dd) deletes the selected task immediately; it is a soft
// delete, so u / :undo can bring it back.
func (m *Model) actionDeleteSelected() (tea.Model, tea.Cmd) {
	t := m.selectedTask()
	if t == nil {
		return m, nil
	}
	if err := m.store.DeleteTask(t.ID); err != nil {
		return m, m.setToast("error", err.Error())
	}
	m.pushUndo(undoEntry{deletedTaskID: t.ID})
	m.reloadAll()
	return m, m.setToast("success", fmt.Sprintf("Deleted: %s · u to undo", truncateLine(t.Title, 40)))
}

// undoEntry is one change u / :undo can revert: a task or note delete, or a
// status change.
type undoEntry struct {
	deletedTaskID int64
	deletedNoteID int64
	status        *store.StatusUndo
}

// maxUndo caps how many changes a session remembers.
const maxUndo = 100

func (m *Model) pushUndo(e undoEntry) {
	m.undoStack = append(m.undoStack, e)
	if len(m.undoStack) > maxUndo {
		m.undoStack = m.undoStack[len(m.undoStack)-maxUndo:]
	}
}

// changeStatus sets a task's status and remembers the change so u can undo it.
func (m *Model) changeStatus(id int64, st model.Status) (*model.Task, error) {
	updated, undo, err := m.store.ChangeTaskStatus(id, st)
	if err != nil {
		return nil, err
	}
	if undo != nil {
		m.pushUndo(undoEntry{status: undo})
	}
	return updated, nil
}

// actionUndo (u / :undo) reverts the most recent delete or status change.
// Entries that no longer apply (the task changed again or was restored
// elsewhere, e.g. from the CLI) are skipped.
func (m *Model) actionUndo() (tea.Model, tea.Cmd) {
	for len(m.undoStack) > 0 {
		e := m.undoStack[len(m.undoStack)-1]
		m.undoStack = m.undoStack[:len(m.undoStack)-1]

		if e.deletedNoteID != 0 {
			n, err := m.store.RestoreNote(e.deletedNoteID)
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			if err != nil {
				return m, m.setToast("error", err.Error())
			}
			m.reloadAll()
			m.reloadNotes(n.ID)
			return m, m.setToast("success", "Restored note: "+truncateLine(n.Headline(), 40))
		}

		var t *model.Task
		var err error
		if e.status != nil {
			t, err = m.store.UndoStatusChange(*e.status)
		} else {
			t, err = m.store.RestoreTask(e.deletedTaskID)
		}
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return m, m.setToast("error", err.Error())
		}
		m.reloadAll()
		m.reloadTasks(t.ID)
		if e.status != nil {
			return m, m.setToast("success", fmt.Sprintf("Undone: %s back to %s", truncateLine(t.Title, 36), t.Status.Label()))
		}
		return m, m.setToast("success", "Restored: "+truncateLine(t.Title, 40))
	}
	return m, m.setToast("info", "Nothing to undo")
}

func (m *Model) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = ModeNormal
		m.searchInput.Blur()
		m.searchQuery = ""
		m.reloadTasks(0)
		m.reloadNotes(0)
		return m, nil
	case "enter":
		m.mode = ModeNormal
		m.searchInput.Blur()
		m.searchQuery = strings.TrimSpace(m.searchInput.Value())
		m.reloadTasks(0)
		m.reloadNotes(0)
		return m, nil
	}
	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	m.searchQuery = strings.TrimSpace(m.searchInput.Value())
	m.reloadTasks(0)
	m.reloadNotes(0)
	return m, cmd
}

func (m *Model) updateCommand(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = ModeNormal
		m.commandInput.Blur()
		return m, nil
	case "enter":
		raw := strings.TrimSpace(m.commandInput.Value())
		m.mode = ModeNormal
		m.commandInput.Blur()
		return m.executeCommand(raw)
	}
	var cmd tea.Cmd
	m.commandInput, cmd = m.commandInput.Update(msg)
	return m, cmd
}

func (m *Model) executeCommand(raw string) (tea.Model, tea.Cmd) {
	if raw == "" {
		return m, nil
	}
	parts := strings.SplitN(raw, " ", 2)
	cmdName := strings.ToLower(parts[0])
	arg := ""
	if len(parts) > 1 {
		arg = strings.TrimSpace(parts[1])
	}

	switch cmdName {
	case "q", "quit", "wq":
		return m, tea.Quit
	case "h", "help":
		m.mode = ModeHelp
		return m, nil
	case "undo", "u":
		return m.actionUndo()
	case "history", "hist":
		m.view = ViewHistory
		m.reloadHistory()
		return m, nil
	case "tasks":
		m.setView(ViewTasks)
		return m, nil
	case "notes":
		m.setView(ViewNotes)
		return m, nil
	case "note", "n":
		if arg == "" {
			m.openNoteForm(nil)
			return m, textarea.Blink
		}
		created, err := m.store.CreateNote(m.currentWorkspaceID(), arg)
		if err != nil {
			return m, m.setToast("error", err.Error())
		}
		m.view = ViewNotes
		m.focus = FocusTasks
		m.reloadAll()
		m.reloadNotes(created.ID)
		return m, m.setToast("success", "+ Noted: "+truncateLine(created.Headline(), 42))
	case "today":
		m.view = ViewHistory
		m.historyDate = m.today()
		m.historyIndex = 0
		m.reloadHistory()
		return m, m.setToast("info", "History: Today")
	case "yesterday":
		m.view = ViewHistory
		m.historyDate = m.today().AddDate(0, 0, -1)
		m.historyIndex = 0
		m.reloadHistory()
		return m, m.setToast("info", "History: Yesterday")
	case "date":
		if arg == "" {
			return m, m.setToast("error", "Usage: :date YYYY-MM-DD")
		}
		parsed, err := parseDateArg(arg, m.today())
		if err != nil {
			return m, m.setToast("error", err.Error())
		}
		m.view = ViewHistory
		m.historyDate = parsed
		m.historyIndex = 0
		m.reloadHistory()
		return m, m.setToast("info", "History: "+parsed.Format("Mon, Jan 2, 2006"))
	case "add", "a":
		if arg == "" {
			m.openTaskForm(nil)
			return m, textinput.Blink
		}
		wsID := m.currentWorkspaceID()
		created, err := m.store.CreateTask(wsID, arg, "", model.PriorityMedium, model.StatusTodo)
		if err != nil {
			return m, m.setToast("error", err.Error())
		}
		m.view = ViewTasks
		m.focus = FocusTasks
		m.reloadAll()
		m.reloadTasks(created.ID)
		return m, m.setToast("success", fmt.Sprintf("+ Added: %s", truncateLine(created.Title, 42)))
	case "ws", "workspace":
		if arg == "" {
			m.openWorkspaceForm(nil)
			return m, textinput.Blink
		}
		// Switch if exists, otherwise create!
		if m.view == ViewHistory {
			m.view = ViewTasks
		}
		if strings.EqualFold(arg, "all") {
			m.selectWorkspace(0)
			return m, m.setToast("info", "Workspace: All")
		}
		for i, ws := range m.workspaces {
			if strings.EqualFold(ws.Name, arg) {
				m.selectWorkspace(i + 1)
				return m, m.setToast("info", "Workspace: "+ws.Name)
			}
		}
		ws, err := m.store.CreateWorkspace(arg, "")
		if err != nil {
			return m, m.setToast("error", err.Error())
		}
		m.reloadAll()
		for i, w := range m.workspaces {
			if w.ID == ws.ID {
				m.selectWorkspace(i + 1)
				break
			}
		}
		return m, m.setToast("success", "+ Created workspace: "+ws.Name)
	case "all", "done":
		m.showCompleted = true
		m.view = ViewTasks
		m.reloadTasks(0)
		return m, m.setToast("info", "Showing all tasks including completed")
	case "active":
		m.showCompleted = false
		m.view = ViewTasks
		m.reloadTasks(0)
		return m, m.setToast("info", "Showing active tasks only")
	case "theme":
		if arg == "" {
			m.openThemePicker()
			return m, nil
		}
		t, ok := ApplyTheme(arg)
		if !ok {
			return m, m.setToast("error", "Unknown theme: "+arg+" (try :theme)")
		}
		_ = m.store.SetSetting("theme", t.Name)
		return m, m.setToast("success", "Theme: "+t.Label)
	case "sidebar", "sb":
		switch strings.ToLower(arg) {
		case "", "toggle":
			return m.setSidebarCollapsed(!m.sidebarCollapsed)
		case "hide", "off", "collapse":
			return m.setSidebarCollapsed(true)
		case "show", "on", "expand":
			return m.setSidebarCollapsed(false)
		default:
			return m, m.setToast("error", "Usage: :sidebar [show|hide]")
		}
	case "pro":
		switch strings.ToLower(arg) {
		case "", "toggle":
			return m.setProMode(!m.proMode)
		case "on", "true", "1":
			return m.setProMode(true)
		case "off", "false", "0":
			return m.setProMode(false)
		default:
			return m, m.setToast("error", "Usage: :pro [on|off]")
		}
	case "timer", "tm":
		return m.executeTimerCommand(arg)
	case "pomo", "pomodoro":
		return m.executePomoCommand(arg)
	case "notify":
		switch strings.ToLower(arg) {
		case "":
			return m.setNotifyEnabled(!m.notifyEnabled)
		case "on", "1", "true":
			return m.setNotifyEnabled(true)
		case "off", "0", "false":
			return m.setNotifyEnabled(false)
		default:
			return m, m.setToast("error", "Usage: :notify [on|off]")
		}
	case "ws-left":
		return m.setWorkspaceBadgeLeft(true)
	case "ws-right":
		return m.setWorkspaceBadgeLeft(false)
	case "ws-pos", "ws-align":
		switch strings.ToLower(arg) {
		case "":
			return m.setWorkspaceBadgeLeft(!m.workspaceBadgeLeft)
		case "left", "l":
			return m.setWorkspaceBadgeLeft(true)
		case "right", "r":
			return m.setWorkspaceBadgeLeft(false)
		default:
			return m, m.setToast("error", "Usage: :ws-pos [left|right]")
		}
	default:
		return m, m.setToast("error", fmt.Sprintf("Unknown command :%s (try :help)", cmdName))
	}
}

func parseDateArg(arg string, today time.Time) (time.Time, error) {
	trimmed := strings.ToLower(strings.TrimSpace(arg))
	switch trimmed {
	case "today", "now":
		return today, nil
	case "yesterday", "y":
		return today.AddDate(0, 0, -1), nil
	case "tomorrow":
		return today.AddDate(0, 0, 1), nil
	}
	if strings.HasSuffix(trimmed, "d") {
		if n, err := strconv.Atoi(strings.TrimSuffix(trimmed, "d")); err == nil && n >= 0 {
			return today.AddDate(0, 0, -n), nil
		}
	}
	if strings.HasPrefix(trimmed, "-") || strings.HasPrefix(trimmed, "+") {
		if offset, err := strconv.Atoi(trimmed); err == nil {
			return today.AddDate(0, 0, offset), nil
		}
	}
	parsed, err := time.ParseInLocation("2006-01-02", trimmed, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q (expected YYYY-MM-DD, today, yesterday, 3d, or -N)", arg)
	}
	return parsed, nil
}

func (m *Model) updateTaskForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	switch k {
	case "esc":
		m.mode = ModeNormal
		m.titleInput.Blur()
		m.notesInput.Blur()
		return m, nil
	case "ctrl+s":
		return m.saveTaskForm()
	case "tab":
		m.setTaskFormFocus((m.formFocus + 1) % 5)
		return m, nil
	case "shift+tab":
		m.setTaskFormFocus((m.formFocus + 4) % 5)
		return m, nil
	}

	// Quick Enter to save when not in multi-line Notes field.
	if k == "enter" && m.formFocus != 4 {
		return m.saveTaskForm()
	}

	switch m.formFocus {
	case 0: // Title
		var cmd tea.Cmd
		m.titleInput, cmd = m.titleInput.Update(msg)
		return m, cmd
	case 1: // Priority
		switch k {
		case "h", "left", "k", "up":
			if m.formPriority > model.PriorityUrgent {
				m.formPriority--
			} else {
				m.formPriority = model.PriorityLow
			}
		case "l", "right", "j", "down", " ":
			if m.formPriority < model.PriorityLow {
				m.formPriority++
			} else {
				m.formPriority = model.PriorityUrgent
			}
		case "1":
			m.formPriority = model.PriorityUrgent
		case "2":
			m.formPriority = model.PriorityHigh
		case "3":
			m.formPriority = model.PriorityMedium
		case "4":
			m.formPriority = model.PriorityLow
		}
		return m, nil
	case 2: // Status
		idx := 0
		for i, st := range model.AllStatuses {
			if st == m.formStatus {
				idx = i
				break
			}
		}
		switch k {
		case "h", "left", "k", "up":
			idx = (idx + len(model.AllStatuses) - 1) % len(model.AllStatuses)
			m.formStatus = model.AllStatuses[idx]
		case "l", "right", "j", "down", " ":
			idx = (idx + 1) % len(model.AllStatuses)
			m.formStatus = model.AllStatuses[idx]
		}
		return m, nil
	case 3: // Workspace
		if len(m.workspaces) == 0 {
			return m, nil
		}
		switch k {
		case "h", "left", "k", "up":
			m.formWorkspaceIdx = (m.formWorkspaceIdx + len(m.workspaces) - 1) % len(m.workspaces)
		case "l", "right", "j", "down", " ":
			m.formWorkspaceIdx = (m.formWorkspaceIdx + 1) % len(m.workspaces)
		}
		return m, nil
	case 4: // Notes
		var cmd tea.Cmd
		m.notesInput, cmd = m.notesInput.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) setTaskFormFocus(idx int) {
	m.formFocus = idx
	if idx == 0 {
		m.titleInput.Focus()
	} else {
		m.titleInput.Blur()
	}
	if idx == 4 {
		m.notesInput.Focus()
	} else {
		m.notesInput.Blur()
	}
}

func (m *Model) saveTaskForm() (tea.Model, tea.Cmd) {
	title := strings.TrimSpace(m.titleInput.Value())
	if title == "" {
		return m, m.setToast("error", "Title cannot be empty")
	}
	notes := strings.TrimRight(m.notesInput.Value(), " \t\n")
	var wsID int64
	if m.formWorkspaceIdx >= 0 && m.formWorkspaceIdx < len(m.workspaces) {
		wsID = m.workspaces[m.formWorkspaceIdx].ID
	}

	var saved *model.Task
	var err error
	var toastMsg string
	if m.editingTaskID == 0 {
		saved, err = m.store.CreateTask(wsID, title, notes, m.formPriority, m.formStatus)
		toastMsg = fmt.Sprintf("+ Added: %s", truncateLine(title, 42))
	} else {
		saved, err = m.store.UpdateTask(m.editingTaskID, title, notes, wsID, m.formPriority, m.formStatus)
		toastMsg = fmt.Sprintf("✎ Updated: %s", truncateLine(title, 42))
	}
	if err != nil {
		return m, m.setToast("error", err.Error())
	}

	m.mode = ModeNormal
	m.titleInput.Blur()
	m.notesInput.Blur()
	m.reloadAll()
	if m.view == ViewTasks && saved != nil {
		m.reloadTasks(saved.ID)
	}
	return m, m.setToast("success", toastMsg)
}

func (m *Model) updateWorkspaceForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	palette := store.WorkspacePalette()

	switch k {
	case "esc":
		m.mode = ModeNormal
		m.wsNameInput.Blur()
		return m, nil
	case "tab", "shift+tab":
		m.wsFormFocus = (m.wsFormFocus + 1) % 2
		if m.wsFormFocus == 0 {
			m.wsNameInput.Focus()
		} else {
			m.wsNameInput.Blur()
		}
		return m, nil
	case "enter", "ctrl+s":
		name := strings.TrimSpace(m.wsNameInput.Value())
		if name == "" {
			return m, m.setToast("error", "Workspace name cannot be empty")
		}
		color := palette[m.wsColorIdx%len(palette)]
		var ws *model.Workspace
		var err error
		if m.editingWsID == 0 {
			ws, err = m.store.CreateWorkspace(name, color)
		} else {
			ws, err = m.store.RenameWorkspace(m.editingWsID, name, color)
		}
		if err != nil {
			return m, m.setToast("error", err.Error())
		}
		m.mode = ModeNormal
		m.wsNameInput.Blur()
		m.reloadAll()
		for i, w := range m.workspaces {
			if w.ID == ws.ID {
				m.selectWorkspace(i + 1)
				break
			}
		}
		if m.editingWsID == 0 {
			return m, m.setToast("success", "+ Created workspace: "+ws.Name)
		}
		return m, m.setToast("success", "✎ Updated workspace: "+ws.Name)
	}

	if m.wsFormFocus == 1 {
		switch k {
		case "h", "left", "k", "up":
			m.wsColorIdx = (m.wsColorIdx + len(palette) - 1) % len(palette)
		case "l", "right", "j", "down", " ":
			m.wsColorIdx = (m.wsColorIdx + 1) % len(palette)
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.wsNameInput, cmd = m.wsNameInput.Update(msg)
	return m, cmd
}

func (m *Model) updateStatusPicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	apply := func(st model.Status) (tea.Model, tea.Cmd) {
		m.mode = ModeNormal
		t := m.selectedTask()
		if t == nil {
			return m, nil
		}
		prev := t.Status
		updated, err := m.changeStatus(t.ID, st)
		if err != nil {
			return m, m.setToast("error", err.Error())
		}
		m.reloadAll()
		if m.view == ViewTasks {
			m.reloadTasks(updated.ID)
		}
		kind, hint := "info", ""
		if st == model.StatusDone {
			kind = "success"
		}
		if !st.IsActive() && prev != st {
			hint = " · u to undo" // the task drops out of the list, so say how to get it back
		}
		return m, m.setToast(kind, fmt.Sprintf("%s %s: %s%s", st.Icon(), st.Label(), truncateLine(updated.Title, 34), hint))
	}

	switch k {
	case "esc", "q":
		m.mode = ModeNormal
		return m, nil
	case "j", "down":
		m.pickerIdx = (m.pickerIdx + 1) % len(model.AllStatuses)
		return m, nil
	case "k", "up":
		m.pickerIdx = (m.pickerIdx + len(model.AllStatuses) - 1) % len(model.AllStatuses)
		return m, nil
	case "enter", " ":
		return apply(model.AllStatuses[m.pickerIdx])
	case "t":
		return apply(model.StatusTodo)
	case "s", "p":
		return apply(model.StatusInProgress)
	case "b":
		return apply(model.StatusBlocked)
	case "d", "x":
		return apply(model.StatusDone)
	case "c":
		return apply(model.StatusCancelled)
	}
	return m, nil
}

func (m *Model) updateMovePicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch k {
	case "esc", "q":
		m.mode = ModeNormal
		return m, nil
	case "j", "down":
		if len(m.workspaces) > 0 {
			m.pickerIdx = (m.pickerIdx + 1) % len(m.workspaces)
		}
		return m, nil
	case "k", "up":
		if len(m.workspaces) > 0 {
			m.pickerIdx = (m.pickerIdx + len(m.workspaces) - 1) % len(m.workspaces)
		}
		return m, nil
	case "enter", " ":
		m.mode = ModeNormal
		if m.pickerIdx < 0 || m.pickerIdx >= len(m.workspaces) {
			return m, nil
		}
		if m.view == ViewNotes {
			return m.moveSelectedNote(m.workspaces[m.pickerIdx])
		}
		t := m.selectedTask()
		if t == nil {
			return m, nil
		}
		dest := m.workspaces[m.pickerIdx]
		if dest.ID == t.WorkspaceID {
			return m, m.setToast("info", "Already in "+dest.Name)
		}
		updated, err := m.store.MoveTask(t.ID, dest.ID)
		if err != nil {
			return m, m.setToast("error", err.Error())
		}
		m.reloadAll()
		return m, m.setToast("success", fmt.Sprintf("→ Moved %q to %s", truncateLine(updated.Title, 28), dest.Name))
	}
	return m, nil
}

func (m *Model) setWorkspaceBadgeLeft(left bool) (tea.Model, tea.Cmd) {
	m.workspaceBadgeLeft = left
	pos := "right"
	if left {
		pos = "left"
	}
	_ = m.store.SetSetting("workspace_badge_pos", pos)
	return m, m.setToast("info", "Workspace badge position: "+pos)
}

// setSidebarCollapsed hides or shows the workspace sidebar and persists the choice.
// While collapsed, the sidebar still appears temporarily whenever it has focus
// (h / Tab), so workspaces remain reachable.
func (m *Model) setSidebarCollapsed(collapsed bool) (tea.Model, tea.Cmd) {
	m.sidebarCollapsed = collapsed
	val := "0"
	if collapsed {
		val = "1"
		if m.focus == FocusSidebar {
			m.focus = FocusTasks
		}
	}
	_ = m.store.SetSetting("sidebar_collapsed", val)
	if collapsed {
		return m, m.setToast("info", "Sidebar hidden (B or h to show)")
	}
	return m, m.setToast("info", "Sidebar shown")
}

// setProMode toggles "pro mode", which strips every on-screen key hint (footer
// hints, pane header hints, empty-state tips) for a minimal UI. The full cheat
// sheet remains available via ?. The choice is persisted.
func (m *Model) setProMode(on bool) (tea.Model, tea.Cmd) {
	m.proMode = on
	val := "0"
	if on {
		val = "1"
	}
	_ = m.store.SetSetting("pro_mode", val)
	if on {
		return m, m.setToast("info", "Pro mode on — key hints hidden (? for help, P to undo)")
	}
	return m, m.setToast("info", "Pro mode off — key hints shown")
}

// sidebarVisible reports whether the workspace sidebar is drawn in the Tasks view.
func (m *Model) sidebarVisible() bool {
	return !m.sidebarCollapsed || m.focus == FocusSidebar
}

func (m *Model) maxWorkspaceBadgeWidth() int {
	maxW := 7 // e.g. "[Inbox]"
	for _, w := range m.workspaces {
		bw := lipgloss.Width("[" + w.Name + "]")
		if bw > maxW {
			maxW = bw
		}
	}
	if maxW > 14 {
		maxW = 14
	}
	return maxW
}

func (m *Model) openThemePicker() {
	m.prevThemeName = ActiveTheme().Name
	m.pickerIdx = 0
	for i, t := range BuiltinThemes() {
		if t.Name == m.prevThemeName {
			m.pickerIdx = i
			break
		}
	}
	m.mode = ModeThemePicker
}

func (m *Model) updateThemePicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	themes := BuiltinThemes()
	if len(themes) == 0 {
		m.mode = ModeNormal
		return m, nil
	}
	switch msg.String() {
	case "esc", "q":
		if m.prevThemeName != "" {
			ApplyTheme(m.prevThemeName)
		}
		m.mode = ModeNormal
		return m, nil
	case "j", "down":
		m.pickerIdx = (m.pickerIdx + 1) % len(themes)
		ApplyTheme(themes[m.pickerIdx].Name)
		return m, nil
	case "k", "up":
		m.pickerIdx = (m.pickerIdx + len(themes) - 1) % len(themes)
		ApplyTheme(themes[m.pickerIdx].Name)
		return m, nil
	case "enter", " ":
		chosen := themes[m.pickerIdx]
		ApplyTheme(chosen.Name)
		_ = m.store.SetSetting("theme", chosen.Name)
		m.mode = ModeNormal
		return m, m.setToast("success", "Theme saved: "+chosen.Label)
	}
	return m, nil
}

func (m *Model) updateConfirmDelete(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "n", "q":
		m.mode = ModeNormal
		return m, nil
	case "y", "enter":
		m.mode = ModeNormal
		if err := m.store.DeleteWorkspace(m.deleteID); err != nil {
			return m, m.setToast("error", err.Error())
		}
		m.selectWorkspace(0)
		m.reloadAll()
		return m, m.setToast("success", fmt.Sprintf("Deleted workspace %q (tasks & notes moved to Inbox)", m.deleteLabel))
	}
	return m, nil
}

func (m *Model) updateHelp(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q", "?", "enter", " ":
		m.mode = ModeNormal
	}
	return m, nil
}

// View renders the entire TUI screen.
func (m *Model) View() string {
	if m.width < 40 || m.height < 12 {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			mutedStyle.Render("Terminal too small — resize to at least 40×12"))
	}

	var base string
	switch m.view {
	case ViewHistory:
		base = m.renderHistoryView()
	case ViewNotes:
		base = m.renderNotesView()
	default:
		base = m.renderTasksView()
	}

	if m.mode == ModeTaskForm || m.mode == ModeNoteForm || m.mode == ModeWorkspaceForm ||
		m.mode == ModeStatusPicker || m.mode == ModeMovePicker ||
		m.mode == ModeThemePicker || m.mode == ModeConfirmDelete || m.mode == ModeHelp {
		return m.renderModalOverlay()
	}

	return base
}
