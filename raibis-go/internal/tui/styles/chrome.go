package styles

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

// CellInset is the spacing unit used by panels, badges and keycaps.
const CellInset = 1

const minPanelWidth = 15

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

	fillStyle := lipgloss.NewStyle().Foreground(fillCol).Background(ColSurface)
	trackStyle := lipgloss.NewStyle().Foreground(ColDim).Background(ColSurface)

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
		Padding(0, CellInset).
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
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, Pill(pairs[i], ColSurfaceRaised, ColGold)+" "+StyleMuted.Render(pairs[i+1]))
	}
	return strings.Join(parts, " ")
}

// JoinPanels leaves one column between neighboring panels and their shadows.
func JoinPanels(panels ...string) string {
	blocks := make([]string, 0, len(panels)*2)
	for i, panel := range panels {
		if i > 0 {
			blocks = append(blocks, strings.Repeat(" ", CellInset))
		}
		blocks = append(blocks, panel)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, blocks...)
}

// PanelContentWidth is the space between a panel's border and side insets.
func PanelContentWidth(width int) int {
	return maxInt(minPanelWidth, width) - 2*(1+CellInset)
}

// PadRight aligns columns in terminal cells, including styled text and emoji.
func PadRight(text string, width int) string {
	return text + strings.Repeat(" ", maxInt(0, width-lipgloss.Width(text)))
}

// SurfaceLine fills a complete row while retaining inline foregrounds and badge
// backgrounds. Restore the surrounding surface after each nested Lipgloss run.
func SurfaceLine(line string, width int, color lipgloss.Color) string {
	line = ansi.Truncate(line, width, "")
	line = PadRight(line, width)
	profile := lipgloss.ColorProfile()
	bg := profile.Color(string(color)).Sequence(true)
	if bg == "" {
		return line
	}
	const reset = "\x1b[0m"
	surface := "\x1b[" + bg + ";" + profile.Color(string(ColText)).Sequence(false) + "m"
	return surface + strings.ReplaceAll(line, reset, reset+surface) + reset
}

// SelectedRow tints the full row (or all lines of a selected card).
func SelectedRow(content string, width int, selected bool) string {
	if !selected {
		return content
	}
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		lines[i] = SurfaceLine(ansi.Truncate(line, width, "…"), width, ColSurfaceRaised)
	}
	return strings.Join(lines, "\n")
}

// ShadowPanel offsets a panel silhouette by one row and one column.
func ShadowPanel(panel string) string {
	lines := strings.Split(panel, "\n")
	width := lipgloss.Width(panel)
	edge := SurfaceLine("", CellInset, shadowColor)
	for i := 1; i < len(lines); i++ {
		lines[i] += edge
	}
	lines = append(lines, " "+SurfaceLine("", width, shadowColor))
	return strings.Join(lines, "\n")
}

// TitledPanel treats width as the face width. Active panels add one cell of
// shadow on the right and bottom. Inset panels use the base surface.
func TitledPanel(title, rightBadge, body string, width int, active bool, goldOverride bool) string {
	width = maxInt(minPanelWidth, width)
	innerW := width - 2
	contentW := PanelContentWidth(width)
	surface, border, titleColor := ColSurface, ColBorder, ColText
	accent := ColAccent
	if active {
		surface = ColCard
		border = blendColor(ColBorder, ColAccent, .40)
	}
	if goldOverride {
		accent = ColGold
		border = blendColor(ColBorder, ColGold, .50)
		titleColor = ColGold
	}
	borderStyle := lipgloss.NewStyle().Foreground(border).Background(surface)
	// Leave space for both the title and its metadata at narrow widths.
	badge := ansi.Truncate(rightBadge, maxInt(0, contentW-6), "…")
	titleW := contentW
	if badge != "" {
		titleW -= lipgloss.Width(badge) + CellInset
	}
	title = ansi.Truncate(title, titleW, "…")
	space := strings.Repeat(" ", contentW-lipgloss.Width(title)-lipgloss.Width(badge))
	inset := strings.Repeat(" ", CellInset)
	endColor := ColSurface
	startColor := ColSurfaceRaised
	if active || goldOverride {
		startColor = blendColor(startColor, accent, .13)
		endColor = ColCard
	}
	header := gradientTitle(inset+title, space+badge+inset, startColor, endColor, titleColor)
	bodyLines := strings.Split(body, "\n")
	out := make([]string, 0, len(bodyLines)+2)
	out = append(out, borderStyle.Render("╭")+header+borderStyle.Render("╮"))
	for _, line := range bodyLines {
		line = ansi.Truncate(line, contentW, "…")
		out = append(out, borderStyle.Render("│")+SurfaceLine(inset+line, innerW, surface)+borderStyle.Render("│"))
	}
	out = append(out, borderStyle.Render("╰"+strings.Repeat("─", innerW)+"╯"))
	panel := strings.Join(out, "\n")
	if active {
		return ShadowPanel(panel)
	}
	return panel
}

func gradientTitle(title, metadata string, start, end, titleColor lipgloss.Color) string {
	width := lipgloss.Width(title + metadata)
	// A short color ramp keeps the ANSI output small even in wide terminals.
	const steps = 18
	var palette [steps]lipgloss.Color
	for i := range palette {
		palette[i] = blendColor(start, end, float64(i)/(steps-1))
	}
	var out strings.Builder
	column := 0
	for _, part := range []struct {
		text  string
		style lipgloss.Style
	}{
		{title, lipgloss.NewStyle().Foreground(titleColor).Bold(true)},
		{metadata, StyleMuted},
	} {
		var run strings.Builder
		index := 0
		graphemes := uniseg.NewGraphemes(part.text)
		for graphemes.Next() {
			next := column * (steps - 1) / maxInt(1, width-1)
			if run.Len() > 0 && next != index {
				out.WriteString(part.style.Background(palette[index]).Render(run.String()))
				run.Reset()
			}
			index = next
			run.WriteString(graphemes.Str())
			column += graphemes.Width()
		}
		if run.Len() > 0 {
			out.WriteString(part.style.Background(palette[index]).Render(run.String()))
		}
	}
	return out.String()
}

func blendColor(from, to lipgloss.Color, weight float64) lipgloss.Color {
	a, _ := strconv.ParseUint(strings.TrimPrefix(string(from), "#"), 16, 24)
	b, _ := strconv.ParseUint(strings.TrimPrefix(string(to), "#"), 16, 24)
	var rgb uint64
	for _, shift := range []uint{16, 8, 0} {
		left, right := float64((a>>shift)&255), float64((b>>shift)&255)
		rgb |= uint64(math.Round(left+(right-left)*weight)) << shift
	}
	return lipgloss.Color(fmt.Sprintf("#%06x", rgb))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
