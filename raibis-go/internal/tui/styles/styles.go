package styles

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Theme defines a complete Lipgloss color palette.
type Theme struct {
	Key           string
	Name          string
	Bg            lipgloss.Color
	Card          lipgloss.Color
	Surface       lipgloss.Color
	SurfaceRaised lipgloss.Color
	Border        lipgloss.Color
	Accent        lipgloss.Color
	Gold          lipgloss.Color
	Muted         lipgloss.Color
	Dim           lipgloss.Color
	Success       lipgloss.Color
	Warning       lipgloss.Color
	Danger        lipgloss.Color
	Text          lipgloss.Color
}

var Themes = map[string]Theme{
	"graphite": {
		Key: "graphite", Name: "Graphite",
		Bg: "#121619", Surface: "#191f23", Card: "#20272c", SurfaceRaised: "#303c43",
		Border: "#49565d", Accent: "#82c8be", Gold: "#e3bd8a",
		Muted: "#aebbc1", Dim: "#85949c", Success: "#8ec3a0", Warning: "#edba75",
		Danger: "#ef929b", Text: "#edf2f3",
	},
	"pico8_rebel": {
		Key: "pico8_rebel", Name: "Rebel Sky PICO-8",
		Bg: "#090d1e", Card: "#151d38", Surface: "#10172d", SurfaceRaised: "#213052", Border: "#2c3e6b", Accent: "#29adff", Gold: "#ffec27",
		Muted: "#83769c", Dim: "#3f5078", Success: "#00e436", Warning: "#ffa300", Danger: "#ff004d", Text: "#fff1e8",
	},
	"raibis_deep": {
		Key: "raibis_deep", Name: "Raibis Deep",
		Bg: "#0f1923", Card: "#162030", Surface: "#131d2b", SurfaceRaised: "#22354b", Border: "#1e3a5f", Accent: "#378ADD", Gold: "#f0c674",
		Muted: "#5a8ab0", Dim: "#3a5a7a", Success: "#6dcc8a", Warning: "#d4a84b", Danger: "#e07070", Text: "#d8e8f5",
	},
	"tokyo_night": {
		Key: "tokyo_night", Name: "Tokyo Night",
		Bg: "#1a1b26", Card: "#24283b", Surface: "#202334", SurfaceRaised: "#303951", Border: "#414868", Accent: "#7aa2f7", Gold: "#e0af68",
		Muted: "#7dcfff", Dim: "#565f89", Success: "#9ece6a", Warning: "#e0af68", Danger: "#f7768e", Text: "#c0caf5",
	},
	"catppuccin_mocha": {
		Key: "catppuccin_mocha", Name: "Catppuccin Mocha",
		Bg: "#1e1e2e", Card: "#313244", Surface: "#282939", SurfaceRaised: "#3d4056", Border: "#45475a", Accent: "#cba6f7", Gold: "#f9e2af",
		Muted: "#89b4fa", Dim: "#6c7086", Success: "#a6e3a1", Warning: "#fab387", Danger: "#f38ba8", Text: "#cdd6f4",
	},
	"phosphor_green": {
		Key: "phosphor_green", Name: "Phosphor CRT Green",
		Bg: "#050d07", Card: "#0b1c10", Surface: "#08170d", SurfaceRaised: "#153524", Border: "#1b5e20", Accent: "#33ff66", Gold: "#b2ff59",
		Muted: "#29cc52", Dim: "#19662d", Success: "#69f0ae", Warning: "#eeff41", Danger: "#ff5252", Text: "#ccffda",
	},
	"cyberpunk_gold": {
		Key: "cyberpunk_gold", Name: "Cyberpunk Gold",
		Bg: "#0d0b14", Card: "#191326", Surface: "#151021", SurfaceRaised: "#2c2140", Border: "#5c4300", Accent: "#ffd700", Gold: "#ffea00",
		Muted: "#00e5ff", Dim: "#6e5c85", Success: "#00e676", Warning: "#ffab00", Danger: "#ff2a85", Text: "#fff8dc",
	},
	"monochrome_zen": {
		Key: "monochrome_zen", Name: "Monochrome Zen",
		Bg: "#141414", Card: "#222222", Surface: "#1c1c1c", SurfaceRaised: "#303030", Border: "#444444", Accent: "#f0f0f0", Gold: "#d0d0d0",
		Muted: "#9e9e9e", Dim: "#616161", Success: "#cfcfcf", Warning: "#b0b0b0", Danger: "#888888", Text: "#ededed",
	},
}

// ThemeKeys returns the available launch-time themes in display order.
func ThemeKeys() []string {
	keys := make([]string, 0, len(Themes))
	for key := range Themes {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// Active palette variables (updated dynamically when ApplyTheme is called).
var (
	ColBg            = lipgloss.Color("#0f1923")
	ColSurface       lipgloss.Color
	ColSurfaceRaised lipgloss.Color
	shadowColor      lipgloss.Color
	ColCard          = lipgloss.Color("#162030")
	ColBorder        = lipgloss.Color("#1e3a5f")
	ColAccent        = lipgloss.Color("#378ADD")
	ColGold          = lipgloss.Color("#f0c674")
	ColMuted         = lipgloss.Color("#5a8ab0")
	ColDim           = lipgloss.Color("#3a5a7a")
	ColSuccess       = lipgloss.Color("#6dcc8a")
	ColWarning       = lipgloss.Color("#d4a84b")
	ColDanger        = lipgloss.Color("#e07070")
	ColText          = lipgloss.Color("#d8e8f5")

	StyleTitle        lipgloss.Style
	StyleMuted        lipgloss.Style
	StyleDim          lipgloss.Style
	StyleBold         lipgloss.Style
	StyleAccent       lipgloss.Style
	StyleGold         lipgloss.Style
	StyleSuccess      lipgloss.Style
	StyleWarning      lipgloss.Style
	StyleDanger       lipgloss.Style
	StyleBorder       lipgloss.Style
	StyleActiveBorder lipgloss.Style
	StyleGoldBorder   lipgloss.Style
	StyleHeader       lipgloss.Style
)

func init() {
	ApplyTheme("pico8_rebel")
}

// ApplyTheme hot-swaps all shared Lipgloss styles to the chosen palette.
func ApplyTheme(key string) {
	th, ok := Themes[key]
	if !ok {
		th = Themes["raibis_deep"]
	}
	ColBg = th.Bg
	ColCard = th.Card
	ColSurface = th.Surface
	ColSurfaceRaised = th.SurfaceRaised
	shadowColor = blendColor(th.Bg, "#000000", .65)
	ColBorder = th.Border
	ColAccent = th.Accent
	ColGold = th.Gold
	ColMuted = th.Muted
	ColDim = th.Dim
	ColSuccess = th.Success
	ColWarning = th.Warning
	ColDanger = th.Danger
	ColText = th.Text

	StyleTitle = lipgloss.NewStyle().Bold(true).Foreground(ColAccent)
	StyleMuted = lipgloss.NewStyle().Foreground(ColMuted)
	StyleDim = lipgloss.NewStyle().Foreground(ColDim)
	StyleBold = lipgloss.NewStyle().Bold(true).Foreground(ColText)
	StyleAccent = lipgloss.NewStyle().Foreground(ColAccent)
	StyleGold = lipgloss.NewStyle().Bold(true).Foreground(ColGold)
	StyleSuccess = lipgloss.NewStyle().Foreground(ColSuccess)
	StyleWarning = lipgloss.NewStyle().Foreground(ColWarning)
	StyleDanger = lipgloss.NewStyle().Foreground(ColDanger)
	StyleBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(ColBorder)
	StyleActiveBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(ColAccent)
	StyleGoldBorder = lipgloss.NewStyle().Border(lipgloss.DoubleBorder()).BorderForeground(ColGold)
	StyleHeader = lipgloss.NewStyle().Background(ColSurfaceRaised).Foreground(ColAccent).Bold(true).Padding(0, 1)
}

func PriorityStyle(p string) lipgloss.Style {
	switch p {
	case "urgent":
		return StyleDanger.Copy().Bold(true)
	case "high":
		return StyleDanger.Copy()
	case "medium":
		return StyleWarning.Copy()
	default:
		return StyleMuted.Copy()
	}
}

func StatusStyle(s string) lipgloss.Style {
	switch s {
	case "done", "completed":
		return StyleSuccess.Copy()
	case "in_progress", "active":
		return StyleAccent.Copy()
	case "review":
		return StyleGold.Copy()
	case "blocked":
		return StyleDanger.Copy()
	default:
		return StyleMuted.Copy()
	}
}

func RankStyle(rank string) lipgloss.Style {
	switch rank {
	case "SS":
		return lipgloss.NewStyle().Bold(true).Foreground(ColGold)
	case "S", "A":
		return lipgloss.NewStyle().Bold(true).Foreground(ColSuccess)
	case "B", "C":
		return lipgloss.NewStyle().Bold(true).Foreground(ColAccent)
	default:
		return lipgloss.NewStyle().Foreground(ColMuted)
	}
}

// Bar renders a compact progress bar with custom fill style.
func Bar(pct, width int, fillStyle lipgloss.Style) string {
	if width < 4 {
		width = 4
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := pct * width / 100
	return fillStyle.Render(strings.Repeat("█", filled)) + StyleDim.Render(strings.Repeat("░", width-filled))
}

func ProgressBar(pct, width int) string {
	return Bar(pct, width, StyleAccent) + StyleMuted.Render(fmt.Sprintf(" %d%%", clampPct(pct)))
}

func HPBar(hp, maxHP, width int) string {
	if maxHP <= 0 {
		maxHP = 100
	}
	pct := hp * 100 / maxHP
	st := StyleSuccess
	if pct <= 30 {
		st = StyleDanger
	} else if pct <= 65 {
		st = StyleWarning
	}
	return Bar(pct, width, st)
}

func BossHPBar(bossHPPct, width int) string {
	if bossHPPct <= 0 {
		return StyleSuccess.Render(strings.Repeat("░", width) + " DEFEATED")
	}
	return StyleDanger.Render(strings.Repeat("▓", bossHPPct*width/100)) +
		StyleDim.Render(strings.Repeat("░", width-(bossHPPct*width/100))) +
		StyleDanger.Render(fmt.Sprintf(" %d%% HP", bossHPPct))
}

func Truncate(s string, maxLen int) string {
	if maxLen <= 1 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return string(runes[:maxLen])
	}
	return string(runes[:maxLen-1]) + "…"
}

func clampPct(p int) int {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}
