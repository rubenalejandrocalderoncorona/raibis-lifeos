package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/tui/pixel"
	st "github.com/raibis/raibis-go/internal/tui/styles"
)

// SetDesignPreview controls the temporary, non-persistent design gallery.
func (a *App) SetDesignPreview(enabled bool) {
	a.preview = enabled
	if !enabled {
		a.previewGear = nil
	}
}

func (a *App) previewCharacter(ch *domain.RPGCharacterState) *domain.RPGCharacterState {
	if ch == nil || !a.preview {
		return ch
	}
	copy := *ch
	for slot, value := range a.previewGear {
		switch slot {
		case "headgear":
			copy.EquippedHeadgear = value
		case "outfit":
			copy.EquippedOutfit = value
		case "tool":
			copy.EquippedTool = value
		case "companion":
			copy.EquippedCompanion = value
		case "aura":
			copy.EquippedAura = value
		case "theme":
			copy.ActiveTheme = value
		}
	}
	return &copy
}

func (a *App) previewSanctuary(sanc *domain.RPGSanctuaryState, inv []*domain.RPGInventoryItem) (*domain.RPGSanctuaryState, []*domain.RPGInventoryItem) {
	if !a.preview {
		return sanc, inv
	}
	state := domain.RPGSanctuaryState{ArchitectureTier: 5}
	if sanc != nil {
		state = *sanc
		state.ArchitectureTier = 5
	}
	items := append([]*domain.RPGInventoryItem(nil), inv...)
	for _, item := range domain.SanctuaryCatalog() {
		if item.Category == "module" {
			items = append(items, &domain.RPGInventoryItem{ItemKey: item.Key, Category: item.Category, Name: item.Name, Quantity: 1})
		}
	}
	return &state, items
}

func artScale(width, height, artW, artRows int) int {
	scale := 1
	for scale < 3 && artW*(scale+1) <= width && artRows*(scale+1) <= height {
		scale++
	}
	return scale
}

func (a *App) renderArtFullscreen() string {
	if a.hud == nil || a.hud.Character == nil {
		return "Loading artwork…"
	}
	ch := a.previewCharacter(a.hud.Character)
	mode := "YOUR COLLECTION"
	if a.preview {
		mode = "DESIGN PREVIEW · NOTHING SAVED"
	}
	var art, title string
	if a.currentTab == tabCharacter {
		scale := artScale(maxIntVal(1, a.width-4), maxIntVal(1, a.height-6), 32, 17)
		art = pixel.RenderCharacterSceneScaled(ch, a.hud.Tier, false, a.animTick, scale)
		title = fmt.Sprintf("CHARACTER STUDIO  /  %s  /  LV %d", ch.CharacterName, ch.Level)
		if a.charSubMode == 2 {
			slot := wardrobeSlots[a.wardrobeSlotIdx]
			mode += "  /  " + strings.ToUpper(slot.Label) + "  ·  j/k SLOT  h/l ITEM"
		}
	} else {
		inv, _ := a.store.ListInventory()
		sanc, _ := a.store.GetSanctuaryState()
		sanc, inv = a.previewSanctuary(sanc, inv)
		scale := artScale(maxIntVal(1, a.width-4), maxIntVal(1, a.height-6), 68, 16)
		art = pixel.RenderCitadelCutawayScaled(sanc, inv, ch, a.animTick, scale)
		title = "THE CITADEL  /  WORKSHOP · OBSERVATION · RETREAT"
	}
	// Center the art horizontally without wrapping ANSI escape sequences.
	artWidth := lipgloss.Width(art)
	pad := maxIntVal(0, (a.width-artWidth)/2)
	lines := strings.Split(art, "\n")
	for i := range lines {
		lines[i] = strings.Repeat(" ", pad) + lines[i]
	}
	return st.StyleGold.Render(title) + "\n" + st.StyleMuted.Render(mode) + "\n" + strings.Join(lines, "\n")
}

// fitScreen reserves the final terminal row for a stable, context-aware key guide.
func (a *App) fitScreen(body string) string {
	guide := "1–8 Views  Tab Next  ↑↓/jk Move  ? Help  PgUp/PgDn Scroll  q Quit"
	if a.currentTab == tabCharacter {
		guide = "1–8 Views  w Wardrobe  f Fullscreen  D Preview  j/k Slot  h/l Item  ? Help  q Quit"
	}
	if a.currentTab == tabSanctuary {
		guide = "1–8 Views  v Shop  f Fullscreen  D Preview  h/l Section  j/k Select  ? Help  q Quit"
	}
	if a.fullscreen {
		guide = "f/Esc Back  D Preview  PgUp/Dn Scroll  1–8 Views  ? Help  q Quit"
		if a.currentTab == tabCharacter {
			guide = "f/Esc Back  w Wardrobe  j/k Slot  h/l Item  D Preview  ? Help  q Quit"
		}
	}
	if a.showHelp {
		guide = "PgUp/PgDn Scroll help  ?/Esc Close  |  1–8 Views  q Quit"
	}
	if a.preview {
		guide = "PREVIEW | " + guide
	}
	width := maxIntVal(1, a.width)
	guide = ansi.Truncate(guide, width, "")
	lines := strings.Split(body, "\n")
	height := maxIntVal(1, a.height-1)
	maxOffset := maxIntVal(0, len(lines)-height)
	if a.scrollOffset > maxOffset {
		a.scrollOffset = maxOffset
	}
	if a.scrollOffset < 0 {
		a.scrollOffset = 0
	}
	end := a.scrollOffset + height
	if end > len(lines) {
		end = len(lines)
	}
	visible := append([]string(nil), lines[a.scrollOffset:end]...)
	for i := range visible {
		visible[i] = ansi.Truncate(visible[i], width, "")
	}
	for len(visible) < height {
		visible = append(visible, "")
	}
	visible = append(visible, st.StyleAccent.Copy().Bold(true).Render(guide))
	return strings.Join(visible, "\n")
}
