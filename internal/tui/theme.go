package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/jaack4/tasker/internal/model"
)

// Adaptive color palette that looks crisp on both dark and light terminals.
var (
	colorPrimary   = lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#A78BFA"} // violet
	colorSecondary = lipgloss.AdaptiveColor{Light: "#0284C7", Dark: "#38BDF8"} // sky
	colorSuccess   = lipgloss.AdaptiveColor{Light: "#059669", Dark: "#34D399"} // emerald
	colorWarning   = lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FBBF24"} // amber
	colorDanger    = lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F87171"} // coral/red
	colorMuted     = lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#9CA3AF"} // gray
	colorSubtle    = lipgloss.AdaptiveColor{Light: "#9CA3AF", Dark: "#6B7280"} // dimmer gray
	colorBorder    = lipgloss.AdaptiveColor{Light: "#D1D5DB", Dark: "#374151"}
	colorFocusBg   = lipgloss.AdaptiveColor{Light: "#EDE9FE", Dark: "#2E2647"}
	colorHeaderBg  = lipgloss.AdaptiveColor{Light: "#F3F4F6", Dark: "#1F2937"}
	colorText      = lipgloss.AdaptiveColor{Light: "#111827", Dark: "#F3F4F6"}
	colorInverse   = lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#111827"}
)

var (
	appTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorInverse).
			Background(colorPrimary).
			Padding(0, 1)

	tabActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary).
			Underline(true).
			Padding(0, 1)

	tabInactiveStyle = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 1)

	headerStatStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	headerAccentStatStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorSuccess)

	paneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	paneFocusedStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorPrimary).
				Padding(0, 1)

	paneTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText)

	paneTitleMutedStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorMuted)

	selectedRowStyle = lipgloss.NewStyle().
				Background(colorFocusBg).
				Foreground(colorText).
				Bold(true)

	normalRowStyle = lipgloss.NewStyle().
			Foreground(colorText)

	doneTitleStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			Strikethrough(true)

	mutedStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	subtleStyle = lipgloss.NewStyle().
			Foreground(colorSubtle)

	boldStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText)

	footerBarStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			Padding(0, 1)

	keyHintStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary)

	toastInfoStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSecondary)

	toastSuccessStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorSuccess)

	toastErrorStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorDanger)

	modalBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorPrimary).
			Padding(1, 2)

	modalTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary).
			MarginBottom(1)

	pillStyle = lipgloss.NewStyle().
			Foreground(colorText).
			Background(colorHeaderBg).
			Padding(0, 1)
)

func priorityStyle(p model.Priority) lipgloss.Style {
	switch p {
	case model.PriorityUrgent:
		return lipgloss.NewStyle().Bold(true).Foreground(colorDanger)
	case model.PriorityHigh:
		return lipgloss.NewStyle().Bold(true).Foreground(colorWarning)
	case model.PriorityMedium:
		return lipgloss.NewStyle().Foreground(colorSecondary)
	case model.PriorityLow:
		return lipgloss.NewStyle().Foreground(colorSubtle)
	default:
		return lipgloss.NewStyle().Foreground(colorMuted)
	}
}

func renderPriorityBadge(p model.Priority) string {
	return priorityStyle(p).Render(p.Short())
}

func statusStyle(s model.Status) lipgloss.Style {
	switch s {
	case model.StatusInProgress:
		return lipgloss.NewStyle().Bold(true).Foreground(colorSecondary)
	case model.StatusBlocked:
		return lipgloss.NewStyle().Bold(true).Foreground(colorDanger)
	case model.StatusDone:
		return lipgloss.NewStyle().Bold(true).Foreground(colorSuccess)
	case model.StatusCancelled:
		return lipgloss.NewStyle().Foreground(colorSubtle)
	default:
		return lipgloss.NewStyle().Foreground(colorMuted)
	}
}

func renderStatusIcon(s model.Status) string {
	return statusStyle(s).Render(s.Icon())
}

func renderStatusPill(s model.Status) string {
	return statusStyle(s).Render(fmt.Sprintf("%s %s", s.Icon(), s.Label()))
}

func renderWorkspaceDot(color string) string {
	if color == "" {
		return lipgloss.NewStyle().Foreground(colorPrimary).Render("●")
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render("●")
}

func renderWorkspaceBadge(name, color string) string {
	c := lipgloss.Color(color)
	if color == "" {
		c = lipgloss.Color("#A78BFA")
	}
	return lipgloss.NewStyle().Foreground(c).Render("[" + name + "]")
}

func renderEventBadge(ev model.EventType) string {
	switch ev {
	case model.EventCompleted:
		return lipgloss.NewStyle().Bold(true).Foreground(colorSuccess).Render("✓ done")
	case model.EventStarted:
		return lipgloss.NewStyle().Bold(true).Foreground(colorSecondary).Render("▶ started")
	case model.EventCreated:
		return lipgloss.NewStyle().Foreground(colorPrimary).Render("+ created")
	case model.EventReopened:
		return lipgloss.NewStyle().Foreground(colorWarning).Render("↺ reopened")
	case model.EventMoved:
		return lipgloss.NewStyle().Foreground(colorMuted).Render("→ moved")
	case model.EventPriorityChanged:
		return lipgloss.NewStyle().Foreground(colorWarning).Render("! prio")
	case model.EventStatusChanged:
		return lipgloss.NewStyle().Foreground(colorMuted).Render("⇄ status")
	default:
		return lipgloss.NewStyle().Foreground(colorMuted).Render("✎ edited")
	}
}

// truncateLine truncates a string cleanly to maxWidth terminal cells with an ellipsis.
func truncateLine(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	s = strings.ReplaceAll(s, "\n", " ")
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return "…"
	}
	return ansi.Truncate(s, maxWidth, "…")
}

// padRight pads s with spaces so its visual width is at least width.
func padRight(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}
