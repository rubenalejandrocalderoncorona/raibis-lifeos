package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/service"
	"github.com/raibis/raibis-go/internal/storage"
	"github.com/raibis/raibis-go/internal/vault"
)

func TestAllEightViewsPixelArtCreatorAndCrossProcessReactivity(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "tui_test.db")
	vltPath := filepath.Join(tmp, "vault")

	store, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	// Create a Boss Project so Tab 4 renders the procedural Pixel Boss Monster
	_, _ = store.CreateProject(&domain.Project{Title: "Void Kraken Gateway", Status: domain.StatusActive})

	vlt, err := vault.New(vltPath)
	if err != nil {
		t.Fatalf("vault.New: %v", err)
	}

	app := NewGame(store, vlt, dbPath, "hermes")
	msg := app.reloadAllCmd()()
	m, _ := app.Update(msg)
	app = m.(*App)

	sizes := []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 160, Height: 48}}
	for _, sz := range sizes {
		_, _ = app.Update(sz)
		for tab := 0; tab < tabCount; tab++ {
			app.currentTab = tab
			rendered := app.View()
			if rendered == "" || strings.Contains(rendered, "Fatal Error") {
				t.Fatalf("tab %d (%s) failed to render at %dx%d", tab+1, tabNames[tab], sz.Width, sz.Height)
			}
		}

		// Verify Kanban 5-column mode in Tab 2
		app.currentTab = tabQuests
		app.questKanbanMode = true
		if kb := app.View(); !strings.Contains(kb, "BACKLOG") || !strings.Contains(kb, "REVIEW") {
			t.Fatalf("expected 5-column Kanban headers in Quests tab")
		}
		app.questKanbanMode = false

		// Verify all 6 sub-modes in Tab 6 (including Creator Studio & Evolution Chain) render half-block pixel art
		app.currentTab = tabCharacter
		for sub := 0; sub < charSubModeCount; sub++ {
			app.charSubMode = sub
			cv := app.View()
			if !strings.Contains(cv, "▀") && !strings.Contains(cv, "█") {
				t.Fatalf("expected half-block pixel art in Character sub-mode %d", sub)
			}
		}

		// Verify Citadel Cutaway Pixel Room in Tab 7
		app.currentTab = tabSanctuary
		if sv := app.View(); !strings.Contains(sv, "▀") && !strings.Contains(sv, "█") {
			t.Fatalf("expected half-block pixel art in Sanctuary cutaway")
		}
		if sz.Width == 80 {
			_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
			if shop := app.View(); !strings.Contains(shop, "SOVEREIGN QUARTERMASTER") || !strings.Contains(shop, "View Citadel") {
				t.Fatal("expected narrow Sanctuary shop and return shortcut")
			}
			_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
			if scene := app.View(); !strings.Contains(scene, "OBSERVATION DECK") || !strings.Contains(scene, "Open Shop") {
				t.Fatal("expected narrow Sanctuary scene and shop shortcut")
			}
		}
	}

	// Test Character Creator Studio randomization & persistence into SQLite avatar_json
	app.currentTab = tabCharacter
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	chSaved, err := store.GetCharacterState()
	if err != nil || chSaved.AvatarJSON == "" || chSaved.AvatarJSON == "{}" {
		t.Fatalf("expected randomized AvatarJSON persisted to SQLite, got %q (err=%v)", chSaved.AvatarJSON, err)
	}

	// Simulate external Agent Harness (Hermes) mutating SQLite via a second connection
	extStore, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("extStore open: %v", err)
	}
	defer extStore.Close()
	extRPG := service.NewRPGService(extStore)
	sp := 5
	tk := &domain.Task{Title: "Agent Created Quest", Status: domain.StatusDone, Priority: domain.PriorityHigh, StoryPoints: &sp, Category: "agentic"}
	tid, _ := extStore.CreateTask(tk)
	tk.ID = tid
	_, _ = extRPG.OnTaskCompleted(tk)

	// Advance 4 animation frames (4 x 250ms = 1.0s) -> PRAGMA data_version triggers external reload!
	for i := 0; i < 4; i++ {
		_, _ = app.Update(tickSecondMsg(time.Now()))
	}
	extMsg := app.loadStateCmd(true)()
	_, _ = app.Update(extMsg)
	if !strings.Contains(app.toastMsg, "Hermes Sync") {
		t.Fatalf("expected live Hermes Sync toast banner, got %q", app.toastMsg)
	}
}
