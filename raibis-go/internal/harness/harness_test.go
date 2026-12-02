package harness

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/raibis/raibis-go/internal/storage"
)

func TestHarnessAgnosticResolutionAndExecution(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "harness_test.db")
	store, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	// 1. Default MUST be Hermes
	h := Resolve("", store)
	if h.ID() != "hermes" || h.DisplayName() != "Hermes" {
		t.Fatalf("expected default harness hermes, got %s (%s)", h.ID(), h.DisplayName())
	}
	if got := strings.Join(h.TUICommand(), " "); got != "hermes --tui" {
		t.Fatalf("expected hermes --tui, got %q", got)
	}
	if !strings.HasSuffix(h.SkillInstallPath("/Users/test"), ".hermes/skills/raibis-lifeos/SKILL.md") {
		t.Fatalf("unexpected skill path: %s", h.SkillInstallPath("/Users/test"))
	}

	// 2. Persist alternative harness in SQLite app_settings
	_ = store.SetSetting("agent_harness", "claude")
	hClaude := Resolve("", store)
	if hClaude.ID() != "claude" || !strings.HasSuffix(hClaude.SkillInstallPath("/Users/test"), ".claude/skills/raibis-lifeos/SKILL.md") {
		t.Fatalf("expected claude harness from DB setting, got %s", hClaude.ID())
	}

	// 3. Custom query command override works with any binary (e.g. /bin/echo)
	_ = store.SetSetting("agent_harness_query_cmd", "echo CoPilotReply:{prompt}")
	hCustom := Resolve("custom", store)
	out, err := hCustom.Query(context.Background(), "PlanSprint")
	if err != nil {
		t.Fatalf("custom harness Query failed: %v", err)
	}
	if out != "CoPilotReply:PlanSprint" {
		t.Fatalf("unexpected custom query output: %q", out)
	}
}
