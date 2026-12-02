package pixel

import (
	"github.com/raibis/raibis-go/internal/domain"
)

// RenderCitadelCutaway draws a 54x26 pixel (54 cols x 13 rows) Rebels-in-the-Sky style
// cutaway spaceship/headquarters deck with live animated modules & your mini character!
func RenderCitadelCutaway(sanc *domain.RPGSanctuaryState, inv []*domain.RPGInventoryItem, ch *domain.RPGCharacterState, tick int) string {
	cv := New(54, 26)
	archTier := 1
	if sanc != nil && sanc.ArchitectureTier > 0 {
		archTier = sanc.ArchitectureTier
	}

	owned := make(map[string]bool)
	trophyCount := 0
	for _, it := range inv {
		if it.Quantity > 0 {
			owned[it.ItemKey] = true
			if it.Category == "trophy" {
				trophyCount++
			}
		}
	}

	// 1. Exterior Cosmic Starfield (visible through panoramic bridge windows!)
	cv.FillStarfieldBackdrop(0, tick)

	// 2. Interior Hull Walls & Deck Floor (expands & upgrades materials across Tiers 1..5)
	wallCol := "#1b2436"
	trimCol := "#33415c"
	floorMain := "#141a29"
	floorTile := "#1e273d"
	if archTier >= 3 {
		wallCol = "#1e2942"
		trimCol = "#3b5dc9"
	}
	if archTier >= 5 {
		trimCol = "#e6a817" // Ascendant Sovereign Gold hull trim!
	}

	// Outer hull shell
	cv.FillRect(1, 2, 52, 22, wallCol)
	cv.DrawRectOutline(0, 1, 54, 24, trimCol)

	// Checkered deck floor (y = 18..23)
	cv.FillRect(1, 18, 52, 6, floorMain)
	for y := 18; y < 24; y += 2 {
		for x := 2; x < 52; x += 4 {
			cv.FillRect(x+(y%4), y, 2, 1, floorTile)
		}
	}

	// Panoramic Starfield Viewport Window(s) in back wall!
	winX, winW := 18, 18
	if archTier == 1 {
		winX, winW = 22, 10 // Small basement/bunker skylight
	} else if archTier >= 4 {
		winX, winW = 10, 34 // Massive Orbital Bridge panoramic glass!
	}
	// Cut window back to live starfield + glass frame
	for y := 4; y < 12; y++ {
		for x := winX; x < winX+winW; x++ {
			bg := "#060a17"
			if (x*7+y*13+tick)%19 == 0 {
				bg = "#fff1e8"
			} else if (x*3+y*5)%17 == 0 {
				bg = "#29adff"
			}
			cv.Set(x, y, bg)
		}
	}
	cv.DrawRectOutline(winX-1, 3, winW+2, 10, trimCol)
	// Distant ringed planet in orbital viewport at Tier 3+
	if archTier >= 3 {
		px, py := winX+winW-7, 6
		cv.FillRect(px, py, 3, 3, "#ff77a8")
		cv.FillRect(px-1, py+1, 5, 1, "#ffec27")
	}

	// 3. Always-Present Core Command Desk (left-center, x=14..22, y=13..18)
	scrCol := "#00e436"
	if (tick/3)%2 == 1 {
		scrCol = "#29adff"
	}
	cv.DrawSprite(14, 13, []string{
		".BBBB.BBBB.",
		".BSSB.BSSB.",
		".BBBB.BBBB.",
		"DDDDDDDDDDD",
		"DD.......DD",
		"DD.......DD",
	}, map[rune]string{'B': "#22252e", 'S': scrCol, 'D': "#5c3c24"})

	// 4. Precision Espresso Station (on side counter, x=9..12, y=14..18)
	if owned["mod_espresso"] {
		steamY := 12 - (tick % 2)
		cv.Set(10, steamY, "#fff1e8")
		cv.DrawSprite(9, 14, []string{
			"RRRR",
			"RSSR",
			"DDDD",
			"D..D",
		}, map[rune]string{'R': "#d91e49", 'S': "#c2c3c7", 'D': "#4a3020"})
	}

	// 5. Systems DAG Glassboard (wall-mounted left, x=4..11, y=5..10)
	if owned["mod_whiteboard"] {
		cv.FillRect(4, 5, 8, 5, "#112b40")
		cv.DrawRectOutline(4, 5, 8, 5, "#29adff")
		cv.Set(6, 7, "#ffec27")
		cv.Set(8, 6, "#00e436")
		cv.Set(9, 8, "#ff77a8")
	}

	// 6. 8x GPU Server Cluster Rack (left bay, x=3..7, y=11..18)
	if owned["mod_gpu_rack"] {
		l1, l2 := "#00e436", "#29adff"
		if tick%2 == 1 {
			l1, l2 = "#29adff", "#ffec27"
		}
		cv.DrawSprite(3, 11, []string{
			"RRRRR",
			"R121R",
			"RRRRR",
			"R212R",
			"RRRRR",
			"R112R",
			"RRRRR",
		}, map[rune]string{'R': "#22252e", '1': l1, '2': l2})
	}

	// 7. Second-Brain Zettelkasten Bookshelf (x=26..31, y=12..18)
	if owned["mod_library"] {
		cv.DrawSprite(26, 12, []string{
			"WWWWWW",
			"WRGBYW",
			"WWWWWW",
			"WCYRMW",
			"WWWWWW",
			"WGBRCW",
		}, map[rune]string{
			'W': "#6e472b", 'R': "#ff004d", 'G': "#00e436",
			'B': "#29adff", 'Y': "#ffec27", 'C': "#ff77a8", 'M': "#a864ff",
		})
	}

	// 8. 40° Home Bouldering Woody Wall / Hangboard (right wing, x=44..51, y=6..18)
	if owned["mod_woody_wall"] {
		cv.DrawSprite(44, 7, []string{
			"WWWWWWW",
			"WP..YWW",
			"WW.C.WW",
			"WG..PWW",
			"WW.Y.WW",
			"WC..GWW",
			"WWWWWWW",
			"MMMMMMM",
		}, map[rune]string{
			'W': "#8a5a36", 'P': "#ff77a8", 'Y': "#ffec27",
			'C': "#29adff", 'G': "#00e436", 'M': "#1d2b53",
		})
	} else if owned["mod_hangboard"] {
		cv.FillRect(45, 9, 5, 2, "#c68642")
	}

	// 9. Biometric Stasis Recovery Pod (right lab, x=38..42, y=11..18)
	if owned["mod_recovery_pod"] {
		podGlow := "#29adff"
		if (tick/2)%2 == 0 {
			podGlow = "#7df9ff"
		}
		cv.DrawSprite(38, 11, []string{
			".TTT.",
			"TGGGT",
			"TGGGT",
			"TGGGT",
			"TGGGT",
			"TTTTT",
			"TTTTT",
		}, map[rune]string{'T': "#8f9bb0", 'G': podGlow})
	}

	// 10. Hydroponic Hinoki Bonsai (x=33..36, y=14..18)
	if owned["mod_zen_bonsai"] {
		cv.DrawSprite(33, 14, []string{
			".GGG.",
			"GGGGG",
			"..B..",
			".PPP.",
		}, map[rune]string{'G': "#00e436", 'B': "#7a4828", 'P': "#b85c00"})
	}

	// 11. Autonomous Agentic Quantum Core (center ceiling/pedestal, x=25..29, y=5..10)
	if owned["mod_quantum_core"] {
		qCol := "#c47aff"
		if tick%2 == 0 {
			qCol = "#ffec27"
		}
		cv.DrawSprite(25, 5, []string{
			"..Q..",
			".QQQ.",
			"QQWQQ",
			".QQQ.",
			"..Q..",
		}, map[rune]string{'Q': qCol, 'W': "#fff1e8"})
	}

	// 12. Sovereign Trophy Pedestals along foreground gallery (y=20..23)
	displayTrophies := trophyCount
	if displayTrophies > 5 {
		displayTrophies = 5
	}
	for i := 0; i < displayTrophies; i++ {
		tx := 6 + i*5
		cv.DrawSprite(tx, 20, []string{
			"GGG",
			".G.",
			"PPP",
		}, map[rune]string{'G': "#ffec27", 'P': "#4a5163"})
	}

	// 13. Draw the Player's Customized Mini Character standing on the Citadel Deck!
	if ch != nil {
		av := ch.ParseAvatar()
		skin := SkinPalettes[clampIdx(av.SkinTone, len(SkinPalettes))].Main
		hair := HairPalettes[clampIdx(av.HairColor, len(HairPalettes))].Main
		prim := DyePalettes[clampIdx(av.PrimaryDye, len(DyePalettes))].Main
		eye := EyeColors[clampIdx(av.EyeColor, len(EyeColors))].Hex
		py := 15
		if (tick/4)%2 == 1 {
			py = 14
		}
		cv.DrawSprite(21, py, []string{
			".HHHH.",
			".SEES.",
			".SSSS.",
			"PPPPPP",
			"PPPPPP",
			".BB.BB",
		}, map[rune]string{'H': hair, 'S': skin, 'E': eye, 'P': prim, 'B': "#101217"})
	}

	return cv.Render()
}
