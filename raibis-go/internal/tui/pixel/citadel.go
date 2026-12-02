package pixel

import "github.com/raibis/raibis-go/internal/domain"

// RenderCitadelCutaway paints three distinct rooms on a true-colour half-block canvas.
// Equipment is drawn in fixed, separate locations so purchases remain recognizable.
func RenderCitadelCutaway(sanc *domain.RPGSanctuaryState, inv []*domain.RPGInventoryItem, ch *domain.RPGCharacterState, tick int) string {
	return RenderCitadelCutawayScaled(sanc, inv, ch, tick, 1)
}

// RenderCitadelCutawayScaled enlarges the scene while retaining crisp edges.
func RenderCitadelCutawayScaled(sanc *domain.RPGSanctuaryState, inv []*domain.RPGInventoryItem, ch *domain.RPGCharacterState, tick, scale int) string {
	cv := New(68, 32)
	tier := 1
	if sanc != nil && sanc.ArchitectureTier > 0 {
		tier = sanc.ArchitectureTier
	}
	owned := make(map[string]bool)
	trophies := 0
	for _, item := range inv {
		if item == nil || item.Quantity <= 0 {
			continue
		}
		owned[item.ItemKey] = true
		if item.Category == "trophy" {
			trophies++
		}
	}

	// The building silhouette encloses three differently coloured rooms.
	cv.FillRect(0, 0, 68, 32, "#080d1b")
	cv.FillRect(1, 1, 66, 29, "#334d68")
	cv.FillRect(2, 2, 64, 26, "#111b30")
	cv.FillRect(3, 3, 18, 22, "#263545")  // workshop
	cv.FillRect(23, 3, 22, 22, "#14283c") // bridge
	cv.FillRect(47, 3, 18, 22, "#253646") // sanctuary
	trim := "#78bfd0"
	if tier >= 3 {
		trim = "#aa9be3"
	}
	if tier >= 5 {
		trim = "#f7c969"
	}
	cv.FillRect(2, 2, 64, 1, trim)
	cv.FillRect(2, 26, 64, 1, trim)
	cv.FillRect(21, 3, 2, 23, "#526b80")
	cv.FillRect(45, 3, 2, 23, "#526b80")
	cv.FillRect(3, 27, 62, 2, "#152638")
	for x := 4; x < 64; x += 8 {
		cv.FillRect(x, 28, 5, 1, "#385268")
	}

	// Beveled floor edges and converging seams suggest depth behind the rooms.
	for i := 0; i < 4; i++ {
		cv.Set(4+i, 24+i/2, "#6a8792")
		cv.Set(63-i, 24+i/2, "#6a8792")
		cv.Set(25+i, 24+i/2, "#567388")
		cv.Set(42-i, 24+i/2, "#567388")
	}
	cv.FillRect(4, 30, 60, 1, "#0d1725")
	cv.FillRect(7, 29, 54, 1, "#708ba0")

	// Oversized central viewport, with a planet and fixed stars. The reflection
	// and frame provide depth while keeping the foreground readable.
	cv.FillRect(25, 4, 18, 11, "#070f26")
	cv.DrawRectOutline(24, 3, 20, 13, "#74b8d4")
	for _, star := range [][2]int{{26, 5}, {30, 7}, {34, 5}, {28, 11}, {40, 5}, {41, 12}, {32, 13}} {
		col := "#8ecde4"
		if (tick+star[0])%8 == 0 {
			col = "#fff1d0"
		}
		cv.Set(star[0], star[1], col)
	}
	cv.DrawSprite(34, 7, []string{
		"...LLL...", "..LMMMM..", ".LMMMHMM.", "RRRMMMRRR", ".LMMMMML.", "..LLLLL..",
	}, map[rune]string{'L': "#a389df", 'M': "#635ea9", 'H': "#f1c6b2", 'R': "#f5cb88"})
	cv.FillRect(25, 14, 18, 1, "#2a718e")

	// Left workshop: workbench and panels are present even for a new player.
	cv.FillRect(5, 5, 13, 8, "#152638")
	cv.DrawRectOutline(5, 5, 13, 8, "#638295")
	cv.DrawSprite(7, 7, []string{"AA..A..AA", ".A.A.A.A.", ".AAAAAAA.", "...A.A..."}, map[rune]string{'A': "#54b9c6"})
	cv.FillRect(4, 21, 16, 2, "#c08759")
	cv.FillRect(5, 23, 2, 3, "#72523f")
	cv.FillRect(17, 23, 2, 3, "#72523f")
	cv.DrawSprite(9, 16, []string{".OOOOOO.", ".OCCCCO.", ".OCWCCO.", ".OOOOOO.", "...TT..."}, map[rune]string{'O': "#111823", 'C': "#3e8fa6", 'W': "#a3f4ed", 'T': "#8ca1ad"})
	if owned["mod_whiteboard"] {
		cv.DrawSprite(7, 6, []string{"W..W..W..W", ".WW.WW.WW.", "..W..W...."}, map[rune]string{'W': "#e6d590"})
	}
	if owned["mod_espresso"] {
		cv.DrawSprite(4, 17, []string{".RRR.", "RWRWR", "RGGGR", "RRRRR"}, map[rune]string{'R': "#e86b61", 'W': "#ffe5c4", 'G': "#40596c"})
		cv.Set(6, 15, "#ebf9fa")
	}
	if owned["mod_gpu_rack"] {
		cv.DrawSprite(16, 14, []string{"OOOO", "OCCO", "OOOO", "OGGO", "OOOO", "OCCO", "OOOO"}, map[rune]string{'O': "#101a2b", 'C': "#70e9e0", 'G': "#8adc81"})
	}
	if owned["mod_sec_vault"] {
		cv.DrawSprite(4, 8, []string{"GGGG", "GCCG", "GCGG", "GGGG"}, map[rune]string{'G': "#ecbd65", 'C': "#394f66"})
	}

	// Central bridge: console, holographic optional modules and operator.
	cv.DrawSprite(26, 18, []string{".OOOOOOOOOOOOOO.", ".OCCCC..CCCCCCO.", ".OCCWC..CWWCCCO.", ".OOOOOOOOOOOOOO.", "DDDDDDDDDDDDDDDD", "DD............DD"}, map[rune]string{'O': "#111a2a", 'C': "#36a5bb", 'W': "#c4f8ed", 'D': "#8196a1"})
	if owned["mod_telemetry"] {
		cv.DrawSprite(25, 9, []string{".CCC.", "CGGGC", "CGCGC", ".CCC."}, map[rune]string{'C': "#75f6ec", 'G': "#3c9b9b"})
	}
	if owned["mod_quantum_core"] {
		cv.DrawSprite(37, 9, []string{"..W..", ".WGW.", "WGCGW", ".WGW.", "..W.."}, map[rune]string{'W': "#ffe4a1", 'G': "#c68bef", 'C': "#ffffff"})
	}
	if ch != nil {
		av := ch.ParseAvatar()
		pal := map[rune]string{'H': HairPalettes[clampIdx(av.HairColor, len(HairPalettes))].Main, 'S': SkinPalettes[clampIdx(av.SkinTone, len(SkinPalettes))].Main, 'E': EyeColors[clampIdx(av.EyeColor, len(EyeColors))].Hex, 'P': DyePalettes[clampIdx(av.PrimaryDye, len(DyePalettes))].Main, 'O': "#0a1220", 'L': "#b8d8dd"}
		cv.DrawSprite(31, 17, []string{".OHHHO.", ".HSSSH.", ".OSESO.", "..SSS..", ".OPPPO.", "OPPLPPO", ".OPPPO.", ".OO.OO."}, pal)
	}

	// Right room: rest area and an illuminated alcove for purchased objects.
	cv.FillRect(49, 5, 14, 9, "#193b41")
	cv.DrawRectOutline(49, 5, 14, 9, "#82c6a9")
	cv.DrawSprite(51, 7, []string{"...G......", "..GGG.....", ".GGGGG..G.", "...T...GGG", "...T....T.", "WWWWWWWWWW"}, map[rune]string{'G': "#60be94", 'T': "#bc936b", 'W': "#72a797"})
	cv.DrawSprite(50, 19, []string{".OOOOOOOOOO.", "OBBBBBBBBBBO", "OBWWWWWWWBBO", "OOOOOOOOOOOO", "..O......O.."}, map[rune]string{'O': "#334c5b", 'B': "#79a5a6", 'W': "#d6d1b5"})
	if owned["mod_library"] {
		cv.DrawSprite(47, 15, []string{"OOOOO", "ORBYO", "OOOOO", "OGPRO", "OOOOO", "OBGYO"}, map[rune]string{'O': "#805d46", 'R': "#e79580", 'B': "#88cde0", 'Y': "#f0ce79", 'G': "#88c88e", 'P': "#bda0dc"})
	}
	if owned["mod_recovery_pod"] {
		cv.DrawSprite(58, 14, []string{".OOOO.", "OCWWCO", "OCWWCO", "OCWWCO", "OCCCCO", ".OOOO."}, map[rune]string{'O': "#b0c4cb", 'C': "#4cb7c0", 'W': "#b6fcf4"})
	}
	if owned["mod_zen_bonsai"] {
		cv.DrawSprite(54, 15, []string{".GGG.", "GGGGG", "..T..", ".PPP."}, map[rune]string{'G': "#96db8a", 'T': "#b3855f", 'P': "#cf9d74"})
	}
	if owned["mod_hangboard"] || owned["mod_woody_wall"] {
		cv.DrawSprite(59, 7, []string{"YYYY", "YGGY", "YCYY", "YGY Y"}, map[rune]string{'Y': "#d4a976", 'G': "#ef7d84", 'C': "#7ed5e2"})
	}
	if owned["mod_trophy_hall"] {
		cv.FillRect(48, 3, 16, 1, "#f2d07b")
	}
	for i := 0; i < trophies && i < 5; i++ {
		cv.DrawSprite(25+i*4, 27, []string{"GGG", ".G."}, map[rune]string{'G': "#ffe08a"})
	}
	return cv.Scale(scale).Render()
}
