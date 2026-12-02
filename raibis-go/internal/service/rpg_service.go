package service

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/storage"
)

// RewardToast summarizes a game reward or notification for TUI banners & CLI JSON.
type RewardToast struct {
	Summary       string  `json:"summary"`
	XPGained      int64   `json:"xp_gained"`
	MPGained      float64 `json:"mp_gained"`
	TokensGained  int64   `json:"tokens_gained"`
	LeveledUp     bool    `json:"leveled_up"`
	NewLevel      int     `json:"new_level"`
	ComebackClear bool    `json:"comeback_cleared"`
}

// SkillWeight represents a normalized routing fraction to a Sub-Skill & its parent Attribute.
type SkillWeight struct {
	SkillID     int64
	SkillName   string
	AttributeID int64
	Weight      float64
}

// RPGService powers the Raibis LifeGame 5-year progression engine, Entropy habit decay,
// Sprint Overdrive buffs, Sovereign Token shop, and customizable multi-user stat profiles.
type RPGService struct {
	store storage.Storage
	nowFn func() time.Time
}

// NewRPGService constructs an RPGService backed by SQLite storage.
func NewRPGService(store storage.Storage) *RPGService {
	return &RPGService{
		store: store,
		nowFn: time.Now,
	}
}

// WithClock overrides the internal clock (used in deterministic 5-year progression tests).
func (r *RPGService) WithClock(fn func() time.Time) *RPGService {
	r.nowFn = fn
	return r
}

func (r *RPGService) now() time.Time {
	return r.nowFn().Local()
}

// ── Pure Progression Math ─────────────────────────────────────────────────────

// XPToNextLevel computes the power-law XP requirement: floor(120 * L^1.42).
func XPToNextLevel(level int) int64 {
	if level < 1 {
		level = 1
	}
	return int64(math.Floor(120.0 * math.Pow(float64(level), 1.42)))
}

// ComputeLevelFromTotalXP converts cumulative TotalXP into Level (1..100), CurrentLevelXP, and NextLevelXP.
func ComputeLevelFromTotalXP(totalXP int64) (level int, curXP int64, nextXP int64) {
	if totalXP < 0 {
		totalXP = 0
	}
	rem := totalXP
	for lv := 1; lv < domain.MaxCharacterLevel; lv++ {
		req := XPToNextLevel(lv)
		if rem < req {
			return lv, rem, req
		}
		rem -= req
	}
	return domain.MaxCharacterLevel, rem, XPToNextLevel(domain.MaxCharacterLevel)
}

// ComputeDiminishingMP applies the continuous anti-burnout / anti-exploit daily curve:
//   - 0.00 → 1.00 MP/day: 100% efficiency (1.0x)
//   - 1.00 → 1.50 MP/day:  50% efficiency (0.5x)
//   - 1.50 → 1.75 MP/day:  25% efficiency (0.25x)
//   - >= 1.75 MP/day:       0% efficiency (hard daily ceiling even with Sprint Overdrive buffs)
func ComputeDiminishingMP(alreadyEarnedToday, rawMP float64) float64 {
	if rawMP <= 0 || alreadyEarnedToday >= domain.DailyMPHardCap {
		return 0
	}
	if alreadyEarnedToday < 0 {
		alreadyEarnedToday = 0
	}
	cur := alreadyEarnedToday
	rem := rawMP
	gained := 0.0

	// Band 1: 100% efficiency up to 1.00 MP
	if cur < domain.DailyMPFullCap && rem > 0 {
		room := domain.DailyMPFullCap - cur
		take := math.Min(rem, room)
		gained += take
		cur += take
		rem -= take
	}
	// Band 2: 50% efficiency from 1.00 → 1.50 MP
	if cur < domain.DailyMPHalfCap && rem > 0 {
		roomOut := domain.DailyMPHalfCap - cur
		rawNeeded := roomOut / 0.50
		takeRaw := math.Min(rem, rawNeeded)
		out := takeRaw * 0.50
		gained += out
		cur += out
		rem -= takeRaw
	}
	// Band 3: 25% efficiency from 1.50 → 1.75 MP (hard daily ceiling)
	if cur < domain.DailyMPHardCap && rem > 0 {
		roomOut := domain.DailyMPHardCap - cur
		rawNeeded := roomOut / 0.25
		takeRaw := math.Min(rem, rawNeeded)
		out := takeRaw * 0.25
		gained += out
		cur += out
	}
	return math.Round(gained*10000) / 10000
}

// EffectiveXPMultiplier computes the active global XP multiplier.
// When HP == 0 / BurnoutActive, all Sprint Boosts are suspended and 0.85x applies.
func (r *RPGService) EffectiveXPMultiplier() (float64, []*domain.RPGActiveBuff, error) {
	ch, err := r.store.GetCharacterState()
	if err != nil {
		return 1.0, nil, err
	}
	nowStr := r.now().UTC().Format("2006-01-02 15:04:05")
	buffs, err := r.store.ListActiveBuffs(nowStr)
	if err != nil {
		return 1.0, nil, err
	}
	if ch.BurnoutActive || ch.HP <= 0 {
		return 0.85, buffs, nil
	}
	mult := 1.0
	for _, b := range buffs {
		if b.Kind == "buff" && b.XPMultiplier > mult {
			mult = b.XPMultiplier
		}
	}
	return mult, buffs, nil
}

// ── Skill Routing Engine ──────────────────────────────────────────────────────

func (r *RPGService) ResolveSkillsForTask(t *domain.Task) ([]SkillWeight, error) {
	prof, err := r.store.GetActiveRPGProfile()
	if err != nil {
		return nil, err
	}
	skills, err := r.store.ListRPGSkills(prof.ID, false)
	if err != nil || len(skills) == 0 {
		return nil, err
	}
	skillByID := make(map[int64]*domain.RPGSkill, len(skills))
	for _, sk := range skills {
		skillByID[sk.ID] = sk
	}
	links, _ := r.store.ListEntitySkillLinks(prof.ID)

	matchRef := func(eType, ref string) []SkillWeight {
		ref = strings.ToLower(strings.TrimSpace(ref))
		if ref == "" {
			return nil
		}
		var matched []SkillWeight
		totalW := 0
		for _, l := range links {
			if l.EntityType == eType && l.EntityRef == ref {
				if sk, ok := skillByID[l.SkillID]; ok {
					matched = append(matched, SkillWeight{
						SkillID:     sk.ID,
						SkillName:   sk.Name,
						AttributeID: sk.AttributeID,
						Weight:      float64(l.WeightPct),
					})
					totalW += l.WeightPct
				}
			}
		}
		if totalW > 0 {
			for i := range matched {
				matched[i].Weight /= float64(totalW)
			}
		}
		return matched
	}

	// 1. Direct project link
	if t.ProjectID != nil {
		if m := matchRef("project", strconv.FormatInt(*t.ProjectID, 10)); len(m) > 0 {
			return m, nil
		}
	}
	// 2. Tags attached to task
	tags := t.Tags
	if len(tags) == 0 && t.ID > 0 {
		tags, _ = r.store.GetEntityTags("task", t.ID)
	}
	var tagWeights []SkillWeight
	for _, tg := range tags {
		tagWeights = append(tagWeights, matchRef("tag", tg.Name)...)
		tagWeights = append(tagWeights, matchRef("tag", strconv.FormatInt(tg.ID, 10))...)
	}
	if len(tagWeights) > 0 {
		return normalizeSkillWeights(tagWeights), nil
	}
	// 3. Category match
	if t.CategoryID != nil {
		if m := matchRef("category", strconv.FormatInt(*t.CategoryID, 10)); len(m) > 0 {
			return m, nil
		}
	}
	if t.CategoryName != "" {
		if m := matchRef("category", t.CategoryName); len(m) > 0 {
			return m, nil
		}
	}
	if t.Category != "" {
		if m := matchRef("category", t.Category); len(m) > 0 {
			return m, nil
		}
		if m := matchRef("tag", t.Category); len(m) > 0 {
			return m, nil
		}
	}
	// 4. Goal match
	if t.GoalID != nil {
		if m := matchRef("goal", strconv.FormatInt(*t.GoalID, 10)); len(m) > 0 {
			return m, nil
		}
	}
	// 5. Keyword match against skill codes/names in active profile
	lowerText := strings.ToLower(t.Title + " " + t.Category + " " + t.CategoryName)
	for _, sk := range skills {
		codeWords := strings.Split(sk.Code, "_")
		for _, cw := range codeWords {
			if len(cw) >= 3 && strings.Contains(lowerText, cw) {
				return []SkillWeight{{SkillID: sk.ID, SkillName: sk.Name, AttributeID: sk.AttributeID, Weight: 1.0}}, nil
			}
		}
	}
	// 6. Default fallback: Deep Work & Sprint Velocity (or last skill in profile)
	for _, sk := range skills {
		if sk.Code == "deep_work_velocity" || strings.Contains(sk.Code, "velocity") || strings.Contains(sk.Code, "sprint") {
			return []SkillWeight{{SkillID: sk.ID, SkillName: sk.Name, AttributeID: sk.AttributeID, Weight: 1.0}}, nil
		}
	}
	def := skills[len(skills)-1]
	return []SkillWeight{{SkillID: def.ID, SkillName: def.Name, AttributeID: def.AttributeID, Weight: 1.0}}, nil
}

func (r *RPGService) ResolveSkillsForHabit(h *domain.Habit) ([]SkillWeight, error) {
	prof, err := r.store.GetActiveRPGProfile()
	if err != nil {
		return nil, err
	}
	skills, err := r.store.ListRPGSkills(prof.ID, false)
	if err != nil || len(skills) == 0 {
		return nil, err
	}
	skillByID := make(map[int64]*domain.RPGSkill, len(skills))
	for _, sk := range skills {
		skillByID[sk.ID] = sk
	}
	links, _ := r.store.ListEntitySkillLinks(prof.ID)

	// 1. Explicit entity_skill_links for habit:<id>
	var explicit []SkillWeight
	for _, l := range links {
		if l.EntityType == "habit" && l.EntityRef == strconv.FormatInt(h.ID, 10) {
			if sk, ok := skillByID[l.SkillID]; ok {
				explicit = append(explicit, SkillWeight{SkillID: sk.ID, SkillName: sk.Name, AttributeID: sk.AttributeID, Weight: float64(l.WeightPct)})
			}
		}
	}
	if len(explicit) > 0 {
		return normalizeSkillWeights(explicit), nil
	}

	// 2. Direct SkillID column on habit
	if h.SkillID != nil {
		if sk, ok := skillByID[*h.SkillID]; ok {
			return []SkillWeight{{SkillID: sk.ID, SkillName: sk.Name, AttributeID: sk.AttributeID, Weight: 1.0}}, nil
		}
	}

	// 3. HabitType link
	var typeMatched []SkillWeight
	for _, l := range links {
		if l.EntityType == "habit_type" && l.EntityRef == strings.ToLower(string(h.Type)) {
			if sk, ok := skillByID[l.SkillID]; ok {
				typeMatched = append(typeMatched, SkillWeight{SkillID: sk.ID, SkillName: sk.Name, AttributeID: sk.AttributeID, Weight: float64(l.WeightPct)})
			}
		}
	}
	if len(typeMatched) > 0 {
		return normalizeSkillWeights(typeMatched), nil
	}

	// 4. Fallback: The Boring Middle Adherence (or last attribute's first skill)
	for _, sk := range skills {
		if sk.Code == "boring_middle" || strings.Contains(sk.Code, "adherence") || strings.Contains(sk.Code, "ritual") {
			return []SkillWeight{{SkillID: sk.ID, SkillName: sk.Name, AttributeID: sk.AttributeID, Weight: 1.0}}, nil
		}
	}
	def := skills[len(skills)-1]
	return []SkillWeight{{SkillID: def.ID, SkillName: def.Name, AttributeID: def.AttributeID, Weight: 1.0}}, nil
}

func normalizeSkillWeights(ws []SkillWeight) []SkillWeight {
	merged := make(map[int64]SkillWeight)
	var order []int64
	total := 0.0
	for _, w := range ws {
		if w.Weight <= 0 {
			w.Weight = 1.0
		}
		if ex, ok := merged[w.SkillID]; ok {
			ex.Weight += w.Weight
			merged[w.SkillID] = ex
		} else {
			merged[w.SkillID] = w
			order = append(order, w.SkillID)
		}
		total += w.Weight
	}
	if total <= 0 {
		return ws
	}
	out := make([]SkillWeight, 0, len(order))
	for _, id := range order {
		it := merged[id]
		it.Weight /= total
		out = append(out, it)
	}
	return out
}

// ── Core XP / MP / Token Grant Helpers ────────────────────────────────────────

func (r *RPGService) grantSkillXPAndMP(
	eventPrefix string,
	sourceType string,
	sourceID int64,
	baseXP int64,
	baseMP float64,
	note string,
	dateStr string,
	weights []SkillWeight,
) (*RewardToast, error) {
	// Check idempotency via prefix
	existing, err := r.store.ListXPLedgerByEventPrefix(eventPrefix)
	if err != nil {
		return nil, err
	}
	if len(existing) > 0 {
		return &RewardToast{Summary: "Already recorded"}, nil
	}

	ch, err := r.store.GetCharacterState()
	if err != nil {
		return nil, err
	}
	oldLevel := ch.Level

	mult, _, err := r.EffectiveXPMultiplier()
	if err != nil {
		mult = 1.0
	}

	scaledTotalXP := int64(math.Round(float64(baseXP) * mult))
	if scaledTotalXP < 1 && baseXP > 0 {
		scaledTotalXP = 1
	}

	earnedToday, _ := r.store.SumDailyPositiveMP(dateStr)
	scaledRawMP := baseMP * mult
	totalFinalMP := ComputeDiminishingMP(earnedToday, scaledRawMP)

	// Enforce 5-year Season hard cap of 1,825 MP
	roomSeason := domain.MaxMasteryPoints - ch.MasteryPoints
	if roomSeason < 0 {
		roomSeason = 0
	}
	if totalFinalMP > roomSeason {
		totalFinalMP = roomSeason
	}

	if len(weights) == 0 {
		// Direct character grant if no skills exist
		ch.TotalXP += scaledTotalXP
		ch.MasteryPoints = math.Min(domain.MaxMasteryPoints, ch.MasteryPoints+totalFinalMP)
		ch.Level, ch.CurrentLevelXP, ch.NextLevelXP = ComputeLevelFromTotalXP(ch.TotalXP)
		ch.Title = domain.TierForProgress(ch.Level, ch.MasteryPoints).Title
		_, _ = r.store.InsertXPLedger(&domain.RPGXPLedger{
			EventKey:   eventPrefix + ":char",
			SourceType: sourceType,
			SourceID:   sourceID,
			RawXP:      baseXP,
			FinalXP:    scaledTotalXP,
			RawMP:      scaledRawMP,
			FinalMP:    totalFinalMP,
			Note:       note,
			Date:       dateStr,
		})
		if err := r.store.SaveCharacterState(ch); err != nil {
			return nil, err
		}
		return &RewardToast{
			Summary:   fmt.Sprintf("+%d XP  +%.2f MP", scaledTotalXP, totalFinalMP),
			XPGained:  scaledTotalXP,
			MPGained:  totalFinalMP,
			LeveledUp: ch.Level > oldLevel,
			NewLevel:  ch.Level,
		}, nil
	}

	var xpDistributed int64
	var mpDistributed float64

	for idx, w := range weights {
		partXP := int64(math.Round(float64(scaledTotalXP) * w.Weight))
		if idx == len(weights)-1 {
			partXP = scaledTotalXP - xpDistributed
		}
		if partXP < 0 {
			partXP = 0
		}
		xpDistributed += partXP

		partMP := math.Round(totalFinalMP*w.Weight*10000) / 10000
		if idx == len(weights)-1 {
			partMP = math.Max(0, math.Round((totalFinalMP-mpDistributed)*10000)/10000)
		}

		sk, err := r.store.GetRPGSkill(w.SkillID)
		if err != nil {
			continue
		}
		attr, err := r.store.GetRPGAttribute(sk.AttributeID)
		if err != nil {
			continue
		}
		mpDistributed += partMP

		sk.TotalXP += partXP
		sk.CurrentXP += partXP
		sk.MasteryPoints += partMP
		sk.RustActive = false
		_ = r.store.UpdateRPGSkill(sk)

		attr.TotalXP += partXP
		attr.MasteryPoints += partMP
		attr.RustActive = false
		_ = r.store.UpdateRPGAttribute(attr)

		skID := sk.ID
		attrID := attr.ID
		_, _ = r.store.InsertXPLedger(&domain.RPGXPLedger{
			EventKey:    fmt.Sprintf("%s:sk:%d", eventPrefix, sk.ID),
			SourceType:  sourceType,
			SourceID:    sourceID,
			SkillID:     &skID,
			AttributeID: &attrID,
			RawXP:       int64(math.Round(float64(baseXP) * w.Weight)),
			FinalXP:     partXP,
			RawMP:       scaledRawMP * w.Weight,
			FinalMP:     partMP,
			Note:        note,
			Date:        dateStr,
		})
	}

	ch.TotalXP += xpDistributed
	ch.MasteryPoints = math.Min(domain.MaxMasteryPoints, math.Round((ch.MasteryPoints+mpDistributed)*10000)/10000)
	ch.Level, ch.CurrentLevelXP, ch.NextLevelXP = ComputeLevelFromTotalXP(ch.TotalXP)
	ch.Title = domain.TierForProgress(ch.Level, ch.MasteryPoints).Title
	if err := r.store.SaveCharacterState(ch); err != nil {
		return nil, err
	}

	skillLabel := weights[0].SkillName
	if len(weights) > 1 {
		skillLabel = fmt.Sprintf("%s +%d", weights[0].SkillName, len(weights)-1)
	}
	summary := fmt.Sprintf("+%d XP  +%.2f MP [%s]", xpDistributed, mpDistributed, skillLabel)
	if ch.Level > oldLevel {
		summary += fmt.Sprintf("  ★ LEVEL UP → Lv %d!", ch.Level)
	}
	return &RewardToast{
		Summary:   summary,
		XPGained:  xpDistributed,
		MPGained:  mpDistributed,
		LeveledUp: ch.Level > oldLevel,
		NewLevel:  ch.Level,
	}, nil
}

func (r *RPGService) grantTokens(eventKey string, delta int64, reason, sourceType string, sourceID int64) (bool, error) {
	if delta == 0 {
		return false, nil
	}
	exists, err := r.store.HasTokenLedgerEvent(eventKey)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}
	ch, err := r.store.GetCharacterState()
	if err != nil {
		return false, err
	}
	if delta < 0 && ch.SovereignTokens+delta < 0 {
		return false, fmt.Errorf("insufficient Sovereign Tokens: have %d ◈, need %d ◈", ch.SovereignTokens, -delta)
	}
	ch.SovereignTokens += delta
	if err := r.store.SaveCharacterState(ch); err != nil {
		return false, err
	}
	_, err = r.store.InsertTokenLedger(&domain.RPGTokenLedger{
		EventKey:     eventKey,
		Delta:        delta,
		BalanceAfter: ch.SovereignTokens,
		Reason:       reason,
		SourceType:   sourceType,
		SourceID:     sourceID,
	})
	return true, err
}

// ── Event Hooks: Habits, Pomodoros, Tasks, Sprints, Projects, Goals ──────────

// AwardHabitCompletion logs a habit completion and awards XP + MP + Streak Bonus.
func (r *RPGService) AwardHabitCompletion(habitID int64, dateStr string) (*RewardToast, error) {
	if dateStr == "" {
		dateStr = r.now().Format("2006-01-02")
	}
	if err := r.store.LogHabitCompletion(habitID, dateStr); err != nil {
		return nil, err
	}
	h, err := r.store.GetHabit(habitID)
	if err != nil {
		return nil, err
	}
	streak, _, _ := r.store.GetHabitStreak(habitID)

	baseXP := 15.0
	rawMP := 0.20
	if h.IsDeepSession {
		baseXP = 25.0
		rawMP = 0.30
	}
	// +2% per streak week, capped at +30%
	streakWeeks := streak / 7
	streakBonus := math.Min(0.30, float64(streakWeeks)*0.02)
	xpWithStreak := int64(math.Round(baseXP * (1.0 + streakBonus)))

	weights, _ := r.ResolveSkillsForHabit(h)
	prefix := fmt.Sprintf("habit:%d:%s", habitID, dateStr)
	toast, err := r.grantSkillXPAndMP(prefix, "habit", habitID, xpWithStreak, rawMP, "Ritual: "+h.Title, dateStr, weights)
	if err != nil {
		return nil, err
	}

	// Clear at-risk decay state on completion
	ds, _ := r.store.GetHabitDecayState(habitID)
	if ds != nil && (ds.AtRisk || ds.ConsecutiveMisses > 0) {
		ds.AtRisk = false
		ds.ConsecutiveMisses = 0
		_ = r.store.SaveHabitDecayState(ds)
	}

	// Advance Comeback Quest if BurnoutActive
	if toast.XPGained > 0 {
		if cleared, _ := r.advanceComebackQuest(0, 1, dateStr); cleared {
			toast.ComebackClear = true
			toast.Summary += "  ♥ COMEBACK COMPLETE (+50 HP!)"
		}
	}
	return toast, nil
}

// RevokeHabitCompletion unchecks a habit for dateStr and cleanly reverses that day's XP/MP.
func (r *RPGService) RevokeHabitCompletion(habitID int64, dateStr string) error {
	if dateStr == "" {
		dateStr = r.now().Format("2006-01-02")
	}
	if err := r.store.RemoveHabitCompletion(habitID, dateStr); err != nil {
		return err
	}
	prefix := fmt.Sprintf("habit:%d:%s", habitID, dateStr)
	removed, err := r.store.DeleteXPLedgerByEventPrefix(prefix)
	if err != nil || len(removed) == 0 {
		return err
	}

	ch, err := r.store.GetCharacterState()
	if err != nil {
		return err
	}
	var xpSub int64
	var mpSub float64
	for _, e := range removed {
		xpSub += e.FinalXP
		mpSub += e.FinalMP
		if e.SkillID != nil {
			if sk, err := r.store.GetRPGSkill(*e.SkillID); err == nil {
				sk.TotalXP = max64(0, sk.TotalXP-e.FinalXP)
				sk.CurrentXP = max64(0, sk.CurrentXP-e.FinalXP)
				sk.MasteryPoints = math.Max(0, sk.MasteryPoints-e.FinalMP)
				_ = r.store.UpdateRPGSkill(sk)
			}
		}
		if e.AttributeID != nil {
			if attr, err := r.store.GetRPGAttribute(*e.AttributeID); err == nil {
				attr.TotalXP = max64(0, attr.TotalXP-e.FinalXP)
				attr.MasteryPoints = math.Max(0, attr.MasteryPoints-e.FinalMP)
				_ = r.store.UpdateRPGAttribute(attr)
			}
		}
	}
	ch.TotalXP = max64(0, ch.TotalXP-xpSub)
	ch.MasteryPoints = math.Max(0, math.Round((ch.MasteryPoints-mpSub)*10000)/10000)
	ch.Level, ch.CurrentLevelXP, ch.NextLevelXP = ComputeLevelFromTotalXP(ch.TotalXP)
	ch.Title = domain.TierForProgress(ch.Level, ch.MasteryPoints).Title
	return r.store.SaveCharacterState(ch)
}

// AwardPomodoro logs a completed Pomodoro session, updates linked task stats, and grants Focus XP/MP.
func (r *RPGService) AwardPomodoro(taskID *int64, durationMins int) (*RewardToast, error) {
	if durationMins <= 0 {
		durationMins = 25
	}
	now := r.now()
	sessID, err := r.store.LogPomodoroSession(&domain.PomodoroSession{
		TaskID:       taskID,
		DurationMins: durationMins,
		Completed:    true,
		StartedAt:    now,
	})
	if err != nil {
		return nil, err
	}

	var weights []SkillWeight
	note := fmt.Sprintf("Pomodoro (%dm)", durationMins)
	if taskID != nil {
		if t, err := r.store.GetTask(*taskID); err == nil {
			t.LoggedMins += durationMins
			fin := 1
			if t.PomodorosFinished != nil {
				fin = *t.PomodorosFinished + 1
			}
			t.PomodorosFinished = &fin
			_ = r.store.UpdateTask(t)
			weights, _ = r.ResolveSkillsForTask(t)
			note = fmt.Sprintf("Pomodoro (%dm): %s", durationMins, t.Title)
		}
	}
	if len(weights) == 0 {
		weights, _ = r.ResolveSkillsForTask(&domain.Task{Title: "Deep Work Focus"})
	}

	units := math.Max(1.0, float64(durationMins)/25.0)
	baseXP := int64(math.Round(10.0 * units))
	rawMP := 0.12 * units
	dateStr := now.Format("2006-01-02")
	prefix := fmt.Sprintf("pomo:%d", sessID)
	return r.grantSkillXPAndMP(prefix, "pomodoro", sessID, baseXP, rawMP, note, dateStr, weights)
}

// OnTaskCompleted awards `12 XP × StoryPoints` (default 1 SP) idempotently when a task reaches status=done.
func (r *RPGService) OnTaskCompleted(t *domain.Task) (*RewardToast, error) {
	if t == nil || t.Status != domain.StatusDone {
		return nil, nil
	}
	sp := 1
	if t.StoryPoints != nil && *t.StoryPoints > 0 {
		sp = *t.StoryPoints
	}
	baseXP := int64(12 * sp)
	rawMP := 0.15 * float64(sp)
	dateStr := r.now().Format("2006-01-02")
	weights, _ := r.ResolveSkillsForTask(t)
	prefix := fmt.Sprintf("task_done:%d", t.ID)

	toast, err := r.grantSkillXPAndMP(prefix, "task", t.ID, baseXP, rawMP, fmt.Sprintf("Quest (%d SP): %s", sp, t.Title), dateStr, weights)
	if err != nil {
		return nil, err
	}
	if toast.XPGained > 0 {
		if cleared, _ := r.advanceComebackQuest(sp, 0, dateStr); cleared {
			toast.ComebackClear = true
			toast.Summary += "  ♥ COMEBACK COMPLETE (+50 HP!)"
		}
	}
	return toast, nil
}

// CompleteProject defeats a Project Boss, awarding +250 XP and +50..+150 Sovereign Tokens (◈).
func (r *RPGService) CompleteProject(projectID int64) (*RewardToast, error) {
	p, err := r.store.GetProject(projectID)
	if err != nil {
		return nil, err
	}
	if p.Status != domain.StatusCompleted {
		p.Status = domain.StatusCompleted
		if err := r.store.UpdateProject(p); err != nil {
			return nil, err
		}
	}

	tasks, _ := r.store.ListTasks(domain.TaskFilter{ProjectID: &projectID})
	completedSP := 0
	for _, t := range tasks {
		if t.Status == domain.StatusDone {
			sp := 1
			if t.StoryPoints != nil && *t.StoryPoints > 0 {
				sp = *t.StoryPoints
			}
			completedSP += sp
		}
	}

	tokens := int64(50 + completedSP*3)
	if tokens > 150 {
		tokens = 150
	}

	dateStr := r.now().Format("2006-01-02")
	weights, _ := r.ResolveSkillsForTask(&domain.Task{ProjectID: &projectID, GoalID: p.GoalID, CategoryID: p.CategoryID, CategoryName: p.CategoryName, Title: p.Title})
	toast, err := r.grantSkillXPAndMP(fmt.Sprintf("project_done:%d", projectID), "project", projectID, 250, 0.40, "Boss Defeated: "+p.Title, dateStr, weights)
	if err != nil {
		return nil, err
	}

	granted, err := r.grantTokens(fmt.Sprintf("project_tokens:%d", projectID), tokens, "Boss Defeated: "+p.Title, "project", projectID)
	if err != nil {
		return nil, err
	}
	if granted {
		toast.TokensGained = tokens
		toast.Summary = fmt.Sprintf("⚔ BOSS DEFEATED [%s]: +%d XP, +%d ◈ Tokens!", p.Title, toast.XPGained, tokens)
	}
	return toast, nil
}

// CompleteGoal clears a Grand Arc, awarding +1,000 XP, +300..+600 Sovereign Tokens (◈), and a Sanctuary Trophy Plaque.
func (r *RPGService) CompleteGoal(goalID int64) (*RewardToast, error) {
	g, err := r.store.GetGoal(goalID)
	if err != nil {
		return nil, err
	}
	if g.Status != domain.StatusCompleted {
		g.Status = domain.StatusCompleted
		if g.Target != nil {
			val := *g.Target
			g.CurrentValue = &val
		}
		if err := r.store.UpdateGoal(g); err != nil {
			return nil, err
		}
	}

	// Sum completed SP across direct tasks + child projects
	completedSP := 0
	directTasks, _ := r.store.ListTasks(domain.TaskFilter{GoalID: &goalID})
	seen := make(map[int64]bool)
	for _, t := range directTasks {
		seen[t.ID] = true
		if t.Status == domain.StatusDone {
			sp := 1
			if t.StoryPoints != nil && *t.StoryPoints > 0 {
				sp = *t.StoryPoints
			}
			completedSP += sp
		}
	}
	projects, _ := r.store.ListProjects("")
	for _, p := range projects {
		if p.GoalID != nil && *p.GoalID == goalID {
			pid := p.ID
			pTasks, _ := r.store.ListTasks(domain.TaskFilter{ProjectID: &pid})
			for _, t := range pTasks {
				if !seen[t.ID] && t.Status == domain.StatusDone {
					seen[t.ID] = true
					sp := 1
					if t.StoryPoints != nil && *t.StoryPoints > 0 {
						sp = *t.StoryPoints
					}
					completedSP += sp
				}
			}
		}
	}

	tokens := int64(300 + completedSP*5)
	if tokens > 600 {
		tokens = 600
	}

	dateStr := r.now().Format("2006-01-02")
	weights, _ := r.ResolveSkillsForTask(&domain.Task{GoalID: &goalID, CategoryID: g.CategoryID, CategoryName: g.CategoryName, Title: g.Title})
	toast, err := r.grantSkillXPAndMP(fmt.Sprintf("goal_done:%d", goalID), "goal", goalID, 1000, 1.00, "Grand Arc Cleared: "+g.Title, dateStr, weights)
	if err != nil {
		return nil, err
	}

	granted, err := r.grantTokens(fmt.Sprintf("goal_tokens:%d", goalID), tokens, "Grand Arc Cleared: "+g.Title, "goal", goalID)
	if err != nil {
		return nil, err
	}
	if granted {
		toast.TokensGained = tokens
		// Mount Unique Sanctuary Trophy Item
		trophyKey := fmt.Sprintf("trophy_goal_%d", goalID)
		_ = r.store.UpsertInventoryItem(&domain.RPGInventoryItem{
			ItemKey:  trophyKey,
			Category: "trophy",
			Name:     "Trophy: " + g.Title,
			Quantity: 1,
			Metadata: fmt.Sprintf("Cleared %s (%d SP)", dateStr, completedSP),
		})
		toast.Summary = fmt.Sprintf("👑 GRAND ARC CLEARED [%s]: +%d XP, +%d ◈ Tokens + Trophy Mounted!", g.Title, toast.XPGained, tokens)
	}
	return toast, nil
}

// ── Sprint Burndown & Momentum Overdrive Ritual ───────────────────────────────

func (r *RPGService) GetSprintBurndown(sprintID int64) (*domain.SprintBurndownSummary, error) {
	sp, err := r.store.GetSprint(sprintID)
	if err != nil {
		return nil, err
	}
	tasks, err := r.store.ListTasks(domain.TaskFilter{SprintID: &sprintID})
	if err != nil {
		return nil, err
	}
	sum := &domain.SprintBurndownSummary{
		SprintID:  sp.ID,
		Title:     sp.Title,
		Status:    sp.Status,
		TaskCount: len(tasks),
	}
	for _, t := range tasks {
		pts := 1
		if t.StoryPoints != nil && *t.StoryPoints > 0 {
			pts = *t.StoryPoints
		}
		sum.CommittedSP += pts
		if t.Status == domain.StatusDone {
			sum.CompletedSP += pts
			sum.DoneTaskCount++
		}
	}
	if sp.StoryPoints != nil && *sp.StoryPoints > sum.CommittedSP {
		sum.CommittedSP = *sp.StoryPoints
	}
	if sum.CommittedSP > 0 {
		sum.CompletionPct = sum.CompletedSP * 100 / sum.CommittedSP
	}

	now := r.now()
	start := sp.CreatedAt
	if sp.StartDate != nil {
		start = *sp.StartDate
		sum.StartDate = start.Format("2006-01-02")
	}
	end := start.AddDate(0, 0, 7)
	if sp.EndDate != nil {
		end = *sp.EndDate
		sum.EndDate = end.Format("2006-01-02")
	}
	daysTotal := int(math.Round(end.Sub(start).Hours()/24.0)) + 1
	if daysTotal < 1 {
		daysTotal = 1
	}
	sum.DaysTotal = daysTotal
	remDays := int(math.Ceil(end.Sub(now).Hours() / 24.0))
	if remDays < 0 {
		remDays = 0
	}
	sum.DaysRemaining = remDays

	// Anti-exploit eligibility: duration >= 5 days AND committed_story_points >= 8 across >= 3 tasks
	durationSpan := int(math.Round(end.Sub(start).Hours() / 24.0))
	sum.EligibleForBuff = durationSpan >= 5 && sum.CommittedSP >= 8 && sum.TaskCount >= 3

	// Generate ASCII burndown series (up to 14 points)
	steps := daysTotal
	if steps > 14 {
		steps = 14
	}
	remainingNow := sum.CommittedSP - sum.CompletedSP
	if remainingNow < 0 {
		remainingNow = 0
	}
	for i := 0; i < steps; i++ {
		d := start.AddDate(0, 0, i*daysTotal/steps)
		ideal := sum.CommittedSP - (sum.CommittedSP * i / maxInt(1, steps-1))
		actual := remainingNow
		if d.Before(now) {
			// Linear interpolation from committed at start to remainingNow today
			elapsedRatio := float64(i) / float64(maxInt(1, steps-1))
			actual = int(math.Round(float64(sum.CommittedSP) - float64(sum.CompletedSP)*elapsedRatio))
		}
		sum.DailyPoints = append(sum.DailyPoints, domain.BurndownPoint{
			Date:        d.Format("01-02"),
			IdealSP:     ideal,
			RemainingSP: actual,
		})
	}
	return sum, nil
}

// CloseSprint closes a Sprint and triggers Momentum Overdrive buffs & Token payouts.
func (r *RPGService) CloseSprint(sprintID int64) (*domain.SprintClearResult, error) {
	sp, err := r.store.GetSprint(sprintID)
	if err != nil {
		return nil, err
	}
	bd, err := r.GetSprintBurndown(sprintID)
	if err != nil {
		return nil, err
	}

	if err := r.store.UpdateSprintStatus(sprintID, string(domain.StatusCompleted)); err != nil {
		return nil, err
	}

	res := &domain.SprintClearResult{
		SprintID:       sprintID,
		Title:          sp.Title,
		CompletionPct:  bd.CompletionPct,
		CommittedSP:    bd.CommittedSP,
		CompletedSP:    bd.CompletedSP,
		BuffMultiplier: 1.0,
	}

	now := r.now()
	eventKey := fmt.Sprintf("sprint_clear:%d", sprintID)
	alreadyPaid, _ := r.store.HasTokenLedgerEvent(eventKey)

	// Check <50% Overcommitted warning
	if bd.CommittedSP > 0 && bd.CompletionPct < 50 {
		res.Tier = "OVERCOMMITTED"
		res.AdvisoryMessage = "Velocity <50% of committed SP. Overcommitted warning active (24h) — ask your AI Co-Pilot to right-size the next sprint."
		_ = r.store.UpsertActiveBuff(&domain.RPGActiveBuff{
			BuffKey:      "sprint_overcommitted",
			Name:         "OVERCOMMITTED",
			Kind:         "debuff",
			XPMultiplier: 1.0,
			Description:  "Completed <50% sprint SP — right-size next sprint capacity.",
			ActivatedAt:  now,
			ExpiresAt:    now.Add(24 * time.Hour),
		})
		return res, nil
	}

	// Check anti-exploit minimums: duration >= 5 days AND committed_sp >= 8 AND tasks >= 3
	if !bd.EligibleForBuff {
		res.Tier = "UNRANKED"
		res.AdvisoryMessage = fmt.Sprintf(
			"Sprint closed (%d%%). Overdrive buffs require >= 5 days duration, >= 8 committed SP, and >= 3 tasks (had %dd span, %d SP, %d tasks).",
			bd.CompletionPct, bd.DaysTotal-1, bd.CommittedSP, bd.TaskCount,
		)
		return res, nil
	}

	if alreadyPaid {
		res.Tier = "ALREADY_CLAIMED"
		return res, nil
	}

	onTime := true
	if sp.EndDate != nil {
		endOfDay := time.Date(sp.EndDate.Year(), sp.EndDate.Month(), sp.EndDate.Day(), 23, 59, 59, 0, now.Location())
		if now.After(endOfDay) {
			onTime = false
		}
	}

	ch, err := r.store.GetCharacterState()
	if err != nil {
		return nil, err
	}

	switch {
	case bd.CompletionPct >= 100 && onTime:
		res.Tier = "GOLD"
		res.BuffName = "FLOW OVERDRIVE"
		res.BuffMultiplier = 1.35
		res.BuffDays = 7
		res.TokensGranted = 75
		res.HPRestored = ch.MaxHP - ch.HP
		ch.HP = ch.MaxHP
		ch.BurnoutActive = false

		// +1 Bonus MP respecting daily 1.75 ceiling and 1,825 season cap
		dateStr := now.Format("2006-01-02")
		earnedToday, _ := r.store.SumDailyPositiveMP(dateStr)
		bonusMP := math.Min(1.0, domain.DailyMPHardCap-earnedToday)
		if bonusMP < 0 {
			bonusMP = 0
		}
		if ch.MasteryPoints+bonusMP > domain.MaxMasteryPoints {
			bonusMP = math.Max(0, domain.MaxMasteryPoints-ch.MasteryPoints)
		}
		res.BonusMP = bonusMP
		ch.MasteryPoints = math.Round((ch.MasteryPoints+bonusMP)*10000) / 10000
		if bonusMP > 0 {
			_, _ = r.store.InsertXPLedger(&domain.RPGXPLedger{
				EventKey:   fmt.Sprintf("sprint_gold_mp:%d", sprintID),
				SourceType: "sprint",
				SourceID:   sprintID,
				RawMP:      1.0,
				FinalMP:    bonusMP,
				Note:       "Gold Sprint Clear Bonus MP: " + sp.Title,
				Date:       dateStr,
			})
		}

		// Sprint Relic Roll — unlock an unowned RelicOnly cosmetic
		inv, _ := r.store.ListInventory()
		owned := make(map[string]bool, len(inv))
		for _, it := range inv {
			owned[it.ItemKey] = true
		}
		for _, cat := range domain.SanctuaryCatalog() {
			if cat.RelicOnly && !owned[cat.Key] {
				_ = r.store.UpsertInventoryItem(&domain.RPGInventoryItem{
					ItemKey:  cat.Key,
					Category: cat.Category,
					Name:     cat.Name,
					Quantity: 1,
					Metadata: "Unlocked via Gold Sprint: " + sp.Title,
				})
				res.UnlockedRelic = cat.Name
				break
			}
		}

	case bd.CompletionPct >= 85:
		res.Tier = "SILVER"
		res.BuffName = "SILVER MOMENTUM"
		res.BuffMultiplier = 1.20
		res.BuffDays = 5
		res.TokensGranted = 35
		oldHP := ch.HP
		ch.HP = minInt(ch.MaxHP, ch.HP+25)
		res.HPRestored = ch.HP - oldHP

	case bd.CompletionPct >= 70:
		res.Tier = "BRONZE"
		res.BuffName = "BRONZE MOMENTUM"
		res.BuffMultiplier = 1.10
		res.BuffDays = 3
		res.TokensGranted = 15
		oldHP := ch.HP
		ch.HP = minInt(ch.MaxHP, ch.HP+10)
		res.HPRestored = ch.HP - oldHP

	default:
		res.Tier = "UNRANKED"
		res.AdvisoryMessage = fmt.Sprintf("Sprint closed at %d%% (70%%+ required for Bronze Overdrive).", bd.CompletionPct)
		return res, nil
	}

	if err := r.store.SaveCharacterState(ch); err != nil {
		return nil, err
	}
	if res.TokensGranted > 0 {
		_, _ = r.grantTokens(eventKey, res.TokensGranted, fmt.Sprintf("Sprint %s Clear: %s", res.Tier, sp.Title), "sprint", sprintID)
	}
	if res.BuffDays > 0 {
		_ = r.store.DeleteActiveBuff("sprint_overcommitted")
		_ = r.store.UpsertActiveBuff(&domain.RPGActiveBuff{
			BuffKey:      "sprint_overdrive",
			Name:         res.BuffName,
			Kind:         "buff",
			XPMultiplier: res.BuffMultiplier,
			Description:  fmt.Sprintf("%.2fx Global XP from %s (%s Clear)", res.BuffMultiplier, sp.Title, res.Tier),
			ActivatedAt:  now,
			ExpiresAt:    now.AddDate(0, 0, res.BuffDays),
		})
	}
	return res, nil
}

// ── Entropy Engine: Habit Miss Penalties & Burnout Comeback ──────────────────

// EvaluateDailyDecay runs idempotently for every calendar day between LastDecayEvalDate and yesterday.
func (r *RPGService) EvaluateDailyDecay() (*domain.DecayReport, error) {
	ch, err := r.store.GetCharacterState()
	if err != nil {
		return nil, err
	}
	now := r.now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	yesterday := today.AddDate(0, 0, -1)
	yesterdayStr := yesterday.Format("2006-01-02")

	rep := &domain.DecayReport{EvaluatedThrough: yesterdayStr}

	// First run: anchor LastDecayEvalDate to yesterday so fresh installs take zero retroactive damage
	if ch.LastDecayEvalDate == "" {
		ch.LastDecayEvalDate = yesterdayStr
		_ = r.store.SaveCharacterState(ch)
		return rep, nil
	}

	lastEval, err := time.ParseInLocation("2006-01-02", ch.LastDecayEvalDate, now.Location())
	if err != nil {
		ch.LastDecayEvalDate = yesterdayStr
		_ = r.store.SaveCharacterState(ch)
		return rep, nil
	}
	if !lastEval.Before(yesterday) {
		// Already evaluated through yesterday; populate current at-risk habits snapshot
		habits, _ := r.store.ListHabits()
		for _, h := range habits {
			if h.AtRisk {
				rep.AtRiskHabits = append(rep.AtRiskHabits, h.Title)
			}
		}
		return rep, nil
	}

	habits, err := r.store.ListHabits()
	if err != nil {
		return nil, err
	}
	inv, _ := r.store.ListInventory()
	hasRecoveryPod := false
	for _, it := range inv {
		if it.ItemKey == "mod_recovery_pod" && it.Quantity > 0 {
			hasRecoveryPod = true
			break
		}
	}

	atRiskSet := make(map[string]bool)
	decayedSet := make(map[string]bool)

	for cur := lastEval.AddDate(0, 0, 1); !cur.After(yesterday); cur = cur.AddDate(0, 0, 1) {
		evalStr := cur.Format("2006-01-02")

		// Check Cryo-Shield protection
		if ch.CryoFreezeUntil != "" && ch.CryoFreezeUntil >= evalStr {
			rep.ShieldProtected = true
			ch.LastDecayEvalDate = evalStr
			continue
		}

		allDailyDone := true
		dailyCount := 0

		for _, h := range habits {
			createdDay := time.Date(h.CreatedAt.Year(), h.CreatedAt.Month(), h.CreatedAt.Day(), 0, 0, 0, 0, now.Location())
			if cur.Before(createdDay) {
				continue
			}

			ds, _ := r.store.GetHabitDecayState(h.ID)
			if ds.LastEvaluatedDate >= evalStr {
				continue
			}

			// Fetch completions up through evalStr
			comps, _ := r.store.ListHabitCompletions(h.ID, "2000-01-01", evalStr)
			compSet := make(map[string]bool, len(comps))
			lastCompDate := createdDay
			for _, d := range comps {
				compSet[d] = true
				if dt, pErr := time.ParseInLocation("2006-01-02", d, now.Location()); pErr == nil && dt.After(lastCompDate) {
					lastCompDate = dt
				}
			}

			missedWindow := false
			cadence := h.CadenceType
			if cadence == "" {
				cadence = "daily"
			}

			if cadence == "daily" {
				dailyCount++
				if compSet[evalStr] {
					ds.ConsecutiveMisses = 0
					ds.AtRisk = false
				} else {
					allDailyDone = false
					missedWindow = true
				}
			} else {
				// Weekly quota habit: evaluate quota on Sundays (Weekday == 0)
				if cur.Weekday() == time.Sunday {
					weekStart := cur.AddDate(0, 0, -6)
					cnt := 0
					for i := 0; i < 7; i++ {
						if compSet[weekStart.AddDate(0, 0, i).Format("2006-01-02")] {
							cnt++
						}
					}
					target := h.TargetPerWeek
					if target <= 0 {
						target = 3
					}
					if cnt >= target {
						ds.ConsecutiveMisses = 0
						ds.AtRisk = false
					} else {
						missedWindow = true
					}
				} else if compSet[evalStr] {
					ds.AtRisk = false
				}
			}

			// Apply missed window escalation (Miss #1 = Grace AT RISK; Miss #2 = -8 HP; Miss #3+ = -15 HP)
			if missedWindow {
				ds.ConsecutiveMisses++
				ds.AtRisk = true
				atRiskSet[h.Title] = true

				if ds.ConsecutiveMisses == 2 {
					ch.HP -= 8
					rep.HPLost += 8
					mpLost := r.applySkillDecay(ch, h, evalStr, fmt.Sprintf("decay:miss2:%d:%s", h.ID, evalStr))
					rep.MPLost += mpLost
					decayedSet[h.Title] = true
				} else if ds.ConsecutiveMisses >= 3 {
					ch.HP -= 15
					rep.HPLost += 15
					mpLost := r.applySkillDecay(ch, h, evalStr, fmt.Sprintf("decay:miss3:%d:%s", h.ID, evalStr))
					rep.MPLost += mpLost
					decayedSet[h.Title] = true
				}
			}

			// Hard max_gap_days breach check (e.g. >10 days without climbing session → -20 HP)
			if h.MaxGapDays > 0 && !compSet[evalStr] {
				gapDays := int(math.Round(cur.Sub(lastCompDate).Hours() / 24.0))
				if gapDays > h.MaxGapDays {
					ds.AtRisk = true
					atRiskSet[h.Title] = true
					ch.HP -= 20
					rep.HPLost += 20
					mpLost := r.applySkillDecay(ch, h, evalStr, fmt.Sprintf("decay:maxgap:%d:%s", h.ID, evalStr))
					rep.MPLost += mpLost
					decayedSet[h.Title] = true
				}
			}

			ds.LastEvaluatedDate = evalStr
			_ = r.store.SaveHabitDecayState(ds)
		}

		// Biometric Recovery Pod passive: +2 HP/day when all daily habits are green
		if hasRecoveryPod && dailyCount > 0 && allDailyDone && ch.HP > 0 && ch.HP < ch.MaxHP {
			rec := minInt(2, ch.MaxHP-ch.HP)
			ch.HP += rec
			rep.HPRecovered += rec
		}

		// Check HP <= 0 Burnout trigger
		if ch.HP <= 0 {
			ch.HP = 0
			if !ch.BurnoutActive {
				ch.BurnoutActive = true
				ch.ComebackProgressSP = 0
				ch.ComebackProgressHabit = 0
				ch.ComebackStartDate = today.Format("2006-01-02")
				rep.BurnoutTriggered = true
			}
		}

		ch.LastDecayEvalDate = evalStr
	}

	if err := r.store.SaveCharacterState(ch); err != nil {
		return nil, err
	}
	for k := range atRiskSet {
		rep.AtRiskHabits = append(rep.AtRiskHabits, k)
	}
	sort.Strings(rep.AtRiskHabits)
	for k := range decayedSet {
		rep.DecayedHabits = append(rep.DecayedHabits, k)
	}
	sort.Strings(rep.DecayedHabits)
	return rep, nil
}

// applySkillDecay deducts 2% of current skill rank XP progress + 0.25 MP across linked skills.
func (r *RPGService) applySkillDecay(ch *domain.RPGCharacterState, h *domain.Habit, evalStr, eventKey string) float64 {
	if exists, _ := r.store.HasXPLedgerEvent(eventKey); exists {
		return 0
	}
	weights, _ := r.ResolveSkillsForHabit(h)
	totalMPLost := 0.0

	for idx, w := range weights {
		sk, err := r.store.GetRPGSkill(w.SkillID)
		if err != nil {
			continue
		}
		attr, err := r.store.GetRPGAttribute(sk.AttributeID)
		if err != nil {
			continue
		}

		xpLoss := int64(math.Max(1.0, math.Round(float64(sk.CurrentXP)*0.02*w.Weight)))
		if sk.CurrentXP == 0 {
			xpLoss = 0
		}
		if xpLoss > sk.CurrentXP {
			xpLoss = sk.CurrentXP
		}

		mpLoss := math.Round(0.25*w.Weight*10000) / 10000
		if mpLoss > sk.MasteryPoints {
			mpLoss = sk.MasteryPoints
		}
		if mpLoss > attr.MasteryPoints {
			mpLoss = attr.MasteryPoints
		}

		sk.CurrentXP -= xpLoss
		sk.MasteryPoints = math.Max(0, sk.MasteryPoints-mpLoss)
		sk.RustActive = true
		_ = r.store.UpdateRPGSkill(sk)

		attr.MasteryPoints = math.Max(0, attr.MasteryPoints-mpLoss)
		attr.RustActive = true
		_ = r.store.UpdateRPGAttribute(attr)

		totalMPLost += mpLoss

		if idx == 0 {
			skID := sk.ID
			attrID := attr.ID
			_, _ = r.store.InsertXPLedger(&domain.RPGXPLedger{
				EventKey:    eventKey,
				SourceType:  "decay",
				SourceID:    h.ID,
				SkillID:     &skID,
				AttributeID: &attrID,
				FinalXP:     -xpLoss,
				FinalMP:     -mpLoss,
				Note:        "Entropy Decay: " + h.Title,
				Date:        evalStr,
			})
		}
	}

	ch.MasteryPoints = math.Max(0, math.Round((ch.MasteryPoints-totalMPLost)*10000)/10000)
	ch.Title = domain.TierForProgress(ch.Level, ch.MasteryPoints).Title
	return totalMPLost
}

// advanceComebackQuest progresses the "Low-Friction Reboot" quest when HP=0 / BurnoutActive:
// Complete 3 small habits OR 3 SP of tasks across 2 days to restore 50 HP and clear burnout.
func (r *RPGService) advanceComebackQuest(spDelta, habitDelta int, dateStr string) (bool, error) {
	ch, err := r.store.GetCharacterState()
	if err != nil || !ch.BurnoutActive {
		return false, err
	}
	if ch.ComebackStartDate != "" {
		if st, pErr := time.Parse("2006-01-02", ch.ComebackStartDate); pErr == nil {
			if cur, cErr := time.Parse("2006-01-02", dateStr); cErr == nil {
				if cur.Sub(st).Hours()/24.0 > 2.0 {
					// Rolling 2-day window reset
					ch.ComebackStartDate = dateStr
					ch.ComebackProgressSP = 0
					ch.ComebackProgressHabit = 0
				}
			}
		}
	} else {
		ch.ComebackStartDate = dateStr
	}

	ch.ComebackProgressSP += spDelta
	ch.ComebackProgressHabit += habitDelta

	if ch.ComebackProgressSP >= 3 || ch.ComebackProgressHabit >= 3 {
		ch.BurnoutActive = false
		ch.HP = maxInt(50, ch.HP+50)
		if ch.HP > ch.MaxHP {
			ch.HP = ch.MaxHP
		}
		ch.ComebackProgressSP = 0
		ch.ComebackProgressHabit = 0
		ch.ComebackStartDate = ""
		return true, r.store.SaveCharacterState(ch)
	}
	return false, r.store.SaveCharacterState(ch)
}

// ── Sanctuary Token Shop, Cosmetics & Rewards ─────────────────────────────────

func (r *RPGService) BuyCatalogItem(itemKey string) (*RewardToast, error) {
	cat, ok := domain.FindCatalogItem(itemKey)
	if !ok {
		return nil, fmt.Errorf("unknown catalog item %q", itemKey)
	}
	if cat.RelicOnly {
		return nil, fmt.Errorf("%q is a Sprint Relic — unlock it via a 100%% Gold Sprint Clear", cat.Name)
	}

	ch, err := r.store.GetCharacterState()
	if err != nil {
		return nil, err
	}
	tier := domain.TierForProgress(ch.Level, ch.MasteryPoints)
	if tier.Tier < cat.RequiredTier {
		return nil, fmt.Errorf("requires Ascension Tier %d (%s) — currently Tier %d", cat.RequiredTier, domain.AscensionTiers[cat.RequiredTier-1].Title, tier.Tier)
	}

	// Non-consumable check
	if cat.Category != "utility" {
		if ex, _ := r.store.GetInventoryItem(cat.Key); ex != nil && ex.Quantity > 0 {
			return nil, fmt.Errorf("%q is already unlocked in your Sanctuary/Wardrobe", cat.Name)
		}
	}

	// Architecture sequential check
	if cat.Category == "architecture" {
		targetArch, _ := strconv.Atoi(cat.SlotValue)
		sanc, err := r.store.GetSanctuaryState()
		if err != nil {
			return nil, err
		}
		if targetArch > sanc.ArchitectureTier+1 {
			return nil, fmt.Errorf("must unlock Architecture Tier %d before Tier %d", sanc.ArchitectureTier+1, targetArch)
		}
	}

	// Cryo-Pass 30-day cooldown check
	now := r.now()
	if cat.Key == "util_cryo_pass" && ch.LastCryoUsedAt != "" {
		if lastUsed, pErr := time.ParseInLocation("2006-01-02", ch.LastCryoUsedAt, now.Location()); pErr == nil {
			daysSince := int(now.Sub(lastUsed).Hours() / 24.0)
			if daysSince < 30 {
				return nil, fmt.Errorf("Cryo-Pass cooldown active: max 1 per 30 days (%d days remaining)", 30-daysSince)
			}
		}
	}

	if ch.SovereignTokens < cat.CostTokens {
		return nil, fmt.Errorf("insufficient Sovereign Tokens: have %d ◈, need %d ◈", ch.SovereignTokens, cat.CostTokens)
	}

	txKey := fmt.Sprintf("shop:%s:%d", cat.Key, now.UnixNano())
	if cat.CostTokens > 0 {
		if _, err := r.grantTokens(txKey, -cat.CostTokens, "Sanctuary Purchase: "+cat.Name, "sanctuary", 0); err != nil {
			return nil, err
		}
		// Refresh character state after token deduction
		ch, _ = r.store.GetCharacterState()
	}

	if err := r.store.UpsertInventoryItem(&domain.RPGInventoryItem{
		ItemKey:  cat.Key,
		Category: cat.Category,
		Name:     cat.Name,
		Quantity: 1,
	}); err != nil {
		return nil, err
	}

	// Apply immediate effects for Architecture & Cryo-Pass
	switch cat.Category {
	case "architecture":
		targetArch, _ := strconv.Atoi(cat.SlotValue)
		sanc, _ := r.store.GetSanctuaryState()
		if sanc != nil && targetArch > sanc.ArchitectureTier {
			sanc.ArchitectureTier = targetArch
			_ = r.store.SaveSanctuaryState(sanc)
		}
	case "utility":
		if cat.Key == "util_cryo_pass" {
			ch.LastCryoUsedAt = now.Format("2006-01-02")
			ch.CryoFreezeUntil = now.AddDate(0, 0, 5).Format("2006-01-02")
			_ = r.store.SaveCharacterState(ch)
			_ = r.store.UpsertActiveBuff(&domain.RPGActiveBuff{
				BuffKey:      "cryo_shield",
				Name:         "CRYO-SHIELD",
				Kind:         "shield",
				XPMultiplier: 1.0,
				Description:  "Habit decay frozen through " + ch.CryoFreezeUntil,
				ActivatedAt:  now,
				ExpiresAt:    now.AddDate(0, 0, 5),
			})
		}
	case "headgear", "outfit", "tool", "companion", "aura", "theme":
		_ = r.EquipCosmetic(cat.Category, cat.Key)
	}

	return &RewardToast{
		Summary:      fmt.Sprintf("Unlocked %s (-%d ◈)", cat.Name, cat.CostTokens),
		TokensGained: -cat.CostTokens,
	}, nil
}

// EquipCosmetic equips an owned wardrobe layer or terminal color theme.
func (r *RPGService) EquipCosmetic(slot, itemKeyOrSlotVal string) error {
	inv, err := r.store.ListInventory()
	if err != nil {
		return err
	}
	owned := make(map[string]bool, len(inv))
	for _, it := range inv {
		if it.Quantity > 0 {
			owned[it.ItemKey] = true
		}
	}

	slotVal := itemKeyOrSlotVal
	found := false
	for _, cat := range domain.SanctuaryCatalog() {
		if cat.Category == slot && (cat.Key == itemKeyOrSlotVal || cat.SlotValue == itemKeyOrSlotVal) {
			if !owned[cat.Key] && cat.CostTokens > 0 {
				return fmt.Errorf("item %q is not yet unlocked", cat.Name)
			}
			slotVal = cat.SlotValue
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("unknown %s item %q", slot, itemKeyOrSlotVal)
	}

	ch, err := r.store.GetCharacterState()
	if err != nil {
		return err
	}
	switch slot {
	case "headgear":
		ch.EquippedHeadgear = slotVal
	case "outfit":
		ch.EquippedOutfit = slotVal
	case "tool":
		ch.EquippedTool = slotVal
	case "companion":
		ch.EquippedCompanion = slotVal
	case "aura":
		ch.EquippedAura = slotVal
	case "theme":
		ch.ActiveTheme = slotVal
	default:
		return fmt.Errorf("unsupported equipment slot %q", slot)
	}
	return r.store.SaveCharacterState(ch)
}

// RedeemCustomReward spends Sovereign Tokens on a user-defined real-world reward.
func (r *RPGService) RedeemCustomReward(rewardID int64) (*RewardToast, error) {
	rw, err := r.store.GetCustomReward(rewardID)
	if err != nil {
		return nil, err
	}
	now := r.now()
	txKey := fmt.Sprintf("custom_reward:%d:%d", rewardID, now.UnixNano())
	if _, err := r.grantTokens(txKey, -rw.CostTokens, "Real-World Reward: "+rw.Title, "reward", rewardID); err != nil {
		return nil, err
	}
	rw.RedeemedCount++
	rw.LastRedeemedAt = &now
	if err := r.store.UpdateCustomReward(rw); err != nil {
		return nil, err
	}
	return &RewardToast{
		Summary:      fmt.Sprintf("Redeemed '%s' (-%d ◈)", rw.Title, rw.CostTokens),
		TokensGained: -rw.CostTokens,
	}, nil
}

// PrestigeSeason ascends a Grandmaster character at 1,825 MP into the next 5-Year Season,
// awarding a Prestige Star while preserving all Trophies, Sanctuary modules, and Cosmetics.
func (r *RPGService) PrestigeSeason() error {
	ch, err := r.store.GetCharacterState()
	if err != nil {
		return err
	}
	if ch.MasteryPoints < domain.MaxMasteryPoints {
		return fmt.Errorf("Prestige requires %g MP (currently %.2f MP)", domain.MaxMasteryPoints, ch.MasteryPoints)
	}
	ch.Season++
	ch.PrestigeStars++
	ch.MasteryPoints = 0

	attrs, _ := r.store.ListRPGAttributes(ch.ProfileID, true)
	for _, a := range attrs {
		a.MasteryPoints = 0
		a.RustActive = false
		_ = r.store.UpdateRPGAttribute(a)
	}
	skills, _ := r.store.ListRPGSkills(ch.ProfileID, true)
	for _, sk := range skills {
		sk.MasteryPoints = 0
		sk.RustActive = false
		_ = r.store.UpdateRPGSkill(sk)
	}
	return r.store.SaveCharacterState(ch)
}

// ──HUD Snapshot & Multi-User Custom Stat Profiles ────────────────────────────

func (r *RPGService) GetHUD() (*domain.CharacterHUD, error) {
	_, _ = r.EvaluateDailyDecay()

	ch, err := r.store.GetCharacterState()
	if err != nil {
		return nil, err
	}
	prof, err := r.store.GetActiveRPGProfile()
	if err != nil {
		return nil, err
	}
	mult, buffs, _ := r.EffectiveXPMultiplier()
	attrs, _ := r.store.ListRPGAttributes(prof.ID, false)
	skills, _ := r.store.ListRPGSkills(prof.ID, false)

	skillsByAttr := make(map[int64][]*domain.RPGSkill)
	for _, sk := range skills {
		skillsByAttr[sk.AttributeID] = append(skillsByAttr[sk.AttributeID], sk)
	}
	for _, a := range attrs {
		a.Skills = skillsByAttr[a.ID]
	}

	habits, _ := r.store.ListHabits()
	var atRisk []*domain.Habit
	for _, h := range habits {
		streak, doneToday, _ := r.store.GetHabitStreak(h.ID)
		h.Streak = streak
		h.DoneToday = doneToday
		if h.AtRisk {
			atRisk = append(atRisk, h)
		}
	}
	if atRisk == nil {
		atRisk = []*domain.Habit{}
	}

	var activeSprintSummary *domain.SprintBurndownSummary
	if sp, _ := r.store.GetAnyActiveSprint(); sp != nil {
		activeSprintSummary, _ = r.GetSprintBurndown(sp.ID)
	}

	// Weekly Capacity Guardrail across active Goals
	activeGoals, _ := r.store.ListGoals(domain.StatusActive)
	goalHours := 0.0
	for _, g := range activeGoals {
		goalHours += g.WeeklyHours
	}
	budget := prof.WeeklyCapacityHours
	if budget <= 0 {
		budget = 18.0
	}
	utilPct := int(math.Round(goalHours / budget * 100.0))

	sanc, _ := r.store.GetSanctuaryState()
	inv, _ := r.store.ListInventory()
	trophies := 0
	for _, it := range inv {
		if it.Category == "trophy" {
			trophies++
		}
	}

	todayStr := r.now().Format("2006-01-02")
	earnedToday, _ := r.store.SumDailyPositiveMP(todayStr)

	return &domain.CharacterHUD{
		Character:       ch,
		Profile:         prof,
		Tier:            domain.TierForProgress(ch.Level, ch.MasteryPoints),
		EffectiveXPMult: mult,
		EarnedMPToday:   earnedToday,
		DailyMPCap:      domain.DailyMPHardCap,
		ActiveBuffs:     buffs,
		Attributes:      attrs,
		AtRiskHabits:    atRisk,
		ActiveSprint:    activeSprintSummary,
		WeeklyCapacity: domain.WeeklyCapacityStatus{
			GoalHoursCommitted: goalHours,
			GoalBudgetCap:      budget,
			WorkBaselineHours:  prof.WorkBaselineHours,
			TotalWeeklyLoad:    prof.WorkBaselineHours + goalHours,
			Overloaded:         goalHours > budget,
			UtilizationPct:     utilPct,
		},
		Sanctuary:   sanc,
		TrophyCount: trophies,
	}, nil
}

// ExportProfile serializes a profile's full Attribute, Sub-Skill, and Entity-Link schema.
func (r *RPGService) ExportProfile(profileID int64) (*domain.ProfileExportBundle, error) {
	profiles, err := r.store.ListRPGProfiles()
	if err != nil {
		return nil, err
	}
	var target *domain.RPGProfile
	for _, p := range profiles {
		if (profileID == 0 && p.IsActive) || p.ID == profileID {
			target = p
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("profile not found")
	}

	attrs, err := r.store.ListRPGAttributes(target.ID, false)
	if err != nil {
		return nil, err
	}
	skills, err := r.store.ListRPGSkills(target.ID, false)
	if err != nil {
		return nil, err
	}
	links, _ := r.store.ListEntitySkillLinks(target.ID)

	skillCodeByID := make(map[int64]string)
	skillsByAttr := make(map[int64][]domain.SkillExportEntry)
	for _, sk := range skills {
		skillCodeByID[sk.ID] = sk.Code
		skillsByAttr[sk.AttributeID] = append(skillsByAttr[sk.AttributeID], domain.SkillExportEntry{
			Code:        sk.Code,
			Name:        sk.Name,
			Description: sk.Description,
		})
	}

	bundle := &domain.ProfileExportBundle{
		Slug:                target.Slug,
		Name:                target.Name,
		Description:         target.Description,
		WeeklyCapacityHours: target.WeeklyCapacityHours,
		WorkBaselineHours:   target.WorkBaselineHours,
	}
	for _, a := range attrs {
		bundle.Attributes = append(bundle.Attributes, domain.AttributeExportEntry{
			Code:        a.Code,
			Name:        a.Name,
			Description: a.Description,
			Color:       a.Color,
			Icon:        a.Icon,
			Skills:      skillsByAttr[a.ID],
		})
	}
	for _, l := range links {
		if code, ok := skillCodeByID[l.SkillID]; ok {
			bundle.Links = append(bundle.Links, domain.LinkExportEntry{
				EntityType: l.EntityType,
				EntityRef:  l.EntityRef,
				SkillCode:  code,
				WeightPct:  l.WeightPct,
			})
		}
	}
	return bundle, nil
}

// ImportProfile creates or updates a custom stat profile from a JSON/YAML ProfileExportBundle.
func (r *RPGService) ImportProfile(bundle *domain.ProfileExportBundle, activate bool) (*domain.RPGProfile, error) {
	if bundle == nil || strings.TrimSpace(bundle.Slug) == "" || strings.TrimSpace(bundle.Name) == "" {
		return nil, fmt.Errorf("profile slug and name are required")
	}
	slug := strings.ToLower(strings.TrimSpace(bundle.Slug))
	existing, _ := r.store.GetRPGProfileBySlug(slug)

	var profID int64
	if existing != nil {
		existing.Name = bundle.Name
		existing.Description = bundle.Description
		if bundle.WeeklyCapacityHours > 0 {
			existing.WeeklyCapacityHours = bundle.WeeklyCapacityHours
		}
		if bundle.WorkBaselineHours > 0 {
			existing.WorkBaselineHours = bundle.WorkBaselineHours
		}
		if err := r.store.UpdateRPGProfile(existing); err != nil {
			return nil, err
		}
		profID = existing.ID
	} else {
		id, err := r.store.CreateRPGProfile(&domain.RPGProfile{
			Slug:                slug,
			Name:                bundle.Name,
			Description:         bundle.Description,
			WeeklyCapacityHours: bundle.WeeklyCapacityHours,
			WorkBaselineHours:   bundle.WorkBaselineHours,
		})
		if err != nil {
			return nil, err
		}
		profID = id
	}

	existingAttrs, _ := r.store.ListRPGAttributes(profID, true)
	attrByCode := make(map[string]*domain.RPGAttribute)
	for _, a := range existingAttrs {
		attrByCode[strings.ToUpper(a.Code)] = a
	}
	existingSkills, _ := r.store.ListRPGSkills(profID, true)
	skillByCode := make(map[string]*domain.RPGSkill)
	for _, sk := range existingSkills {
		skillByCode[strings.ToLower(sk.Code)] = sk
	}

	skillIDByCode := make(map[string]int64)
	for aPos, ae := range bundle.Attributes {
		code := strings.ToUpper(strings.TrimSpace(ae.Code))
		var attrID int64
		if ex, ok := attrByCode[code]; ok {
			ex.Name = ae.Name
			ex.Description = ae.Description
			if ae.Color != "" {
				ex.Color = ae.Color
			}
			if ae.Icon != "" {
				ex.Icon = ae.Icon
			}
			ex.Position = aPos
			ex.Archived = false
			_ = r.store.UpdateRPGAttribute(ex)
			attrID = ex.ID
		} else {
			id, err := r.store.CreateRPGAttribute(&domain.RPGAttribute{
				ProfileID:   profID,
				Code:        code,
				Name:        ae.Name,
				Description: ae.Description,
				Color:       ae.Color,
				Icon:        ae.Icon,
				Position:    aPos,
			})
			if err != nil {
				return nil, err
			}
			attrID = id
		}

		for sPos, se := range ae.Skills {
			sCode := strings.ToLower(strings.TrimSpace(se.Code))
			if exSk, ok := skillByCode[sCode]; ok {
				exSk.AttributeID = attrID
				exSk.Name = se.Name
				exSk.Description = se.Description
				exSk.Position = sPos
				exSk.Archived = false
				_ = r.store.UpdateRPGSkill(exSk)
				skillIDByCode[sCode] = exSk.ID
			} else {
				skID, err := r.store.CreateRPGSkill(&domain.RPGSkill{
					AttributeID: attrID,
					ProfileID:   profID,
					Code:        sCode,
					Name:        se.Name,
					Description: se.Description,
					Position:    sPos,
				})
				if err != nil {
					return nil, err
				}
				skillIDByCode[sCode] = skID
			}
		}
	}

	for _, lnk := range bundle.Links {
		if skID, ok := skillIDByCode[strings.ToLower(lnk.SkillCode)]; ok {
			_, _ = r.store.UpsertEntitySkillLink(&domain.RPGEntitySkillLink{
				ProfileID:  profID,
				EntityType: lnk.EntityType,
				EntityRef:  lnk.EntityRef,
				SkillID:    skID,
				WeightPct:  lnk.WeightPct,
			})
		}
	}

	if activate {
		if err := r.store.SetActiveRPGProfile(profID); err != nil {
			return nil, err
		}
	}
	return r.store.GetRPGProfileBySlug(slug)
}

// ParseProfileData parses either JSON or indented YAML-subset ProfileExportBundle files.
func ParseProfileData(raw []byte) (*domain.ProfileExportBundle, error) {
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "{") {
		var b domain.ProfileExportBundle
		if err := json.Unmarshal(raw, &b); err != nil {
			return nil, err
		}
		return &b, nil
	}
	// Minimal clean YAML parser for ProfileExportBundle
	b := &domain.ProfileExportBundle{WeeklyCapacityHours: 18, WorkBaselineHours: 40}
	inAttrs := false
	inSkills := false
	for _, line := range strings.Split(trimmed, "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		clean := strings.TrimSpace(line)

		if indent == 0 {
			inSkills = false
			if clean == "attributes:" {
				inAttrs = true
				continue
			}
			inAttrs = false
			k, v := splitKV(clean)
			switch k {
			case "slug":
				b.Slug = v
			case "name":
				b.Name = v
			case "description":
				b.Description = v
			case "weekly_capacity_hours":
				b.WeeklyCapacityHours, _ = strconv.ParseFloat(v, 64)
			case "work_baseline_hours":
				b.WorkBaselineHours, _ = strconv.ParseFloat(v, 64)
			}
			continue
		}

		if inAttrs {
			if indent <= 4 && strings.HasPrefix(clean, "- ") {
				inSkills = false
				b.Attributes = append(b.Attributes, domain.AttributeExportEntry{Color: "#7aa2f7", Icon: "◈"})
				k, v := splitKV(strings.TrimPrefix(clean, "- "))
				setAttrField(&b.Attributes[len(b.Attributes)-1], k, v)
				continue
			}
			if len(b.Attributes) == 0 {
				continue
			}
			curAttr := &b.Attributes[len(b.Attributes)-1]
			if clean == "skills:" {
				inSkills = true
				continue
			}
			if inSkills && indent >= 6 {
				if strings.HasPrefix(clean, "- ") {
					curAttr.Skills = append(curAttr.Skills, domain.SkillExportEntry{})
					k, v := splitKV(strings.TrimPrefix(clean, "- "))
					setSkillField(&curAttr.Skills[len(curAttr.Skills)-1], k, v)
				} else if len(curAttr.Skills) > 0 {
					k, v := splitKV(clean)
					setSkillField(&curAttr.Skills[len(curAttr.Skills)-1], k, v)
				}
			} else {
				k, v := splitKV(clean)
				setAttrField(curAttr, k, v)
			}
		}
	}
	if b.Slug == "" || b.Name == "" {
		return nil, fmt.Errorf("invalid YAML/JSON profile: missing slug or name")
	}
	return b, nil
}

// FormatProfileYAML renders a ProfileExportBundle as human-friendly YAML.
func FormatProfileYAML(b *domain.ProfileExportBundle) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("slug: %q\n", b.Slug))
	sb.WriteString(fmt.Sprintf("name: %q\n", b.Name))
	sb.WriteString(fmt.Sprintf("description: %q\n", b.Description))
	sb.WriteString(fmt.Sprintf("weekly_capacity_hours: %.1f\n", b.WeeklyCapacityHours))
	sb.WriteString(fmt.Sprintf("work_baseline_hours: %.1f\n", b.WorkBaselineHours))
	sb.WriteString("attributes:\n")
	for _, a := range b.Attributes {
		sb.WriteString(fmt.Sprintf("  - code: %q\n", a.Code))
		sb.WriteString(fmt.Sprintf("    name: %q\n", a.Name))
		sb.WriteString(fmt.Sprintf("    description: %q\n", a.Description))
		sb.WriteString(fmt.Sprintf("    color: %q\n", a.Color))
		sb.WriteString(fmt.Sprintf("    icon: %q\n", a.Icon))
		if len(a.Skills) > 0 {
			sb.WriteString("    skills:\n")
			for _, sk := range a.Skills {
				sb.WriteString(fmt.Sprintf("      - code: %q\n", sk.Code))
				sb.WriteString(fmt.Sprintf("        name: %q\n", sk.Name))
				sb.WriteString(fmt.Sprintf("        description: %q\n", sk.Description))
			}
		}
	}
	return sb.String()
}

func splitKV(s string) (string, string) {
	idx := strings.Index(s, ":")
	if idx < 0 {
		return strings.TrimSpace(s), ""
	}
	k := strings.TrimSpace(s[:idx])
	v := strings.TrimSpace(s[idx+1:])
	v = strings.Trim(v, `"'`)
	return k, v
}

func setAttrField(a *domain.AttributeExportEntry, k, v string) {
	switch k {
	case "code":
		a.Code = v
	case "name":
		a.Name = v
	case "description":
		a.Description = v
	case "color":
		a.Color = v
	case "icon":
		a.Icon = v
	}
}

func setSkillField(sk *domain.SkillExportEntry, k, v string) {
	switch k {
	case "code":
		sk.Code = v
	case "name":
		sk.Name = v
	case "description":
		sk.Description = v
	}
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
