package pixel

import (
	"github.com/raibis/raibis-go/internal/domain"
)

// ── Exported Customization Catalogs for the Interactive Character Studio ──────

var ArchetypeNames = []string{
	"Human Sovereign",
	"Cyber-Synth",
	"Void Elf",
	"Solar Construct",
	"Astral Nomad",
}

type ToneTriple struct {
	Name   string
	Light  string
	Main   string
	Shadow string
}

var SkinPalettes = []ToneTriple{
	{"Warm Ivory", "#ffe3cc", "#ffccaa", "#c98b68"},
	{"Golden Tan", "#f7cba0", "#ebaf7c", "#ab6e3e"},
	{"Sunlit Bronze", "#de9e5b", "#c68642", "#7d491c"},
	{"Deep Umber", "#9c623e", "#7a4828", "#42210e"},
	{"Alabaster", "#ffffff", "#f0e1d8", "#b59e92"},
	{"Titanium Synth", "#eef2f7", "#b8c0cf", "#697287"},
	{"Cobalt Android", "#8ab0ff", "#4c7df0", "#223f8f"},
	{"Jade Construct", "#8cf0c8", "#4cc295", "#1f6e50"},
}

var HairStyleNames = []string{
	"Spiky Rebel",
	"Swept Ronin",
	"Cyber Undercut",
	"Flowing Locks",
	"Braided Dreads",
	"Tousled Hacker",
	"Monk Shaved",
	"Twin-Crest",
}

var HairPalettes = []ToneTriple{
	{"Obsidian", "#3d518c", "#1d2b53", "#0a0f24"},
	{"Silver Frost", "#ffffff", "#dce6f2", "#8b9bb4"},
	{"Rebel Crimson", "#ff6b97", "#ff004d", "#8f002b"},
	{"Electric Cyan", "#94ecff", "#29adff", "#0e5c9e"},
	{"Astral Violet", "#dbb8ff", "#9e54ff", "#4c1c8f"},
	{"Solar Gold", "#fff9a6", "#ffec27", "#b88400"},
	{"Chestnut", "#b86b52", "#8a4836", "#4a1e13"},
	{"Neon Emerald", "#7dff9e", "#00e436", "#007838"},
	{"Copper Flame", "#ffd073", "#ffa300", "#a64800"},
	{"Sakura Pink", "#ffc2db", "#ff77a8", "#a82d5f"},
}

var EyeStyleNames = []string{
	"Sharp Rebel",
	"Cyber Optic",
	"Calm Stoic",
	"Starlight",
	"Fierce",
	"Dual-Core",
}

var EyeColors = []struct {
	Name string
	Hex  string
	Dark string
}{
	{"Sky Cyan", "#29adff", "#0d5994"},
	{"Amber Gold", "#ffec27", "#b37700"},
	{"Matrix Green", "#00e436", "#007a29"},
	{"Neon Violet", "#c47aff", "#6826ad"},
	{"Ruby Red", "#ff004d", "#8f0029"},
	{"Starlight White", "#fff1e8", "#9badb7"},
	{"Deep Sapphire", "#4d79ff", "#1c3694"},
	{"Obsidian", "#2c3e6b", "#0b1021"},
}

type DyeTriple struct {
	Name  string
	Main  string
	Dark  string
	Light string
}

var DyePalettes = []DyeTriple{
	{"Midnight Slate", "#3a4b6e", "#1c253b", "#6c82ad"},
	{"Rebel Indigo", "#3b5dc9", "#1d2b53", "#739bff"},
	{"Crimson Corsair", "#d91e49", "#780e28", "#ff6b8b"},
	{"Emerald Ranger", "#169c65", "#0a5235", "#52e3a4"},
	{"Sovereign Gold", "#e6a817", "#855900", "#ffe478"},
	{"Cyber Teal", "#1496a8", "#094a54", "#5ce8f5"},
	{"Royal Amethyst", "#7b3cc4", "#3d186b", "#b882ff"},
	{"Obsidian Stealth", "#262b38", "#11141c", "#525b73"},
	{"Alabaster Core", "#dce3ed", "#8794ab", "#ffffff"},
	{"Sunset Blaze", "#eb5e28", "#8c2d09", "#ffa375"},
}

var FacialMarkNames = []string{
	"Clean",
	"Cyber-Circuit",
	"Starlight Scar",
	"Rebel Stripe",
	"Trimmed Beard",
}

var BackdropNames = []string{
	"Deep Space Starfield",
	"Nebula Dusk",
	"Orbital Horizon",
	"Synthwave Grid",
	"Crimson Eclipse",
}

const outlineHex = "#080b17"

// ── High-Detail 32x34 Outlined Pixel Character Scene ──────────────────────────

// RenderCharacterScene renders a 32x34 pixel (32 cols x 17 rows) outlined 16-bit RPG portrait!
func RenderCharacterScene(ch *domain.RPGCharacterState, tier domain.AscensionTier, flowOverdrive bool, tick int) string {
	return renderCharacterInternal(ch, tier, flowOverdrive, tick, false, 1)
}

// RenderCompactHeroPortrait renders a 24x20 pixel (24 cols x 10 rows) animated bust portrait for Tab 1 Command Deck!
func RenderCompactHeroPortrait(ch *domain.RPGCharacterState, tier domain.AscensionTier, flowOverdrive bool, tick int) string {
	return renderCharacterInternal(ch, tier, flowOverdrive, tick, true, 1)
}

// RenderCharacterSceneScaled enlarges the full portrait without smoothing its pixels.
func RenderCharacterSceneScaled(ch *domain.RPGCharacterState, tier domain.AscensionTier, flow bool, tick, scale int) string {
	return renderCharacterInternal(ch, tier, flow, tick, false, scale)
}

func renderCharacterInternal(ch *domain.RPGCharacterState, tier domain.AscensionTier, flowOverdrive bool, tick int, compactBust bool, scale int) string {
	w, h := 32, 34
	if compactBust {
		w, h = 26, 20
	}
	cv := New(w, h)
	if ch == nil {
		cv.FillStarfieldBackdrop(0, tick)
		return cv.Scale(scale).Render()
	}

	av := ch.ParseAvatar()
	cv.FillStarfieldBackdrop(av.BackdropIdx, tick)

	// Distant ringed planet in Deep Space backdrop (Rebels in the Sky touch!)
	if av.BackdropIdx%5 == 0 {
		px, py := w-7, 4
		cv.FillRect(px, py, 3, 3, "#5c3c94")
		cv.Set(px, py, "#9e78ff")
		cv.Set(px-2, py+2, "#ffec27")
		cv.Set(px-1, py+1, "#ffec27")
		cv.Set(px+3, py+1, "#cca000")
		cv.Set(px+4, py, "#cca000")
	}

	ox := (w - 32) / 2 // center offset for compact bust (-3)

	if !compactBust {
		// Glowing hover-disc platform under character's boots
		cv.FillRect(ox+8, 31, 16, 1, "#162447")
		cv.FillRect(ox+6, 30, 20, 1, "#1f4068")
		cv.FillRect(ox+9, 30, 14, 1, "#29adff")
		// Layered rim and soft underlighting make the display plinth read in depth.
		cv.FillRect(ox+8, 32, 16, 1, "#314767")
		cv.FillRect(ox+10, 33, 12, 1, "#0c152a")
		cv.Set(ox+7, 31, "#87e7f4")
		cv.Set(ox+24, 31, "#87e7f4")
	}

	// Aura / Flow Overdrive rising energy sparks
	drawDetailedAura(cv, ox, ch.EquippedAura, flowOverdrive, tier.Tier, tick, compactBust)

	bob := 0
	if (tick/4)%2 == 1 && !ch.BurnoutActive && ch.HP > 25 {
		bob = -1
	}
	if ch.BurnoutActive || ch.HP <= 0 {
		bob = 1
	}

	skin := SkinPalettes[clampIdx(av.SkinTone, len(SkinPalettes))]
	hair := HairPalettes[clampIdx(av.HairColor, len(HairPalettes))]
	eye := EyeColors[clampIdx(av.EyeColor, len(EyeColors))]
	prim := DyePalettes[clampIdx(av.PrimaryDye, len(DyePalettes))]
	acc := DyePalettes[clampIdx(av.AccentDye, len(DyePalettes))]

	// 1. Outlined Flowing Back Cape
	if tier.Tier >= 2 || ch.EquippedOutfit == "trench" || ch.EquippedOutfit == "mantle" {
		drawOutlinedCape(cv, ox, acc, tick, bob)
	}

	// 2. Boots & Greaves (full scene only)
	if !compactBust {
		drawOutlinedLegs(cv, ox, ch.EquippedOutfit, prim, acc, tier.Tier)
	}

	// 3. Detailed Outlined Torso / Pauldrons / Jacket
	drawOutlinedTorso(cv, ox, ch.EquippedOutfit, prim, acc, skin, tier.Tier, bob)

	// 4. Sculpted 12x10 Outlined Head, Expressive Multi-Pixel Eyes, Brows & Ears
	blink := (tick % 14) == 0
	drawOutlinedHead(cv, ox, av, skin, eye.Hex, eye.Dark, ch.HP, ch.BurnoutActive, flowOverdrive, blink, bob)

	// 5. Shaded 3-Tone Hair Layer with Specular Shine
	drawOutlinedHair(cv, ox, av.HairStyle, hair, bob)

	// 6. Equippable Headgear Layer
	drawOutlinedHeadgear(cv, ox, ch.EquippedHeadgear, acc, tick, bob)

	// 7. Held Primary Weapon / Cyberdeck
	if !compactBust {
		drawOutlinedTool(cv, ox, ch.EquippedTool, acc, tick, bob)
	}

	// 8. Outlined Animated Companion Pet
	drawOutlinedCompanion(cv, ox, ch.EquippedCompanion, tick, compactBust)

	return cv.Scale(scale).Render()
}

// RenderEvolutionMiniSprite renders a crisp 14x16 pixel (14 cols x 8 rows) outlined evolution card!
func RenderEvolutionMiniSprite(ch *domain.RPGCharacterState, previewTier int, unlocked bool, tick int) string {
	cv := New(14, 16)
	bg := "#0b1124"
	if !unlocked {
		bg = "#080b14"
	}
	cv.FillRect(0, 0, 14, 16, bg)
	if ch == nil {
		return cv.Render()
	}
	av := ch.ParseAvatar()
	skin := SkinPalettes[clampIdx(av.SkinTone, len(SkinPalettes))]
	hair := HairPalettes[clampIdx(av.HairColor, len(HairPalettes))]
	prim := DyePalettes[clampIdx(av.PrimaryDye, len(DyePalettes))]
	acc := DyePalettes[clampIdx(av.AccentDye, len(DyePalettes))]
	eye := EyeColors[clampIdx(av.EyeColor, len(EyeColors))].Hex

	if !unlocked {
		skin = ToneTriple{"Locked", "#3b4766", "#283147", "#181e2e"}
		hair = ToneTriple{"Locked", "#49587d", "#323d59", "#1d2436"}
		prim = DyeTriple{"Locked", "#2c3652", "#1b2236", "#44537a"}
		acc = DyeTriple{"Locked", "#526491", "#2c3652", "#7088c2"}
		eye = "#7df9ff"
	}

	if previewTier >= 3 {
		cv.FillRect(2, 8, 10, 6, acc.Dark)
	}
	if previewTier >= 5 {
		cv.DrawSprite(4, 0, []string{"G.GG.G", "GGGGGG"}, map[rune]string{'G': "#ffec27"})
	} else if previewTier == 4 {
		cv.Set(6, 1, "#ffec27")
		cv.Set(7, 1, "#ffec27")
	}

	pal := map[rune]string{
		'O': outlineHex, 'H': hair.Main, 'L': hair.Light,
		'S': skin.Main, 'E': eye, 'W': "#fff1e8",
		'P': prim.Main, 'D': prim.Dark, 'A': acc.Main, 'G': acc.Light,
	}
	rows := []string{
		"...OOOOOO...",
		"..OHHLLHHO..",
		"..OHHHHHHO..",
		"..OSSSSSSO..",
		"..OWESSEWO..",
		"...OSSSSO...",
		"..OAPPPPAO..",
		".OAAPPPPAAO.",
		"..OPDGGDPO..",
		"...OOOOOO...",
		"...OO..OO...",
	}
	if previewTier == 1 {
		rows[6] = "...OPPPPO..."
		rows[7] = "..OPPPPPPO.."
	}
	cv.DrawSprite(1, 3, rows, pal)
	return cv.Render()
}

// ── Outlined Pixel Layer Renderers ────────────────────────────────────────────

func drawDetailedAura(cv *Canvas, ox int, aura string, overdrive bool, tier int, tick int, compact bool) {
	if !overdrive && (aura == "" || aura == "standard") && tier < 4 {
		return
	}
	c1, c2 := "#29adff", "#fff1e8"
	switch aura {
	case "phosphor":
		c1, c2 = "#00e436", "#7dff9e"
	case "arc":
		c1, c2 = "#29adff", "#94ecff"
	case "singularity":
		c1, c2 = "#ffec27", "#c47aff"
	}
	if overdrive {
		c1, c2 = "#ffec27", "#ffa300"
	}
	pts := [][2]int{{5, 26}, {6, 18}, {7, 9}, {26, 25}, {25, 17}, {24, 8}, {9, 4}, {22, 4}}
	for i, p := range pts {
		py := p[1] - ((tick + i*2) % 6)
		if compact && py >= 19 {
			continue
		}
		col := c1
		if (i+tick)%2 == 1 {
			col = c2
		}
		cv.Set(ox+p[0], py, col)
	}
}

func drawOutlinedCape(cv *Canvas, ox int, acc DyeTriple, tick, bob int) {
	wave := (tick / 3) % 2
	pal := map[rune]string{'O': outlineHex, 'C': acc.Main, 'D': acc.Dark, 'L': acc.Light}
	if wave == 0 {
		cv.DrawSprite(ox+7, 16+bob, []string{
			".OOOOOOOOOOOOOO.",
			"OCLLLLLLLLLLLLCO",
			"OCCDDDDDDDDDDCCO",
			"OCDDDDDDDDDDDDCO",
			"OCDDDDDDDDDDDDCO",
			".OCDDDDDDDDDDCO.",
			".OCDDDDDDDDDDCO.",
			"..OCDDDDDDDDCO..",
			"..OCDOO..OODCO..",
		}, pal)
	} else {
		cv.DrawSprite(ox+6, 16+bob, []string{
			"..OOOOOOOOOOOOOO.",
			".OCLLLLLLLLLLLLCO",
			"OCCDDDDDDDDDDDCCO",
			"OCDDDDDDDDDDDDCO.",
			"OCDDDDDDDDDDDCO..",
			".OCDDDDDDDDDDCO..",
			".OCDDDDDDDDDCO...",
			"..OCDDDDDDDCO....",
			"..OCDOO..OOCO....",
		}, pal)
	}
}

func drawOutlinedLegs(cv *Canvas, ox int, outfit string, prim, acc DyeTriple, tier int) {
	boot := "#1c2233"
	bootHi := "#3d4966"
	if outfit == "exorig" || outfit == "mantle" || tier >= 4 {
		boot = prim.Dark
		bootHi = acc.Main
	}
	pal := map[rune]string{
		'O': outlineHex,
		'P': "#20273b",
		'K': acc.Main,
		'H': bootHi,
		'B': boot,
	}
	cv.DrawSprite(ox+10, 24, []string{
		".OOOOOOOOOO.",
		".OPPPPPPPPO.",
		".OPPO..OPPO.",
		".OKKO..OKKO.",
		".OHBO..OBHO.",
		"OOBBO..OBBOO",
		"OOOOO..OOOOO",
	}, pal)
}

func drawOutlinedTorso(cv *Canvas, ox int, outfit string, prim, acc DyeTriple, skin ToneTriple, tier, bob int) {
	pal := map[rune]string{
		'O': outlineHex,
		'P': prim.Main,
		'D': prim.Dark,
		'L': prim.Light,
		'A': acc.Main,
		'G': acc.Light,
		'S': skin.Main,
		'N': skin.Shadow,
		'W': "#fff1e8",
		'C': "#29adff",
	}
	y := 15 + bob
	switch outfit {
	case "climber":
		cv.DrawSprite(ox+8, y, []string{
			"...OONNNNOO...",
			"..OSPPPPPPPSO.",
			".OSPPAOOAAPPSO",
			".OSPPLAAAPLPSO",
			"OSSPPPPPPPPSSO",
			"OSSPDGGGGDPSSO",
			".OODPWWWWPDOO.",
			"...OPPPPPPO...",
		}, pal)
	case "trench":
		cv.DrawSprite(ox+8, y, []string{
			"..OAAANNNNAAAO",
			".OAAPPLOOLPPAO",
			".ODPPPPOOPPPDO",
			"ODPPPPGAAGPPPDO",
			"OSSPPPPOOPPPSSO",
			".OODPPPOOPPDOO",
			"...OPPP..PPPO.",
		}, pal)
	case "exorig":
		cv.DrawSprite(ox+7, y, []string{
			".OAAAPPPPPPPPAAAO",
			"OAGPPLCCCCCCLPPGAO",
			"OADPPPCCCCCCPPPDO.",
			".ODPPPPCCCCPPPPDO.",
			".OSSAAGGGGGGAASSO.",
			"..OODDPPPPPPDDDO..",
			"....OPPPPPPPPO....",
		}, pal)
	case "mantle":
		cv.DrawSprite(ox+6, y, []string{
			"OGGGAAAPPPPPPAAAGGO",
			"OAAAPPLGGWWGGLPPAAO",
			".ODPPPPGGGGGGPPPDO.",
			".ODPPPPGGGGGGPPPDO.",
			"..OSSAAAGGGGAAASSO.",
			"...OODDPPPPPPDDDO..",
			".....OPPPPPPPPO....",
		}, pal)
	default: // Initiate Tech-Fleece / Rebel Jacket with collar & zipper!
		cv.DrawSprite(ox+8, y, []string{
			"...OONNNNOO...",
			"..OAAPPPPPAAO.",
			".OPPLPPPPPLPPO",
			".OPPPPGAAPPPPO",
			"OSSPPPPPPPPSSO",
			"OSSPDPPPPPDSSO",
			"..OODPPPPPDOO.",
			"...OPPPPPPO...",
		}, pal)
	}
}

func drawOutlinedHead(cv *Canvas, ox int, av domain.AvatarConfig, skin ToneTriple, eyeHex, eyeDark string, hp int, burnout, overdrive, blink bool, bob int) {
	y := 5 + bob
	sclera := "#fff1e8"
	if av.Archetype%len(ArchetypeNames) == 1 {
		sclera = "#0f172a"
	}
	if overdrive {
		eyeHex = "#ffec27"
		eyeDark = "#ffa300"
	}
	pal := map[rune]string{
		'O': outlineHex,
		'L': skin.Light,
		'S': skin.Main,
		'D': skin.Shadow,
		'W': sclera,
		'E': eyeHex,
		'I': eyeDark,
		'B': "#1c2236", // eyebrow / lash line
		'M': "#6e3b3b", // mouth shadow
	}

	// Sculpted 12x10 anime/16-bit RPG head with cheekbones & chin contour
	head := []string{
		"..OOOOOOOO..",
		".OLLLLLLLLSO",
		"OSSSSSSSSSSO",
		"OSBBBSSBBBSO",
		"OSWEISSIEWSO",
		"OSWEISSIEWSO",
		"OSSSSDDSSSSO",
		"OSSDDMMDDSSO",
		".ODDDDDDDDO.",
		"..OOOOOOOO..",
	}

	// Eye style & HP/Blink expressions
	switch {
	case burnout || hp <= 0:
		head[4] = "OSBBOSSBBSO"
		head[5] = "OSSSSSSSSSSO"
		head[7] = "OSSDDMMMDSSO"
	case blink || hp < 25:
		head[4] = "OSSSSSSSSSSO"
		head[5] = "OSBBBSSBBBSO"
	default:
		switch av.EyeStyle % len(EyeStyleNames) {
		case 1: // Cyber Optic Visor Strip
			head[4] = "OSEEEEEEEEESO"
			head[4] = "OSEEEEEEEESO"
			head[5] = "OSIIIIIIIIISO"
			head[5] = "OSIIIIIIIISO"
		case 2: // Calm Stoic
			head[3] = "OSSSSSSSSSSO"
			head[4] = "OSBBBSSBBBSO"
		case 3: // Starlight Catchlight
			head[4] = "OSWWISSWIWSO"
			head[5] = "OSEEISSEIESO"
		case 4: // Fierce Angled Brow
			head[3] = "OBBSSSSSSBBO"
			head[4] = "OSBBISSIBBSO"
		case 5: // Dual-Core Heterochromia
			head[4] = "OSWEISSREWSO"
			head[5] = "OSWEISSREWSO"
			pal['R'] = "#ff004d"
		}
	}

	// Confident Rebel grin at >=75 HP!
	if hp >= 75 && !burnout {
		head[7] = "OSSDDMWDDSSO"
	}

	cv.DrawSprite(ox+10, y, head, pal)

	// Archetype Ears / Cyber-Antennas / Horns
	switch av.Archetype % len(ArchetypeNames) {
	case 0: // Human ears
		cv.DrawSprite(ox+9, y+4, []string{"OS", "OD"}, pal)
		cv.DrawSprite(ox+21, y+4, []string{"SO", "DO"}, pal)
	case 1: // Cyber-Synth dual telemetry antennas
		cv.DrawSprite(ox+8, y+2, []string{".E", "OO", "OO"}, map[rune]string{'E': eyeHex, 'O': "#697287"})
		cv.DrawSprite(ox+22, y+2, []string{"E.", "OO", "OO"}, map[rune]string{'E': eyeHex, 'O': "#697287"})
	case 2: // Void Elf long pointed ears
		cv.DrawSprite(ox+7, y+3, []string{"OO.", ".LS", "..D"}, pal)
		cv.DrawSprite(ox+22, y+3, []string{".OO", "SL.", "D.."}, pal)
	case 3: // Solar Construct radiant third-eye gem
		cv.Set(ox+15, y+2, "#ffec27")
		cv.Set(ox+16, y+2, "#fff1e8")
	case 4: // Astral Nomad curved horns
		cv.DrawSprite(ox+7, y-1, []string{"GG.", ".WW", "..O"}, map[rune]string{'G': "#ffec27", 'W': "#fff1e8", 'O': outlineHex})
		cv.DrawSprite(ox+22, y-1, []string{".GG", "WW.", "O.."}, map[rune]string{'G': "#ffec27", 'W': "#fff1e8", 'O': outlineHex})
	}

	// Facial Marks
	switch av.FacialMark % len(FacialMarkNames) {
	case 1: // Cyber-Circuit cheek trace
		cv.Set(ox+11, y+6, "#29adff")
		cv.Set(ox+12, y+7, "#29adff")
		cv.Set(ox+20, y+6, "#29adff")
	case 2: // Starlight Scar across bridge/cheek
		cv.Set(ox+18, y+3, "#d95763")
		cv.Set(ox+18, y+6, "#d95763")
		cv.Set(ox+19, y+7, "#d95763")
	case 3: // Rebel Crimson War-Stripe
		cv.FillRect(ox+11, y+6, 2, 1, "#ff004d")
		cv.FillRect(ox+19, y+6, 2, 1, "#ff004d")
	case 4: // Sculpted Beard
		cv.DrawSprite(ox+12, y+7, []string{
			"BBMMMBB",
			"BBBBBBB",
		}, map[rune]string{'B': "#1d2436", 'M': skin.Shadow})
	}
}

func drawOutlinedHair(cv *Canvas, ox int, styleIdx int, hair ToneTriple, bob int) {
	y := 2 + bob
	pal := map[rune]string{
		'O': outlineHex,
		'L': hair.Light,
		'H': hair.Main,
		'D': hair.Shadow,
	}
	switch styleIdx % len(HairStyleNames) {
	case 0: // Spiky Rebel (multi-spike with shine band!)
		cv.DrawSprite(ox+8, y, []string{
			"..OO..OOO..OO...",
			".OHLOOHLHLOOHLO.",
			"OHHLLLLHLLLLHHHO",
			"OHHHHHHHHHHHHHHO",
			"OHDHH..HH..HHDHO",
			".ODO........ODO.",
		}, pal)
	case 1: // Swept Ronin Topknot
		cv.DrawSprite(ox+9, y-1, []string{
			"....OOOOOO....",
			"...OHLLLLHO...",
			"....ODDDDO....",
			".OOOHHHHHHOOO.",
			"OHHLLLLLLLLHHO",
			"OHHH......HHHO",
			"ODO........ODO",
		}, pal)
	case 2: // Cyber Asymmetrical Undercut
		cv.DrawSprite(ox+9, y+1, []string{
			"..OOOOOOOOO...",
			".OHHLLLLLLHHO.",
			"OHHHHHHHHHHHDO",
			"OHHHHHH....DDO",
			"OHHH........OO",
		}, pal)
	case 3: // Flowing Long Locks
		cv.DrawSprite(ox+8, y+1, []string{
			"...OOOOOOOOOO...",
			"..OHHLLLLLLHHO..",
			".OHHHHHHHHHHHHO.",
			".OHHH......HHHO.",
			"OHDH........HDHO",
			"OHDH........HDHO",
			"ODDO........ODDO",
			"ODO..........ODO",
		}, pal)
	case 4: // Braided Dreads
		cv.DrawSprite(ox+8, y+1, []string{
			"..OOOOOOOOOOOO..",
			".OHLHHLHHLHHLO..",
			"OHDHHHDHHHDHHDO.",
			"ODHO..OHHO..OHDO",
			"OHDO........ODHO",
			"ODHO........OHDO",
			".OO..........OO.",
		}, pal)
	case 5: // Tousled Hacker
		cv.DrawSprite(ox+9, y+1, []string{
			".OO.OOOOOO.OO.",
			"OHLHHHHHHHHLHO",
			"OHHLLLLLLLLHHO",
			"OHHHH.HH.HHHHO",
			"ODO........ODO",
		}, pal)
	case 6: // Monk Shaved
		return
	case 7: // Twin-Crest Tails
		cv.DrawSprite(ox+7, y+1, []string{
			"OOO..OOOOOOOO..OOO",
			"OHLOOHLLLLLLHOOLHO",
			"OHDHHHHHHHHHHHHDHO",
			"ODDO.OHH..HHO.ODDO",
			"ODO...........ODO.",
		}, pal)
	}
}

func drawOutlinedHeadgear(cv *Canvas, ox int, gear string, acc DyeTriple, tick, bob int) {
	y := 5 + bob
	switch gear {
	case "visor":
		glow := "#29adff"
		hi := "#ffffff"
		if (tick/2)%2 == 0 {
			glow = "#5ce8f5"
		}
		cv.DrawSprite(ox+9, y+3, []string{
			"OOOOOOOOOOOOOO",
			"OAGGHHHHGGGGGAO",
			"OOOOOOOOOOOOOO",
		}, map[rune]string{'O': outlineHex, 'A': acc.Main, 'G': glow, 'H': hi})
	case "headphones":
		cv.FillRect(ox+11, y-2, 10, 1, "#262b38")
		cv.DrawSprite(ox+8, y+3, []string{"OAO", "OAO", "OAO"}, map[rune]string{'O': outlineHex, 'A': acc.Light})
		cv.DrawSprite(ox+21, y+3, []string{"OAO", "OAO", "OAO"}, map[rune]string{'O': outlineHex, 'A': acc.Light})
	case "circlet":
		cv.DrawSprite(ox+11, y+1, []string{
			"GGGGCWGGGG",
		}, map[rune]string{'G': "#ffec27", 'C': "#29adff", 'W': "#ffffff"})
	case "crown":
		cv.DrawSprite(ox+11, y-4, []string{
			"O..OO..O..O",
			"OG.GG.GG.GO",
			"OGGGGGGGGGO",
			"OGCRGGGGRGO",
			"OOOOOOOOOOO",
		}, map[rune]string{'O': outlineHex, 'G': "#ffec27", 'C': "#29adff", 'R': "#ff004d"})
	case "diadem":
		cv.DrawSprite(ox+9, y-4, []string{
			"W....GGGG....W",
			"WW..GGCCGG..WW",
			".WWGGGGGGGGWW.",
			"..OOOOOOOOOO..",
		}, map[rune]string{'O': outlineHex, 'G': "#ffec27", 'C': "#29adff", 'W': "#ffffff"})
	}
}

func drawOutlinedTool(cv *Canvas, ox int, tool string, acc DyeTriple, tick, bob int) {
	y := 18 + bob
	switch tool {
	case "cyberdeck":
		led := "#00e436"
		if tick%2 == 1 {
			led = "#29adff"
		}
		cv.DrawSprite(ox+22, y-2, []string{
			"...R..",
			"..ORO.",
			".OOOOO",
			".ODLDO",
			".ODLDO",
			".OOOOO",
		}, map[rune]string{'O': outlineHex, 'R': "#ff004d", 'D': "#2c354d", 'L': led})
	case "chalk":
		cv.DrawSprite(ox+22, y+1, []string{
			".WWWW.",
			"OAAAAO",
			"OADDAO",
			".OOOO.",
		}, map[rune]string{'O': outlineHex, 'W': "#ffffff", 'A': acc.Main, 'D': acc.Dark})
	case "ledger":
		cv.DrawSprite(ox+22, y-1, []string{
			"OOOOOO",
			"OGWWGO",
			"OGAAGO",
			"OGGGGO",
			"OOOOOO",
		}, map[rune]string{'O': outlineHex, 'G': "#ffec27", 'W': "#fff1e8", 'A': "#7b3cc4"})
	case "staff":
		gem := "#29adff"
		if (tick/2)%2 == 0 {
			gem = "#ffec27"
		}
		cv.DrawSprite(ox+24, 7+bob, []string{
			".OOOO.",
			"OGWWGO",
			"OGGGGO",
			".OAAO.",
			"..SS..",
			"..SS..",
			"..SS..",
			"..SS..",
			"..SS..",
			"..SS..",
			"..SS..",
			"..SS..",
			"..SS..",
			"..SS..",
		}, map[rune]string{'O': outlineHex, 'G': gem, 'W': "#ffffff", 'A': "#ffec27", 'S': "#b88400"})
	default:
		cv.FillRect(ox+12, y+3, 3, 1, "#29adff")
		cv.FillRect(ox+17, y+3, 3, 1, "#29adff")
	}
}

func drawOutlinedCompanion(cv *Canvas, ox int, comp string, tick int, compact bool) {
	if comp == "" || comp == "none" {
		return
	}
	hy := 6 + (tick/2)%2
	if compact {
		hy = 3 + (tick/2)%2
	}
	switch comp {
	case "caiman":
		py := 23 + (tick/3)%2
		if compact {
			py = 13
		}
		cv.DrawSprite(max0(ox+1), py, []string{
			"..OOOOOO..",
			".OGGRGGGO.",
			"OGGGGGGGGO",
			"OWWWWGGGGO",
			".OOOOOOOO.",
		}, map[rune]string{'O': outlineHex, 'G': "#00e436", 'R': "#ff004d", 'W': "#ffffff"})

	case "owl":
		rows := []string{
			".OO..OO.",
			"OBBBBBBO",
			"OBWBBWBO",
			"OBBYYBBO",
			".OOOOOO.",
		}
		if (tick/2)%2 == 1 {
			rows[2] = "GBWBBWBG"
		}
		cv.DrawSprite(max0(ox+1), hy, rows, map[rune]string{
			'O': outlineHex, 'B': "#cca000", 'W': "#29adff", 'Y': "#ffffff", 'G': "#ffec27",
		})

	case "probe":
		ring := "#29adff"
		if tick%2 == 0 {
			ring = "#94ecff"
		}
		cv.DrawSprite(minW(cv.W-8, ox+23), hy-1, []string{
			"..RRRR..",
			".OOOOOO.",
			"RODRRDOR",
			".OOOOOO.",
			"..RRRR..",
		}, map[rune]string{'O': outlineHex, 'D': "#49587d", 'R': ring})

	case "phoenix":
		cv.DrawSprite(max0(ox+1), hy-1, []string{
			"..YYYY..",
			"OOYYYYOO",
			"ROOYYOOR",
			"..OOOO..",
			"...RR...",
		}, map[rune]string{'O': "#ffa300", 'Y': "#ffec27", 'R': "#ff004d"})
	}
}

// ── Detailed Outlined 20x14 Pixel Boss Monsters (Tab 1 & Tab 4) ───────────────

func RenderBossPixelSprite(projectID int64, bossHPPct int, tick int) string {
	cv := New(20, 14)
	cv.FillStarfieldBackdrop(4, tick) // Dramatic crimson eclipse arena backdrop!

	if bossHPPct <= 0 {
		cv.DrawSprite(4, 3, []string{
			".O...OO...O.",
			"OGO.OGGO.OGO",
			"OGGGGGGGGGGO",
			"OGCRGGGGRCGO",
			"OGGGGGGGGGGO",
			".OOOOOOOOOO.",
		}, map[rune]string{'O': outlineHex, 'G': "#ffec27", 'C': "#29adff", 'R': "#ff004d"})
		return cv.Render()
	}

	bob := (tick / 3) % 2
	core := "#ff004d"
	armor := "#7e2553"
	hi := "#ff77a8"
	if bossHPPct <= 35 && tick%2 == 0 {
		core = "#ffec27"
		hi = "#ffffff"
	}

	switch int(projectID) % 4 {
	case 0: // Mecha-Colossus
		cv.DrawSprite(3, 2+bob, []string{
			"...OOOOOOOO...",
			"..OHHHHHHHHO..",
			".OAAAAAAAAAAO.",
			"OAAOCCWWCCOAAO",
			"OAAACCCCCCAACO",
			"OAAOAAAAAAOAAO",
			".OO.OO..OO.OO.",
			"....OO..OO....",
		}, map[rune]string{'O': outlineHex, 'A': armor, 'H': hi, 'C': core, 'W': "#ffffff"})
	case 1: // Void Kraken
		cv.DrawSprite(3, 2+bob, []string{
			"...OOOOOOOO...",
			"..OHHAAAAHHO..",
			".OAAAAAAAAAAO.",
			".OACWAAAACWAO.",
			"..OAAAAAAAAO..",
			".OA.OO..OO.AO.",
			"OO..O....O..OO",
		}, map[rune]string{'O': outlineHex, 'A': "#3b5dc9", 'H': "#94ecff", 'C': core, 'W': "#ffffff"})
	case 2: // Cyber-Wyrm
		cv.DrawSprite(2, 2+bob, []string{
			"GG..OOOOOOOO..GG",
			"OGGOAAAAAAAAOGGO",
			".OOACWAAACWAOO..",
			"...OAAAAAAAAO...",
			"....OOWWWWOO....",
			"...OAAAAAAAAO...",
			"....OOOOOOOO....",
		}, map[rune]string{'O': outlineHex, 'A': "#169c65", 'G': "#ffec27", 'C': core, 'W': "#ffffff"})
	default: // Quantum Beholder
		cv.DrawSprite(3, 2+bob, []string{
			".G..OOOOOOOO..G.",
			".OO.OAAAAAAO.OO.",
			"..OOOWWWWWWWOOO.",
			"..OAWWWCCWWWAO..",
			"..OOOWWWWWWWOOO.",
			"....OAAAAAAO....",
			"....OO.OO.OO....",
		}, map[rune]string{'O': outlineHex, 'A': "#7b3cc4", 'G': "#29adff", 'W': "#ffffff", 'C': core})
	}
	return cv.Render()
}

func clampIdx(v, n int) int {
	if n <= 0 {
		return 0
	}
	v %= n
	if v < 0 {
		v += n
	}
	return v
}

func max0(v int) int {
	if v < 0 {
		return 0
	}
	return v
}

func minW(a, b int) int {
	if a < b {
		return a
	}
	return b
}
