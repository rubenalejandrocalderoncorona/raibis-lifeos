package main

import (
	"path/filepath"
	"testing"

	"github.com/raibis/raibis-go/internal/domain"
)

func TestMCPToolsEndToEnd(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "mcp_test.db")

	tools := mcpToolCatalog()
	if len(tools) < 7 {
		t.Fatalf("expected >=7 MCP tools, got %d", len(tools))
	}

	// 1. lifeos_get_hud
	hudRaw, err := executeMCPTool(dbPath, "lifeos_get_hud", map[string]any{})
	if err != nil {
		t.Fatalf("lifeos_get_hud: %v", err)
	}
	hud := hudRaw.(*domain.CharacterHUD)
	if hud.Profile.Slug != "principal_ai_ascendant" || len(hud.Attributes) != 6 {
		t.Fatalf("unexpected default HUD profile: %+v", hud.Profile)
	}

	// 2. lifeos_manage_tasks (capture + complete)
	capRaw, err := executeMCPTool(dbPath, "lifeos_manage_tasks", map[string]any{
		"action":       "capture",
		"capture_text": "Build MCP stdio bridge ~5sp #urgent %mcp !2026-12-15",
	})
	if err != nil {
		t.Fatalf("capture task via MCP: %v", err)
	}
	captured := capRaw.(*domain.Task)

	_, err = executeMCPTool(dbPath, "lifeos_manage_tasks", map[string]any{
		"action": "complete",
		"id":     float64(captured.ID),
	})
	if err != nil {
		t.Fatalf("complete task via MCP: %v", err)
	}

	// Verify HUD reflects +60 XP (5 SP * 12 XP)
	hudAfterRaw, _ := executeMCPTool(dbPath, "lifeos_get_hud", map[string]any{})
	hudAfter := hudAfterRaw.(*domain.CharacterHUD)
	if hudAfter.Character.TotalXP != 60 {
		t.Fatalf("expected 60 XP after 5 SP task completion, got %d", hudAfter.Character.TotalXP)
	}
}
