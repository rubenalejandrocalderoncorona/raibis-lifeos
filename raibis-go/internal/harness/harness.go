package harness

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/storage"
)

// Harness abstracts any external AI Agent CLI/TUI harness (defaulting to Hermes,
// while supporting Claude Code, Codex, Gemini CLI, OpenCode, or any custom CLI).
type Harness interface {
	ID() string
	DisplayName() string
	Query(ctx context.Context, prompt string) (string, error)
	TUICommand() []string
	SkillInstallPath(homeDir string) string
	BinaryAvailable() bool
}

// Config describes a concrete CLI/TUI agent harness driver.
type Config struct {
	DriverID    string   `json:"id"`
	Name        string   `json:"name"`
	QueryBinary string   `json:"query_binary"`
	QueryArgs   []string `json:"query_args"` // Use "{prompt}" placeholder or trailing arg
	TUIBinary   string   `json:"tui_binary"`
	TUIArgs     []string `json:"tui_args"`
	SkillRelDir string   `json:"skill_rel_dir"`
}

type cliHarness struct {
	cfg Config
}

// Presets returns all built-in harness configurations, with "hermes" first as default.
func Presets() []Config {
	return []Config{
		{
			DriverID:    "hermes",
			Name:        "Hermes",
			QueryBinary: "hermes",
			QueryArgs:   []string{"chat", "-q", "{prompt}"},
			TUIBinary:   "hermes",
			TUIArgs:     []string{"--tui"},
			SkillRelDir: filepath.Join(".hermes", "skills", "raibis-lifeos"),
		},
		{
			DriverID:    "claude",
			Name:        "Claude Code",
			QueryBinary: "claude",
			QueryArgs:   []string{"-p", "{prompt}"},
			TUIBinary:   "claude",
			TUIArgs:     nil,
			SkillRelDir: filepath.Join(".claude", "skills", "raibis-lifeos"),
		},
		{
			DriverID:    "codex",
			Name:        "Codex CLI",
			QueryBinary: "codex",
			QueryArgs:   []string{"exec", "{prompt}"},
			TUIBinary:   "codex",
			TUIArgs:     nil,
			SkillRelDir: filepath.Join(".codex", "skills", "raibis-lifeos"),
		},
		{
			DriverID:    "gemini",
			Name:        "Gemini CLI",
			QueryBinary: "gemini",
			QueryArgs:   []string{"-p", "{prompt}"},
			TUIBinary:   "gemini",
			TUIArgs:     nil,
			SkillRelDir: filepath.Join(".gemini", "skills", "raibis-lifeos"),
		},
		{
			DriverID:    "opencode",
			Name:        "OpenCode",
			QueryBinary: "opencode",
			QueryArgs:   []string{"run", "{prompt}"},
			TUIBinary:   "opencode",
			TUIArgs:     nil,
			SkillRelDir: filepath.Join(".config", "opencode", "skills", "raibis-lifeos"),
		},
	}
}

// Resolve selects and configures the active Agent Harness:
//   1. explicitName (e.g. --harness flag)
//   2. LIFEOS_HARNESS environment variable
//   3. SQLite app_settings["agent_harness"]
//   4. Default: "hermes"
// Also applies LIFEOS_HARNESS_QUERY_CMD / LIFEOS_HARNESS_TUI_CMD overrides if set.
func Resolve(explicitName string, store storage.Storage) Harness {
	name := strings.ToLower(strings.TrimSpace(explicitName))
	if name == "" {
		name = strings.ToLower(strings.TrimSpace(os.Getenv("LIFEOS_HARNESS")))
	}
	if name == "" && store != nil {
		if saved, ok, _ := store.GetSetting("agent_harness"); ok && strings.TrimSpace(saved) != "" {
			name = strings.ToLower(strings.TrimSpace(saved))
		}
	}
	if name == "" {
		name = "hermes"
	}

	cfg := findPreset(name)

	// Apply custom query command override (env or DB setting)
	queryOverride := strings.TrimSpace(os.Getenv("LIFEOS_HARNESS_QUERY_CMD"))
	if queryOverride == "" && store != nil {
		if saved, ok, _ := store.GetSetting("agent_harness_query_cmd"); ok {
			queryOverride = strings.TrimSpace(saved)
		}
	}
	if queryOverride != "" {
		parts := strings.Fields(queryOverride)
		if len(parts) > 0 {
			cfg.QueryBinary = parts[0]
			cfg.QueryArgs = parts[1:]
		}
	}

	// Apply custom TUI command override (env or DB setting)
	tuiOverride := strings.TrimSpace(os.Getenv("LIFEOS_HARNESS_TUI_CMD"))
	if tuiOverride == "" && store != nil {
		if saved, ok, _ := store.GetSetting("agent_harness_tui_cmd"); ok {
			tuiOverride = strings.TrimSpace(saved)
		}
	}
	if tuiOverride != "" {
		parts := strings.Fields(tuiOverride)
		if len(parts) > 0 {
			cfg.TUIBinary = parts[0]
			cfg.TUIArgs = parts[1:]
		}
	}

	return &cliHarness{cfg: cfg}
}

func findPreset(id string) Config {
	for _, p := range Presets() {
		if p.DriverID == id {
			return p
		}
	}
	return Config{
		DriverID:    id,
		Name:        strings.ToUpper(id[:1]) + id[1:],
		QueryBinary: id,
		QueryArgs:   []string{"{prompt}"},
		TUIBinary:   id,
		SkillRelDir: filepath.Join("." + id, "skills", "raibis-lifeos"),
	}
}

func (h *cliHarness) ID() string          { return h.cfg.DriverID }
func (h *cliHarness) DisplayName() string { return h.cfg.Name }

func (h *cliHarness) BinaryAvailable() bool {
	_, err := exec.LookPath(h.cfg.QueryBinary)
	return err == nil
}

func (h *cliHarness) TUICommand() []string {
	out := []string{h.cfg.TUIBinary}
	out = append(out, h.cfg.TUIArgs...)
	return out
}

func (h *cliHarness) SkillInstallPath(homeDir string) string {
	if custom := strings.TrimSpace(os.Getenv("LIFEOS_HARNESS_SKILL_PATH")); custom != "" {
		return custom
	}
	return filepath.Join(homeDir, h.cfg.SkillRelDir, "SKILL.md")
}

func (h *cliHarness) Query(ctx context.Context, prompt string) (string, error) {
	binPath, err := exec.LookPath(h.cfg.QueryBinary)
	if err != nil {
		return "", fmt.Errorf(
			"%s CLI (%q) not found on PATH. Install %s, switch harness (Tab in Ctrl+H drawer or LIFEOS_HARNESS=<hermes|claude|codex|gemini>), or set LIFEOS_HARNESS_QUERY_CMD",
			h.cfg.Name, h.cfg.QueryBinary, h.cfg.Name,
		)
	}

	var args []string
	replaced := false
	for _, a := range h.cfg.QueryArgs {
		if strings.Contains(a, "{prompt}") {
			args = append(args, strings.ReplaceAll(a, "{prompt}", prompt))
			replaced = true
		} else {
			args = append(args, a)
		}
	}
	if !replaced {
		args = append(args, prompt)
	}

	qCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	cmd := exec.CommandContext(qCtx, binPath, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	out := strings.TrimSpace(stdout.String())
	if err != nil {
		errTxt := strings.TrimSpace(stderr.String())
		if errTxt != "" {
			return out, fmt.Errorf("%s failed: %s", h.cfg.Name, errTxt)
		}
		return out, fmt.Errorf("%s failed: %w", h.cfg.Name, err)
	}
	if out == "" {
		out = strings.TrimSpace(stderr.String())
	}
	return out, nil
}

// BuildCoPilotPrompt injects concise, data-driven Character HUD context into a user query
// so any AI harness (Hermes, Claude, Codex, Gemini, etc.) can act as an accurate Game Master.
func BuildCoPilotPrompt(hud *domain.CharacterHUD, dbPath, userQuery string) string {
	if hud == nil || hud.Character == nil {
		return userQuery
	}
	ch := hud.Character
	var sb strings.Builder
	sb.WriteString("[Raibis LifeOS Live HUD Context]\n")
	sb.WriteString(fmt.Sprintf("- Operator: %s (%s, Tier %s) | Lv %d (%d/%d XP) | Mastery: %.2f / %.0f MP (Today: %.2f/%.2f MP)\n",
		ch.CharacterName, hud.Tier.Title, hud.Tier.Roman,
		ch.Level, ch.CurrentLevelXP, ch.NextLevelXP,
		ch.MasteryPoints, domain.MaxMasteryPoints,
		hud.EarnedMPToday, hud.DailyMPCap,
	))
	sb.WriteString(fmt.Sprintf("- HP: %d/%d (Burnout: %v) | Sovereign Tokens: %d ◈ | XP Mult: %.2fx\n",
		ch.HP, ch.MaxHP, ch.BurnoutActive, ch.SovereignTokens, hud.EffectiveXPMult,
	))
	sb.WriteString(fmt.Sprintf("- Weekly Goal Capacity: %.1fh / %.1fh side-budget (Overloaded: %v)\n",
		hud.WeeklyCapacity.GoalHoursCommitted, hud.WeeklyCapacity.GoalBudgetCap, hud.WeeklyCapacity.Overloaded,
	))
	if hud.ActiveSprint != nil {
		sb.WriteString(fmt.Sprintf("- Active Sprint: %q — %d/%d SP (%d%%), %d days left\n",
			hud.ActiveSprint.Title, hud.ActiveSprint.CompletedSP, hud.ActiveSprint.CommittedSP,
			hud.ActiveSprint.CompletionPct, hud.ActiveSprint.DaysRemaining,
		))
	}
	if len(hud.AtRiskHabits) > 0 {
		var names []string
		for _, h := range hud.AtRiskHabits {
			names = append(names, h.Title)
		}
		sb.WriteString(fmt.Sprintf("- ⚠ At-Risk Habits: %s\n", strings.Join(names, ", ")))
	}
	if dbPath != "" {
		sb.WriteString(fmt.Sprintf("- CLI Tooling: `lifeos agent <domain> <action> --db %q --json`\n", dbPath))
	}
	sb.WriteString("\n[User Request]\n")
	sb.WriteString(userQuery)
	return sb.String()
}
