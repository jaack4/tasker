package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jaack4/tasker/internal/model"
	"github.com/jaack4/tasker/internal/store"
)

// --- State helpers ---

func (m *Model) selectedNote() *model.Note {
	if m.noteIndex < 0 || m.noteIndex >= len(m.notes) {
		return nil
	}
	n := m.notes[m.noteIndex]
	return &n
}

func (m *Model) reloadNotes(preferNoteID int64) {
	prevID := preferNoteID
	if prevID == 0 {
		if n := m.selectedNote(); n != nil {
			prevID = n.ID
		}
	}
	notes, err := m.store.ListNotes(m.currentWorkspaceID(), m.searchQuery)
	if err != nil {
		m.setToast("error", "Load notes failed: "+err.Error())
		return
	}
	m.notes = notes
	if len(m.notes) == 0 {
		m.noteIndex = 0
		m.noteScroll = 0
		return
	}
	if prevID != 0 {
		for i, n := range m.notes {
			if n.ID == prevID {
				m.noteIndex = i
				break
			}
		}
	}
	m.noteIndex = max(0, min(m.noteIndex, len(m.notes)-1))
	m.ensureNoteScroll()
}

func (m *Model) ensureNoteScroll() {
	vh := m.taskViewportHeight()
	if m.noteIndex < m.noteScroll {
		m.noteScroll = m.noteIndex
	}
	if m.noteIndex >= m.noteScroll+vh {
		m.noteScroll = m.noteIndex - vh + 1
	}
	if m.noteScroll < 0 {
		m.noteScroll = 0
	}
}

// --- Normal-mode keys in the Notes view ---

func (m *Model) updateNotesNormal(k string) (tea.Model, tea.Cmd) {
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
	}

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

	switch k {
	case "a", "o":
		m.openNoteForm(nil)
		return m, textarea.Blink
	case "e", "enter":
		if n := m.selectedNote(); n != nil {
			m.openNoteForm(n)
			return m, textarea.Blink
		}
		return m, nil
	case "m":
		if n := m.selectedNote(); n != nil {
			m.mode = ModeMovePicker
			m.pickerIdx = 0
			for i, w := range m.workspaces {
				if w.ID == n.WorkspaceID {
					m.pickerIdx = i
					break
				}
			}
		}
		return m, nil
	}
	return m, nil
}

// setView switches the main view, reloading what it shows.
func (m *Model) setView(v ViewMode) {
	m.view = v
	switch v {
	case ViewTasks:
		m.reloadTasks(0)
	case ViewNotes:
		m.reloadNotes(0)
	case ViewHistory:
		m.reloadHistory()
	}
}

// actionDeleteNote (dd in the Notes view) deletes the selected note right away;
// u / :undo brings it back.
func (m *Model) actionDeleteNote() (tea.Model, tea.Cmd) {
	n := m.selectedNote()
	if n == nil {
		return m, nil
	}
	if err := m.store.DeleteNote(n.ID); err != nil {
		return m, m.setToast("error", err.Error())
	}
	m.pushUndo(undoEntry{deletedNoteID: n.ID})
	m.reloadAll()
	return m, m.setToast("success", fmt.Sprintf("Deleted note: %s · u to undo", truncateLine(n.Headline(), 36)))
}

func (m *Model) moveSelectedNote(dest model.Workspace) (tea.Model, tea.Cmd) {
	n := m.selectedNote()
	if n == nil {
		return m, nil
	}
	if dest.ID == n.WorkspaceID {
		return m, m.setToast("info", "Already in "+dest.Name)
	}
	updated, err := m.store.MoveNote(n.ID, dest.ID)
	if err != nil {
		return m, m.setToast("error", err.Error())
	}
	m.reloadAll()
	return m, m.setToast("success", fmt.Sprintf("→ Moved note %q to %s", truncateLine(updated.Headline(), 28), dest.Name))
}

// --- Note form ---

func (m *Model) openNoteForm(existing *model.Note) {
	m.mode = ModeNoteForm
	m.noteFormFocus = 0
	m.noteFormWsIdx = 0
	if existing != nil {
		m.editingNoteID = existing.ID
		m.noteBodyInput.SetValue(existing.Body)
		for i, w := range m.workspaces {
			if w.ID == existing.WorkspaceID {
				m.noteFormWsIdx = i
				break
			}
		}
	} else {
		m.editingNoteID = 0
		m.noteBodyInput.SetValue("")
		if m.wsIndex > 0 && m.wsIndex-1 < len(m.workspaces) {
			m.noteFormWsIdx = m.wsIndex - 1
		}
	}
	m.noteBodyInput.Focus()
}

func (m *Model) closeNoteForm() {
	m.mode = ModeNormal
	m.noteBodyInput.Blur()
}

func (m *Model) updateNoteForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch k {
	case "esc":
		m.closeNoteForm()
		return m, nil
	case "ctrl+s":
		return m.saveNoteForm()
	case "tab", "shift+tab":
		m.noteFormFocus = 1 - m.noteFormFocus
		if m.noteFormFocus == 0 {
			m.noteBodyInput.Focus()
		} else {
			m.noteBodyInput.Blur()
		}
		return m, nil
	}

	if m.noteFormFocus == 1 {
		n := len(m.workspaces)
		switch k {
		case "enter":
			return m.saveNoteForm()
		case "h", "left", "k", "up":
			if n > 0 {
				m.noteFormWsIdx = (m.noteFormWsIdx + n - 1) % n
			}
		case "l", "right", "j", "down", " ":
			if n > 0 {
				m.noteFormWsIdx = (m.noteFormWsIdx + 1) % n
			}
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.noteBodyInput, cmd = m.noteBodyInput.Update(msg)
	return m, cmd
}

func (m *Model) saveNoteForm() (tea.Model, tea.Cmd) {
	body := m.noteBodyInput.Value()
	if strings.TrimSpace(body) == "" {
		return m, m.setToast("error", "Note cannot be empty")
	}
	var wsID int64
	if m.noteFormWsIdx >= 0 && m.noteFormWsIdx < len(m.workspaces) {
		wsID = m.workspaces[m.noteFormWsIdx].ID
	}

	var saved *model.Note
	var err error
	verb := "+ Noted"
	if m.editingNoteID == 0 {
		saved, err = m.store.CreateNote(wsID, body)
	} else {
		saved, err = m.store.UpdateNote(m.editingNoteID, body, wsID)
		verb = "✎ Updated note"
	}
	if err != nil {
		return m, m.setToast("error", err.Error())
	}

	m.closeNoteForm()
	m.view = ViewNotes
	m.focus = FocusTasks
	m.reloadAll()
	m.reloadNotes(saved.ID)
	return m, m.setToast("success", fmt.Sprintf("%s: %s", verb, truncateLine(saved.Headline(), 40)))
}

// --- Rendering ---

func (m *Model) renderNotesView() string {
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
		detailW = max(32, min(48, m.width*2/5))
	}
	listW := m.width - sidebarW - detailW
	if listW < 28 {
		showDetail = false
		detailW = 0
		listW = m.width - sidebarW
	}

	var panes []string
	if sidebarW > 0 {
		panes = append(panes, m.renderSidebarPane(sidebarW, bodyH))
	}
	panes = append(panes, m.renderNoteListPane(listW, bodyH))
	if showDetail {
		panes = append(panes, m.renderNoteDetailPane(detailW, bodyH, m.selectedNote()))
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, panes...)
	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m *Model) renderNoteListPane(outerW, outerH int) string {
	style := paneStyle
	if m.focus == FocusTasks {
		style = paneFocusedStyle
	}
	contentW := max(16, outerW-4)
	innerH := max(3, outerH-2)

	label := m.currentWorkspaceName() + " notes"
	titlePart := paneTitleMutedStyle.Render(label)
	if m.focus == FocusTasks {
		titlePart = paneTitleStyle.Render(label)
	}
	badges := []string{mutedStyle.Render(fmt.Sprintf("%d", len(m.notes)))}
	if m.searchQuery != "" {
		badges = append(badges, lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("/"+m.searchQuery))
	}
	headerLeft := titlePart + " " + strings.Join(badges, " ")
	headerRight := ""
	if !m.proMode {
		headerRight = subtleStyle.Render("a:add  dd:delete")
	}
	headerLine := headerLeft
	if gap := contentW - lipgloss.Width(headerLeft) - lipgloss.Width(headerRight); gap >= 2 {
		headerLine = headerLeft + strings.Repeat(" ", gap) + headerRight
	}

	lines := []string{
		truncateLine(headerLine, contentW),
		subtleStyle.Render(strings.Repeat("─", contentW)),
	}
	listH := max(1, innerH-2)

	if len(m.notes) == 0 {
		lines = append(lines, "")
		if m.searchQuery != "" {
			lines = append(lines, mutedStyle.Render(truncateLine(fmt.Sprintf("  No notes matching %q", m.searchQuery), contentW)))
			if !m.proMode {
				lines = append(lines, subtleStyle.Render("  Press Esc to clear search"))
			}
		} else {
			lines = append(lines, mutedStyle.Render("  No notes yet."))
			if !m.proMode {
				lines = append(lines, subtleStyle.Render(truncateLine("  Press a to jot something down for later", contentW)))
			}
		}
	} else {
		end := min(len(m.notes), m.noteScroll+listH)
		showWs := m.wsIndex == 0
		for i := m.noteScroll; i < end; i++ {
			lines = append(lines, m.renderNoteRow(m.notes[i], i == m.noteIndex, showWs, contentW))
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

func (m *Model) renderNoteRow(n model.Note, selected, showWs bool, contentW int) string {
	focused := selected && m.focus == FocusTasks
	cursor := "  "
	if focused {
		cursor = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("▸ ")
	} else if selected {
		cursor = subtleStyle.Render("▸ ")
	}
	prefix := cursor + lipgloss.NewStyle().Foreground(lipgloss.Color(n.WorkspaceColor)).Render("▪") + " "

	var rightParts []string
	if n.HasMore() {
		rightParts = append(rightParts, subtleStyle.Render("≡"))
	}
	if showWs {
		rightParts = append(rightParts, renderWorkspaceBadge(n.WorkspaceName, n.WorkspaceColor))
	}
	rightParts = append(rightParts, subtleStyle.Render(model.FormatRelativeTime(n.UpdatedAt, m.nowFn())))
	right := strings.Join(rightParts, " ")

	availW := contentW - lipgloss.Width(prefix) - lipgloss.Width(right) - 2
	if availW < 8 {
		right = ""
		availW = contentW - lipgloss.Width(prefix) - 1
	}
	text := truncateLine(n.Headline(), availW)
	if focused {
		text = boldStyle.Render(text)
	} else {
		text = normalRowStyle.Render(text)
	}

	left := prefix + text
	gap := max(1, contentW-lipgloss.Width(left)-lipgloss.Width(right))
	row := left + strings.Repeat(" ", gap) + right
	if focused {
		return lipgloss.NewStyle().Background(colorFocusBg).Width(contentW).Render(row)
	}
	return row
}

func (m *Model) renderNoteDetailPane(outerW, outerH int, n *model.Note) string {
	contentW := max(16, outerW-4)
	innerH := max(3, outerH-2)

	lines := []string{
		paneTitleMutedStyle.Render("NOTE"),
		subtleStyle.Render(strings.Repeat("─", contentW)),
	}
	if n == nil {
		lines = append(lines, "", mutedStyle.Render("Notes are for things to keep,"), mutedStyle.Render("not things to do."))
	} else {
		meta := fmt.Sprintf("%s %s  %s", renderWorkspaceDot(n.WorkspaceColor), normalRowStyle.Render(n.WorkspaceName),
			subtleStyle.Render(fmt.Sprintf("#%d", n.ID)))
		lines = append(lines, truncateLine(meta, contentW))
		stamp := "Added " + n.CreatedAt.Local().Format("Jan 2, 15:04")
		if n.UpdatedAt.Sub(n.CreatedAt) > 0 {
			stamp += " · edited " + model.FormatRelativeTime(n.UpdatedAt, m.nowFn())
		}
		lines = append(lines, subtleStyle.Render(truncateLine(stamp, contentW)), "")

		wrapped := lipgloss.NewStyle().Foreground(colorText).Width(contentW).Render(n.Body)
		bodyLines := strings.Split(wrapped, "\n")
		room := innerH - len(lines)
		if len(bodyLines) > room && room > 0 {
			more := "… (press e to see it all)"
			if m.proMode {
				more = "…"
			}
			bodyLines = append(bodyLines[:room-1], subtleStyle.Render(more))
		}
		lines = append(lines, bodyLines...)
	}

	for len(lines) < innerH {
		lines = append(lines, "")
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	return paneStyle.Width(outerW - 2).Height(innerH).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderNoteFormModal() string {
	boxW := min(72, max(44, m.width-8))
	innerW := boxW - 6

	title := "New Note"
	if m.editingNoteID != 0 {
		title = fmt.Sprintf("Edit Note #%d", m.editingNoteID)
	}

	compact := m.height < 28
	m.noteBodyInput.SetWidth(innerW)
	switch {
	case m.height < 20:
		m.noteBodyInput.SetHeight(3)
	case compact:
		m.noteBodyInput.SetHeight(6)
	default:
		m.noteBodyInput.SetHeight(min(14, m.height-16))
	}

	label := func(idx int, text string) string {
		if m.noteFormFocus == idx {
			return lipgloss.NewStyle().Bold(true).Foreground(colorPrimary).Render("▸ " + text)
		}
		return mutedStyle.Render("  " + text)
	}

	wsName := store.DefaultWorkspaceName
	wsColor := store.DefaultWorkspaceColor
	if m.noteFormWsIdx >= 0 && m.noteFormWsIdx < len(m.workspaces) {
		wsName = m.workspaces[m.noteFormWsIdx].Name
		wsColor = m.workspaces[m.noteFormWsIdx].Color
	}
	wsValue := fmt.Sprintf("◀  %s %s  ▶", renderWorkspaceDot(wsColor), boldStyle.Render(wsName))
	if m.noteFormFocus == 1 {
		wsValue = lipgloss.NewStyle().Background(colorFocusBg).Padding(0, 1).Render(wsValue)
	}

	var sections []string
	if compact {
		sections = append(sections, lipgloss.NewStyle().Bold(true).Foreground(colorPrimary).Render(title))
	} else {
		sections = append(sections, modalTitleStyle.Render(title))
	}
	sections = append(sections, label(0, "Note (first line is its title)"), m.noteBodyInput.View())
	if !compact {
		sections = append(sections, "")
	}
	sections = append(sections, label(1, "Workspace (h/l)"), "  "+wsValue)
	sections = append(sections,
		subtleStyle.Render(strings.Repeat("─", innerW)),
		renderHintPairs([][2]string{{"Ctrl+S", "save"}, {"Tab", "workspace"}, {"Esc", "cancel"}}),
	)

	boxStyle := modalBoxStyle
	if compact {
		boxStyle = boxStyle.Padding(0, 2)
	}
	return boxStyle.Width(boxW).Render(strings.Join(sections, "\n"))
}
