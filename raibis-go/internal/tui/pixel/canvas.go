package pixel

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Canvas is a 24-bit truecolor sub-pixel framebuffer rendered via Unicode half-blocks (▀ / ▄ / █).
// Two vertical pixels map to one terminal character cell, giving 2x vertical pixel density
// matching Ratatui/PICO-8 terminal games like Rebels in the Sky and Pokeductor.
type Canvas struct {
	W   int
	H   int
	pix [][]string // "" means transparent
}

// New creates a transparent pixel canvas of dimensions W x H (H is rounded up to an even integer).
func New(w, h int) *Canvas {
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	if h%2 != 0 {
		h++
	}
	pix := make([][]string, h)
	for y := 0; y < h; y++ {
		pix[y] = make([]string, w)
	}
	return &Canvas{W: w, H: h, pix: pix}
}

func (c *Canvas) Set(x, y int, hex string) {
	if x < 0 || x >= c.W || y < 0 || y >= c.H || hex == "" {
		return
	}
	c.pix[y][x] = hex
}

func (c *Canvas) Get(x, y int) string {
	if x < 0 || x >= c.W || y < 0 || y >= c.H {
		return ""
	}
	return c.pix[y][x]
}

func (c *Canvas) FillRect(x, y, w, h int, hex string) {
	if hex == "" {
		return
	}
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			c.Set(x+dx, y+dy, hex)
		}
	}
}

func (c *Canvas) DrawRectOutline(x, y, w, h int, hex string) {
	for dx := 0; dx < w; dx++ {
		c.Set(x+dx, y, hex)
		c.Set(x+dx, y+h-1, hex)
	}
	for dy := 0; dy < h; dy++ {
		c.Set(x, y+dy, hex)
		c.Set(x+w-1, y+dy, hex)
	}
}

// Scale uses nearest-neighbour enlargement to keep pixel art crisp.
func (c *Canvas) Scale(factor int) *Canvas {
	if factor < 2 {
		return c
	}
	out := New(c.W*factor, c.H*factor)
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			out.FillRect(x*factor, y*factor, factor, factor, c.Get(x, y))
		}
	}
	return out
}

// DrawSprite blits an ASCII pixel-map onto (ox, oy), ignoring '.' and ' ' as transparent.
func (c *Canvas) DrawSprite(ox, oy int, rows []string, palette map[rune]string) {
	for dy, row := range rows {
		dx := 0
		for _, ch := range row {
			if ch != '.' && ch != ' ' {
				if hex, ok := palette[ch]; ok && hex != "" {
					c.Set(ox+dx, oy+dy, hex)
				}
			}
			dx++
		}
	}
}

// DrawSpriteFlippedX blits a horizontally mirrored sprite onto (ox, oy).
func (c *Canvas) DrawSpriteFlippedX(ox, oy int, rows []string, palette map[rune]string) {
	for dy, row := range rows {
		runes := []rune(row)
		w := len(runes)
		for i, ch := range runes {
			if ch != '.' && ch != ' ' {
				if hex, ok := palette[ch]; ok && hex != "" {
					c.Set(ox+(w-1-i), oy+dy, hex)
				}
			}
		}
	}
}

// FillStarfieldBackdrop paints an animated Rebels-in-the-Sky cosmic or cyber backdrop.
func (c *Canvas) FillStarfieldBackdrop(sceneIdx, tick int) {
	switch sceneIdx % 5 {
	case 0: // Deep Space Starfield (Rebels in the Sky signature)
		for y := 0; y < c.H; y++ {
			bg := "#070b19"
			if y > c.H*2/3 {
				bg = "#0d152c"
			} else if y > c.H/3 {
				bg = "#090f22"
			}
			c.FillRect(0, y, c.W, 1, bg)
		}
		// Subtle diagonal nebula band
		for y := 2; y < c.H-4; y++ {
			nx := (c.W - 4) - (y * c.W / c.H)
			c.Set(nx, y, "#1a1438")
			c.Set(nx+1, y, "#231947")
			c.Set(nx-1, y+1, "#161d3d")
		}
		c.drawTwinklingStars(tick, "#fff1e8", "#29adff", "#ffec27")

	case 1: // Nebula Dusk (PICO-8 purple-crimson horizon)
		bands := []string{"#120824", "#1d1036", "#2b1548", "#3f1c54", "#5c225c", "#7e2553"}
		for y := 0; y < c.H; y++ {
			idx := y * len(bands) / c.H
			c.FillRect(0, y, c.W, 1, bands[idx])
		}
		c.drawTwinklingStars(tick, "#ffec27", "#ff77a8", "#fff1e8")

	case 2: // Orbital Planet Horizon
		c.FillRect(0, 0, c.W, c.H, "#050914")
		c.drawTwinklingStars(tick, "#c2c3c7", "#29adff", "#fff1e8")
		// Curved glowing atmosphere at bottom
		horizonY := c.H - 6
		for x := 0; x < c.W; x++ {
			curve := (x - c.W/2) * (x - c.W/2) / max1(c.W*2)
			hy := horizonY + curve
			c.Set(x, hy, "#29adff")
			c.Set(x, hy+1, "#1d6fa5")
			for py := hy + 2; py < c.H; py++ {
				c.Set(x, py, "#0d2b45")
			}
		}

	case 3: // Synthwave / Cyber Grid
		c.FillRect(0, 0, c.W, c.H*2/3, "#09081a")
		c.FillRect(0, c.H*2/3, c.W, c.H-c.H*2/3, "#140c2e")
		// Glowing horizon line + perspective grid
		hy := c.H * 2 / 3
		c.FillRect(0, hy, c.W, 1, "#ff004d")
		for y := hy + 2; y < c.H; y += 3 {
			c.FillRect(0, y, c.W, 1, "#3b1754")
		}
		for x := (tick % 4); x < c.W; x += 5 {
			for y := hy + 1; y < c.H; y++ {
				c.Set(x, y, "#471e66")
			}
		}

	case 4: // Crimson Eclipse
		c.FillRect(0, 0, c.W, c.H, "#0f050a")
		// Eclipse ring in upper right
		cx, cy := c.W-7, 6
		for y := cy - 4; y <= cy+4; y++ {
			for x := cx - 4; x <= cx+4; x++ {
				d2 := (x-cx)*(x-cx) + (y-cy)*(y-cy)
				if d2 >= 9 && d2 <= 16 {
					c.Set(x, y, "#ff004d")
				} else if d2 < 9 {
					c.Set(x, y, "#050204")
				}
			}
		}
		c.drawTwinklingStars(tick, "#ffa300", "#ff004d", "#fff1e8")
	}
}

func (c *Canvas) drawTwinklingStars(tick int, c1, c2, c3 string) {
	stars := [][2]int{
		{2, 2}, {7, 5}, {19, 3}, {22, 9}, {4, 13}, {20, 16}, {11, 2}, {15, 7}, {3, 21}, {21, 22},
		{29, 4}, {36, 8}, {44, 3}, {51, 6}, {33, 12}, {48, 11},
	}
	for i, s := range stars {
		if s[0] >= c.W || s[1] >= c.H {
			continue
		}
		phase := (tick + i*3) % 8
		switch {
		case phase == 0:
			c.Set(s[0], s[1], c1)
		case phase < 4:
			c.Set(s[0], s[1], c2)
		case phase == 5:
			c.Set(s[0], s[1], c3)
		default:
			c.Set(s[0], s[1], "#41506b")
		}
	}
}

// Render converts the pixel buffer into half-block ANSI/Lipgloss rows.
func (c *Canvas) Render() string {
	rows := make([]string, 0, c.H/2)

	type cellKey struct {
		glyph string
		fg    string
		bg    string
	}

	for y := 0; y < c.H; y += 2 {
		var line strings.Builder
		var curKey cellKey
		var run strings.Builder

		flush := func() {
			if run.Len() == 0 {
				return
			}
			txt := run.String()
			run.Reset()
			if curKey.fg == "" && curKey.bg == "" {
				line.WriteString(txt)
				return
			}
			st := lipgloss.NewStyle()
			if curKey.fg != "" {
				st = st.Foreground(lipgloss.Color(curKey.fg))
			}
			if curKey.bg != "" {
				st = st.Background(lipgloss.Color(curKey.bg))
			}
			line.WriteString(st.Render(txt))
		}

		for x := 0; x < c.W; x++ {
			top := c.pix[y][x]
			bot := c.pix[y+1][x]
			var k cellKey
			switch {
			case top == "" && bot == "":
				k = cellKey{glyph: " ", fg: "", bg: ""}
			case top != "" && bot == "":
				k = cellKey{glyph: "▀", fg: top, bg: ""}
			case top == "" && bot != "":
				k = cellKey{glyph: "▄", fg: bot, bg: ""}
			case top == bot:
				k = cellKey{glyph: "█", fg: top, bg: ""}
			default:
				k = cellKey{glyph: "▀", fg: top, bg: bot}
			}
			if k != curKey {
				flush()
				curKey = k
			}
			run.WriteString(k.glyph)
		}
		flush()
		rows = append(rows, line.String())
	}
	return strings.Join(rows, "\n")
}

func max1(v int) int {
	if v < 1 {
		return 1
	}
	return v
}
