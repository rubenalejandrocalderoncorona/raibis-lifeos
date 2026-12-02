package service

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/storage"
)

func openTestRPG(t *testing.T, start time.Time) (storage.Storage, *RPGService, *time.Time) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "lifeos_test.db")
	store, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	cur := start
	rpg := NewRPGService(store).WithClock(func() time.Time { return cur })

	// Anchor LastDecayEvalDate to start - 1 day
	ch, err := store.GetCharacterState()
	if err != nil {
		t.Fatalf("GetCharacterState: %v", err)
	}
	ch.LastDecayEvalDate = cur.AddDate(0, 0, -1).Format("2006-01-02")
	if err := store.SaveCharacterState(ch); err != nil {
		t.Fatalf("SaveCharacterState: %v", err)
	}
	return store, rpg, &cur
}

func TestFiveYearMasteryPacingAndDiminishingReturns(t *testing.T) {
	// 1. Verify exact piecewise curve & path-independence
	if got := ComputeDiminishingMP(0.0, 1.0); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("expected 1.0 MP at full rate, got %f", got)
	}
	if got := ComputeDiminishingMP(0.0, 2.0); math.Abs(got-1.5) > 1e-6 {
		t.Fatalf("expected 1.5 MP from 2.0 raw MP, got %f", got)
	}
	if got := ComputeDiminishingMP(0.0, 10.0); math.Abs(got-1.75) > 1e-6 {
		t.Fatalf("expected hard daily ceiling 1.75 MP even from 10.0 raw MP, got %f", got)
	}
	// Path independence: 0.6 + 0.8 + 0.6 == 2.0 raw MP → 1.50 total
	p1 := ComputeDiminishingMP(0.0, 0.6)
	p2 := ComputeDiminishingMP(p1, 0.8)
	p3 := ComputeDiminishingMP(p1+p2, 0.6)
	if math.Abs((p1+p2+p3)-1.50) > 1e-6 {
		t.Fatalf("path-independence broken: got %f, want 1.50", p1+p2+p3)
	}

	// 2. Verify ~1.0 MP/day across 5 years (1,825 days) hits 1,825 MP cap cleanly and cannot exceed 1,825
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.Local)
	store, rpg, clock := openTestRPG(t, start)

	hID, err := store.CreateHabit(&domain.Habit{
		Title:         "Deep Agentic Architecture",
		Type:          domain.HabitTypeLearning,
		CadenceType:   "daily",
		TargetPerWeek: 7,
		IsDeepSession: true, // 0.30 raw MP
	})
	if err != nil {
		t.Fatalf("CreateHabit: %v", err)
	}

	// Simulate grinding 20 tasks in ONE day: must never exceed 1.75 MP/day!
	for i := 0; i < 20; i++ {
		sp := 13
		tk := &domain.Task{Title: "Grind Task", Status: domain.StatusDone, Priority: domain.PriorityHigh, StoryPoints: &sp, Category: "agentic"}
		id, _ := store.CreateTask(tk)
		tk.ID = id
		_, _ = rpg.OnTaskCompleted(tk)
	}
	ch, _ := store.GetCharacterState()
	if ch.MasteryPoints > 1.7501 {
		t.Fatalf("anti-grind daily ceiling breached: got %.4f MP on day 1 (max 1.75)", ch.MasteryPoints)
	}

	// Now simulate steady ~1.0 MP/day over 1,830 days and verify hard cap at 1,825.0 MP + Prestige!
	for day := 1; day <= 1835; day++ {
		*clock = start.AddDate(0, 0, day)
		dateStr := clock.Format("2006-01-02")
		_, _ = rpg.AwardHabitCompletion(hID, dateStr) // ~0.30 MP (+streak)
		sp := 5                                       // 0.75 raw MP -> total ~1.05 raw MP/day (~1.025 final MP/day)
		tk := &domain.Task{
			Title:       "Daily Compounding Deliverable",
			Status:      domain.StatusDone,
			Priority:    domain.PriorityMedium,
			StoryPoints: &sp,
			Category:    " string",
		}
		// Spread across all 6 attributes so none individually caps out before 1,825
		cats := []string{"agentic", "infra", "cognition", "vitality", "leverage", "discipline"}
		tk.Category = cats[day%len(cats)]
		id, _ := store.CreateTask(tk)
		tk.ID = id
		_, _ = rpg.OnTaskCompleted(tk)
	}

	ch, _ = store.GetCharacterState()
	if math.Abs(ch.MasteryPoints-domain.MaxMasteryPoints) > 0.01 {
		t.Fatalf("expected Grand Mastery Cap %.2f MP after 5 years, got %.2f MP", domain.MaxMasteryPoints, ch.MasteryPoints)
	}
	tier := domain.TierForProgress(ch.Level, ch.MasteryPoints)
	if tier.Tier != 5 || tier.Title != "Ascendant" {
		t.Fatalf("expected Tier 5 Ascendant, got Tier %d (%s)", tier.Tier, tier.Title)
	}

	// Verify Prestige Season II transition preserves trophies/tokens and resets seasonal MP
	if err := rpg.PrestigeSeason(); err != nil {
		t.Fatalf("PrestigeSeason failed: %v", err)
	}
	ch, _ = store.GetCharacterState()
	if ch.Season != 2 || ch.PrestigeStars != 1 || ch.MasteryPoints != 0 {
		t.Fatalf("unexpected Prestige state: season=%d stars=%d mp=%f", ch.Season, ch.PrestigeStars, ch.MasteryPoints)
	}
}

func TestHabitDecayMiss1GraceVsMiss2AndBurnoutComeback(t *testing.T) {
	start := time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)
	store, rpg, clock := openTestRPG(t, start)

	hID, err := store.CreateHabit(&domain.Habit{
		Title:         "Hangboard & Antagonists",
		Type:          domain.HabitTypeFitness,
		CadenceType:   "daily",
		TargetPerWeek: 7,
		IsDeepSession: true,
	})
	if err != nil {
		t.Fatalf("CreateHabit: %v", err)
	}

	// Day 0 (2026-03-01): Complete habit to earn baseline XP & MP
	if _, err := rpg.AwardHabitCompletion(hID, "2026-03-01"); err != nil {
		t.Fatalf("AwardHabitCompletion: %v", err)
	}
	chDay0, _ := store.GetCharacterState()
	if chDay0.MasteryPoints <= 0 {
		t.Fatalf("expected positive MP on day 0")
	}

	// Advance to 2026-03-03 -> evaluates 2026-03-01 (done) and 2026-03-02 (1st miss!)
	*clock = time.Date(2026, 3, 3, 10, 0, 0, 0, time.Local)
	rep1, err := rpg.EvaluateDailyDecay()
	if err != nil {
		t.Fatalf("EvaluateDailyDecay miss #1: %v", err)
	}
	chAfterMiss1, _ := store.GetCharacterState()
	if chAfterMiss1.HP != 100 || rep1.HPLost != 0 || rep1.MPLost != 0 {
		t.Fatalf("Miss #1 MUST be Grace Warning (0 HP / 0 MP lost), got HP=%d hpLost=%d mpLost=%f", chAfterMiss1.HP, rep1.HPLost, rep1.MPLost)
	}
	hAfterMiss1, _ := store.GetHabit(hID)
	if !hAfterMiss1.AtRisk || hAfterMiss1.ConsecutiveMisses != 1 {
		t.Fatalf("expected habit AtRisk=true, ConsecutiveMisses=1 after Miss #1; got AtRisk=%v misses=%d", hAfterMiss1.AtRisk, hAfterMiss1.ConsecutiveMisses)
	}

	// Advance to 2026-03-04 -> evaluates 2026-03-03 (2nd consecutive miss -> -8 HP + MP/XP decay!)
	*clock = time.Date(2026, 3, 4, 10, 0, 0, 0, time.Local)
	rep2, err := rpg.EvaluateDailyDecay()
	if err != nil {
		t.Fatalf("EvaluateDailyDecay miss #2: %v", err)
	}
	chAfterMiss2, _ := store.GetCharacterState()
	if chAfterMiss2.HP != 92 || rep2.HPLost != 8 {
		t.Fatalf("Miss #2 expected HP=92 (-8 HP), got HP=%d (lost=%d)", chAfterMiss2.HP, rep2.HPLost)
	}
	if chAfterMiss2.MasteryPoints >= chDay0.MasteryPoints {
		t.Fatalf("expected MP decay on Miss #2: before=%f after=%f", chDay0.MasteryPoints, chAfterMiss2.MasteryPoints)
	}

	// Simulate prolonged neglect (7 more days) -> HP hits 0 and BurnoutActive triggers!
	*clock = time.Date(2026, 3, 12, 10, 0, 0, 0, time.Local)
	repBurn, err := rpg.EvaluateDailyDecay()
	if err != nil {
		t.Fatalf("EvaluateDailyDecay burnout: %v", err)
	}
	chBurn, _ := store.GetCharacterState()
	if chBurn.HP != 0 || !chBurn.BurnoutActive || !repBurn.BurnoutTriggered {
		t.Fatalf("expected HP=0 and BurnoutActive=true, got HP=%d burnout=%v", chBurn.HP, chBurn.BurnoutActive)
	}

	// Verify Sprint Overdrive multiplier is suspended to 0.85x while BurnoutActive
	_ = store.UpsertActiveBuff(&domain.RPGActiveBuff{
		BuffKey:      "sprint_overdrive",
		Name:         "FLOW OVERDRIVE",
		Kind:         "buff",
		XPMultiplier: 1.35,
		ActivatedAt:  *clock,
		ExpiresAt:    clock.AddDate(0, 0, 5),
	})
	mult, _, _ := rpg.EffectiveXPMultiplier()
	if math.Abs(mult-0.85) > 1e-6 {
		t.Fatalf("expected 0.85x burnout penalty suspending overdrive, got %f", mult)
	}

	// Complete Low-Friction Reboot Comeback Quest (3 SP task) -> restores 50 HP & clears Burnout!
	sp3 := 3
	rebootTask := &domain.Task{Title: "Reboot Momentum Task", Status: domain.StatusDone, Priority: domain.PriorityMedium, StoryPoints: &sp3}
	tid, _ := store.CreateTask(rebootTask)
	rebootTask.ID = tid
	toast, err := rpg.OnTaskCompleted(rebootTask)
	if err != nil {
		t.Fatalf("OnTaskCompleted comeback: %v", err)
	}
	if !toast.ComebackClear {
		t.Fatalf("expected ComebackClear=true on 3 SP completion")
	}
	chRec, _ := store.GetCharacterState()
	if chRec.BurnoutActive || chRec.HP < 50 {
		t.Fatalf("expected Burnout cleared & HP>=50, got burnout=%v HP=%d", chRec.BurnoutActive, chRec.HP)
	}
	// Now FLOW OVERDRIVE 1.35x resumes!
	multAfter, _, _ := rpg.EffectiveXPMultiplier()
	if math.Abs(multAfter-1.35) > 1e-6 {
		t.Fatalf("expected 1.35x overdrive restored after comeback, got %f", multAfter)
	}
}

func TestSprintAntiExploitAndGoldOverdriveClear(t *testing.T) {
	start := time.Date(2026, 5, 1, 9, 0, 0, 0, time.Local)
	store, rpg, clock := openTestRPG(t, start)

	// 1. Short 2-day sprint with 1 task MUST fail anti-exploit check (UNRANKED, 0 tokens)
	s1Start := start
	s1End := start.AddDate(0, 0, 2)
	sp10 := 10
	tinySprintID, _ := store.CreateSprint(&domain.Sprint{
		Title:     "Exploit Micro-Sprint",
		StartDate: &s1Start,
		EndDate:   &s1End,
		Status:    domain.StatusActive,
	})
	_, _ = store.CreateTask(&domain.Task{SprintID: &tinySprintID, Title: "Only 1 task", Status: domain.StatusDone, StoryPoints: &sp10})

	res1, err := rpg.CloseSprint(tinySprintID)
	if err != nil {
		t.Fatalf("CloseSprint tiny: %v", err)
	}
	if res1.Tier != "UNRANKED" || res1.TokensGranted != 0 {
		t.Fatalf("expected UNRANKED with 0 tokens for anti-exploit violation, got tier=%s tokens=%d", res1.Tier, res1.TokensGranted)
	}

	// 2. Valid 7-day Sprint with 3 tasks totaling 11 SP completed on time -> GOLD CLEAR!
	s2Start := start
	s2End := start.AddDate(0, 0, 7)
	validSprintID, _ := store.CreateSprint(&domain.Sprint{
		Title:     "Sprint 01: MCP Gateway",
		StartDate: &s2Start,
		EndDate:   &s2End,
		Status:    domain.StatusActive,
	})
	pts := []int{3, 3, 5}
	for i, p := range pts {
		pv := p
		_, _ = store.CreateTask(&domain.Task{
			SprintID:    &validSprintID,
			Title:       "Sprint Deliverable " + string(rune('A'+i)),
			Status:      domain.StatusDone,
			StoryPoints: &pv,
		})
	}
	*clock = start.AddDate(0, 0, 6) // Before end_date!
	resGold, err := rpg.CloseSprint(validSprintID)
	if err != nil {
		t.Fatalf("CloseSprint gold: %v", err)
	}
	if resGold.Tier != "GOLD" || resGold.TokensGranted != 75 || resGold.BuffMultiplier != 1.35 || resGold.UnlockedRelic == "" {
		t.Fatalf("unexpected Gold Sprint result: %+v", resGold)
	}
}

func TestCustomUserProfileImportExportAndSanctuaryEconomy(t *testing.T) {
	start := time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local)
	store, rpg, clock := openTestRPG(t, start)

	// Export Academic Scholar preset, tweak YAML, re-import as "med_resident" and activate
	medYAML := `
slug: "med_resident"
name: "Medical Resident"
description: "Clinical rotations, USMLE mastery, and surgical stamina"
weekly_capacity_hours: 15.0
work_baseline_hours: 60.0
attributes:
  - code: "CLINICAL"
    name: "Clinical Acumen"
    description: "Diagnostics and patient rounds"
    color: "#7aa2f7"
    icon: "🩺"
    skills:
      - code: "diagnostics"
        name: "Differential Diagnosis"
        description: "Case pattern recognition"
  - code: "STAMINA"
    name: "Call Stamina"
    description: "Sleep and shift recovery"
    color: "#9ece6a"
    icon: "💚"
    skills:
      - code: "shift_recovery"
        name: "Post-Call Recovery"
        description: "Circadian reset"
`
	parsed, err := ParseProfileData([]byte(medYAML))
	if err != nil {
		t.Fatalf("ParseProfileData: %v", err)
	}
	prof, err := rpg.ImportProfile(parsed, true)
	if err != nil {
		t.Fatalf("ImportProfile: %v", err)
	}
	if !prof.IsActive || prof.Slug != "med_resident" {
		t.Fatalf("expected active med_resident profile, got %+v", prof)
	}

	// Complete a Goal to earn Sovereign Tokens + Trophy
	gid, _ := store.CreateGoal(&domain.Goal{Title: "Pass Board Exam", Status: domain.StatusActive, WeeklyHours: 12})
	gToast, err := rpg.CompleteGoal(gid)
	if err != nil {
		t.Fatalf("CompleteGoal: %v", err)
	}
	if gToast.TokensGained < 300 {
		t.Fatalf("expected >=300 tokens for Goal clear, got %d", gToast.TokensGained)
	}

	// Buy Cryo-Pass (150 ◈) and verify 30-day cooldown blocks immediate repurchase
	if _, err := rpg.BuyCatalogItem("util_cryo_pass"); err != nil {
		t.Fatalf("BuyCatalogItem cryo_pass #1 failed: %v", err)
	}
	*clock = start.AddDate(0, 0, 5)
	if _, err := rpg.BuyCatalogItem("util_cryo_pass"); err == nil {
		t.Fatalf("expected 30-day cooldown error on second Cryo-Pass purchase within 5 days")
	}

	// Verify Rich Quick Capture
	svc := New(store)
	captured, err := svc.QuickCapture("Fix auth proxy ~5sp #high %diagnostics !2026-12-15")
	if err != nil {
		t.Fatalf("QuickCapture: %v", err)
	}
	if captured.StoryPoints == nil || *captured.StoryPoints != 5 || captured.Priority != domain.PriorityHigh {
		t.Fatalf("unexpected captured task: %+v", captured)
	}
}
