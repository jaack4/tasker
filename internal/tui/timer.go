package tui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jaack4/tasker/internal/model"
	"github.com/jaack4/tasker/internal/store"
)

const (
	timerTickActive = time.Second
	// While idle we still poll occasionally so a timer started from the CLI shows up.
	timerTickIdle = 5 * time.Second
)

type timerTickMsg struct {
	gen int
}

// chordTimeout is how long a lone "t" waits for a second key (ts / tx) before
// it toggles the timer.
const chordTimeout = 400 * time.Millisecond

type chordTimeoutMsg struct {
	gen int
}

func (m *Model) scheduleChordTimeout() tea.Cmd {
	m.chordGen++
	gen := m.chordGen
	return tea.Tick(chordTimeout, func(time.Time) tea.Msg { return chordTimeoutMsg{gen: gen} })
}

// handleChordTimeout fires a pending lone "t" once no second key arrived in time.
func (m *Model) handleChordTimeout(msg chordTimeoutMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.chordGen || m.pendingKey != "t" {
		return m, nil
	}
	m.pendingKey = ""
	return m.actionTimerToggle()
}

// resolveTimerChord handles the key after a pending "t": ts stops the timer,
// tx discards it, Esc cancels, and anything else toggles the timer before
// being handled as a normal key.
func (m *Model) resolveTimerChord(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "s":
		return m.actionTimerStop()
	case "x":
		return m.actionTimerDiscard()
	case "esc":
		return m, nil
	}
	_, toggleCmd := m.actionTimerToggle()
	_, keyCmd := m.updateNormal(msg)
	return m, tea.Batch(toggleCmd, keyCmd)
}

// actionJumpToTimedTask (gt) selects the task the timer is running on, switching
// to the Tasks view and to its workspace (and clearing search) if it is hidden.
func (m *Model) actionJumpToTimedTask() (tea.Model, tea.Cmd) {
	if m.timer == nil {
		return m, m.setToast("info", "No timer running (t: stopwatch, p: pomodoro)")
	}
	id := m.timer.TaskID
	m.view = ViewTasks
	m.focus = FocusTasks
	m.reloadTasks(id)
	if sel := m.selectedTask(); sel != nil && sel.ID == id {
		return m, nil
	}
	task, err := m.store.GetTask(id)
	if err != nil {
		return m, m.setToast("error", err.Error())
	}
	m.searchQuery = ""
	if cur := m.currentWorkspaceID(); cur != 0 && cur != task.WorkspaceID {
		for i, w := range m.workspaces {
			if w.ID == task.WorkspaceID {
				m.wsIndex = i + 1
				break
			}
		}
	}
	if !task.Status.IsActive() {
		m.showCompleted = true
	}
	m.reloadTasks(id)
	return m, nil
}

// scheduleTimerTick starts a fresh tick chain; ticks from older chains are ignored,
// so there is only ever one chain running.
func (m *Model) scheduleTimerTick() tea.Cmd {
	m.timerTickGen++
	return m.nextTimerTick()
}

func (m *Model) nextTimerTick() tea.Cmd {
	gen := m.timerTickGen
	interval := timerTickIdle
	if m.timer != nil && m.timer.Running {
		interval = timerTickActive
	}
	return tea.Tick(interval, func(time.Time) tea.Msg { return timerTickMsg{gen: gen} })
}

func (m *Model) handleTimerTick(msg timerTickMsg) (tea.Model, tea.Cmd) {
	if msg.gen != m.timerTickGen {
		return m, nil
	}
	cmd := m.syncTimer()
	return m, tea.Batch(cmd, m.nextTimerTick())
}

// syncTimer reloads the timer from the store (picking up phase changes and CLI
// edits) and returns a notification command when a pomodoro phase just ended.
func (m *Model) syncTimer() tea.Cmd {
	prev := m.timer
	next, err := m.store.GetTimer()
	if err != nil {
		return nil
	}
	m.timer = next

	switch {
	case prev == nil && next == nil:
		return nil
	case prev == nil || next == nil || prev.TaskID != next.TaskID:
		// Started or stopped elsewhere: task statuses and tracked totals may have changed.
		m.reloadAll()
		return nil
	case prev.Phase == next.Phase && prev.Waiting() == next.Waiting():
		return nil
	}

	m.reloadAll()
	title, body := phaseChangeMessage(next)
	toast := m.setToast("success", title+" — "+body)
	if !m.notifyEnabled || m.notifyFn == nil {
		return toast
	}
	notify := m.notifyFn
	return tea.Batch(toast, func() tea.Msg {
		notify(title, body)
		return nil
	})
}

func phaseChangeMessage(t *model.Timer) (string, string) {
	cfg := t.Config.Normalized()
	switch {
	case t.Waiting():
		return "Break over", fmt.Sprintf("Press p to start focus session %d on %s", t.Pomodoros+1, truncateLine(t.TaskTitle, 40))
	case t.Phase == model.PhaseLongBreak:
		return fmt.Sprintf("Pomodoro %d done", t.Pomodoros), fmt.Sprintf("Take a %s long break", model.FormatDuration(cfg.LongBreak))
	case t.Phase == model.PhaseShortBreak:
		return fmt.Sprintf("Pomodoro %d done", t.Pomodoros), fmt.Sprintf("Take a %s break", model.FormatDuration(cfg.ShortBreak))
	default:
		return "Focus", "Back to " + truncateLine(t.TaskTitle, 40)
	}
}

func (m *Model) timedTask(id int64) bool {
	return m.timer != nil && m.timer.TaskID == id
}

// afterTimerChange refreshes data and restarts ticking at the right pace.
func (m *Model) afterTimerChange(t *model.Timer, focusTaskID int64) tea.Cmd {
	m.timer = t
	m.reloadAll()
	if m.view == ViewTasks && focusTaskID != 0 {
		m.reloadTasks(focusTaskID)
	}
	return m.scheduleTimerTick()
}

// actionTimerToggle (t): start a stopwatch on the selected task, or pause/resume its timer.
func (m *Model) actionTimerToggle() (tea.Model, tea.Cmd) {
	sel := m.selectedTask()
	if sel == nil {
		return m, nil
	}
	if m.timedTask(sel.ID) {
		return m.actionTimerPauseResume()
	}
	return m.startTimer(sel.ID, model.TimerStopwatch, nil)
}

// actionPomodoro (p): start a pomodoro on the selected task, or pause/resume its timer.
func (m *Model) actionPomodoro() (tea.Model, tea.Cmd) {
	sel := m.selectedTask()
	if sel == nil {
		return m, nil
	}
	if m.timedTask(sel.ID) {
		return m.actionTimerPauseResume()
	}
	return m.startTimer(sel.ID, model.TimerPomodoro, nil)
}

func (m *Model) startTimer(taskID int64, mode model.TimerMode, cfgOverride *model.PomodoroConfig) (tea.Model, tea.Cmd) {
	cfg, err := m.store.PomodoroConfig()
	if err != nil {
		return m, m.setToast("error", err.Error())
	}
	if cfgOverride != nil {
		cfg = *cfgOverride
	}
	prev := m.timer
	t, err := m.store.StartTimer(taskID, mode, cfg)
	if err != nil {
		return m, m.setToast("error", err.Error())
	}
	tick := m.afterTimerChange(t, taskID)

	var msg string
	if mode == model.TimerPomodoro {
		cfg = t.Config.Normalized()
		msg = fmt.Sprintf("◉ Pomodoro %s/%s: %s", model.FormatDuration(cfg.Focus), model.FormatDuration(cfg.ShortBreak), truncateLine(t.TaskTitle, 36))
	} else {
		msg = fmt.Sprintf("◷ Timer started: %s", truncateLine(t.TaskTitle, 40))
	}
	if prev != nil && prev.TaskID != taskID {
		msg += " (stopped previous timer)"
	}
	return m, tea.Batch(tick, m.setToast("info", msg))
}

func (m *Model) timerErrToast(err error) tea.Cmd {
	if errors.Is(err, store.ErrNoTimer) {
		m.timer = nil
		return m.setToast("info", "No timer running (t: stopwatch, p: pomodoro)")
	}
	return m.setToast("error", err.Error())
}

func (m *Model) actionTimerPauseResume() (tea.Model, tea.Cmd) {
	if m.timer == nil {
		return m, m.timerErrToast(store.ErrNoTimer)
	}
	if m.timer.Running {
		return m.actionTimerPause()
	}
	return m.actionTimerResume()
}

func (m *Model) actionTimerPause() (tea.Model, tea.Cmd) {
	t, err := m.store.PauseTimer()
	if err != nil {
		return m, m.timerErrToast(err)
	}
	return m, tea.Batch(m.afterTimerChange(t, 0), m.setToast("info", "‖ Timer paused: "+truncateLine(t.TaskTitle, 40)+" (:timer stop to end)"))
}

func (m *Model) actionTimerResume() (tea.Model, tea.Cmd) {
	t, err := m.store.ResumeTimer()
	if err != nil {
		return m, m.timerErrToast(err)
	}
	return m, tea.Batch(m.afterTimerChange(t, 0), m.setToast("info", "▶ "+t.StatusLabel()+": "+truncateLine(t.TaskTitle, 40)))
}

func (m *Model) actionTimerSkip() (tea.Model, tea.Cmd) {
	t, err := m.store.SkipTimerPhase()
	if err != nil {
		return m, m.timerErrToast(err)
	}
	return m, tea.Batch(m.afterTimerChange(t, 0), m.setToast("info", "» "+t.StatusLabel()))
}

func (m *Model) actionTimerStop() (tea.Model, tea.Cmd) {
	t, err := m.store.StopTimer()
	if err != nil {
		return m, m.timerErrToast(err)
	}
	session, _ := m.store.TrackedSince(t.TaskID, t.StartedAt)
	msg := fmt.Sprintf("■ Stopped: %s — %s tracked", truncateLine(t.TaskTitle, 32), model.FormatDuration(session))
	if t.Mode == model.TimerPomodoro && t.Pomodoros > 0 {
		msg += fmt.Sprintf(", %d pomodoro", t.Pomodoros)
		if t.Pomodoros > 1 {
			msg += "s"
		}
	}
	return m, tea.Batch(m.afterTimerChange(nil, t.TaskID), m.setToast("success", msg))
}

// actionTimerDiscard stops the timer and throws away the time it tracked this session.
func (m *Model) actionTimerDiscard() (tea.Model, tea.Cmd) {
	t, discarded, err := m.store.DiscardTimer()
	if err != nil {
		return m, m.timerErrToast(err)
	}
	msg := fmt.Sprintf("✕ Discarded timer: %s — %s not logged", truncateLine(t.TaskTitle, 32), model.FormatDuration(discarded))
	return m, tea.Batch(m.afterTimerChange(nil, t.TaskID), m.setToast("info", msg))
}

// executeTimerCommand handles ":timer [start|pomo|pause|resume|skip|stop|discard]".
func (m *Model) executeTimerCommand(arg string) (tea.Model, tea.Cmd) {
	sub := strings.ToLower(strings.TrimSpace(arg))
	switch sub {
	case "", "toggle":
		if m.timer != nil {
			return m.actionTimerPauseResume()
		}
		if sel := m.selectedTask(); sel != nil {
			return m.startTimer(sel.ID, model.TimerStopwatch, nil)
		}
		return m, m.setToast("info", "Select a task to time")
	case "start":
		if sel := m.selectedTask(); sel != nil {
			return m.startTimer(sel.ID, model.TimerStopwatch, nil)
		}
		return m, m.setToast("info", "Select a task to time")
	case "pomo", "pomodoro":
		return m.executePomoCommand("")
	case "pause":
		return m.actionTimerPause()
	case "resume", "continue":
		return m.actionTimerResume()
	case "skip", "next":
		return m.actionTimerSkip()
	case "stop", "end":
		return m.actionTimerStop()
	case "discard", "cancel":
		return m.actionTimerDiscard()
	default:
		return m, m.setToast("error", "Usage: :timer [start|pomo|pause|resume|skip|stop|discard]")
	}
}

// executePomoCommand handles ":pomo [focus[/break[/long]]]", e.g. ":pomo 50/10".
func (m *Model) executePomoCommand(arg string) (tea.Model, tea.Cmd) {
	sel := m.selectedTask()
	if sel == nil {
		return m, m.setToast("info", "Select a task to start a pomodoro on")
	}
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return m.startTimer(sel.ID, model.TimerPomodoro, nil)
	}
	cfg, err := m.store.PomodoroConfig()
	if err != nil {
		return m, m.setToast("error", err.Error())
	}
	parts := strings.FieldsFunc(arg, func(r rune) bool { return r == '/' || r == ' ' || r == ',' })
	targets := []*time.Duration{&cfg.Focus, &cfg.ShortBreak, &cfg.LongBreak}
	if len(parts) > len(targets) {
		return m, m.setToast("error", "Usage: :pomo [focus[/break[/long]]], e.g. :pomo 50/10")
	}
	for i, p := range parts {
		d, err := model.ParseMinutes(p)
		if err != nil {
			return m, m.setToast("error", err.Error())
		}
		*targets[i] = d
	}
	return m.startTimer(sel.ID, model.TimerPomodoro, &cfg)
}

func (m *Model) setNotifyEnabled(on bool) (tea.Model, tea.Cmd) {
	m.notifyEnabled = on
	val := "1"
	state := "on"
	if !on {
		val = "0"
		state = "off"
	}
	_ = m.store.SetSetting("timer_notify", val)
	return m, m.setToast("info", "Timer desktop notifications: "+state)
}

// --- Rendering ---

func timerStyle(t *model.Timer) lipgloss.Style {
	switch {
	case !t.Running:
		return lipgloss.NewStyle().Foreground(colorWarning).Bold(true)
	case t.Phase.IsBreak():
		return lipgloss.NewStyle().Foreground(colorSuccess).Bold(true)
	default:
		return lipgloss.NewStyle().Foreground(colorSecondary).Bold(true)
	}
}

func timerIcon(t *model.Timer) string {
	switch {
	case !t.Running:
		return "‖"
	case t.Phase.IsBreak():
		return "◌"
	case t.Mode == model.TimerPomodoro:
		return "◉"
	default:
		return "◷"
	}
}

// renderTimerClock renders the compact "◉ 18:22" badge.
func (m *Model) renderTimerClock(t *model.Timer) string {
	return timerStyle(t).Render(timerIcon(t) + " " + t.Clock(m.nowFn()))
}

// renderHeaderTimer renders the header segment, e.g. "◉ 18:22 Focus 1/4 · Ship v1".
func (m *Model) renderHeaderTimer(maxW int) string {
	t := m.timer
	if t == nil || maxW < 10 {
		return ""
	}
	clock := m.renderTimerClock(t)
	label := timerStyle(t).UnsetBold().Render(t.StatusLabel())
	full := clock + " " + label
	if lipgloss.Width(full) > maxW {
		return clock
	}
	titleW := maxW - lipgloss.Width(full) - 3
	if titleW >= 8 {
		full += subtleStyle.Render(" · ") + mutedStyle.Render(truncateLine(t.TaskTitle, min(titleW, 28)))
	}
	return full
}

// trackedWithLive is the task's logged time plus the unlogged running stretch.
// For the timed task it uses the timer's own total, so it always matches the clock.
func (m *Model) trackedWithLive(t *model.Task) time.Duration {
	if m.timedTask(t.ID) {
		return m.timer.TotalTracked(m.nowFn())
	}
	return t.Tracked()
}
