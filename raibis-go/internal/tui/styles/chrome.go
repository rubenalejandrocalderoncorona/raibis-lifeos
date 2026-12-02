package styles

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var eighthBlocks = [8]string{" ", "▏", "▎", "▍", "▌", "▋", "▊", "▉"}

// SmoothBar renders a sub-character 1/8th-block PICO-8 style gauge bar on a dark track.
func SmoothBar(pct float64, width int, fillCol lipgloss.Color) string {
	if width < 3 {
		width = 3
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	totalEighths := int(math.Round(pct / 100.0 * float64(width*8)))
	fullCells := totalEighths / 8
	rem := totalEighths % 8

	fillStyle := lipgloss.NewStyle().Foreground(fillCol).Background(ColCard)
	trackStyle := lipgloss.NewStyle().Foreground(ColDim).Background(ColCard)

	var sb strings.Builder
	if fullCells > 0 {
		sb.WriteString(fillStyle.Render(strings.Repeat("█", fullCells)))
	}
	used := fullCells
	if rem > 0 && used < width {
		sb.WriteString(fillStyle.Render(eighthBlocks[rem]))
		used++
	}
	if used < width {
		sb.WriteString(trackStyle.Render(strings.Repeat("─", width-used)))
	}
	return sb.String()
}

// Pill renders a Pokédex / PICO-8 style colored badge capsule.
func Pill(text string, bg, fg lipgloss.Color) string {
	return lipgloss.NewStyle().
		Bold(true).
		Background(bg).
		Foreground(fg).
		Padding(0, 1).
		Render(text)
}

// PriorityPill renders a vibrant capsule for task urgency.
func PriorityPill(p string) string {
	switch p {
	case "urgent":
		return Pill("URGENT", ColDanger, lipgloss.Color("#fff1e8"))
	case "high":
		return Pill("HIGH", lipgloss.Color("#b83b5e"), lipgloss.Color("#fff1e8"))
	case "medium":
		return Pill("MED", ColCard, ColWarning)
	default:
		return Pill("LOW", ColCard, ColMuted)
	}
}

// RankPill renders a Pokédex-tier rank capsule (F -> SS).
func RankPill(rank string) string {
	switch rank {
	case "SS":
		return Pill("SS", ColGold, lipgloss.Color("#120824"))
	case "S":
		return Pill("S+", ColSuccess, lipgloss.Color("#071a0e"))
	case "A":
		return Pill("A ", ColAccent, lipgloss.Color("#071224"))
	case "B":
		return Pill("B ", lipgloss.Color("#7b3cc4"), lipgloss.Color("#fff1e8"))
	default:
		return Pill(fmt.Sprintf("%-2s", rank), ColCard, ColMuted)
	}
}

// KeyBar renders a crisp bottom arcade keycap legend (`[x] Done  [p] Focus`).
func KeyBar(pairs ...string) string {
	keyCap := lipgloss.NewStyle().
		Bold(true).
		Background(ColCard).
		Foreground(ColGold).
		Padding(0, 1)
	descSt := StyleMuted
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, keyCap.Render(pairs[i])+" "+descSt.Render(pairs[i+1]))
	}
	return strings.Join(parts, StyleDim.Render("  "))
}

// TitledPanel renders a Ratatui / Rebels-in-the-Sky framed panel with inline top-border title & right badge,
// using ANSI-aware truncation so right borders stay 100% column-aligned at any terminal width!
func TitledPanel(title, rightBadge, body string, width int, active bool, goldOverride bool) string {
	if width < 18 {
		width = 18
	}
	innerW := width - 2

	bCol := ColBorder
	tl, tr, bl, br, hz, vt := "╭", "╮", "╰", "╯", "─", "│"
	tStyle := StyleAccent.Copy().Bold(true)
	if active {
		bCol = ColAccent
		tStyle = StyleGold
	}
	if goldOverride {
		bCol = ColGold
		tl, tr, bl, br, hz, vt = "╔", "╗", "╚", "╝", "═", "║"
		tStyle = StyleGold
	}
	borderSt := lipgloss.NewStyle().Foreground(bCol)

	maxTitleW := innerW - 4
	cleanTitle := ansi.Truncate(title, maxInt(6, maxTitleW), "…")
	titleRendered := " " + tStyle.Render(cleanTitle) + " "
	titleW := lipgloss.Width(titleRendered)

	badgeRendered := ""
	badgeW := 0
	if rightBadge != "" {
		badgeRendered = " " + StyleMuted.Render(rightBadge) + " "
		badgeW = lipgloss.Width(badgeRendered)
	}
	if titleW+badgeW+2 > innerW {
		badgeRendered = ""
		badgeW = 0
	}

	fillCount := innerW - 1 - titleW - badgeW
	if fillCount < 0 {
		fillCount = 0
	}
	topLine := borderSt.Render(tl+hz) + titleRendered + borderSt.Render(strings.Repeat(hz, fillCount)) + badgeRendered + borderSt.Render(tr)

	bodyLines := strings.Split(body, "\n")
	out := make([]string, 0, len(bodyLines)+2)
	out = append(out, topLine)

	padInner := innerW - 2
	if padInner < 1 {
		padInner = 1
	}

	for _, ln := range bodyLines {
		lw := lipgloss.Width(ln)
		if lw > padInner {
			ln = ansi.Truncate(ln, padInner, "…")
			lw = lipgloss.Width(ln)
		}
		pad := padInner - lw
		if pad < 0 {
			pad = 0
		}
		out = append(out, borderSt.Render(vt)+" "+ln+strings.Repeat(" ", pad)+" "+borderSt.Render(vt))
	}

	botLine := borderSt.Render(bl + strings.Repeat(hz, innerW) + br)
	out = append(out, botLine)
	return strings.Join(out, "\n")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
