package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/jaack4/tasker/internal/model"
	"github.com/jaack4/tasker/internal/store"
)

func (m *Model) renderModalOverlay() string {
	var box string
	switch m.mode {
	case ModeTaskForm:
		box = m.renderTaskFormModal()
	case ModeWorkspaceForm:
		box = m.renderWorkspaceFormModal()
	case ModeStatusPicker:
		box = m.renderStatusPickerModal()
	case ModeMovePicker:
		box = m.renderMovePickerModal()
	case ModeThemePicker:
		box = m.renderThemePickerModal()
	case ModeConfirmDelete:
		box = m.renderConfirmDeleteModal()
	case ModeHelp:
		box = m.renderHelpModal()
	}

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m *Model) renderTaskFormModal() string {
	boxW := min(68, max(44, m.width-8))
	innerW := boxW - 6

	title := "New Task"
	if m.editingTaskID != 0 {
		title = fmt.Sprintf("Edit Task #%d", m.editingTaskID)
	}

	m.titleInput.Width = innerW - 2
	m.notesInput.SetWidth(innerW)
	if m.height < 28 {
		m.notesInput.SetHeight(2)
	} else {
		m.notesInput.SetHeight(5)
	}

	label := func(idx int, text string) string {
		if m.formFocus == idx {
			return lipgloss.NewStyle().Bold(true).Foreground(colorPrimary).Render("▸ " + text)
		}
		return mutedStyle.Render("  " + text)
	}

	// Priority selector row
	var prioPills []string
	for _, p := range model.AllPriorities {
		txt := fmt.Sprintf("%s %s", p.Short(), p.Label())
		if p == m.formPriority {
			prioPills = append(prioPills, lipgloss.NewStyle().Bold(true).Foreground(colorInverse).Background(colorPrimary).Padding(0, 1).Render(txt))
		} else {
			prioPills = append(prioPills, priorityStyle(p).Padding(0, 1).Render(txt))
		}
	}

	// Status selector row
	var statusPills []string
	for _, st := range model.AllStatuses {
		txt := fmt.Sprintf("%s %s", st.Icon(), st.Label())
		if st == m.formStatus {
			statusPills = append(statusPills, lipgloss.NewStyle().Bold(true).Foreground(colorInverse).Background(colorPrimary).Padding(0, 1).Render(txt))
		} else {
			statusPills = append(statusPills, statusStyle(st).Padding(0, 1).Render(txt))
		}
	}

	// Workspace selector row
	wsName := store.DefaultWorkspaceName
	wsColor := store.DefaultWorkspaceColor
	if m.formWorkspaceIdx >= 0 && m.formWorkspaceIdx < len(m.workspaces) {
		wsName = m.workspaces[m.formWorkspaceIdx].Name
		wsColor = m.workspaces[m.formWorkspaceIdx].Color
	}
	wsValue := fmt.Sprintf("◀  %s %s  ▶", renderWorkspaceDot(wsColor), boldStyle.Render(wsName))
	if m.formFocus == 3 {
		wsValue = lipgloss.NewStyle().Background(colorFocusBg).Padding(0, 1).Render(wsValue)
	}

	compact := m.height < 28
	var sections []string
	if compact {
		sections = append(sections, lipgloss.NewStyle().Bold(true).Foreground(colorPrimary).Render(title))
	} else {
		sections = append(sections, modalTitleStyle.Render(title))
	}

	sections = append(sections, label(0, "Title"))
	sections = append(sections, "  "+m.titleInput.View())
	if !compact {
		sections = append(sections, "")
	}

	sections = append(sections, label(1, "Priority (h/l or 1-4)"))
	sections = append(sections, "  "+strings.Join(prioPills, " "))
	if !compact {
		sections = append(sections, "")
	}

	sections = append(sections, label(2, "Status (h/l)"))
	sections = append(sections, "  "+strings.Join(statusPills, " "))
	if !compact {
		sections = append(sections, "")
	}

	sections = append(sections, label(3, "Workspace (h/l)"))
	sections = append(sections, "  "+wsValue)
	if !compact {
		sections = append(sections, "")
	}

	sections = append(sections, label(4, "Notes"))
	sections = append(sections, m.notesInput.View())

	footerHint := renderHintPairs([][2]string{
		{"Tab", "next"},
		{"Enter/Ctrl+S", "save"},
		{"Esc", "cancel"},
	})
	sections = append(sections, subtleStyle.Render(strings.Repeat("─", innerW)))
	sections = append(sections, footerHint)

	boxStyle := modalBoxStyle
	if compact {
		boxStyle = boxStyle.Padding(0, 2)
	}
	return boxStyle.Width(boxW).Render(strings.Join(sections, "\n"))
}

func (m *Model) renderWorkspaceFormModal() string {
	boxW := min(56, max(40, m.width-8))
	innerW := boxW - 6

	title := "New Workspace"
	if m.editingWsID != 0 {
		title = "Edit Workspace"
	}

	m.wsNameInput.Width = innerW - 2

	nameLabel := mutedStyle.Render("  Name")
	colorLabel := mutedStyle.Render("  Accent Color (h/l)")
	if m.wsFormFocus == 0 {
		nameLabel = lipgloss.NewStyle().Bold(true).Foreground(colorPrimary).Render("▸ Name")
	} else {
		colorLabel = lipgloss.NewStyle().Bold(true).Foreground(colorPrimary).Render("▸ Accent Color (h/l)")
	}

	palette := store.WorkspacePalette()
	var swatches []string
	for i, c := range palette {
		dot := lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render("●")
		if i == m.wsColorIdx {
			swatches = append(swatches, lipgloss.NewStyle().Background(colorFocusBg).Bold(true).Padding(0, 1).Render("["+dot+"]"))
		} else {
			swatches = append(swatches, " "+dot+" ")
		}
	}

	lines := []string{
		modalTitleStyle.Render(title),
		nameLabel,
		"  " + m.wsNameInput.View(),
		"",
		colorLabel,
		"  " + strings.Join(swatches, " "),
		"",
		subtleStyle.Render(strings.Repeat("─", innerW)),
		renderHintPairs([][2]string{
			{"Tab", "switch"},
			{"Enter", "save"},
			{"Esc", "cancel"},
		}),
	}

	return modalBoxStyle.Width(boxW).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderStatusPickerModal() string {
	boxW := 40
	shortcuts := []string{"t", "s", "b", "d", "c"}

	lines := []string{
		modalTitleStyle.Render("Set Status"),
	}
	for i, st := range model.AllStatuses {
		cursor := "  "
		if i == m.pickerIdx {
			cursor = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("▸ ")
		}
		keyBadge := subtleStyle.Render("[" + shortcuts[i] + "]")
		row := fmt.Sprintf("%s%s  %s", cursor, keyBadge, renderStatusPill(st))
		if i == m.pickerIdx {
			row = lipgloss.NewStyle().Background(colorFocusBg).Width(boxW - 6).Render(row)
		}
		lines = append(lines, row)
	}
	lines = append(lines, "")
	lines = append(lines, renderHintPairs([][2]string{{"j/k", "select"}, {"Enter", "apply"}, {"Esc", "cancel"}}))

	return modalBoxStyle.Width(boxW).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderMovePickerModal() string {
	boxW := 44
	lines := []string{
		modalTitleStyle.Render("Move Task to Workspace"),
	}
	for i, w := range m.workspaces {
		cursor := "  "
		if i == m.pickerIdx {
			cursor = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("▸ ")
		}
		row := fmt.Sprintf("%s%s %s %s", cursor, renderWorkspaceDot(w.Color), w.Name, subtleStyle.Render(fmt.Sprintf("(%d)", w.ActiveCount)))
		if i == m.pickerIdx {
			row = lipgloss.NewStyle().Background(colorFocusBg).Width(boxW - 6).Render(row)
		}
		lines = append(lines, row)
	}
	lines = append(lines, "")
	lines = append(lines, renderHintPairs([][2]string{{"j/k", "select"}, {"Enter", "move"}, {"Esc", "cancel"}}))

	return modalBoxStyle.Width(boxW).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderThemePickerModal() string {
	themes := BuiltinThemes()
	boxW := min(64, max(48, m.width-8))
	innerW := boxW - 6

	lines := []string{
		modalTitleStyle.Render("Choose Theme"),
	}
	for i, t := range themes {
		cursor := "  "
		if i == m.pickerIdx {
			cursor = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("▸ ")
		}

		var dots []string
		for _, hex := range t.Swatches {
			dots = append(dots, lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Render("●"))
		}
		swatchStr := strings.Join(dots, " ")

		nameStr := padRight(t.Label, 13)
		if i == m.pickerIdx {
			nameStr = boldStyle.Render(nameStr)
		} else {
			nameStr = normalRowStyle.Render(nameStr)
		}

		descAvail := innerW - 2 - 13 - 2 - lipgloss.Width(swatchStr) - 2
		descStr := subtleStyle.Render(truncateLine(t.Description, descAvail))

		row := fmt.Sprintf("%s%s  %s  %s", cursor, nameStr, swatchStr, descStr)
		if i == m.pickerIdx {
			row = lipgloss.NewStyle().Background(colorFocusBg).Width(innerW).Render(row)
		}
		lines = append(lines, row)
	}

	lines = append(lines, "")
	lines = append(lines, renderHintPairs([][2]string{
		{"j/k", "preview"},
		{"Enter", "save"},
		{"Esc", "cancel"},
	}))

	return modalBoxStyle.Width(boxW).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderConfirmDeleteModal() string {
	boxW := min(54, max(38, m.width-8))

	title := "Delete Task?"
	extra := "This permanently removes the task and its history."
	if m.deleteKind == "workspace" {
		title = "Delete Workspace?"
		extra = "Existing tasks in this workspace will be moved to Inbox."
	}

	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(colorDanger).MarginBottom(1).Render(title),
		boldStyle.Render(truncateLine(m.deleteLabel, boxW-8)),
		"",
		mutedStyle.Render(extra),
		"",
		renderHintPairs([][2]string{{"y / Enter", "delete"}, {"n / Esc", "cancel"}}),
	}

	return modalBoxStyle.BorderForeground(colorDanger).Width(boxW).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderHelpModal() string {
	boxW := min(76, max(64, m.width-4))
	colW := (boxW - 8) / 2

	section := func(heading string, rows [][2]string) string {
		out := []string{lipgloss.NewStyle().Bold(true).Foreground(colorPrimary).Render(heading)}
		for _, r := range rows {
			out = append(out, fmt.Sprintf(" %s %s",
				padRight(keyHintStyle.Render(r[0]), 9),
				mutedStyle.Render(r[1]),
			))
		}
		return strings.Join(out, "\n")
	}

	leftCol := lipgloss.NewStyle().Width(colW).Render(strings.Join([]string{
		section("Navigation", [][2]string{
			{"j / k", "Move down / up"},
			{"gg / G", "Jump top / bottom"},
			{"h / l", "Sidebar / tasks pane"},
			{"Tab / i", "Switch pane / details"},
		}),
		section("Tasks", [][2]string{
			{"a / o", "Add new task"},
			{"e / Enter", "Edit task & notes"},
			{"s / b", "Start / toggle blocked"},
			{"x / Space", "Toggle Done"},
			{"S / 1-4", "Pick status / P1..P4"},
			{"m / dd", "Move ws / delete"},
			{"c", "Show/hide completed"},
		}),
		section("Timer", [][2]string{
			{"t", "Stopwatch / pause-resume"},
			{"p", "Pomodoro / pause-resume"},
			{"ts / tx", "Stop / discard timer"},
			{"gt", "Jump to timed task"},
		}),
	}, "\n"))

	rightCol := lipgloss.NewStyle().Width(colW).Render(strings.Join([]string{
		section("Workspaces", [][2]string{
			{"W", "New workspace"},
			{"[ / ]", "Prev / next workspace"},
			{"a / r", "Add / rename (sidebar)"},
			{"dd", "Delete (sidebar)"},
			{"B", "Hide / show sidebar"},
		}),
		section("History (Day by Day)", [][2]string{
			{"H", "Toggle History view"},
			{"h / l", "Prev / next day"},
			{"{ / }", "Prev / next week"},
			{"p / n", "Prev / next active day"},
			{"t / f / w", "Today / filter / ws"},
			{"e / dd", "Edit / delete task"},
		}),
		section("Search & Commands", [][2]string{
			{"/  :", "Search / command bar"},
			{"T", "Theme picker"},
			{"P", "Pro mode (hide key hints)"},
			{"q  ?", "Quit / close help"},
		}),
	}, "\n"))

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftCol, "  ", rightCol)
	content := strings.Join([]string{
		lipgloss.NewStyle().Bold(true).Foreground(colorText).Render("✦ tasker — Vim Keybindings"),
		body,
		subtleStyle.Render("Commands: :add <title> · :ws <name> · :pomo 50/10 · :timer stop · :pro · :q"),
	}, "\n")

	return modalBoxStyle.Padding(0, 2).Width(boxW).Render(content)
}
