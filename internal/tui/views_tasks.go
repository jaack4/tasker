package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/jaack4/tasker/internal/model"
)

func (m *Model) renderHeader() string {
	brand := appTitleStyle.Render("✦ tasker")

	tasksTab := tabInactiveStyle.Render("Tasks")
	notesLabel, histLabel := "Notes [N]", "History [H]"
	if m.proMode {
		notesLabel, histLabel = "Notes", "History"
	}
	notesTab := tabInactiveStyle.Render(notesLabel)
	histTab := tabInactiveStyle.Render(histLabel)
	switch m.view {
	case ViewTasks:
		tasksTab = tabActiveStyle.Render("Tasks")
	case ViewNotes:
		notesTab = tabActiveStyle.Render("Notes")
	default:
		histTab = tabActiveStyle.Render("History")
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, brand, " ", tasksTab, notesTab, histTab)

	// Right-aligned live stats.
	var statParts []string
	statParts = append(statParts, headerStatStyle.Render(fmt.Sprintf("%d active", m.stats.ActiveCount)))
	if m.stats.InProgressCnt > 0 {
		statParts = append(statParts, lipgloss.NewStyle().Foreground(colorSecondary).Bold(true).Render(fmt.Sprintf("▶ %d wip", m.stats.InProgressCnt)))
	}
	statParts = append(statParts, headerAccentStatStyle.Render(fmt.Sprintf("✓ %d today", m.stats.DoneToday)))
	if m.stats.StreakDays > 1 {
		statParts = append(statParts, lipgloss.NewStyle().Foreground(colorWarning).Bold(true).Render(fmt.Sprintf("★ %dd streak", m.stats.StreakDays)))
	}
	right := strings.Join(statParts, subtleStyle.Render(" · "))
	if m.timer != nil {
		sep := subtleStyle.Render("  │  ")
		avail := m.width - lipgloss.Width(left) - lipgloss.Width(right) - lipgloss.Width(sep) - 4
		if seg := m.renderHeaderTimer(avail); seg != "" {
			right = seg + sep + right
		}
	}

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 2
	if gap < 1 {
		gap = 1
	}

	bar := lipgloss.NewStyle().
		Width(m.width).
		Padding(0, 1).
		Render(left + strings.Repeat(" ", gap) + right)

	divider := lipgloss.NewStyle().
		Foreground(colorBorder).
		Render(strings.Repeat("─", m.width))

	return lipgloss.JoinVertical(lipgloss.Left, bar, divider)
}

func (m *Model) renderFooter() string {
	if m.mode == ModeSearch {
		m.searchInput.Width = max(20, m.width-6)
		return footerBarStyle.Width(m.width).Render(m.searchInput.View())
	}
	if m.mode == ModeCommand {
		m.commandInput.Width = max(20, m.width-6)
		return footerBarStyle.Width(m.width).Render(m.commandInput.View())
	}

	// Left side: pending vim chord or toast or contextual key hints.
	var left string
	if m.pendingKey != "" {
		left = keyHintStyle.Render(m.pendingKey + "…")
	} else if m.toast != "" {
		switch m.toastKind {
		case "success":
			left = toastSuccessStyle.Render(m.toast)
		case "error":
			left = toastErrorStyle.Render(m.toast)
		default:
			left = toastInfoStyle.Render(m.toast)
		}
	} else if m.proMode {
		// Pro mode: no key hints; the bar only carries toasts and chords.
		left = ""
	} else if m.view == ViewHistory {
		left = renderHintPairs([][2]string{
			{"h/l", "day"},
			{"p/n", "active day"},
			{"t", "today"},
			{"f", "filter"},
			{"w", "workspace"},
			{"j/k", "select"},
			{"e", "edit"},
			{"dd", "delete"},
			{"H", "tasks"},
			{"?", "help"},
		})
	} else if m.focus == FocusSidebar {
		listName := "tasks"
		if m.view == ViewNotes {
			listName = "notes"
		}
		left = renderHintPairs([][2]string{
			{"j/k", "select"},
			{"l/↵", listName},
			{"a", "new ws"},
			{"r", "rename"},
			{"dd", "delete"},
			{"B", "hide"},
			{"H", "history"},
			{"?", "help"},
		})
	} else if m.view == ViewNotes {
		left = renderHintPairs([][2]string{
			{"a", "add note"},
			{"e", "edit"},
			{"dd", "delete"},
			{"u", "undo"},
			{"m", "move"},
			{"[/]", "workspace"},
			{"/", "search"},
			{"N", "tasks"},
			{"H", "history"},
			{"?", "help"},
		})
	} else {
		left = renderHintPairs([][2]string{
			{"a", "add"},
			{"e", "edit"},
			{"dd", "delete"},
			{"u", "undo"},
			{"s", "start"},
			{"x", "done"},
			{"t", "timer"},
			{"p", "pomo"},
			{"1-4", "prio"},
			{"S", "status"},
			{"m", "move"},
			{"c", "completed"},
			{"N", "notes"},
			{"H", "history"},
			{"/", "search"},
			{":", "cmd"},
			{"?", "help"},
		})
	}

	return footerBarStyle.Width(m.width).Render(truncateLine(left, m.width-2))
}

func renderHintPairs(pairs [][2]string) string {
	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		parts = append(parts, keyHintStyle.Render(p[0])+" "+mutedStyle.Render(p[1]))
	}
	return strings.Join(parts, subtleStyle.Render(" · "))
}

func (m *Model) renderTasksView() string {
	header := m.renderHeader()
	footer := m.renderFooter()

	bodyH := m.height - lipgloss.Height(header) - lipgloss.Height(footer)
	if bodyH < 6 {
		bodyH = 6
	}

	sidebarW := 0
	if m.sidebarVisible() {
		sidebarW = 24
		if m.width < 80 {
			sidebarW = 18
		}
	}
	showDetail := m.showDetail && m.width >= 102
	detailW := 0
	if showDetail {
		detailW = max(32, min(42, m.width/3))
	}
	tasksW := m.width - sidebarW - detailW
	if tasksW < 28 {
		showDetail = false
		detailW = 0
		tasksW = m.width - sidebarW
	}

	var panes []string
	if sidebarW > 0 {
		panes = append(panes, m.renderSidebarPane(sidebarW, bodyH))
	}
	panes = append(panes, m.renderTaskListPane(tasksW, bodyH))
	if showDetail {
		panes = append(panes, m.renderTaskDetailPane(detailW, bodyH, m.selectedTask(), m.selectedEvents))
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, panes...)

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m *Model) renderSidebarPane(outerW, outerH int) string {
	style := paneStyle
	title := paneTitleMutedStyle.Render("WORKSPACES")
	if m.focus == FocusSidebar {
		style = paneFocusedStyle
		title = paneTitleStyle.Render("WORKSPACES")
	}

	contentW := max(8, outerW-4)
	innerH := max(3, outerH-2)

	var lines []string
	lines = append(lines, title)
	lines = append(lines, subtleStyle.Render(strings.Repeat("─", contentW)))

	// Rows count active tasks, or notes while the Notes view is showing.
	count := func(w model.Workspace) int {
		if m.view == ViewNotes {
			return w.NoteCount
		}
		return w.ActiveCount
	}

	// Virtual "All" workspace at index 0.
	total := 0
	for _, w := range m.workspaces {
		total += count(w)
	}
	lines = append(lines, m.renderSidebarRow(0, "◈", "All", total, contentW))

	for i, w := range m.workspaces {
		dot := renderWorkspaceDot(w.Color)
		lines = append(lines, m.renderSidebarRow(i+1, dot, w.Name, count(w), contentW))
	}

	// Pad remaining space and show quick add hint at bottom.
	for len(lines) < innerH-1 {
		lines = append(lines, "")
	}
	if len(lines) < innerH && !m.proMode {
		lines = append(lines, subtleStyle.Render("W new workspace"))
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}

	return style.Width(outerW - 2).Height(innerH).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderSidebarRow(idx int, icon, name string, count int, contentW int) string {
	selected := idx == m.wsIndex
	countStr := fmt.Sprintf("%d", count)
	maxNameW := contentW - lipgloss.Width(countStr) - 5
	if maxNameW < 4 {
		maxNameW = 4
	}
	trimmedName := truncateLine(name, maxNameW)

	prefix := "  "
	if selected {
		prefix = "▸ "
	}
	left := prefix + icon + " " + trimmedName
	gap := contentW - lipgloss.Width(left) - lipgloss.Width(countStr)
	if gap < 1 {
		gap = 1
	}

	if selected {
		row := left + strings.Repeat(" ", gap) + countStr
		return selectedRowStyle.Width(contentW).Render(row)
	}
	return left + strings.Repeat(" ", gap) + mutedStyle.Render(countStr)
}

func (m *Model) renderTaskListPane(outerW, outerH int) string {
	style := paneStyle
	if m.focus == FocusTasks {
		style = paneFocusedStyle
	}

	contentW := max(16, outerW-4)
	innerH := max(3, outerH-2)

	// Header inside task pane.
	wsLabel := m.currentWorkspaceName()
	var titlePart string
	if m.focus == FocusTasks {
		titlePart = paneTitleStyle.Render(wsLabel)
	} else {
		titlePart = paneTitleMutedStyle.Render(wsLabel)
	}

	var badges []string
	badges = append(badges, mutedStyle.Render(fmt.Sprintf("%d", len(m.tasks))))
	if m.showCompleted {
		badges = append(badges, pillStyle.Render("all"))
	}
	if m.searchQuery != "" {
		badges = append(badges, lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("/"+m.searchQuery))
	}
	headerLeft := titlePart + " " + strings.Join(badges, " ")
	headerRight := ""
	if !m.proMode {
		headerRight = subtleStyle.Render("a:add  x:done")
	}
	gap := contentW - lipgloss.Width(headerLeft) - lipgloss.Width(headerRight)
	headerLine := headerLeft
	if gap >= 2 {
		headerLine = headerLeft + strings.Repeat(" ", gap) + headerRight
	}

	var lines []string
	lines = append(lines, truncateLine(headerLine, contentW))
	lines = append(lines, subtleStyle.Render(strings.Repeat("─", contentW)))

	listH := innerH - 2
	if listH < 1 {
		listH = 1
	}

	if len(m.tasks) == 0 {
		lines = append(lines, "")
		if m.searchQuery != "" {
			lines = append(lines, mutedStyle.Render(fmt.Sprintf("  No tasks matching %q", m.searchQuery)))
			if !m.proMode {
				lines = append(lines, subtleStyle.Render("  Press Esc to clear search"))
			}
		} else {
			lines = append(lines, mutedStyle.Render("  All clear here!"))
			if !m.proMode {
				lines = append(lines, subtleStyle.Render("  Press a to add a task, N for notes, or H for History"))
			}
		}
	} else {
		end := min(len(m.tasks), m.taskScroll+listH)
		showWsPill := m.wsIndex == 0 // Show workspace pill when viewing "All"
		for i := m.taskScroll; i < end; i++ {
			lines = append(lines, m.renderTaskRow(m.tasks[i], i == m.taskIndex, showWsPill, contentW))
		}
	}

	for len(lines) < innerH {
		lines = append(lines, "")
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}

	return style.Width(outerW - 2).Height(innerH).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderTaskRow(t model.Task, selected bool, showWsPill bool, contentW int) string {
	now := m.nowFn()
	cursor := "  "
	if selected && m.focus == FocusTasks {
		cursor = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("▸ ")
	} else if selected {
		cursor = subtleStyle.Render("▸ ")
	}

	statusIcon := renderStatusIcon(t.Status)
	prioBadge := renderPriorityBadge(t.Priority)

	var rightParts []string
	if t.Notes != "" {
		rightParts = append(rightParts, subtleStyle.Render("≡"))
	}
	if showWsPill && !m.workspaceBadgeLeft {
		rightParts = append(rightParts, renderWorkspaceBadge(t.WorkspaceName, t.WorkspaceColor))
	}
	if m.timedTask(t.ID) {
		rightParts = append(rightParts, m.renderTimerClock(m.timer))
	} else if t.TrackedSeconds > 0 && t.Status != model.StatusDone && t.Status != model.StatusCancelled {
		// Show logged focus time rather than wall time since start, so it matches "Tracked".
		rightParts = append(rightParts, mutedStyle.Render("◷ "+model.FormatDuration(t.Tracked())))
	} else if t.Status == model.StatusInProgress && t.StartedAt != nil {
		rightParts = append(rightParts, lipgloss.NewStyle().Foreground(colorSecondary).Render(model.FormatDuration(now.Sub(*t.StartedAt))))
	} else if t.Status == model.StatusDone && t.CompletedAt != nil {
		rightParts = append(rightParts, subtleStyle.Render(model.FormatRelativeTime(*t.CompletedAt, now)))
	} else {
		rightParts = append(rightParts, subtleStyle.Render(model.FormatRelativeTime(t.UpdatedAt, now)))
	}
	right := strings.Join(rightParts, " ")

	prefix := cursor + statusIcon + " " + prioBadge + " "
	if showWsPill && m.workspaceBadgeLeft {
		maxW := m.maxWorkspaceBadgeWidth()
		wsName := truncateLine(t.WorkspaceName, maxW-2)
		prefix += padRight(renderWorkspaceBadge(wsName, t.WorkspaceColor), maxW) + " "
	}
	availTitleW := contentW - lipgloss.Width(prefix) - lipgloss.Width(right) - 2
	if availTitleW < 8 {
		right = ""
		availTitleW = contentW - lipgloss.Width(prefix) - 1
	}

	titleText := truncateLine(t.Title, availTitleW)
	var styledTitle string
	switch t.Status {
	case model.StatusDone, model.StatusCancelled:
		styledTitle = doneTitleStyle.Render(titleText)
	default:
		if selected && m.focus == FocusTasks {
			styledTitle = boldStyle.Render(titleText)
		} else {
			styledTitle = normalRowStyle.Render(titleText)
		}
	}

	left := prefix + styledTitle
	gap := contentW - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	row := left + strings.Repeat(" ", gap) + right

	if selected && m.focus == FocusTasks {
		return lipgloss.NewStyle().Background(colorFocusBg).Width(contentW).Render(row)
	}
	return row
}

func (m *Model) renderTaskDetailPane(outerW, outerH int, t *model.Task, events []model.TaskEvent) string {
	contentW := max(16, outerW-4)
	innerH := max(3, outerH-2)

	var lines []string
	lines = append(lines, paneTitleMutedStyle.Render("DETAILS"))
	lines = append(lines, subtleStyle.Render(strings.Repeat("─", contentW)))

	if t == nil {
		lines = append(lines, "")
		lines = append(lines, mutedStyle.Render("Select a task to inspect details,"))
		lines = append(lines, mutedStyle.Render("notes, and its activity timeline."))
	} else {
		// Title (wrapped cleanly)
		wrappedTitle := lipgloss.NewStyle().Bold(true).Foreground(colorText).Width(contentW).Render(t.Title)
		lines = append(lines, strings.Split(wrappedTitle, "\n")...)
		lines = append(lines, "")

		// Metadata rows
		lines = append(lines, fmt.Sprintf("%s  %s", mutedStyle.Render("ID       "), subtleStyle.Render(fmt.Sprintf("#%d", t.ID))))
		lines = append(lines, fmt.Sprintf("%s  %s", mutedStyle.Render("Status   "), renderStatusPill(t.Status)))
		lines = append(lines, fmt.Sprintf("%s  %s %s", mutedStyle.Render("Priority "), renderPriorityBadge(t.Priority), mutedStyle.Render(t.Priority.Label())))
		lines = append(lines, fmt.Sprintf("%s  %s %s", mutedStyle.Render("Workspace"), renderWorkspaceDot(t.WorkspaceColor), normalRowStyle.Render(t.WorkspaceName)))

		lines = append(lines, "")
		lines = append(lines, fmt.Sprintf("%s  %s", mutedStyle.Render("Created  "), subtleStyle.Render(t.CreatedAt.Local().Format("Jan 2, 15:04"))))
		if t.StartedAt != nil {
			lines = append(lines, fmt.Sprintf("%s  %s", mutedStyle.Render("Started  "), subtleStyle.Render(t.StartedAt.Local().Format("Jan 2, 15:04"))))
		}
		if t.CompletedAt != nil {
			compStr := t.CompletedAt.Local().Format("Jan 2, 15:04")
			if t.StartedAt != nil {
				compStr += " (" + model.FormatDuration(t.CompletedAt.Sub(*t.StartedAt)) + ")"
			}
			lines = append(lines, fmt.Sprintf("%s  %s", mutedStyle.Render("Completed"), lipgloss.NewStyle().Foreground(colorSuccess).Render(compStr)))
		}
		if m.timedTask(t.ID) {
			lines = append(lines, fmt.Sprintf("%s  %s %s", mutedStyle.Render("Timer    "), m.renderTimerClock(m.timer), mutedStyle.Render(m.timer.StatusLabel())))
		}
		if tracked := m.trackedWithLive(t); tracked > 0 {
			lines = append(lines, fmt.Sprintf("%s  %s", mutedStyle.Render("Tracked  "), normalRowStyle.Render(model.FormatDuration(tracked))))
		}

		// Notes section
		if strings.TrimSpace(t.Notes) != "" {
			lines = append(lines, "")
			lines = append(lines, paneTitleMutedStyle.Render("NOTES"))
			wrappedNotes := lipgloss.NewStyle().Foreground(colorText).Width(contentW).Render(t.Notes)
			noteLines := strings.Split(wrappedNotes, "\n")
			maxNotes := max(2, innerH/3)
			if len(noteLines) > maxNotes {
				more := "… (press e to edit)"
				if m.proMode {
					more = "…"
				}
				noteLines = append(noteLines[:maxNotes-1], subtleStyle.Render(more))
			}
			lines = append(lines, noteLines...)
		}

		// Timeline section
		if len(events) > 0 && len(lines) < innerH-2 {
			lines = append(lines, "")
			lines = append(lines, paneTitleMutedStyle.Render("TIMELINE"))
			for _, ev := range events {
				if len(lines) >= innerH {
					break
				}
				ts := ev.OccurredAt.Local().Format("Jan 02 15:04")
				detail := ev.EventType.Label()
				if ev.ToValue != "" && (ev.EventType == model.EventMoved || ev.EventType == model.EventPriorityChanged || ev.EventType == model.EventStatusChanged) {
					detail += " → " + ev.ToValue
				}
				evLine := fmt.Sprintf("%s %s %s",
					subtleStyle.Render(ts),
					renderEventIconOnly(ev.EventType),
					mutedStyle.Render(detail),
				)
				lines = append(lines, truncateLine(evLine, contentW))
			}
		}
	}

	for len(lines) < innerH {
		lines = append(lines, "")
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}

	return paneStyle.Width(outerW - 2).Height(innerH).Render(strings.Join(lines, "\n"))
}

func renderEventIconOnly(ev model.EventType) string {
	switch ev {
	case model.EventCompleted:
		return lipgloss.NewStyle().Foreground(colorSuccess).Bold(true).Render(ev.Icon())
	case model.EventStarted:
		return lipgloss.NewStyle().Foreground(colorSecondary).Bold(true).Render(ev.Icon())
	case model.EventCreated:
		return lipgloss.NewStyle().Foreground(colorPrimary).Render(ev.Icon())
	case model.EventReopened:
		return lipgloss.NewStyle().Foreground(colorWarning).Render(ev.Icon())
	default:
		return mutedStyle.Render(ev.Icon())
	}
}
