package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/harness"
	st "github.com/raibis/raibis-go/internal/tui/styles"
)

// ── Generic Multi-Field Modal Form ────────────────────────────────────────────

type FormField struct {
	Key         string
	Label       string
	Placeholder string
	Value       string
	Multiline   bool
}

type FormSubmitMsg struct {
	Kind     string
	EntityID int64
	ParentID int64
	Values   map[string]string
}

type FormCancelMsg struct{}

type FormModal struct {
	Visible  bool
	Kind     string
	Title    string
	EntityID int64
	ParentID int64
	Fields   []FormField
	inputs   []textinput.Model
	areas    map[int]textarea.Model
	focused  int
	width    int
}

func OpenFormModal(kind, title string, entityID, parentID int64, fields []FormField, width int) FormModal {
	w := width - 16
	if w > 68 {
		w = 68
	}
	if w < 32 {
		w = 32
	}
	m := FormModal{
		Visible:  true,
		Kind:     kind,
		Title:    title,
		EntityID: entityID,
		ParentID: parentID,
		Fields:   fields,
		inputs:   make([]textinput.Model, len(fields)),
		areas:    make(map[int]textarea.Model),
		width:    w,
	}
	for i, f := range fields {
		if f.Multiline {
			ta := textarea.New()
			ta.Placeholder = f.Placeholder
			ta.SetValue(f.Value)
			ta.SetWidth(w - 4)
			ta.SetHeight(5)
			if i == 0 {
				ta.Focus()
			}
			m.areas[i] = ta
		} else {
			ti := textinput.New()
			ti.Placeholder = f.Placeholder
			ti.SetValue(f.Value)
			ti.CharLimit = 300
			ti.Width = w - 4
			if i == 0 {
				ti.Focus()
			}
			m.inputs[i] = ti
		}
	}
	return m
}

func (m FormModal) Update(msg tea.Msg) (FormModal, tea.Cmd) {
	if !m.Visible {
		return m, nil
	}
	if km, ok := msg.(tea.KeyMsg); ok {
		isMultiline := len(m.Fields) > m.focused && m.Fields[m.focused].Multiline
		switch km.String() {
		case "esc":
			m.Visible = false
			return m, func() tea.Msg { return FormCancelMsg{} }
		case "tab", "down":
			if !isMultiline || km.String() == "tab" {
				m.blurCurrent()
				m.focused = (m.focused + 1) % len(m.Fields)
				return m, m.focusCurrent()
			}
		case "shift+tab", "up":
			if !isMultiline || km.String() == "shift+tab" {
				m.blurCurrent()
				m.focused = (m.focused - 1 + len(m.Fields)) % len(m.Fields)
				return m, m.focusCurrent()
			}
		case "ctrl+s":
			return m.submit()
		case "enter":
			if !isMultiline {
				if m.focused < len(m.Fields)-1 {
					m.blurCurrent()
					m.focused++
					return m, m.focusCurrent()
				}
				return m.submit()
			}
		}
	}

	var cmd tea.Cmd
	if len(m.Fields) > m.focused && m.Fields[m.focused].Multiline {
		ta := m.areas[m.focused]
		ta, cmd = ta.Update(msg)
		m.areas[m.focused] = ta
	} else if len(m.inputs) > m.focused {
		m.inputs[m.focused], cmd = m.inputs[m.focused].Update(msg)
	}
	return m, cmd
}

func (m *FormModal) blurCurrent() {
	if len(m.Fields) <= m.focused {
		return
	}
	if m.Fields[m.focused].Multiline {
		ta := m.areas[m.focused]
		ta.Blur()
		m.areas[m.focused] = ta
	} else {
		m.inputs[m.focused].Blur()
	}
}

func (m *FormModal) focusCurrent() tea.Cmd {
	if len(m.Fields) <= m.focused {
		return nil
	}
	if m.Fields[m.focused].Multiline {
		ta := m.areas[m.focused]
		cmd := ta.Focus()
		m.areas[m.focused] = ta
		return cmd
	}
	return m.inputs[m.focused].Focus()
}

func (m FormModal) submit() (FormModal, tea.Cmd) {
	vals := make(map[string]string, len(m.Fields))
	for i, f := range m.Fields {
		if f.Multiline {
			vals[f.Key] = strings.TrimSpace(m.areas[i].Value())
		} else {
			vals[f.Key] = strings.TrimSpace(m.inputs[i].Value())
		}
	}
	m.Visible = false
	return m, func() tea.Msg {
		return FormSubmitMsg{
			Kind:     m.Kind,
			EntityID: m.EntityID,
			ParentID: m.ParentID,
			Values:   vals,
		}
	}
}

func (m FormModal) View() string {
	if !m.Visible {
		return ""
	}
	var rows []string
	rows = append(rows, st.StyleGold.Render("❖ "+m.Title))
	for i, f := range m.Fields {
		lblStyle := st.StyleMuted
		if i == m.focused {
			lblStyle = st.StyleAccent.Copy().Bold(true)
		}
		rows = append(rows, lblStyle.Render("▸ "+f.Label+":"))
		if f.Multiline {
			rows = append(rows, m.areas[i].View())
		} else {
			rows = append(rows, m.inputs[i].View())
		}
	}
	rows = append(rows, st.StyleDim.Render("Tab/Shift+Tab: field  ·  Enter/Ctrl+S: save  ·  Esc: cancel"))
	return st.StyleActiveBorder.Copy().Padding(0, 2).Width(m.width + 4).Render(strings.Join(rows, "\n"))
}

// ── Harness-Agnostic AI Co-Pilot Drawer (Ctrl+H — Hermes Default) ─────────────

type CoPilotReplyMsg struct {
	Prompt string
	Reply  string
	Err    error
}

type CoPilotSwitchHarnessMsg struct {
	NextDriverID string
}

type CoPilotDrawer struct {
	Visible  bool
	Busy     bool
	Input    textinput.Model
	LastQ    string
	Response string
	ScrollY  int
}

func NewCoPilotDrawer() CoPilotDrawer {
	ti := textinput.New()
	ti.Placeholder = "Ask Game Master (e.g. 'Size my backlog into an 18h sprint' or 'Audit at-risk habits')..."
	ti.CharLimit = 500
	ti.Width = 72
	return CoPilotDrawer{
		Input:    ti,
		Response: "Ready. Live Character HUD, Sprint Burndown, and Weekly Capacity context are automatically injected into every prompt.",
	}
}

func (d CoPilotDrawer) Toggle() CoPilotDrawer {
	d.Visible = !d.Visible
	if d.Visible {
		d.Input.Focus()
	} else {
		d.Input.Blur()
	}
	return d
}

func (d CoPilotDrawer) Update(msg tea.Msg, h harness.Harness, hud *domain.CharacterHUD, dbPath string) (CoPilotDrawer, tea.Cmd) {
	if !d.Visible {
		return d, nil
	}
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "ctrl+h":
			d.Visible = false
			d.Input.Blur()
			return d, nil
		case "ctrl+t":
			// Cycle active harness preset live!
			presets := harness.Presets()
			nextID := "hermes"
			for i, p := range presets {
				if p.DriverID == h.ID() {
					nextID = presets[(i+1)%len(presets)].DriverID
					break
				}
			}
			return d, func() tea.Msg { return CoPilotSwitchHarnessMsg{NextDriverID: nextID} }
		case "pgup", "ctrl+u":
			if d.ScrollY > 0 {
				d.ScrollY -= 4
				if d.ScrollY < 0 {
					d.ScrollY = 0
				}
			}
			return d, nil
		case "pgdn", "ctrl+d":
			d.ScrollY += 4
			return d, nil
		case "enter":
			q := strings.TrimSpace(d.Input.Value())
			if q == "" || d.Busy {
				return d, nil
			}
			d.Input.SetValue("")
			d.Busy = true
			d.LastQ = q
			d.ScrollY = 0
			d.Response = fmt.Sprintf("⟳ Dispatching to %s (%s) with live HUD telemetry...", h.DisplayName(), h.ID())
			fullPrompt := harness.BuildCoPilotPrompt(hud, dbPath, q)
			activeH := h
			return d, func() tea.Msg {
				reply, err := activeH.Query(context.Background(), fullPrompt)
				return CoPilotReplyMsg{Prompt: q, Reply: reply, Err: err}
			}
		}
	}
	var cmd tea.Cmd
	d.Input, cmd = d.Input.Update(msg)
	return d, cmd
}

func (d CoPilotDrawer) View(h harness.Harness, width int) string {
	if !d.Visible {
		return ""
	}
	w := width - 4
	if w < 50 {
		w = 50
	}
	binBadge := st.StyleSuccess.Render("● CLI READY")
	if !h.BinaryAvailable() {
		binBadge = st.StyleWarning.Render("○ CLI NOT ON PATH")
	}
	header := fmt.Sprintf("🤖 %s AI Co-Pilot Drawer [%s] %s   %s",
		h.DisplayName(), h.ID(), binBadge,
		st.StyleDim.Render("(Ctrl+T: switch harness · PgUp/PgDn: scroll · Ctrl+H/Esc: close)"),
	)

	respLines := strings.Split(wordWrap(d.Response, w-6), "\n")
	if d.ScrollY >= len(respLines) {
		d.ScrollY = maxIntVal(0, len(respLines)-1)
	}
	visibleLines := respLines[d.ScrollY:]
	if len(visibleLines) > 10 {
		visibleLines = visibleLines[:10]
	}

	var body []string
	body = append(body, st.StyleGold.Render(header))
	if d.LastQ != "" {
		body = append(body, st.StyleMuted.Render("You: "+d.LastQ))
	}
	body = append(body, st.StyleBold.Render(strings.Join(visibleLines, "\n")))
	body = append(body, st.StyleAccent.Render("Prompt ❯ ")+d.Input.View())

	return st.StyleGoldBorder.Copy().Width(w).Padding(0, 1).Render(strings.Join(body, "\n"))
}

// ── Sprint Clear Summary Modal ────────────────────────────────────────────────

func RenderSprintClearModal(res *domain.SprintClearResult, width int) string {
	if res == nil {
		return ""
	}
	w := 64
	if width-8 < w && width > 36 {
		w = width - 8
	}
	titleStyle := st.StyleGold
	if res.Tier == "OVERCOMMITTED" {
		titleStyle = st.StyleDanger
	}
	lines := []string{
		titleStyle.Render(fmt.Sprintf("⚡ SPRINT COMPLETION RITUAL — %s", res.Tier)),
		st.StyleBold.Render(fmt.Sprintf("Campaign: %s  (%d / %d SP · %d%%)", res.Title, res.CompletedSP, res.CommittedSP, res.CompletionPct)),
		"",
	}
	if res.TokensGranted > 0 {
		lines = append(lines, st.StyleGold.Render(fmt.Sprintf("  + %d ◈ Sovereign Tokens Granted", res.TokensGranted)))
	}
	if res.BuffDays > 0 {
		lines = append(lines, st.StyleSuccess.Render(fmt.Sprintf("  + Buff Activated: %s (%.2fx XP for %d days)", res.BuffName, res.BuffMultiplier, res.BuffDays)))
	}
	if res.HPRestored > 0 {
		lines = append(lines, st.StyleSuccess.Render(fmt.Sprintf("  + Vitality Restored: +%d HP", res.HPRestored)))
	}
	if res.BonusMP > 0 {
		lines = append(lines, st.StyleAccent.Render(fmt.Sprintf("  + Mastery Bonus: +%.2f MP", res.BonusMP)))
	}
	if res.UnlockedRelic != "" {
		lines = append(lines, st.StyleGold.Render(fmt.Sprintf("  ✦ RARE SPRINT RELIC UNLOCKED: %s!", res.UnlockedRelic)))
	}
	if res.AdvisoryMessage != "" {
		lines = append(lines, st.StyleWarning.Render("  "+wordWrap(res.AdvisoryMessage, w-6)))
	}
	lines = append(lines, "", st.StyleDim.Render("Press Enter or Esc to continue"))
	return st.StyleGoldBorder.Copy().Width(w).Padding(1, 2).Render(strings.Join(lines, "\n"))
}

// ── Keybinding Cheat-Sheet (?) ────────────────────────────────────────────────

func RenderHelpModal(width int) string {
	left := strings.Join([]string{
		st.StyleGold.Render("GLOBAL NAVIGATION"),
		"  1–8 / Tab / Shift+Tab   Switch Primary Tabs",
		"  Space / :               Enhanced Quick Capture (~5sp #high @proj ^sprint %tag !date)",
		"  Ctrl+H                  Toggle AI Co-Pilot Drawer (any configured harness)",
		"  /                       Fuzzy Filter active list",
		"  ?                       Toggle Keybinding Cheat-Sheet",
		"  Page Up / Page Down     Scroll long views and this reference",
		"  q / Ctrl+C              Quit Raibis LifeGame",
		"",
		st.StyleGold.Render("QUESTS, KANBAN & POMODORO (Tabs 1–2)"),
		"  j/k, h/l                Vim Navigation across rows & Kanban columns",
		"  x                       Toggle Task Done (+12 XP × SP) / Check Habit",
		"  p                       Start / Pause 25m Pomodoro Timer (+10 XP)",
		"  [ / ]                   Cycle Fibonacci Story Points (1,2,3,5,8,13)",
		"  < / > (or H / L)        Move Task status left/right across Kanban",
		"  v                       Toggle Nested Tree vs 5-Col Kanban",
		"  n / N / e / d           New Task / Subtask / Edit / Delete",
		"  E / c                   Open Task Note in $EDITOR / Add Comment",
	}, "\n")

	right := strings.Join([]string{
		st.StyleGold.Render("SPRINTS, CAMPAIGNS & RITUALS (Tabs 3–5)"),
		"  n / e / d               Create / Edit / Delete Sprint, Project, Goal, Habit",
		"  a / C (Tab 3)           Activate Sprint / Execute Sprint Close Ritual",
		"  + (Tab 3)               Assign backlog task into selected Sprint",
		"  C (Tab 4)               Defeat Project Boss / Clear Goal (+◈ Tokens & Trophy)",
		"  + / - (Tab 4 Goals)     Increment / Decrement Goal numeric progress",
		"",
		st.StyleGold.Render("CHARACTER STUDIO, SANCTUARY & HARNESS (Tabs 6–8)"),
		"  f / Esc (Tabs 6–7)      Enter / exit fullscreen artwork",
		"  D (Tabs 6–7)            Toggle temporary locked-item design preview",
		"  v (Tab 7, narrow)       Switch between Citadel and shop",
		"  c / r (Tab 6)           Pixel Character Creator Studio / Randomize Rebel",
		"  v (Tab 6)               5-Year Ascension Evolution Chain Analyzer",
		"  w / S / P (Tab 6)       Wardrobe Loadout / Stat & Skill Editor / Profiles",
		"  Enter (Tab 6)           Expand Sub-Skills or Rename Operator Callsign",
		"  G (Tab 6)               Ascend Season Prestige (at 1,825/1,825 MP)",
		"  h / l (Tab 7)           Shop / Trophy Hall / Real-World Rewards / Themes",
		"  b / Enter (Tab 7)       Purchase Citadel Module or Redeem Reward",
		"  h / l (Tab 8 Harness)     Notes | Resources | Workspaces | Automations | Custom",
		"  E (Tab 8 Notes)         Open Vault Markdown file directly in $EDITOR",
	}, "\n")

	var body string
	if width >= 120 {
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, "    ", right)
	} else {
		body = left + "\n\n" + right
	}
	return st.StyleActiveBorder.Copy().Padding(1, 2).Render(
		st.StyleBold.Render("⚔  RAIBIS LIFEGAME TUI — COMMAND REFERENCE") + "\n\n" + body + "\n\n" + st.StyleDim.Render("Press ? or Esc to close"),
	)
}

func wordWrap(text string, width int) string {
	if width < 20 {
		return text
	}
	var out []string
	for _, rawLine := range strings.Split(text, "\n") {
		words := strings.Fields(rawLine)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		cur := words[0]
		for _, w := range words[1:] {
			if len([]rune(cur))+1+len([]rune(w)) > width {
				out = append(out, cur)
				cur = w
			} else {
				cur += " " + w
			}
		}
		out = append(out, cur)
	}
	return strings.Join(out, "\n")
}

func maxIntVal(a, b int) int {
	if a > b {
		return a
	}
	return b
}
