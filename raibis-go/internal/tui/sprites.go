package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/tui/pixel"
	st "github.com/raibis/raibis-go/internal/tui/styles"
)

// RenderCharacterCard renders the 32x34 outlined 16-bit pixel-art portrait inside a Ratatui-style titled frame.
func RenderCharacterCard(ch *domain.RPGCharacterState, tier domain.AscensionTier, flowOverdrive bool, animTick int) string {
	if ch == nil {
		return ""
	}
	av := ch.ParseAvatar()
	archName := pixel.ArchetypeNames[av.Archetype%len(pixel.ArchetypeNames)]
	scene := pixel.RenderCharacterScene(ch, tier, flowOverdrive, animTick)

	var statePill string
	switch {
	case ch.BurnoutActive || ch.HP <= 0:
		statePill = st.Pill("BURNOUT 0.85x", st.ColDanger, lipgloss.Color("#fff1e8"))
	case flowOverdrive:
		statePill = st.Pill("✦ FLOW 1.35x", st.ColGold, lipgloss.Color("#120824"))
	case ch.HP < 30:
		statePill = st.Pill("LOW HP", st.ColWarning, lipgloss.Color("#120824"))
	default:
		statePill = st.Pill("PEAK FOCUS", st.ColSuccess, lipgloss.Color("#071a0e"))
	}

	stars := ""
	if ch.PrestigeStars > 0 {
		stars = " " + strings.Repeat("★", ch.PrestigeStars)
	}
	metaLine1 := st.StyleBold.Render(fmt.Sprintf("%s%s", ch.CharacterName, stars)) + " " + st.StyleMuted.Render("· "+archName)
	metaLine2 := fmt.Sprintf("%s %s", st.Pill("T-"+tier.Roman+" "+strings.ToUpper(tier.Title), st.ColCard, st.ColAccent), statePill)

	body := strings.Join([]string{
		scene,
		metaLine1,
		metaLine2,
	}, "\n")

	return st.TitledPanel("⚔ SOVEREIGN AVATAR", fmt.Sprintf("Lv.%d", ch.Level), body, 36, true, flowOverdrive)
}

// RenderDeckHeroPanel renders the compact 26x20 animated bust + 6 Core Stat mini-bars right on Tab 1 Command Deck!
func RenderDeckHeroPanel(hud *domain.CharacterHUD, animTick int, width int) string {
	if hud == nil || hud.Character == nil {
		return ""
	}
	ch := hud.Character
	flowOverdrive := false
	for _, b := range hud.ActiveBuffs {
		if b.Name == "FLOW OVERDRIVE" {
			flowOverdrive = true
		}
	}
	av := ch.ParseAvatar()
	archName := pixel.ArchetypeNames[av.Archetype%len(pixel.ArchetypeNames)]
	portrait := pixel.RenderCompactHeroPortrait(ch, hud.Tier, flowOverdrive, animTick)

	var lines []string
	lines = append(lines, portrait)
	lines = append(lines, st.StyleBold.Render(ch.CharacterName)+" "+st.StyleMuted.Render("· "+archName))

	for _, attr := range hud.Attributes {
		pct := attr.MasteryPoints / domain.MaxAttributeMPDefault * 100.0
		if pct > 100 {
			pct = 100
		}
		lines = append(lines, fmt.Sprintf("%s %-5s %s %s",
			attr.Icon, st.Truncate(attr.Code, 5),
			st.SmoothBar(pct, maxIntVal(6, width-20), lipgloss.Color(attr.Color)),
			st.RankStyle(attr.Rank).Render(fmt.Sprintf("%-2s", attr.Rank)),
		))
	}
	lines = append(lines, st.StyleDim.Render("[6→c] Customize · [r] Roll"))
	return st.TitledPanel("🧑‍🚀 CREW CAPTAIN", fmt.Sprintf("Lv.%d", ch.Level), strings.Join(lines, "\n"), width, false, flowOverdrive)
}

// RenderSanctuaryCard renders the 54x26 half-block cutaway Citadel deck + installed module legend.
func RenderSanctuaryCard(sanc *domain.RPGSanctuaryState, inv []*domain.RPGInventoryItem, ch *domain.RPGCharacterState, animTick int) string {
	archTier := 1
	citadelName := "The Sovereign Citadel"
	if sanc != nil {
		if sanc.ArchitectureTier > 0 {
			archTier = sanc.ArchitectureTier
		}
		if sanc.CitadelName != "" {
			citadelName = sanc.CitadelName
		}
	}
	archNames := map[int]string{
		1: "Basement Terminal",
		2: "Hacker Studio",
		3: "Cybernetic Loft",
		4: "Orbital Command Deck",
		5: "Ascendant Citadel",
	}

	cutaway := pixel.RenderCitadelCutaway(sanc, inv, ch, animTick)

	owned := make(map[string]bool)
	trophies := 0
	for _, it := range inv {
		if it.Quantity > 0 {
			owned[it.ItemKey] = true
			if it.Category == "trophy" {
				trophies++
			}
		}
	}

	chip := func(key, label string) string {
		if owned[key] {
			return st.Pill(label, st.ColSuccess, lipgloss.Color("#071a0e"))
		}
		return st.Pill(label, st.ColCard, st.ColDim)
	}

	row1 := strings.Join([]string{
		chip("mod_espresso", "☕ Espresso"),
		chip("mod_gpu_rack", "▤ GPUx8"),
		chip("mod_woody_wall", "🧗 Woody 40°"),
		chip("mod_library", "📚 Zettel"),
	}, " ")
	row2 := strings.Join([]string{
		chip("mod_recovery_pod", "✚ Stasis+2HP"),
		chip("mod_zen_bonsai", "🌲 Hinoki"),
		chip("mod_quantum_core", "⚛ Core"),
		st.Pill(fmt.Sprintf("🏆 %d Trophies", trophies), st.ColCard, st.ColGold),
	}, " ")

	body := cutaway + "\n" + row1 + "\n" + row2
	return st.TitledPanel(
		"🏛 "+strings.ToUpper(citadelName),
		fmt.Sprintf("TIER %d · %s", archTier, archNames[archTier]),
		body,
		58,
		true,
		archTier >= 5,
	)
}
