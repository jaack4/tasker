package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/jaack4/tasker/internal/model"
)

func (m *Model) historyWorkspaceLabel() string {
	if m.historyWorkspaceID == 0 {
		return "All workspaces"
	}
	for _, w := range m.workspaces {
		if w.ID == m.historyWorkspaceID {
			return w.Name
		}
	}
	return "All workspaces"
}

func (m *Model) renderHistoryView() string {
	header := m.renderHeader()
	footer := m.renderFooter()
	strip := m.renderHistoryDayStrip()

	bodyH := m.height - lipgloss.Height(header) - lipgloss.Height(strip) - lipgloss.Height(footer)
	if bodyH < 6 {
		bodyH = 6
	}

	showDetail := m.showDetail && m.width >= 100
	detailW := 0
	if showDetail {
		detailW = max(32, min(44, m.width/3))
	}
	listW := m.width - detailW

	listPane := m.renderHistoryListPane(listW, bodyH)
	var body string
	if showDetail {
		detailPane := m.renderTaskDetailPane(detailW, bodyH, m.selectedTask(), m.historyEvents)
		body = lipgloss.JoinHorizontal(lipgloss.Top, listPane, detailPane)
	} else {
		body = listPane
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, strip, body, footer)
}

func (m *Model) renderHistoryDayStrip() string {
	// Fit an odd number of day tiles cleanly across the terminal width.
	tileW := 9 // outer width of each day tile
	availW := m.width - 8
	numDays := availW / tileW
	if numDays > 13 {
		numDays = 13
	}
	if numDays < 5 {
		numDays = 5
	}
	if numDays%2 == 0 {
		numDays--
	}
	half := numDays / 2

	todayStr := m.todayStr()
	selectedStr := m.historyDate.Format("2006-01-02")

	tiles := make([]string, 0, numDays+2)
	tiles = append(tiles, lipgloss.NewStyle().Foreground(colorMuted).Padding(1, 1).Render("◀"))

	for offset := -half; offset <= half; offset++ {
		d := m.historyDate.AddDate(0, 0, offset)
		ds := d.Format("2006-01-02")
		dc := m.historyCounts[ds]

		weekday := d.Format("Mon")
		dayNum := d.Format("02")
		if ds == todayStr {
			weekday = "Today"
		}

		var badge string
		if dc.CompletedCount > 0 {
			badge = lipgloss.NewStyle().Bold(true).Foreground(colorSuccess).Render(fmt.Sprintf("✓%d", dc.CompletedCount))
		} else if dc.TotalEvents > 0 {
			badge = lipgloss.NewStyle().Foreground(colorSecondary).Render(fmt.Sprintf("•%d", dc.TotalEvents))
		} else {
			badge = subtleStyle.Render("·")
		}

		cellStyle := lipgloss.NewStyle().
			Width(tileW - 2).
			Align(lipgloss.Center).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder)

		topLine := mutedStyle.Render(weekday)
		midLine := normalRowStyle.Render(dayNum)

		if ds == selectedStr {
			cellStyle = cellStyle.
				BorderForeground(colorPrimary).
				Background(colorFocusBg)
			topLine = lipgloss.NewStyle().Bold(true).Foreground(colorPrimary).Render(weekday)
			midLine = lipgloss.NewStyle().Bold(true).Foreground(colorText).Render(dayNum)
		} else if ds == todayStr {
			cellStyle = cellStyle.BorderForeground(colorSecondary)
			topLine = lipgloss.NewStyle().Bold(true).Foreground(colorSecondary).Render(weekday)
		}

		tile := cellStyle.Render(lipgloss.JoinVertical(lipgloss.Center, topLine, midLine+" "+badge))
		tiles = append(tiles, tile)
	}

	tiles = append(tiles, lipgloss.NewStyle().Foreground(colorMuted).Padding(1, 1).Render("▶"))

	stripRow := lipgloss.JoinHorizontal(lipgloss.Center, tiles...)
	return lipgloss.NewStyle().Width(m.width).Align(lipgloss.Center).Render(stripRow)
}

func (m *Model) renderHistoryListPane(outerW, outerH int) string {
	contentW := max(24, outerW-4)
	innerH := max(4, outerH-2)

	dateTitle := m.historyDate.Format("Monday, Jan 2, 2006")
	relDay := formatRelativeDayLabel(m.historyDate, m.today())
	if relDay != "" {
		dateTitle += "  " + lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("("+relDay+")")
	}

	// Filter pills on the right of the banner
	modeLabel := "✓ Completed"
	if !m.historyCompletedOnly {
		modeLabel = "All activity"
	}
	filterPills := pillStyle.Render(modeLabel) + " " + pillStyle.Render(m.historyWorkspaceLabel())

	leftHeader := paneTitleStyle.Render(dateTitle)
	gap := contentW - lipgloss.Width(leftHeader) - lipgloss.Width(filterPills)
	headerLine := leftHeader
	if gap >= 2 {
		headerLine = leftHeader + strings.Repeat(" ", gap) + filterPills
	}

	// Day summary line
	compCnt, startCnt, createCnt := 0, 0, 0
	if m.historyData != nil {
		compCnt = m.historyData.CompletedCount
		startCnt = m.historyData.StartedCount
		createCnt = m.historyData.CreatedCount
	}
	summaryParts := []string{
		lipgloss.NewStyle().Bold(true).Foreground(colorSuccess).Render(fmt.Sprintf("✓ %d completed", compCnt)),
		lipgloss.NewStyle().Foreground(colorSecondary).Render(fmt.Sprintf("▶ %d started", startCnt)),
		lipgloss.NewStyle().Foreground(colorPrimary).Render(fmt.Sprintf("+ %d created", createCnt)),
	}
	if m.historyData != nil && m.historyData.TrackedSeconds > 0 {
		focused := time.Duration(m.historyData.TrackedSeconds) * time.Second
		summaryParts = append(summaryParts, lipgloss.NewStyle().Foreground(colorWarning).Render("◷ "+model.FormatDuration(focused)+" focused"))
	}
	if m.stats.TotalDone > 0 {
		summaryParts = append(summaryParts, mutedStyle.Render(fmt.Sprintf("%d total done all-time", m.stats.TotalDone)))
	}
	summaryLine := strings.Join(summaryParts, subtleStyle.Render("  ·  "))

	var lines []string
	lines = append(lines, truncateLine(headerLine, contentW))
	lines = append(lines, truncateLine(summaryLine, contentW))
	lines = append(lines, subtleStyle.Render(strings.Repeat("─", contentW)))

	listH := innerH - 3
	if listH < 1 {
		listH = 1
	}

	if m.historyData == nil || len(m.historyData.Items) == 0 {
		lines = append(lines, "")
		if m.historyCompletedOnly && (startCnt > 0 || createCnt > 0) {
			lines = append(lines, mutedStyle.Render("  No tasks completed on this day."))
			activity := fmt.Sprintf("  There were %d started / %d created — press f to view all activity.", startCnt, createCnt)
			if m.proMode {
				activity = fmt.Sprintf("  There were %d started / %d created.", startCnt, createCnt)
			}
			lines = append(lines, subtleStyle.Render(activity))
		} else {
			lines = append(lines, mutedStyle.Render("  No recorded activity on this day."))
			if !m.proMode {
				lines = append(lines, subtleStyle.Render("  Use p / n to jump to the previous or next active day, or t for Today."))
			}
		}
	} else {
		end := min(len(m.historyData.Items), m.historyScroll+listH)
		for i := m.historyScroll; i < end; i++ {
			lines = append(lines, m.renderHistoryRow(m.historyData.Items[i], i == m.historyIndex, contentW))
		}
	}

	for len(lines) < innerH {
		lines = append(lines, "")
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}

	return paneFocusedStyle.Width(outerW - 2).Height(innerH).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderHistoryRow(item model.DayActivityItem, selected bool, contentW int) string {
	cursor := "  "
	if selected {
		cursor = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("▸ ")
	}

	timeStr := subtleStyle.Render(item.LastEventAt.Local().Format("15:04"))
	prio := renderPriorityBadge(item.Task.Priority)

	// Primary day badge for this task
	var primaryBadge string
	switch {
	case item.CompletedOn:
		primaryBadge = renderEventBadge(model.EventCompleted)
	case len(item.Events) > 0 && item.Events[len(item.Events)-1].EventType == model.EventReopened:
		primaryBadge = renderEventBadge(model.EventReopened)
	case item.StartedOn:
		primaryBadge = renderEventBadge(model.EventStarted)
	case item.CreatedOn:
		primaryBadge = renderEventBadge(model.EventCreated)
	case len(item.Events) > 0:
		primaryBadge = renderEventBadge(item.Events[len(item.Events)-1].EventType)
	}

	var rightParts []string
	if item.CompletedOn && item.Task.StartedAt != nil && item.Task.CompletedAt != nil {
		dur := item.Task.CompletedAt.Sub(*item.Task.StartedAt)
		if dur > 0 {
			rightParts = append(rightParts, subtleStyle.Render("took "+model.FormatDuration(dur)))
		}
	}
	if m.historyWorkspaceID == 0 && !m.workspaceBadgeLeft {
		rightParts = append(rightParts, renderWorkspaceBadge(item.Task.WorkspaceName, item.Task.WorkspaceColor))
	}
	right := strings.Join(rightParts, " ")

	prefix := fmt.Sprintf("%s%s %s %s ", cursor, timeStr, prio, padRight(primaryBadge, 9))
	if m.historyWorkspaceID == 0 && m.workspaceBadgeLeft {
		maxW := m.maxWorkspaceBadgeWidth()
		wsName := truncateLine(item.Task.WorkspaceName, maxW-2)
		prefix += padRight(renderWorkspaceBadge(wsName, item.Task.WorkspaceColor), maxW) + " "
	}
	availTitleW := contentW - lipgloss.Width(prefix) - lipgloss.Width(right) - 2
	if availTitleW < 10 {
		right = ""
		availTitleW = contentW - lipgloss.Width(prefix) - 1
	}

	title := truncateLine(item.Task.Title, availTitleW)
	styledTitle := normalRowStyle.Render(title)
	if selected {
		styledTitle = boldStyle.Render(title)
	}

	left := prefix + styledTitle
	gap := contentW - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	row := left + strings.Repeat(" ", gap) + right
	if selected {
		return lipgloss.NewStyle().Background(colorFocusBg).Width(contentW).Render(row)
	}
	return row
}

func formatRelativeDayLabel(date, today time.Time) string {
	days := int(date.Sub(today).Hours() / 24)
	switch {
	case days == 0:
		return "Today"
	case days == -1:
		return "Yesterday"
	case days == 1:
		return "Tomorrow"
	case days < -1:
		return fmt.Sprintf("%d days ago", -days)
	default:
		return fmt.Sprintf("in %d days", days)
	}
}
