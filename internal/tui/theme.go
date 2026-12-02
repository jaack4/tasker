package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/jaack4/tasker/internal/model"
)

const DefaultThemeName = "neutral"

// Theme defines a complete adaptive terminal color palette.
type Theme struct {
	Name        string
	Label       string
	Description string
	Primary     lipgloss.AdaptiveColor
	Secondary   lipgloss.AdaptiveColor
	Success     lipgloss.AdaptiveColor
	Warning     lipgloss.AdaptiveColor
	Danger      lipgloss.AdaptiveColor
	Muted       lipgloss.AdaptiveColor
	Subtle      lipgloss.AdaptiveColor
	Border      lipgloss.AdaptiveColor
	FocusBg     lipgloss.AdaptiveColor
	HeaderBg    lipgloss.AdaptiveColor
	Text        lipgloss.AdaptiveColor
	Inverse     lipgloss.AdaptiveColor
	Brand       lipgloss.AdaptiveColor
	KeyHint     lipgloss.AdaptiveColor
	Swatches    [4]string // Preview swatch hex colors for the theme picker
}

var builtinThemes = []Theme{
	{
		Name:        "neutral",
		Label:       "Neutral",
		Description: "Quiet neutral chrome with refined semantic accents",
		Primary:     lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#D4D4D8"},
		Secondary:   lipgloss.AdaptiveColor{Light: "#2563EB", Dark: "#60A5FA"},
		Success:     lipgloss.AdaptiveColor{Light: "#059669", Dark: "#5AC896"},
		Warning:     lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#E5B567"},
		Danger:      lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F07178"},
		Muted:       lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#9CA3AF"},
		Subtle:      lipgloss.AdaptiveColor{Light: "#9CA3AF", Dark: "#636B78"},
		Border:      lipgloss.AdaptiveColor{Light: "#D4D4D8", Dark: "#2F333B"},
		FocusBg:     lipgloss.AdaptiveColor{Light: "#F1F3F5", Dark: "#22252B"},
		HeaderBg:    lipgloss.AdaptiveColor{Light: "#E5E7EB", Dark: "#1E2127"},
		Text:        lipgloss.AdaptiveColor{Light: "#111827", Dark: "#ECEEF2"},
		Inverse:     lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#111318"},
		Brand:       lipgloss.AdaptiveColor{Light: "#111827", Dark: "#F4F4F5"},
		KeyHint:     lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#E4E4E7"},
		Swatches:    [4]string{"#D4D4D8", "#60A5FA", "#5AC896", "#E5B567"},
	},
	{
		Name:        "amber",
		Label:       "Warm Amber",
		Description: "Cozy honey-amber studio palette (Gruvbox-inspired)",
		Primary:     lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#E5A95C"},
		Secondary:   lipgloss.AdaptiveColor{Light: "#0F766E", Dark: "#83A598"},
		Success:     lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#86B98B"},
		Warning:     lipgloss.AdaptiveColor{Light: "#C2410C", Dark: "#E5A95C"},
		Danger:      lipgloss.AdaptiveColor{Light: "#B91C1C", Dark: "#E06C62"},
		Muted:       lipgloss.AdaptiveColor{Light: "#78716C", Dark: "#A89F93"},
		Subtle:      lipgloss.AdaptiveColor{Light: "#A8A29E", Dark: "#6E675F"},
		Border:      lipgloss.AdaptiveColor{Light: "#D6D3D1", Dark: "#332E28"},
		FocusBg:     lipgloss.AdaptiveColor{Light: "#FEF3C7", Dark: "#26221D"},
		HeaderBg:    lipgloss.AdaptiveColor{Light: "#F5F5F4", Dark: "#211E1A"},
		Text:        lipgloss.AdaptiveColor{Light: "#1C1917", Dark: "#ECE6DC"},
		Inverse:     lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#141210"},
		Brand:       lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#E5A95C"},
		KeyHint:     lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#E5A95C"},
		Swatches:    [4]string{"#E5A95C", "#86B98B", "#83A598", "#E06C62"},
	},
	{
		Name:        "copper",
		Label:       "Copper & Ink",
		Description: "Crisp monochrome with a warm terracotta accent",
		Primary:     lipgloss.AdaptiveColor{Light: "#C2410C", Dark: "#E07A5F"},
		Secondary:   lipgloss.AdaptiveColor{Light: "#2563EB", Dark: "#7AA2F7"},
		Success:     lipgloss.AdaptiveColor{Light: "#059669", Dark: "#6CC495"},
		Warning:     lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#E5B567"},
		Danger:      lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#E06C75"},
		Muted:       lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#9AA0AA"},
		Subtle:      lipgloss.AdaptiveColor{Light: "#9CA3AF", Dark: "#626874"},
		Border:      lipgloss.AdaptiveColor{Light: "#D1D5DB", Dark: "#2A2D34"},
		FocusBg:     lipgloss.AdaptiveColor{Light: "#FFF1EB", Dark: "#212328"},
		HeaderBg:    lipgloss.AdaptiveColor{Light: "#F3F4F6", Dark: "#1C1E23"},
		Text:        lipgloss.AdaptiveColor{Light: "#111827", Dark: "#E6E8EC"},
		Inverse:     lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#111316"},
		Brand:       lipgloss.AdaptiveColor{Light: "#111827", Dark: "#F3F4F6"},
		KeyHint:     lipgloss.AdaptiveColor{Light: "#C2410C", Dark: "#E07A5F"},
		Swatches:    [4]string{"#E07A5F", "#6CC495", "#7AA2F7", "#9AA0AA"},
	},
	{
		Name:        "sage",
		Label:       "Sage & Stone",
		Description: "Calm botanical green and warm sand (Everforest)",
		Primary:     lipgloss.AdaptiveColor{Light: "#2F7D4E", Dark: "#8FC49A"},
		Secondary:   lipgloss.AdaptiveColor{Light: "#0E7490", Dark: "#7FBBB3"},
		Success:     lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#A7C080"},
		Warning:     lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#E2B974"},
		Danger:      lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#E07A7A"},
		Muted:       lipgloss.AdaptiveColor{Light: "#64746B", Dark: "#9EB0A3"},
		Subtle:      lipgloss.AdaptiveColor{Light: "#94A39B", Dark: "#647369"},
		Border:      lipgloss.AdaptiveColor{Light: "#CBD5CF", Dark: "#2A332D"},
		FocusBg:     lipgloss.AdaptiveColor{Light: "#ECFDF3", Dark: "#1F2822"},
		HeaderBg:    lipgloss.AdaptiveColor{Light: "#F0F4F1", Dark: "#1A221D"},
		Text:        lipgloss.AdaptiveColor{Light: "#14201A", Dark: "#E4ECE6"},
		Inverse:     lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#101613"},
		Brand:       lipgloss.AdaptiveColor{Light: "#2F7D4E", Dark: "#8FC49A"},
		KeyHint:     lipgloss.AdaptiveColor{Light: "#2F7D4E", Dark: "#8FC49A"},
		Swatches:    [4]string{"#8FC49A", "#E2B974", "#7FBBB3", "#E07A7A"},
	},
	{
		Name:        "glacier",
		Label:       "Glacier",
		Description: "Crisp Nordic cyan-teal on slate graphite",
		Primary:     lipgloss.AdaptiveColor{Light: "#0F766E", Dark: "#76C7C0"},
		Secondary:   lipgloss.AdaptiveColor{Light: "#0369A1", Dark: "#7FB4CA"},
		Success:     lipgloss.AdaptiveColor{Light: "#059669", Dark: "#86D9A8"},
		Warning:     lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#EAB676"},
		Danger:      lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F07178"},
		Muted:       lipgloss.AdaptiveColor{Light: "#64748B", Dark: "#94A3B8"},
		Subtle:      lipgloss.AdaptiveColor{Light: "#94A3B8", Dark: "#647082"},
		Border:      lipgloss.AdaptiveColor{Light: "#CBD5E1", Dark: "#28303E"},
		FocusBg:     lipgloss.AdaptiveColor{Light: "#ECFEFF", Dark: "#1C232F"},
		HeaderBg:    lipgloss.AdaptiveColor{Light: "#F1F5F9", Dark: "#181E29"},
		Text:        lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#E2E8F0"},
		Inverse:     lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#0E1218"},
		Brand:       lipgloss.AdaptiveColor{Light: "#0F766E", Dark: "#76C7C0"},
		KeyHint:     lipgloss.AdaptiveColor{Light: "#0F766E", Dark: "#76C7C0"},
		Swatches:    [4]string{"#76C7C0", "#86D9A8", "#EAB676", "#F07178"},
	},
	{
		Name:        "rose-pine",
		Label:       "Rosé Pine",
		Description: "Dusty rose, pine teal, and soft gold",
		Primary:     lipgloss.AdaptiveColor{Light: "#B4637A", Dark: "#EBBCBA"},
		Secondary:   lipgloss.AdaptiveColor{Light: "#286983", Dark: "#9CCFD8"},
		Success:     lipgloss.AdaptiveColor{Light: "#2D7A6E", Dark: "#76B9A6"},
		Warning:     lipgloss.AdaptiveColor{Light: "#EA9D34", Dark: "#F6C177"},
		Danger:      lipgloss.AdaptiveColor{Light: "#B4637A", Dark: "#EB6F92"},
		Muted:       lipgloss.AdaptiveColor{Light: "#797593", Dark: "#908CAA"},
		Subtle:      lipgloss.AdaptiveColor{Light: "#9893A5", Dark: "#6E6A86"},
		Border:      lipgloss.AdaptiveColor{Light: "#DFDAD9", Dark: "#312E47"},
		FocusBg:     lipgloss.AdaptiveColor{Light: "#F4EDE8", Dark: "#26233A"},
		HeaderBg:    lipgloss.AdaptiveColor{Light: "#FAF4ED", Dark: "#1F1D2E"},
		Text:        lipgloss.AdaptiveColor{Light: "#575279", Dark: "#E0DEF4"},
		Inverse:     lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#191724"},
		Brand:       lipgloss.AdaptiveColor{Light: "#B4637A", Dark: "#EBBCBA"},
		KeyHint:     lipgloss.AdaptiveColor{Light: "#B4637A", Dark: "#EBBCBA"},
		Swatches:    [4]string{"#EBBCBA", "#9CCFD8", "#F6C177", "#EB6F92"},
	},
	{
		Name:        "catppuccin",
		Label:       "Catppuccin",
		Description: "Mocha sapphire, peach, and soft pastel green",
		Primary:     lipgloss.AdaptiveColor{Light: "#1E66F5", Dark: "#89B4FA"},
		Secondary:   lipgloss.AdaptiveColor{Light: "#04A5E5", Dark: "#74C7EC"},
		Success:     lipgloss.AdaptiveColor{Light: "#40A02B", Dark: "#A6E3A1"},
		Warning:     lipgloss.AdaptiveColor{Light: "#DF8E1D", Dark: "#FAB387"},
		Danger:      lipgloss.AdaptiveColor{Light: "#D20F39", Dark: "#F38BA8"},
		Muted:       lipgloss.AdaptiveColor{Light: "#6C6F85", Dark: "#A6ADC8"},
		Subtle:      lipgloss.AdaptiveColor{Light: "#8C8FA1", Dark: "#6C7086"},
		Border:      lipgloss.AdaptiveColor{Light: "#CCD0DA", Dark: "#313244"},
		FocusBg:     lipgloss.AdaptiveColor{Light: "#E6E9EF", Dark: "#262738"},
		HeaderBg:    lipgloss.AdaptiveColor{Light: "#EFF1F5", Dark: "#1E1E2E"},
		Text:        lipgloss.AdaptiveColor{Light: "#4C4F69", Dark: "#CDD6F4"},
		Inverse:     lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#11111B"},
		Brand:       lipgloss.AdaptiveColor{Light: "#1E66F5", Dark: "#89B4FA"},
		KeyHint:     lipgloss.AdaptiveColor{Light: "#1E66F5", Dark: "#89B4FA"},
		Swatches:    [4]string{"#89B4FA", "#A6E3A1", "#FAB387", "#F38BA8"},
	},
	{
		Name:        "mono",
		Label:       "Monochrome",
		Description: "Pure high-contrast editorial ink",
		Primary:     lipgloss.AdaptiveColor{Light: "#111111", Dark: "#FAFAFA"},
		Secondary:   lipgloss.AdaptiveColor{Light: "#3F3F46", Dark: "#D4D4D8"},
		Success:     lipgloss.AdaptiveColor{Light: "#27272A", Dark: "#D4D4D8"},
		Warning:     lipgloss.AdaptiveColor{Light: "#52525B", Dark: "#A1A1AA"},
		Danger:      lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#F4F4F5"},
		Muted:       lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#A1A1AA"},
		Subtle:      lipgloss.AdaptiveColor{Light: "#A1A1AA", Dark: "#63636B"},
		Border:      lipgloss.AdaptiveColor{Light: "#D4D4D8", Dark: "#2E2E32"},
		FocusBg:     lipgloss.AdaptiveColor{Light: "#F4F4F5", Dark: "#232326"},
		HeaderBg:    lipgloss.AdaptiveColor{Light: "#E4E4E7", Dark: "#1C1C1F"},
		Text:        lipgloss.AdaptiveColor{Light: "#09090B", Dark: "#F4F4F5"},
		Inverse:     lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#09090B"},
		Brand:       lipgloss.AdaptiveColor{Light: "#09090B", Dark: "#FAFAFA"},
		KeyHint:     lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#E4E4E7"},
		Swatches:    [4]string{"#FAFAFA", "#A1A1AA", "#52525B", "#27272A"},
	},
}

// BuiltinThemes returns all available built-in themes.
func BuiltinThemes() []Theme {
	return builtinThemes
}

// BuiltinThemeNames returns the canonical names of all built-in themes.
func BuiltinThemeNames() []string {
	names := make([]string, len(builtinThemes))
	for i, t := range builtinThemes {
		names[i] = t.Name
	}
	return names
}

// LookupTheme resolves a theme by name (case-insensitive, supports hyphens/underscores).
func LookupTheme(name string) (Theme, bool) {
	norm := strings.ToLower(strings.TrimSpace(name))
	norm = strings.ReplaceAll(norm, "_", "-")
	for _, t := range builtinThemes {
		if t.Name == norm || strings.ToLower(t.Label) == norm {
			return t, true
		}
	}
	return Theme{}, false
}

// Active theme state and derived styles.
var (
	activeTheme    Theme
	colorPrimary   lipgloss.AdaptiveColor
	colorSecondary lipgloss.AdaptiveColor
	colorSuccess   lipgloss.AdaptiveColor
	colorWarning   lipgloss.AdaptiveColor
	colorDanger    lipgloss.AdaptiveColor
	colorMuted     lipgloss.AdaptiveColor
	colorSubtle    lipgloss.AdaptiveColor
	colorBorder    lipgloss.AdaptiveColor
	colorFocusBg   lipgloss.AdaptiveColor
	colorHeaderBg  lipgloss.AdaptiveColor
	colorText      lipgloss.AdaptiveColor
	colorInverse   lipgloss.AdaptiveColor
	colorBrand     lipgloss.AdaptiveColor
	colorKeyHint   lipgloss.AdaptiveColor

	appTitleStyle         lipgloss.Style
	tabActiveStyle        lipgloss.Style
	tabInactiveStyle      lipgloss.Style
	headerStatStyle       lipgloss.Style
	headerAccentStatStyle lipgloss.Style
	paneStyle             lipgloss.Style
	paneFocusedStyle      lipgloss.Style
	paneTitleStyle        lipgloss.Style
	paneTitleMutedStyle   lipgloss.Style
	selectedRowStyle      lipgloss.Style
	normalRowStyle        lipgloss.Style
	doneTitleStyle        lipgloss.Style
	mutedStyle            lipgloss.Style
	subtleStyle           lipgloss.Style
	boldStyle             lipgloss.Style
	footerBarStyle        lipgloss.Style
	keyHintStyle          lipgloss.Style
	toastInfoStyle        lipgloss.Style
	toastSuccessStyle     lipgloss.Style
	toastErrorStyle       lipgloss.Style
	modalBoxStyle         lipgloss.Style
	modalTitleStyle       lipgloss.Style
	pillStyle             lipgloss.Style
)

func init() {
	ApplyTheme(DefaultThemeName)
}

// ActiveTheme returns the currently applied theme.
func ActiveTheme() Theme {
	return activeTheme
}

// ApplyTheme activates a built-in theme by name and rebuilds all derived styles.
func ApplyTheme(name string) (Theme, bool) {
	t, ok := LookupTheme(name)
	if !ok {
		return activeTheme, false
	}
	applyThemeStruct(t)
	return t, true
}

func applyThemeStruct(t Theme) {
	activeTheme = t
	colorPrimary = t.Primary
	colorSecondary = t.Secondary
	colorSuccess = t.Success
	colorWarning = t.Warning
	colorDanger = t.Danger
	colorMuted = t.Muted
	colorSubtle = t.Subtle
	colorBorder = t.Border
	colorFocusBg = t.FocusBg
	colorHeaderBg = t.HeaderBg
	colorText = t.Text
	colorInverse = t.Inverse
	colorBrand = t.Brand
	colorKeyHint = t.KeyHint

	appTitleStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(colorBrand)

	tabActiveStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(colorText).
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
		Foreground(colorKeyHint)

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
		Foreground(colorText).
		MarginBottom(1)

	pillStyle = lipgloss.NewStyle().
		Foreground(colorText).
		Background(colorHeaderBg).
		Padding(0, 1)
}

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
		return lipgloss.NewStyle().Foreground(colorSecondary).Render("●")
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render("●")
}

func renderWorkspaceBadge(name, color string) string {
	c := lipgloss.Color(color)
	if color == "" {
		return lipgloss.NewStyle().Foreground(colorSecondary).Render("[" + name + "]")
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
