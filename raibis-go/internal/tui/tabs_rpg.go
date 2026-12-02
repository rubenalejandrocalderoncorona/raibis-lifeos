package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/tui/pixel"
	st "github.com/raibis/raibis-go/internal/tui/styles"
)

// ── TAB 5: RITUALS (HABITS MATRIX + PICO-8 12-WEEK HEATMAP) ───────────────────

func (a *App) renderRitualsView(w, h int) string {
	leftW := (w * 53) / 100
	if leftW < 42 {
		leftW = w - 2
	}
	rightW := w - leftW - 3

	var left []string
	if a.habitIdx >= len(a.habits) {
		a.habitIdx = maxIntVal(0, len(a.habits)-1)
	}
	if len(a.habits) == 0 {
		left = append(left, st.StyleDim.Render("No rituals forged yet. Press [n] to create a Daily or Weekly Quota Ritual."))
	} else {
		for i, hb := range a.habits {
			cur := "  "
			selected := i == a.habitIdx
			if selected {
				cur = st.StyleGold.Render("▶ ")
			}
			chk := st.StyleDim.Render("◻")
			if hb.DoneToday {
				chk = st.StyleSuccess.Render("◼")
			}
			cadence := "DAILY"
			if hb.CadenceType == "weekly" {
				cadence = fmt.Sprintf("%d/%d WK", hb.DoneThisWeek, hb.TargetPerWeek)
			}
			gapTxt := ""
			if hb.MaxGapDays > 0 {
				gapCol := st.ColMuted
				if hb.DaysSinceLast >= hb.MaxGapDays {
					gapCol = st.ColDanger
				} else if hb.DaysSinceLast >= hb.MaxGapDays-2 {
					gapCol = st.ColWarning
				}
				gapTxt = " " + st.Pill(fmt.Sprintf("%d/%dd", hb.DaysSinceLast, hb.MaxGapDays), st.ColCard, gapCol)
			}
			risk := ""
			if hb.AtRisk {
				risk = " " + st.Pill(fmt.Sprintf("⚠M%d", hb.ConsecutiveMisses), st.ColDanger, lipgloss.Color("#fff1e8"))
			}
			xpVal := "+15XP"
			if hb.IsDeepSession {
				xpVal = "+25XP"
			}
			title := st.Truncate(hb.Title, maxIntVal(14, leftW-34))
			if i == a.habitIdx {
				title = st.StyleBold.Render(title)
			}
			left = append(left, st.SelectedRow(fmt.Sprintf("%s%s %s %s %s 🔥%d%s%s",
				cur, chk, st.PadRight(title, 18),
				st.Pill(cadence, st.ColCard, st.ColAccent),
				st.StyleGold.Render(xpVal),
				hb.Streak, gapTxt, risk,
			), st.PanelContentWidth(leftW), selected))
		}
	}
	leftPanel := st.TitledPanel("🕯 RITUAL CODEX & STREAKS", fmt.Sprintf("%d RITUALS", len(a.habits)), strings.Join(left, "\n"), leftW, true, false)

	var right []string
	if len(a.habits) > 0 {
		sel := a.habits[a.habitIdx]
		right = append(right, st.StyleBold.Render("Selected: "+sel.Title))
		right = append(right, a.render12WeekHeatmap(sel.ID))
	} else {
		right = append(right, st.StyleDim.Render("Select a ritual to inspect its 84-day consistency grid."))
	}
	right = append(right, "", st.StyleAccent.Copy().Bold(true).Render("── 28-DAY AGGREGATE INTENSITY ──"))
	right = append(right, a.renderAggregate12WeekHeatmap())
	right = append(right, "",
		st.StyleDim.Render("• Miss #1: Grace ⚠ AT RISK (0 HP / 0 MP lost)"),
		st.StyleDim.Render("• Miss #2+: -8/-15 HP & -0.25 MP / -2% Skill Rust"),
		st.StyleDim.Render("• Max-Gap Breach (>N days): -20 HP De-adaptation"),
	)
	rightPanel := st.TitledPanel("📅 12-WEEK AUTOMATICITY GRID", "84 DAYS", strings.Join(right, "\n"), maxIntVal(36, rightW), false, false)

	keys := st.KeyBar("j/k", "Select", "x/Enter", "Check Today (+XP)", "n", "New Ritual", "e", "Edit Cadence/Gap", "d", "Delete")
	if w >= 90 {
		return st.JoinPanels(leftPanel, rightPanel) + "\n" + keys
	}
	return leftPanel + "\n" + rightPanel + "\n" + keys
}

func (a *App) render12WeekHeatmap(habitID int64) string {
	now := time.Now().Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := today.AddDate(0, 0, -83)
	dates, _ := a.store.ListHabitCompletions(habitID, start.Format("2006-01-02"), today.Format("2006-01-02"))
	done := make(map[string]bool, len(dates))
	for _, d := range dates {
		done[d] = true
	}

	dayNames := [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	wd := int(today.Weekday())
	if wd == 0 {
		wd = 7
	}
	thisMon := today.AddDate(0, 0, -(wd - 1))
	gridStart := thisMon.AddDate(0, 0, -11*7)

	var rows []string
	for row := 0; row < 7; row++ {
		var sb strings.Builder
		sb.WriteString(st.StyleMuted.Render(fmt.Sprintf("%s ", dayNames[row])))
		for wk := 0; wk < 12; wk++ {
			cellDate := gridStart.AddDate(0, 0, wk*7+row)
			ds := cellDate.Format("2006-01-02")
			if cellDate.After(today) {
				sb.WriteString(st.StyleDim.Render(" ·"))
			} else if done[ds] {
				sb.WriteString(st.StyleSuccess.Render(" ■"))
			} else {
				sb.WriteString(st.StyleDim.Render(" □"))
			}
		}
		rows = append(rows, sb.String())
	}
	return strings.Join(rows, "\n")
}

func (a *App) renderAggregate12WeekHeatmap() string {
	now := time.Now().Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := today.AddDate(0, 0, -83)
	counts := make(map[string]int)
	for _, hb := range a.habits {
		dates, _ := a.store.ListHabitCompletions(hb.ID, start.Format("2006-01-02"), today.Format("2006-01-02"))
		for _, d := range dates {
			counts[d]++
		}
	}
	totalH := maxIntVal(1, len(a.habits))
	var sb strings.Builder
	for i := 27; i >= 0; i-- {
		ds := today.AddDate(0, 0, -i).Format("2006-01-02")
		c := counts[ds]
		ratio := float64(c) / float64(totalH)
		switch {
		case c == 0:
			sb.WriteString(st.StyleDim.Render("□"))
		case ratio < 0.5:
			sb.WriteString(st.StyleMuted.Render("▪"))
		case ratio < 1.0:
			sb.WriteString(st.StyleAccent.Render("◼"))
		default:
			sb.WriteString(st.StyleSuccess.Render("█"))
		}
	}
	return sb.String()
}

// ── TAB 6: CHARACTER STUDIO, SKILL RADAR, WARDROBE & EVOLUTION ANALYZER ──────

const charSubModeCount = 6

func (a *App) renderCharacterView(w, h int) string {
	if a.hud == nil || a.hud.Character == nil {
		return st.StyleDim.Render("Loading Character Studio...")
	}
	ch := a.previewCharacter(a.hud.Character)
	flowOverdrive := false
	for _, b := range a.hud.ActiveBuffs {
		if b.Name == "FLOW OVERDRIVE" {
			flowOverdrive = true
		}
	}

	leftCard := RenderCharacterCard(ch, a.hud.Tier, flowOverdrive, a.animTick)

	// Recent XP Ledger card underneath avatar portrait
	var ledgerLines []string
	recent, _ := a.store.ListRecentXPLedger(4)
	if len(recent) == 0 {
		ledgerLines = append(ledgerLines, st.StyleDim.Render("Complete quests to log XP!"))
	}
	for _, e := range recent {
		sign := "+"
		col := st.StyleSuccess
		if e.FinalXP < 0 || e.FinalMP < 0 {
			sign = ""
			col = st.StyleDanger
		}
		ledgerLines = append(ledgerLines, col.Render(fmt.Sprintf("%s%dXP %+.2fMP", sign, e.FinalXP, e.FinalMP))+" "+st.StyleDim.Render(st.Truncate(e.Note, 13)))
	}
	leftCol := leftCard + "\n" + st.TitledPanel("📜 XP STREAM", "LIVE", strings.Join(ledgerLines, "\n"), 36, false, false)

	// Sub-mode switcher pills
	modes := []string{
		"Stats",
		"Creator [c]",
		"Wardrobe [w]",
		"Evolution [v]",
		"Stat Editor [S]",
		"Profiles [P]",
	}
	var modePills []string
	for idx, m := range modes {
		if idx == a.charSubMode {
			modePills = append(modePills, st.Pill(m, st.ColGold, lipgloss.Color("#120824")))
		} else {
			modePills = append(modePills, st.Pill(m, st.ColSurface, st.ColMuted))
		}
	}
	modeBar := strings.Join(modePills, " ")
	if a.charSubMode == 2 {
		modeBar = st.Pill("WARDROBE", st.ColGold, lipgloss.Color("#120824")) + "  " + st.StyleMuted.Render("LIVE LOADOUT  /  PIXEL PREVIEW")
	}

	rightW := maxIntVal(46, w-39)
	if w < 87 {
		rightW = maxIntVal(18, w-1)
	}
	var rightBody string
	panelTitle := "⚡ CORE ATTRIBUTES & SKILL MATRIX"

	switch a.charSubMode {
	case 0:
		rightBody = a.renderAttributesAndSkillTree(rightW)
	case 1:
		panelTitle = "🎨 REBEL CHARACTER CREATOR STUDIO"
		rightBody = a.renderCreatorStudio(rightW)
	case 2:
		panelTitle = "🛡 GEAR & WARDROBE LOADOUT"
		rightBody = a.renderWardrobeSwitcher(rightW)
	case 3:
		panelTitle = "🧬 5-YEAR ASCENSION EVOLUTION ANALYZER"
		rightBody = a.renderEvolutionAnalyzer(rightW)
	case 4:
		panelTitle = "🔧 CUSTOM STAT & SKILL TAXONOMY EDITOR"
		rightBody = a.renderStatEditor(rightW)
	case 5:
		panelTitle = "🗂 LIFEGAME PROFILE TEMPLATES"
		rightBody = a.renderProfileTemplates(rightW)
	}

	rightPanel := st.TitledPanel(panelTitle, a.hud.Profile.Name, modeBar+"\n\n"+rightBody, rightW, true, false)

	keys := st.KeyBar("[/]", "Sub-Tab", "c", "Customize Avatar", "r", "Randomize Rebel", "w", "Wardrobe", "v", "Evolution", "S", "Stat Editor", "P", "Profiles")
	if w >= 87 {
		return st.JoinPanels(leftCol, rightPanel) + "\n" + keys
	}
	return leftCard + "\n" + rightPanel + "\n" + keys
}

func (a *App) renderAttributesAndSkillTree(width int) string {
	attrs := a.hud.Attributes
	if a.charAttrIdx >= len(attrs) {
		a.charAttrIdx = maxIntVal(0, len(attrs)-1)
	}
	var lines []string
	mpPct := a.hud.Character.MasteryPoints / domain.MaxMasteryPoints * 100.0
	lines = append(lines, fmt.Sprintf("5-Year Grand Mastery  %s  %s",
		st.SmoothBar(mpPct, 18, st.ColGold),
		st.StyleGold.Render(fmt.Sprintf("%.2f / %.0f MP (Season %d)", a.hud.Character.MasteryPoints, domain.MaxMasteryPoints, a.hud.Character.Season)),
	))
	lines = append(lines, "")

	for i, attr := range attrs {
		cur := "  "
		selected := i == a.charAttrIdx
		if selected {
			cur = st.StyleGold.Render("▶ ")
		}
		pct := math.Min(100, attr.MasteryPoints/domain.MaxAttributeMPDefault*100.0)
		barCol := lipgloss.Color(attr.Color)
		rustBadge := ""
		if attr.RustActive {
			rustBadge = " " + st.Pill("RUSTING", st.ColDanger, lipgloss.Color("#fff1e8"))
			barCol = st.ColDanger
		}
		expGlyph := "▸"
		if a.expandedAttrs[attr.ID] {
			expGlyph = "▾"
		}
		lines = append(lines, st.SelectedRow(fmt.Sprintf("%s%s %s %-10s %s %s %6.2f MP%s",
			cur, expGlyph, attr.Icon, attr.Code,
			st.RankPill(attr.Rank),
			st.SmoothBar(pct, 16, barCol),
			attr.MasteryPoints, rustBadge,
		), st.PanelContentWidth(width), selected))
		if a.expandedAttrs[attr.ID] {
			for _, sk := range attr.Skills {
				skRust := ""
				if sk.RustActive {
					skRust = st.StyleDanger.Render(" [-RUST]")
				}
				lines = append(lines, fmt.Sprintf("      └─ %-32s %s Lv.%-2d %5d XP (%.2f MP)%s",
					st.Truncate(sk.Name, 32),
					st.RankPill(sk.Rank),
					sk.Level, sk.CurrentXP, sk.MasteryPoints, skRust,
				))
			}
		}
	}
	lines = append(lines, "", st.StyleDim.Render("Press [Enter] to expand Sub-Skills · Press [c] to open Pixel Character Creator!"))
	if a.hud.Character.MasteryPoints >= domain.MaxMasteryPoints {
		lines = append(lines, st.StyleGold.Render("★ 1,825 / 1,825 GRAND MASTERY REACHED! Press [G] to Ascend to Season Prestige!"))
	}
	return strings.Join(lines, "\n")
}

// renderCreatorStudio renders the Rebels-in-the-Sky 11-trait interactive Pixel Character Creator!
func (a *App) renderCreatorStudio(width int) string {
	ch := a.hud.Character
	av := ch.ParseAvatar()

	swatch := func(hex string) string {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Render("██")
	}

	skin := pixel.SkinPalettes[av.SkinTone%len(pixel.SkinPalettes)]
	hairCol := pixel.HairPalettes[av.HairColor%len(pixel.HairPalettes)]
	eyeCol := pixel.EyeColors[av.EyeColor%len(pixel.EyeColors)]
	prim := pixel.DyePalettes[av.PrimaryDye%len(pixel.DyePalettes)]
	acc := pixel.DyePalettes[av.AccentDye%len(pixel.DyePalettes)]

	rows := []struct {
		Label string
		Value string
	}{
		{"Operator Callsign", st.StyleBold.Render(ch.CharacterName) + st.StyleDim.Render("  [Press Enter to Rename]")},
		{"Origin Archetype", fmt.Sprintf("◀  %s  ▶", st.StyleAccent.Copy().Bold(true).Render(pixel.ArchetypeNames[av.Archetype%len(pixel.ArchetypeNames)]))},
		{"Skin / Chassis", fmt.Sprintf("◀  %s %s  ▶", swatch(skin.Main), skin.Name)},
		{"Hairstyle / Crest", fmt.Sprintf("◀  %s  ▶", st.StyleBold.Render(pixel.HairStyleNames[av.HairStyle%len(pixel.HairStyleNames)]))},
		{"Hair Pigment", fmt.Sprintf("◀  %s %s  ▶", swatch(hairCol.Main), hairCol.Name)},
		{"Optic / Eye Style", fmt.Sprintf("◀  %s  ▶", st.StyleBold.Render(pixel.EyeStyleNames[av.EyeStyle%len(pixel.EyeStyleNames)]))},
		{"Optic / Iris Glow", fmt.Sprintf("◀  %s %s  ▶", swatch(eyeCol.Hex), eyeCol.Name)},
		{"Primary Outfit Dye", fmt.Sprintf("◀  %s %s  ▶", swatch(prim.Main), prim.Name)},
		{"Cape & Trim Dye", fmt.Sprintf("◀  %s %s  ▶", swatch(acc.Main), acc.Name)},
		{"Facial Detail", fmt.Sprintf("◀  %s  ▶", st.StyleBold.Render(pixel.FacialMarkNames[av.FacialMark%len(pixel.FacialMarkNames)]))},
		{"Cosmic Backdrop", fmt.Sprintf("◀  %s  ▶", st.StyleGold.Render(pixel.BackdropNames[av.BackdropIdx%len(pixel.BackdropNames)]))},
	}

	var out []string
	out = append(out, st.StyleMuted.Render("Use [j/k] to pick trait, [h/l] to cycle live pixel layers, or [r] to Randomize Rebel!"))
	out = append(out, "")
	for i, r := range rows {
		lblSt := st.StyleMuted
		cur := "  "
		selected := i == a.creatorRowIdx
		if selected {
			cur = st.StyleGold.Render("▶ ")
			lblSt = st.StyleGold
		}
		out = append(out, st.SelectedRow(fmt.Sprintf("%s%s : %s", cur, st.PadRight(lblSt.Render(r.Label), 20), r.Value), st.PanelContentWidth(width), selected))
	}
	return strings.Join(out, "\n")
}

// renderEvolutionAnalyzer renders Pokeductor-style connected evolution sprite cards across Years 1..5!
func (a *App) renderEvolutionAnalyzer(width int) string {
	ch := a.hud.Character
	curTier := a.hud.Tier.Tier

	var cards []string
	for i := 0; i < 5; i++ {
		tDef := domain.AscensionTiers[i]
		unlocked := curTier >= tDef.Tier
		mini := pixel.RenderEvolutionMiniSprite(ch, tDef.Tier, unlocked, a.animTick)
		badge := st.Pill(fmt.Sprintf("Y%d · T-%s", tDef.Tier, tDef.Roman), st.ColCard, st.ColMuted)
		if curTier == tDef.Tier {
			badge = st.Pill("★ CURRENT", st.ColGold, lipgloss.Color("#120824"))
		} else if unlocked {
			badge = st.Pill("✓ CLEARED", st.ColSuccess, lipgloss.Color("#071a0e"))
		}
		cardBody := strings.Join([]string{
			mini,
			st.StyleBold.Render(fmt.Sprintf("%-11s", tDef.Title)),
			st.StyleDim.Render(fmt.Sprintf("Lv.%d-%d", tDef.MinLevel, tDef.MaxLevel)),
			st.StyleMuted.Render(fmt.Sprintf("%.0f MP", tDef.MinMP)),
			badge,
		}, "\n")
		cards = append(cards, cardBody)
	}

	var chain []string
	arrow := "\n\n\n" + st.StyleGold.Render(" ──▶ ")
	for i, c := range cards {
		chain = append(chain, c)
		if i < len(cards)-1 && width >= 118 {
			chain = append(chain, arrow)
		} else if i < len(cards)-1 {
			chain = append(chain, " ")
		}
	}

	var grid string
	if width >= 100 {
		grid = lipgloss.JoinHorizontal(lipgloss.Top, chain...)
	} else {
		grid = lipgloss.JoinHorizontal(lipgloss.Top, cards[0], "  ", cards[1], "  ", cards[2]) +
			"\n\n" + lipgloss.JoinHorizontal(lipgloss.Top, cards[3], "  ", cards[4])
	}

	desc := st.StyleMuted.Render("Each Ascension Era (~365 MP / ~1 Year) upgrades your Character Aura, Cape, Pauldrons, and Citadel Wing!")
	return grid + "\n\n" + desc
}

var wardrobeSlots = []struct {
	Slot  string
	Label string
}{
	{"headgear", "Headgear"},
	{"outfit", "Armor / Coat"},
	{"tool", "Tool / Deck"},
	{"companion", "Companion Drone"},
	{"aura", "Aura Field"},
	{"theme", "Arcade Theme"},
}

func (a *App) renderWardrobeSwitcher(width int) string {
	inv, _ := a.store.ListInventory()
	owned := make(map[string]bool)
	for _, it := range inv {
		if it.Quantity > 0 {
			owned[it.ItemKey] = true
		}
	}
	ch := a.previewCharacter(a.hud.Character)
	equippedFor := map[string]string{
		"headgear": ch.EquippedHeadgear, "outfit": ch.EquippedOutfit,
		"tool": ch.EquippedTool, "companion": ch.EquippedCompanion,
		"aura": ch.EquippedAura, "theme": ch.ActiveTheme,
	}

	var lines []string
	lines = append(lines, st.StyleAccent.Copy().Bold(true).Render("  ◇  EQUIPMENT LOADOUT"),
		st.StyleDim.Render("  ─────────────────────────────────────"))
	var selectedChoices []domain.CatalogItem
	selectedIndex := 0
	for i, sl := range wardrobeSlots {
		labelStyle := st.StyleMuted
		cur := "  "
		selected := i == a.wardrobeSlotIdx
		if selected {
			cur = st.StyleGold.Render("▸ ")
			labelStyle = st.StyleGold
		}
		var choices []domain.CatalogItem
		currentIndex := 0
		found := false
		for _, cat := range domain.SanctuaryCatalog() {
			if cat.Category == sl.Slot && (a.preview || cat.CostTokens == 0 || owned[cat.Key]) {
				if cat.SlotValue == equippedFor[sl.Slot] {
					currentIndex = len(choices)
					found = true
				}
				choices = append(choices, cat)
			}
		}
		name := "Not equipped"
		if found {
			name = choices[currentIndex].Name
		}
		if i == a.wardrobeSlotIdx {
			selectedChoices, selectedIndex = choices, currentIndex
		}
		nameWidth := maxIntVal(10, width-27)
		lines = append(lines, st.SelectedRow(fmt.Sprintf("%s%s %s", cur, st.PadRight(labelStyle.Render(sl.Label), 15), st.StyleBold.Render(st.Truncate(name, nameWidth))), st.PanelContentWidth(width), selected))
	}
	lines = append(lines, "", st.StyleAccent.Copy().Bold(true).Render("  ◇  SELECTED ITEM"), st.StyleDim.Render("  ─────────────────────────────────────"))
	if len(selectedChoices) > 0 {
		item := selectedChoices[selectedIndex]
		if a.preview && item.CostTokens > 0 && !owned[item.Key] {
			lines = append(lines, "  "+st.StyleGold.Render("PREVIEW · LOCKED"))
		}
		lines = append(lines, "  "+st.StyleGold.Render("◀  "+item.Name+"  ▶"),
			"  "+st.StyleMuted.Render(fmt.Sprintf("%d / %d available", selectedIndex+1, len(selectedChoices))),
			"  "+st.StyleDim.Render(wordWrap(item.Description, maxIntVal(12, width-8))))
		if len(selectedChoices) > 1 {
			next := selectedChoices[(selectedIndex+1)%len(selectedChoices)]
			lines = append(lines, "  "+st.StyleDim.Render("Next: "+st.Truncate(next.Name, maxIntVal(10, width-12))))
		}
	} else {
		lines = append(lines, st.StyleDim.Render("  No unlocked items for this slot."))
	}
	lines = append(lines, "", st.StyleMuted.Render("  j/k select  ·  h/l change  ·  7 shop"))
	return strings.Join(lines, "\n")
}

func (a *App) renderStatEditor(width int) string {
	attrs := a.hud.Attributes
	if a.charAttrIdx >= len(attrs) {
		a.charAttrIdx = maxIntVal(0, len(attrs)-1)
	}
	var lines []string
	lines = append(lines, st.StyleMuted.Render("[a] Add Attribute · [e] Edit Attribute · [s] Add Sub-Skill · [m] Map Tag/Category→Skill"))
	lines = append(lines, "")
	for i, attr := range attrs {
		cur := "  "
		selected := i == a.charAttrIdx
		if selected {
			cur = st.StyleGold.Render("▶ ")
		}
		lines = append(lines, st.SelectedRow(fmt.Sprintf("%s%s %-12s — %s (%d sub-skills)",
			cur, attr.Icon, attr.Code, attr.Name, len(attr.Skills)), st.PanelContentWidth(width), selected))
		if i == a.charAttrIdx {
			for _, sk := range attr.Skills {
				lines = append(lines, st.StyleDim.Render(fmt.Sprintf("      • [#%d %s] %s", sk.ID, sk.Code, sk.Name)))
			}
		}
	}
	links, _ := a.store.ListEntitySkillLinks(a.hud.Profile.ID)
	if len(links) > 0 {
		lines = append(lines, "", st.StyleAccent.Copy().Bold(true).Render(fmt.Sprintf("── SKILL ROUTING WEIGHTS (%d) ──", len(links))))
		for i, l := range links {
			if i >= 5 {
				lines = append(lines, st.StyleDim.Render(fmt.Sprintf("  ... +%d more mappings", len(links)-5)))
				break
			}
			lines = append(lines, fmt.Sprintf("  %s:%s  ──(%d%%)──▶  %s",
				l.EntityType, l.EntityRef, l.WeightPct, st.StyleAccent.Render(l.SkillName)))
		}
	}
	return strings.Join(lines, "\n")
}

func (a *App) renderProfileTemplates(width int) string {
	profs, _ := a.store.ListRPGProfiles()
	if a.profileIdx >= len(profs) {
		a.profileIdx = maxIntVal(0, len(profs)-1)
	}
	var lines []string
	lines = append(lines, st.StyleMuted.Render("[Enter] Activate Selected Profile · [n] Create Custom Blank-Slate Profile"))
	lines = append(lines, "")
	for i, p := range profs {
		cur := "  "
		selected := i == a.profileIdx
		if selected {
			cur = st.StyleGold.Render("▶ ")
		}
		act := ""
		if p.IsActive {
			act = " " + st.Pill("ACTIVE", st.ColSuccess, lipgloss.Color("#071a0e"))
		}
		lines = append(lines, st.SelectedRow(fmt.Sprintf("%s%s (%.0fh/wk cap)%s", cur, st.PadRight(st.StyleBold.Render(p.Name), 24), p.WeeklyCapacityHours, act), st.PanelContentWidth(width), selected))
		lines = append(lines, st.SelectedRow(st.StyleDim.Render("    "+st.Truncate(p.Description, maxIntVal(20, width-10))), st.PanelContentWidth(width), selected))
	}
	return strings.Join(lines, "\n")
}

// ── TAB 7: SANCTUARY ("THE CITADEL") PIXEL CUTAWAY & TOKEN SHOP ──────────────

func (a *App) renderSanctuaryView(w, h int) string {
	inv, _ := a.store.ListInventory()
	sanc, _ := a.store.GetSanctuaryState()
	var ch *domain.RPGCharacterState
	if a.hud != nil {
		ch = a.hud.Character
	}

	ch = a.previewCharacter(ch)
	sceneSanc, sceneInv := a.previewSanctuary(sanc, inv)
	citadelCard := RenderSanctuaryCard(sceneSanc, sceneInv, ch, a.animTick)

	subNames := []string{"Token Shop", "Trophy Hall", "Real Rewards", "Themes"}
	var subPills []string
	for i, nm := range subNames {
		if i == a.sancSubTab {
			subPills = append(subPills, st.Pill(nm, st.ColGold, lipgloss.Color("#120824")))
		} else {
			subPills = append(subPills, st.Pill(nm, st.ColSurface, st.ColMuted))
		}
	}

	rightW := maxIntVal(40, w-75)
	if w < 116 {
		rightW = maxIntVal(18, w-1)
	}
	owned := make(map[string]bool)
	var trophies []*domain.RPGInventoryItem
	for _, it := range inv {
		if it.Quantity > 0 {
			owned[it.ItemKey] = true
		}
		if it.Category == "trophy" {
			trophies = append(trophies, it)
		}
	}

	tokens := int64(0)
	if ch != nil {
		tokens = ch.SovereignTokens
	}
	var panel []string
	panel = append(panel, strings.Join(subPills, " "))
	panel = append(panel, st.StyleMuted.Render("Collect upgrades and make the Citadel your own."))
	panel = append(panel, "")

	switch a.sancSubTab {
	case 0:
		cat := a.shopItems(false)
		if a.shopIdx >= len(cat) {
			a.shopIdx = maxIntVal(0, len(cat)-1)
		}
		maxR := maxIntVal(4, h-11)
		start := scrollWindowStart(a.shopIdx, len(cat), maxR)
		for i := start; i < len(cat) && i < start+maxR; i++ {
			it := cat[i]
			cur := "  "
			selected := i == a.shopIdx
			if selected {
				cur = st.StyleGold.Render("▶ ")
			}
			price := st.Pill(fmt.Sprintf("%4d◈", it.CostTokens), st.ColCard, st.ColGold)
			if owned[it.Key] && it.Category != "utility" {
				price = st.Pill("OWNED", st.ColSuccess, lipgloss.Color("#071a0e"))
			} else if it.RelicOnly {
				price = st.Pill("RELIC", lipgloss.Color("#7b3cc4"), lipgloss.Color("#fff1e8"))
			}
			panel = append(panel, st.SelectedRow(fmt.Sprintf("%s%s [T%d·%-7s] %s",
				cur, price, it.RequiredTier, st.Truncate(it.Category, 7), st.Truncate(it.Name, maxIntVal(14, rightW-28))), st.PanelContentWidth(rightW), selected))
		}
		if len(cat) > 0 {
			sel := cat[a.shopIdx]
			panel = append(panel, "", st.StyleMuted.Render(wordWrap(sel.Description, rightW-6)))
		}

	case 1:
		if len(trophies) == 0 {
			panel = append(panel, st.StyleDim.Render("Clear a Grand Arc Goal in Tab 4 [C] to mount golden plaques on your Citadel deck!"))
		}
		for _, tr := range trophies {
			panel = append(panel, st.StyleGold.Render("🏆 "+tr.Name)+" — "+st.StyleMuted.Render(tr.Metadata))
		}

	case 2:
		rewards, _ := a.store.ListCustomRewards()
		if a.rewardIdx >= len(rewards) {
			a.rewardIdx = maxIntVal(0, len(rewards)-1)
		}
		for i, rw := range rewards {
			cur := "  "
			selected := i == a.rewardIdx
			if selected {
				cur = st.StyleGold.Render("▶ ")
			}
			panel = append(panel, st.SelectedRow(fmt.Sprintf("%s%s %-24s %s",
				cur, st.Pill(fmt.Sprintf("%4d◈", rw.CostTokens), st.ColCard, st.ColGold),
				st.Truncate(rw.Title, 24),
				st.StyleMuted.Render(fmt.Sprintf("(%dx)", rw.RedeemedCount)),
			), st.PanelContentWidth(rightW), selected))
		}

	case 3:
		themes := a.shopItems(true)
		if a.themeIdx >= len(themes) {
			a.themeIdx = maxIntVal(0, len(themes)-1)
		}
		for i, th := range themes {
			cur := "  "
			selected := i == a.themeIdx
			if selected {
				cur = st.StyleGold.Render("▶ ")
			}
			badge := st.Pill(fmt.Sprintf("%d◈", th.CostTokens), st.ColCard, st.ColGold)
			if ch != nil && ch.ActiveTheme == th.SlotValue {
				badge = st.Pill("ACTIVE", st.ColSuccess, lipgloss.Color("#071a0e"))
			} else if owned[th.Key] || th.CostTokens == 0 {
				badge = st.Pill("READY", st.ColCard, st.ColAccent)
			}
			panel = append(panel, st.SelectedRow(fmt.Sprintf("%s%s %s", cur, badge, st.StyleBold.Render(th.Name)), st.PanelContentWidth(rightW), selected))
		}
	}

	rightPanel := st.TitledPanel("💎 SOVEREIGN QUARTERMASTER", fmt.Sprintf("◈ %d TOKENS", tokens), strings.Join(panel, "\n"), rightW, true, false)
	keys := st.KeyBar("h/l", "Sub-Tab", "j/k", "Select", "b/Enter", "Buy / Equip / Redeem", "n", "Add Real-Life Reward")
	if w >= 116 {
		return st.JoinPanels(citadelCard, rightPanel) + "\n" + keys
	}
	if a.sancShowShop {
		return rightPanel + "\n" + st.KeyBar("v", "View Citadel", "h/l", "Section", "j/k", "Select", "Enter", "Buy / Equip")
	}
	return citadelCard + "\n" + st.KeyBar("v", "Open Shop & Rewards", "7", "Citadel")
}

func (a *App) shopItems(themesOnly bool) []domain.CatalogItem {
	var out []domain.CatalogItem
	for _, it := range domain.SanctuaryCatalog() {
		if themesOnly && it.Category == "theme" {
			out = append(out, it)
		} else if !themesOnly && it.Category != "theme" {
			out = append(out, it)
		}
	}
	return out
}

// ── TAB 8: HARNESS (VAULT NOTES, RESOURCES, WORKSPACES, AUTOMATIONS, CUSTOM) ───

func (a *App) renderHarnessView(w, h int) string {
	panelW := maxIntVal(18, w-1)
	subTabs := []string{"Vault Notes", "Resources", "Workspaces", "Automations", "Custom Schemas"}
	var bar []string
	for i, nm := range subTabs {
		if i == a.harnessSubTab {
			bar = append(bar, st.Pill(nm, st.ColGold, lipgloss.Color("#120824")))
		} else {
			bar = append(bar, st.Pill(nm, st.ColSurface, st.ColMuted))
		}
	}

	var lines []string
	lines = append(lines, strings.Join(bar, " "), "")
	if a.harness != nil {
		lines = append(lines, st.StyleMuted.Render("Active harness: ")+st.StyleBold.Render(a.harness.DisplayName())+
			"  "+st.StyleMuted.Render("Ctrl+H Co-Pilot"), "")
	}

	switch a.harnessSubTab {
	case 0:
		notes, _ := a.store.ListNotes(nil, nil, nil)
		if a.harnessIdx >= len(notes) {
			a.harnessIdx = maxIntVal(0, len(notes)-1)
		}
		if len(notes) == 0 {
			lines = append(lines, st.StyleDim.Render("No vault notes yet. Press [n] to create or [E] to open in $EDITOR."))
		}
		for i, n := range notes {
			cur := "  "
			selected := i == a.harnessIdx
			if selected {
				cur = st.StyleGold.Render("▶ ")
			}
			fp := ""
			if n.FilePath != nil {
				fp = *n.FilePath
			}
			lines = append(lines, st.SelectedRow(fmt.Sprintf("%s#%-3d %s %s", cur, n.ID, st.PadRight(st.StyleBold.Render(st.Truncate(n.Title, 32)), 32), st.StyleDim.Render(st.Truncate(fp, 44))), st.PanelContentWidth(panelW), selected))
		}
		if len(notes) > 0 && a.vlt != nil {
			sel := notes[a.harnessIdx]
			body := sel.Body
			if sel.FilePath != nil {
				if content, err := a.vlt.ReadFile(*sel.FilePath); err == nil && content != "" {
					body = content
				}
			}
			if body != "" {
				lines = append(lines, "", st.StyleAccent.Render("── Markdown Preview ──"), st.StyleMuted.Render(st.Truncate(body, 240)))
			}
		}

	case 1:
		resList, _ := a.store.ListResources()
		if a.harnessIdx >= len(resList) {
			a.harnessIdx = maxIntVal(0, len(resList)-1)
		}
		for i, r := range resList {
			cur := "  "
			selected := i == a.harnessIdx
			if selected {
				cur = st.StyleGold.Render("▶ ")
			}
			lines = append(lines, st.SelectedRow(fmt.Sprintf("%s%s %-32s %s", cur, st.Pill(strings.ToUpper(r.ResourceType), st.ColCard, st.ColAccent), st.Truncate(r.Title, 32), st.StyleMuted.Render(r.URL)), st.PanelContentWidth(panelW), selected))
		}

	case 2:
		wsList, _ := a.store.ListWorkspaces()
		if a.harnessIdx >= len(wsList)+1 {
			a.harnessIdx = 0
		}
		allCur := "  "
		selected := a.harnessIdx == 0
		if selected {
			allCur = st.StyleGold.Render("▶ ")
		}
		allAct := ""
		if a.activeWorkspaceID == nil {
			allAct = " " + st.Pill("ACTIVE", st.ColSuccess, lipgloss.Color("#071a0e"))
		}
		lines = append(lines, st.SelectedRow(fmt.Sprintf("%s🌐 All Workspaces (Global View)%s", allCur, allAct), st.PanelContentWidth(panelW), selected))
		for idx, ws := range wsList {
			cur := "  "
			selected := idx+1 == a.harnessIdx
			if selected {
				cur = st.StyleGold.Render("▶ ")
			}
			act := ""
			if a.activeWorkspaceID != nil && *a.activeWorkspaceID == ws.ID {
				act = " " + st.Pill("ACTIVE", st.ColSuccess, lipgloss.Color("#071a0e"))
			}
			lines = append(lines, st.SelectedRow(fmt.Sprintf("%s%s %s%s", cur, ws.Icon, ws.Name, act), st.PanelContentWidth(panelW), selected))
		}

	case 3:
		autos, _ := a.store.ListAutomations("")
		if a.harnessIdx >= len(autos) {
			a.harnessIdx = maxIntVal(0, len(autos)-1)
		}
		for i, au := range autos {
			cur := "  "
			selected := i == a.harnessIdx
			if selected {
				cur = st.StyleGold.Render("▶ ")
			}
			en := st.Pill("ON", st.ColSuccess, lipgloss.Color("#071a0e"))
			if !au.Enabled {
				en = st.Pill("OFF", st.ColCard, st.ColDim)
			}
			lines = append(lines, st.SelectedRow(fmt.Sprintf("%s%s %-28s (%s: %s → %s)", cur, en, st.Truncate(au.Name, 28), au.EntityType, au.TriggerType, au.ActionType), st.PanelContentWidth(panelW), selected))
		}

	case 4:
		cTypes, _ := a.store.ListCustomEntityTypes()
		if len(cTypes) == 0 {
			lines = append(lines, st.StyleDim.Render("Press [T] to define a Custom Entity Schema (e.g. 'certification', 'paper', 'route')."))
		} else {
			if a.customTypeIdx >= len(cTypes) {
				a.customTypeIdx = 0
			}
			ct := cTypes[a.customTypeIdx]
			lines = append(lines, st.StyleAccent.Render(fmt.Sprintf("Active Schema [</>]: %s %s (%s)", ct.Icon, ct.DisplayName, ct.Name)))
			recs, _ := a.store.ListCustomEntities(ct.Name)
			if a.harnessIdx >= len(recs) {
				a.harnessIdx = maxIntVal(0, len(recs)-1)
			}
			for i, rc := range recs {
				cur := "  "
				selected := i == a.harnessIdx
				if selected {
					cur = st.StyleGold.Render("▶ ")
				}
				lines = append(lines, st.SelectedRow(fmt.Sprintf("%s#%-3d %s", cur, rc.ID, rc.Title), st.PanelContentWidth(panelW), selected))
			}
		}
	}

	panel := st.TitledPanel("Harness", "OBSIDIAN SYNC", strings.Join(lines, "\n"), panelW, true, false)
	keys := st.KeyBar("h/l", "Section", "j/k", "Select", "n/e", "New/Edit", "E", "$EDITOR (.md)", "T", "New Schema", "d", "Delete")
	return panel + "\n" + keys
}
