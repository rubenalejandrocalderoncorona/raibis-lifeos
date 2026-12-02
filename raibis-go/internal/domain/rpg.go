package domain

import (
	"encoding/json"
	"time"
)

// ── Progression Constants ─────────────────────────────────────────────────────

const (
	MaxMasteryPoints      = 1825.0 // 365 days × 5 years
	MaxAttributeMPDefault = 305.0  // 1825 / 6 core attributes (rounded cap)
	MaxCharacterLevel     = 100
	MaxCharacterHP        = 100
	DailyMPFullCap        = 1.00 // 100% efficiency up to 1.0 MP/day
	DailyMPHalfCap        = 1.50 // 50% efficiency from 1.0 → 1.5 MP/day
	DailyMPHardCap        = 1.75 // Hard daily ceiling even with Sprint Overdrive buffs
)

// AscensionTier describes one of the 5 major yearly eras across Lv 1–100 / 0–1825 MP.
type AscensionTier struct {
	Tier        int     `json:"tier"`
	Roman       string  `json:"roman"`
	Title       string  `json:"title"`
	Subtitle    string  `json:"subtitle"`
	MinLevel    int     `json:"min_level"`
	MaxLevel    int     `json:"max_level"`
	MinMP       float64 `json:"min_mp"`
	MaxMP       float64 `json:"max_mp"`
	BadgeSymbol string  `json:"badge_symbol"`
}

var AscensionTiers = [5]AscensionTier{
	{1, "I", "Initiate", "Foundation & 66-Day Automaticity", 1, 20, 0, 365, "◇"},
	{2, "II", "Vanguard", "Deliberate Practice & Proof", 21, 40, 365, 730, "◆"},
	{3, "III", "Architect", "Market Leap & High Mastery", 41, 60, 730, 1095, "❖"},
	{4, "IV", "Principal", "Compounding Leverage", 61, 80, 1095, 1460, "✦"},
	{5, "V", "Ascendant", "Grandmaster of the Five-Year Arc", 81, 100, 1460, 1825, "👑"},
}

// TierForProgress returns the AscensionTier matching the character's Level and MasteryPoints.
func TierForProgress(level int, mp float64) AscensionTier {
	lvIdx := (level - 1) / 20
	if lvIdx < 0 {
		lvIdx = 0
	}
	if lvIdx > 4 {
		lvIdx = 4
	}
	mpIdx := int(mp / 365.0)
	if mp >= 1461 {
		mpIdx = 4
	} else if mpIdx > 4 {
		mpIdx = 4
	}
	if mpIdx < 0 {
		mpIdx = 0
	}
	// Take the higher unlocked milestone if MP or Level crosses threshold, or min?
	// Using max(lvIdx, mpIdx) rewards both deep mastery days and milestone XP bursts,
	// except Tier V requires either Lv 81+ or 1461+ MP.
	idx := lvIdx
	if mpIdx > idx {
		idx = mpIdx
	}
	return AscensionTiers[idx]
}

// RankForAttributeMP maps 0..305 MP on a single Attribute to Ranks F → SS.
func RankForAttributeMP(mp float64) (rank string, pctInRank int) {
	type band struct {
		r        string
		min, max float64
	}
	bands := []band{
		{"F", 0, 20},
		{"E", 20, 50},
		{"D", 50, 90},
		{"C", 90, 140},
		{"B", 140, 195},
		{"A", 195, 250},
		{"S", 250, 295},
		{"SS", 295, 305.01},
	}
	if mp < 0 {
		mp = 0
	}
	if mp >= 295 {
		pct := int((mp - 295) / 10.0 * 100)
		if pct > 100 {
			pct = 100
		}
		return "SS", pct
	}
	for _, b := range bands {
		if mp >= b.min && mp < b.max {
			pct := int((mp - b.min) / (b.max - b.min) * 100)
			return b.r, pct
		}
	}
	return "F", 0
}

// RankForSkillXP maps a Sub-Skill's current XP to a Rank & progress percentage.
func RankForSkillXP(xp int64) (rank string, level int, pct int) {
	if xp < 0 {
		xp = 0
	}
	thresholds := []struct {
		r   string
		min int64
		max int64
	}{
		{"F", 0, 250},
		{"E", 250, 750},
		{"D", 750, 1800},
		{"C", 1800, 4000},
		{"B", 4000, 8500},
		{"A", 8500, 16000},
		{"S", 16000, 30000},
		{"SS", 30000, 60000},
	}
	level = int(xp/250) + 1
	if level > 100 {
		level = 100
	}
	if xp >= 30000 {
		p := int((xp - 30000) * 100 / 30000)
		if p > 100 {
			p = 100
		}
		return "SS", level, p
	}
	for _, t := range thresholds {
		if xp >= t.min && xp < t.max {
			p := int((xp - t.min) * 100 / (t.max - t.min))
			return t.r, level, p
		}
	}
	return "F", 1, 0
}

// ── Database Entities ─────────────────────────────────────────────────────────

// RPGProfile represents a customizable stat/skill taxonomy ("Build Your Own LifeGame").
type RPGProfile struct {
	ID                  int64     `json:"id"`
	Slug                string    `json:"slug"`
	Name                string    `json:"name"`
	Description         string    `json:"description"`
	IsActive            bool      `json:"is_active"`
	WeeklyCapacityHours float64   `json:"weekly_capacity_hours"` // sustainable side-goal budget (default 18h)
	WorkBaselineHours   float64   `json:"work_baseline_hours"`   // baseline job/study load (default 40h)
	CreatedAt           time.Time `json:"created_at"`
}

// RPGCharacterState stores the player's live progression, avatar loadout, and entropy state.
type RPGCharacterState struct {
	ID                    int64     `json:"id"`
	ProfileID             int64     `json:"profile_id"`
	CharacterName         string    `json:"character_name"`
	Title                 string    `json:"title"`
	Season                int       `json:"season"`
	PrestigeStars         int       `json:"prestige_stars"`
	Level                 int       `json:"level"`
	TotalXP               int64     `json:"total_xp"`
	CurrentLevelXP        int64     `json:"current_level_xp"`
	NextLevelXP           int64     `json:"next_level_xp"`
	MasteryPoints         float64   `json:"mastery_points"`
	HP                    int       `json:"hp"`
	MaxHP                 int       `json:"max_hp"`
	SovereignTokens       int64     `json:"sovereign_tokens"`
	EquippedHeadgear      string    `json:"equipped_headgear"`
	EquippedOutfit        string    `json:"equipped_outfit"`
	EquippedTool          string    `json:"equipped_tool"`
	EquippedCompanion     string    `json:"equipped_companion"`
	EquippedAura          string    `json:"equipped_aura"`
	ActiveTheme           string    `json:"active_theme"`
	LastDecayEvalDate     string    `json:"last_decay_eval_date"`
	BurnoutActive         bool      `json:"burnout_active"`
	ComebackProgressSP    int       `json:"comeback_progress_sp"`
	ComebackProgressHabit int       `json:"comeback_progress_habit"`
	ComebackStartDate     string    `json:"comeback_start_date"`
	CryoFreezeUntil       string    `json:"cryo_freeze_until"`
	LastCryoUsedAt        string    `json:"last_cryo_used_at"`
	AvatarJSON            string    `json:"avatar_json,omitempty"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// AvatarConfig stores deep Rebels-in-the-Sky style pixel-art character customization.
type AvatarConfig struct {
	Archetype   int `json:"archetype"`    // 0:Human Sovereign, 1:Cyber-Synth, 2:Void Elf, 3:Solar Construct, 4:Astral Nomad
	SkinTone    int `json:"skin_tone"`    // 0..7 skin/chassis palettes
	HairStyle   int `json:"hair_style"`   // 0..7 pixel hairstyles
	HairColor   int `json:"hair_color"`   // 0..9 PICO-8 hair colors
	EyeStyle    int `json:"eye_style"`    // 0..5 eye/optic shapes
	EyeColor    int `json:"eye_color"`    // 0..7 iris/visor glow colors
	PrimaryDye  int `json:"primary_dye"`  // 0..9 outfit main color
	AccentDye   int `json:"accent_dye"`   // 0..9 trim/cape accent color
	FacialMark  int `json:"facial_mark"`  // 0:None, 1:Cyber-Circuit, 2:Starlight Scar, 3:Rebel Stripe, 4:Beard/Goatee
	BackdropIdx int `json:"backdrop_idx"` // 0:Deep Space Starfield, 1:Nebula Dusk, 2:Orbital Horizon, 3:Cyber Grid, 4:Crimson Eclipse
}

// DefaultAvatarConfig returns a vibrant Rebels-in-the-Sky default look.
func DefaultAvatarConfig() AvatarConfig {
	return AvatarConfig{
		Archetype:   0,
		SkinTone:    1,
		HairStyle:   0,
		HairColor:   3, // Electric Cyan-Silver
		EyeStyle:    0,
		EyeColor:    0, // Sky Cyan
		PrimaryDye:  1, // Rebel Indigo
		AccentDye:   4, // Sovereign Gold
		FacialMark:  1, // Subtle Cyber-Circuit
		BackdropIdx: 0, // Deep Space Starfield
	}
}

// ParseAvatar decodes AvatarJSON or returns DefaultAvatarConfig when unset.
func (c *RPGCharacterState) ParseAvatar() AvatarConfig {
	def := DefaultAvatarConfig()
	if c == nil || c.AvatarJSON == "" || c.AvatarJSON == "{}" {
		return def
	}
	var cfg AvatarConfig
	if err := json.Unmarshal([]byte(c.AvatarJSON), &cfg); err != nil {
		return def
	}
	return cfg
}

// SetAvatar serializes cfg into AvatarJSON.
func (c *RPGCharacterState) SetAvatar(cfg AvatarConfig) {
	if b, err := json.Marshal(cfg); err == nil {
		c.AvatarJSON = string(b)
	}
}

// RPGAttribute represents one of the Core Attributes (default 6, customizable).
type RPGAttribute struct {
	ID            int64       `json:"id"`
	ProfileID     int64       `json:"profile_id"`
	Code          string      `json:"code"`
	Name          string      `json:"name"`
	Description   string      `json:"description"`
	Color         string      `json:"color"`
	Icon          string      `json:"icon"`
	Position      int         `json:"position"`
	Archived      bool        `json:"archived"`
	MasteryPoints float64     `json:"mastery_points"`
	TotalXP       int64       `json:"total_xp"`
	RustActive    bool        `json:"rust_active"`
	Rank          string      `json:"rank"`
	RankPct       int         `json:"rank_pct"`
	Skills        []*RPGSkill `json:"skills,omitempty"`
}

// RPGSkill represents an expandable Sub-Skill beneath an RPGAttribute.
type RPGSkill struct {
	ID            int64   `json:"id"`
	AttributeID   int64   `json:"attribute_id"`
	ProfileID     int64   `json:"profile_id"`
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	Position      int     `json:"position"`
	Archived      bool    `json:"archived"`
	TotalXP       int64   `json:"total_xp"`
	CurrentXP     int64   `json:"current_xp"`
	MasteryPoints float64 `json:"mastery_points"`
	RustActive    bool    `json:"rust_active"`
	Rank          string  `json:"rank"`
	Level         int     `json:"level"`
	RankPct       int     `json:"rank_pct"`
	AttributeCode string  `json:"attribute_code,omitempty"`
}

// RPGEntitySkillLink maps a Category, Tag, Project, Goal, Habit, or HabitType to Sub-Skills with weights.
type RPGEntitySkillLink struct {
	ID         int64  `json:"id"`
	ProfileID  int64  `json:"profile_id"`
	EntityType string `json:"entity_type"` // category | tag | project | goal | habit | habit_type
	EntityRef  string `json:"entity_ref"`  // ID string or lowercase name/slug
	SkillID    int64  `json:"skill_id"`
	WeightPct  int    `json:"weight_pct"` // e.g. 70 + 30 = 100
	SkillName  string `json:"skill_name,omitempty"`
}

// RPGXPLedger records every XP and Mastery Point mutation (positive or decay).
type RPGXPLedger struct {
	ID          int64     `json:"id"`
	EventKey    string    `json:"event_key"`
	SourceType  string    `json:"source_type"` // task | habit | pomodoro | project | goal | sprint | decay
	SourceID    int64     `json:"source_id"`
	SkillID     *int64    `json:"skill_id,omitempty"`
	AttributeID *int64    `json:"attribute_id,omitempty"`
	RawXP       int64     `json:"raw_xp"`
	FinalXP     int64     `json:"final_xp"`
	RawMP       float64   `json:"raw_mp"`
	FinalMP     float64   `json:"final_mp"`
	Note        string    `json:"note"`
	Date        string    `json:"date"` // YYYY-MM-DD
	CreatedAt   time.Time `json:"created_at"`
}

// RPGTokenLedger records every Sovereign Token (◈) grant or Sanctuary purchase.
type RPGTokenLedger struct {
	ID           int64     `json:"id"`
	EventKey     string    `json:"event_key"`
	Delta        int64     `json:"delta"`
	BalanceAfter int64     `json:"balance_after"`
	Reason       string    `json:"reason"`
	SourceType   string    `json:"source_type"`
	SourceID     int64     `json:"source_id"`
	CreatedAt    time.Time `json:"created_at"`
}

// RPGActiveBuff represents a timed multiplier, shield, or warning state.
type RPGActiveBuff struct {
	ID           int64     `json:"id"`
	BuffKey      string    `json:"buff_key"`
	Name         string    `json:"name"`
	Kind         string    `json:"kind"` // buff | debuff | shield
	XPMultiplier float64   `json:"xp_multiplier"`
	Description  string    `json:"description"`
	ActivatedAt  time.Time `json:"activated_at"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// RPGInventoryItem tracks owned Sanctuary modules, Avatar cosmetics, Themes, and Utility items.
type RPGInventoryItem struct {
	ID          int64     `json:"id"`
	ItemKey     string    `json:"item_key"`
	Category    string    `json:"category"` // architecture | module | headgear | outfit | tool | companion | aura | theme | utility | trophy
	Name        string    `json:"name"`
	Quantity    int       `json:"quantity"`
	Metadata    string    `json:"metadata,omitempty"` // JSON or plaque inscription for trophies
	AcquiredAt  time.Time `json:"acquired_at"`
}

// RPGSanctuaryState tracks the player's Citadel headquarters layout.
type RPGSanctuaryState struct {
	ID               int64     `json:"id"`
	ArchitectureTier int       `json:"architecture_tier"` // 1..5
	CitadelName      string    `json:"citadel_name"`
	LayoutJSON       string    `json:"layout_json"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// RPGCustomReward represents a user-defined real-life reward redeemable with Sovereign Tokens.
type RPGCustomReward struct {
	ID             int64      `json:"id"`
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	CostTokens     int64      `json:"cost_tokens"`
	RedeemedCount  int        `json:"redeemed_count"`
	LastRedeemedAt *time.Time `json:"last_redeemed_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// HabitDecayState persists daily miss counters per habit for idempotent Entropy evaluation.
type HabitDecayState struct {
	HabitID           int64  `json:"habit_id"`
	ConsecutiveMisses int    `json:"consecutive_misses"`
	AtRisk            bool   `json:"at_risk"`
	LastEvaluatedDate string `json:"last_evaluated_date"`
}

// ── Composite HUD & Summary Payloads ──────────────────────────────────────────

// SprintBurndownSummary holds metrics for an active or closed sprint.
type SprintBurndownSummary struct {
	SprintID        int64            `json:"sprint_id"`
	Title           string           `json:"title"`
	Status          Status           `json:"status"`
	StartDate       string           `json:"start_date,omitempty"`
	EndDate         string           `json:"end_date,omitempty"`
	DaysTotal       int              `json:"days_total"`
	DaysRemaining   int              `json:"days_remaining"`
	TaskCount       int              `json:"task_count"`
	DoneTaskCount   int              `json:"done_task_count"`
	CommittedSP     int              `json:"committed_sp"`
	CompletedSP     int              `json:"completed_sp"`
	CompletionPct   int              `json:"completion_pct"`
	EligibleForBuff bool             `json:"eligible_for_buff"`
	DailyPoints     []BurndownPoint  `json:"daily_points,omitempty"`
}

type BurndownPoint struct {
	Date        string `json:"date"`
	IdealSP     int    `json:"ideal_sp"`
	RemainingSP int    `json:"remaining_sp"`
}

// SprintClearResult summarizes rewards granted upon closing a Sprint.
type SprintClearResult struct {
	SprintID        int64   `json:"sprint_id"`
	Title           string  `json:"title"`
	Tier            string  `json:"tier"` //GOLD | SILVER | BRONZE | UNRANKED | OVERCOMMITTED
	CompletionPct   int     `json:"completion_pct"`
	CommittedSP     int     `json:"committed_sp"`
	CompletedSP     int     `json:"completed_sp"`
	TokensGranted   int64   `json:"tokens_granted"`
	HPRestored      int     `json:"hp_restored"`
	BonusMP         float64 `json:"bonus_mp"`
	BuffName        string  `json:"buff_name,omitempty"`
	BuffMultiplier  float64 `json:"buff_multiplier"`
	BuffDays        int     `json:"buff_days"`
	UnlockedRelic   string  `json:"unlocked_relic,omitempty"`
	AdvisoryMessage string  `json:"advisory_message,omitempty"`
}

// DecayReport summarizes changes produced by EvaluateDailyDecay.
type DecayReport struct {
	EvaluatedThrough string   `json:"evaluated_through"`
	AtRiskHabits     []string `json:"at_risk_habits"`
	DecayedHabits    []string `json:"decayed_habits"`
	HPLost           int      `json:"hp_lost"`
	HPRecovered      int      `json:"hp_recovered"`
	MPLost           float64  `json:"mp_lost"`
	BurnoutTriggered bool     `json:"burnout_triggered"`
	ShieldProtected  bool     `json:"shield_protected"`
}

// WeeklyCapacityStatus tracks Goal committed weekly hours against sustainable guardrails.
type WeeklyCapacityStatus struct {
	GoalHoursCommitted float64 `json:"goal_hours_committed"`
	GoalBudgetCap      float64 `json:"goal_budget_cap"`
	WorkBaselineHours  float64 `json:"work_baseline_hours"`
	TotalWeeklyLoad    float64 `json:"total_weekly_load"`
	Overloaded         bool    `json:"overloaded"`
	UtilizationPct     int     `json:"utilization_pct"`
}

// CharacterHUD is the unified snapshot returned to TUI and `lifeos agent status --json`.
type CharacterHUD struct {
	Character       *RPGCharacterState     `json:"character"`
	Profile         *RPGProfile            `json:"profile"`
	Tier            AscensionTier          `json:"tier"`
	EffectiveXPMult float64                `json:"effective_xp_multiplier"`
	EarnedMPToday   float64                `json:"earned_mp_today"`
	DailyMPCap      float64                `json:"daily_mp_cap"`
	ActiveBuffs     []*RPGActiveBuff       `json:"active_buffs"`
	Attributes      []*RPGAttribute        `json:"attributes"`
	AtRiskHabits    []*Habit               `json:"at_risk_habits"`
	ActiveSprint    *SprintBurndownSummary `json:"active_sprint,omitempty"`
	WeeklyCapacity  WeeklyCapacityStatus   `json:"weekly_capacity"`
	Sanctuary       *RPGSanctuaryState     `json:"sanctuary"`
	TrophyCount     int                    `json:"trophy_count"`
}

// ProfileExportBundle enables YAML/JSON import/export of custom stat profiles.
type ProfileExportBundle struct {
	Slug                string                 `json:"slug"`
	Name                string                 `json:"name"`
	Description         string                 `json:"description"`
	WeeklyCapacityHours float64                `json:"weekly_capacity_hours"`
	WorkBaselineHours   float64                `json:"work_baseline_hours"`
	Attributes          []AttributeExportEntry `json:"attributes"`
	Links               []LinkExportEntry      `json:"links,omitempty"`
}

type AttributeExportEntry struct {
	Code        string             `json:"code"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Color       string             `json:"color"`
	Icon        string             `json:"icon"`
	Skills      []SkillExportEntry `json:"skills"`
}

type SkillExportEntry struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type LinkExportEntry struct {
	EntityType string `json:"entity_type"`
	EntityRef  string `json:"entity_ref"`
	SkillCode  string `json:"skill_code"`
	WeightPct  int    `json:"weight_pct"`
}

// ── Sanctuary & Wardrobe Catalog (5-Year Token Economy, >18,000 ◈ Total) ─────

type CatalogItem struct {
	Key          string `json:"key"`
	Name         string `json:"name"`
	Category     string `json:"category"` // architecture | module | headgear | outfit | tool | companion | aura | theme | utility
	SlotValue    string `json:"slot_value"`
	CostTokens   int64  `json:"cost_tokens"`
	RequiredTier int    `json:"required_tier"` // 1..5
	RelicOnly    bool   `json:"relic_only"`    // true = Sprint Gold Clear Relic Roll drop (or ultra-rare)
	Description  string `json:"description"`
	ASCIIGlyph   string `json:"ascii_glyph"`
}

// SanctuaryCatalog returns the full 5-year progression catalog (46 items totaling ~19,200 ◈).
func SanctuaryCatalog() []CatalogItem {
	return []CatalogItem{
		// ── 1. Architectural Tiers (500 → 5,000 ◈) ───────────────────────────
		{Key: "arch_tier_1", Name: "Basement Terminal", Category: "architecture", SlotValue: "1", CostTokens: 0, RequiredTier: 1, Description: "Starter subterranean node with concrete walls and a single CRT desk.", ASCIIGlyph: "[T1]"},
		{Key: "arch_tier_2", Name: "Hacker Studio", Category: "architecture", SlotValue: "2", CostTokens: 500, RequiredTier: 1, Description: "Expanded brick-and-steel studio with dedicated training & server alcoves.", ASCIIGlyph: "[T2]"},
		{Key: "arch_tier_3", Name: "Cybernetic Loft", Category: "architecture", SlotValue: "3", CostTokens: 1500, RequiredTier: 2, Description: "High-ceiling skyline loft with panoramic telemetry glass and two-wing floorplan.", ASCIIGlyph: "[T3]"},
		{Key: "arch_tier_4", Name: "Orbital Command Deck", Category: "architecture", SlotValue: "4", CostTokens: 3200, RequiredTier: 3, Description: "Low-orbit strategic bridge overlooking continents with zero-G training bay.", ASCIIGlyph: "[T4]"},
		{Key: "arch_tier_5", Name: "Ascendant Citadel", Category: "architecture", SlotValue: "5", CostTokens: 5000, RequiredTier: 4, Description: "Five-wing sovereign spire of mastery, housing the Grand Archive & Quantum Core.", ASCIIGlyph: "[T5]"},

		// ── 2. Functional & Aesthetic Sanctuary Modules (12 Modules) ─────────
		{Key: "mod_espresso", Name: "Precision Espresso Station", Category: "module", SlotValue: "espresso", CostTokens: 120, RequiredTier: 1, Description: "9-bar rotary espresso rig & burr grinder steaming quietly in the corner.", ASCIIGlyph: "☕[ESP]"},
		{Key: "mod_whiteboard", Name: "Systems Architecture Glassboard", Category: "module", SlotValue: "glassboard", CostTokens: 160, RequiredTier: 1, Description: "Edge-lit glass wall etched with distributed systems & Bayesian DAGs.", ASCIIGlyph: "▦[DAG]"},
		{Key: "mod_hangboard", Name: "20mm Edge Hangboard Rig", Category: "module", SlotValue: "hangboard", CostTokens: 220, RequiredTier: 1, Description: "Doorframe beechwood fingerboard for disciplined tendon conditioning.", ASCIIGlyph: "╦[20mm]"},
		{Key: "mod_trophy_hall", Name: "Sovereign Trophy Hall", Category: "module", SlotValue: "trophy_hall", CostTokens: 250, RequiredTier: 1, Description: "Illuminated obsidian gallery mounting named plaques for every cleared Goal.", ASCIIGlyph: "🏆[HALL]"},
		{Key: "mod_library", Name: "Second-Brain Library Wing", Category: "module", SlotValue: "library", CostTokens: 380, RequiredTier: 2, Description: "Floor-to-ceiling zettelkasten stacks linked to your live Markdown Vault.", ASCIIGlyph: "📚[LIB]"},
		{Key: "mod_woody_wall", Name: "Home Bouldering Woody (40°)", Category: "module", SlotValue: "woody_wall", CostTokens: 520, RequiredTier: 2, Description: "Overhanging 40-degree spray wall with LED moon-hold problem presets.", ASCIIGlyph: "🧗[40°]"},
		{Key: "mod_gpu_rack", Name: "Server & GPU Cluster Rack", Category: "module", SlotValue: "gpu_rack", CostTokens: 650, RequiredTier: 2, Description: "Liquid-cooled 8x GPU inference rack humming with local agent swarms.", ASCIIGlyph: "▤[GPUx8]"},
		{Key: "mod_recovery_pod", Name: "Biometric Recovery Pod", Category: "module", SlotValue: "recovery_pod", CostTokens: 800, RequiredTier: 2, Description: "Passive Effect: +2 HP regen/day whenever all daily habits are completed.", ASCIIGlyph: "✚[POD]"},
		{Key: "mod_zen_bonsai", Name: "Hydroponic Hinoki Garden", Category: "module", SlotValue: "bonsai", CostTokens: 300, RequiredTier: 2, Description: "Mist-lit cypress & moss sanctuary calming high-stakes decision loops.", ASCIIGlyph: "🌲[ZEN]"},
		{Key: "mod_telemetry", Name: "Global Pipeline Holomap", Category: "module", SlotValue: "holomap", CostTokens: 700, RequiredTier: 3, Description: "3D projection globe tracking international career capital & venture nodes.", ASCIIGlyph: "🌐[MAP]"},
		{Key: "mod_sec_vault", Name: "Zero-Trust Airgap Bunker", Category: "module", SlotValue: "airgap", CostTokens: 900, RequiredTier: 3, Description: "Faraday-shielded cryptographic terminal & hardware key forge.", ASCIIGlyph: "🛡[SEC]"},
		{Key: "mod_quantum_core", Name: "Autonomous Agentic Core", Category: "module", SlotValue: "quantum_core", CostTokens: 1400, RequiredTier: 4, Description: "Crystalline multi-agent orchestrator pulsing at the center of the Citadel.", ASCIIGlyph: "⚛[CORE]"},

		// ── 3. Character Wardrobe: Headgear ──────────────────────────────────
		{Key: "head_none", Name: "Unadorned Focus", Category: "headgear", SlotValue: "none", CostTokens: 0, RequiredTier: 1, Description: "Clean baseline silhouette.", ASCIIGlyph: " "},
		{Key: "head_visor", Name: "Telemetry HUD Visor", Category: "headgear", SlotValue: "visor", CostTokens: 90, RequiredTier: 1, Description: "Translucent amber optic bar displaying Pomodoro & velocity metrics.", ASCIIGlyph: "═"},
		{Key: "head_headphones", Name: "ANC Deep-Work Cans", Category: "headgear", SlotValue: "headphones", CostTokens: 110, RequiredTier: 1, Description: "Matte-black studio headphones sealing out distraction.", ASCIIGlyph: "🎧"},
		{Key: "head_circlet", Name: "Neural Link Circlet", Category: "headgear", SlotValue: "circlet", CostTokens: 320, RequiredTier: 2, Description: "Titanium temple band bridging thought to MCP toolchains.", ASCIIGlyph: "◈"},
		{Key: "head_halo", Name: "Crown of Stochastic Clarity", Category: "headgear", SlotValue: "crown", CostTokens: 850, RequiredTier: 4, Description: "Floating geometric crown of a Principal Systems Architect.", ASCIIGlyph: "♛"},
		{Key: "head_relic_helm", Name: "Relic: Astral Vanguard Diadem", Category: "headgear", SlotValue: "diadem", CostTokens: 950, RequiredTier: 2, RelicOnly: true, Description: "Rare Sprint Gold Relic forged in flawless velocity.", ASCIIGlyph: "✦"},

		// ── 4. Character Wardrobe: Outfits / Armor ───────────────────────────
		{Key: "outfit_hoodie", Name: "Initiate Tech-Fleece", Category: "outfit", SlotValue: "hoodie", CostTokens: 0, RequiredTier: 1, Description: "Reliable heavyweight charcoal hoodie.", ASCIIGlyph: "/|\\"},
		{Key: "outfit_chalk", Name: "Climber's Utility Harness", Category: "outfit", SlotValue: "climber", CostTokens: 140, RequiredTier: 1, Description: "Chalk-dusted athletic shell with brushed-aluminum carabiners.", ASCIIGlyph: "/╬\\"},
		{Key: "outfit_trench", Name: "Architect's Cyber-Coat", Category: "outfit", SlotValue: "trench", CostTokens: 340, RequiredTier: 2, Description: "High-collar weatherproof coat lined with fiber-optic seams.", ASCIIGlyph: "/║\\"},
		{Key: "outfit_exo", Name: "Vanguard Exo-Rig", Category: "outfit", SlotValue: "exorig", CostTokens: 680, RequiredTier: 3, Description: "Carbon-titanium posture & endurance exoskeleton.", ASCIIGlyph: "╔╬╗"},
		{Key: "outfit_mantle", Name: "Ascendant Sovereign Mantle", Category: "outfit", SlotValue: "mantle", CostTokens: 1200, RequiredTier: 5, Description: "Ceremonial obsidian-and-gold regalia of 5-year mastery.", ASCIIGlyph: "╔❖╗"},

		// ── 5. Character Wardrobe: Primary Tool / Deck ───────────────────────
		{Key: "tool_kb", Name: "Split Ortho Mechanical Deck", Category: "tool", SlotValue: "keyboard", CostTokens: 0, RequiredTier: 1, Description: "40% wireless split keyboard.", ASCIIGlyph: "⌨"},
		{Key: "tool_cyberdeck", Name: "Hermes Field Cyberdeck", Category: "tool", SlotValue: "cyberdeck", CostTokens: 180, RequiredTier: 1, Description: "Rugged portable terminal wired directly to your AI Co-Pilot.", ASCIIGlyph: "▣"},
		{Key: "tool_chalkbag", Name: "Mag-Lock Chalk & Brush Kit", Category: "tool", SlotValue: "chalk", CostTokens: 150, RequiredTier: 1, Description: "Boar-hair crimp brush & competition chalk.", ASCIIGlyph: "◈"},
		{Key: "tool_grimoire", Name: "Bayesian Decision Ledger", Category: "tool", SlotValue: "ledger", CostTokens: 420, RequiredTier: 2, Description: "Leather-bound Monte Carlo & EV calibration tome.", ASCIIGlyph: "📖"},
		{Key: "tool_scepter", Name: "Staff of Distributed Consensus", Category: "tool", SlotValue: "staff", CostTokens: 900, RequiredTier: 4, Description: "Forged from zero-downtime production deployments.", ASCIIGlyph: "☤"},

		// ── 6. Companions / Drones ───────────────────────────────────────────
		{Key: "comp_none", Name: "Solo Operator", Category: "companion", SlotValue: "none", CostTokens: 0, RequiredTier: 1, Description: "No active drone companion.", ASCIIGlyph: " "},
		{Key: "comp_caiman", Name: "cAIman Cyber-Gator", Category: "companion", SlotValue: "caiman", CostTokens: 280, RequiredTier: 1, Description: "Armored emerald cyber-alligator snapping up scope creep.", ASCIIGlyph: "<º=="},
		{Key: "comp_owl", Name: "Owl of Athena", Category: "companion", SlotValue: "owl", CostTokens: 320, RequiredTier: 2, Description: "Brass-and-sapphire mechanical owl watching over deep study.", ASCIIGlyph: "{o,o}"},
		{Key: "comp_probe", Name: "Orbital Telemetry Probe", Category: "companion", SlotValue: "probe", CostTokens: 480, RequiredTier: 2, Description: "Silent hovering sphere projecting burndown vectors.", ASCIIGlyph: "-(◎)-"},
		{Key: "comp_relic_phoenix", Name: "Relic: Entropy-Eater Sprite", Category: "companion", SlotValue: "phoenix", CostTokens: 950, RequiredTier: 3, RelicOnly: true, Description: "Rare Sprint Gold Relic companion radiating golden momentum.", ASCIIGlyph: "~✦~"},

		// ── 7. Aura Borders ──────────────────────────────────────────────────
		{Key: "aura_none", Name: "Standard Frame", Category: "aura", SlotValue: "standard", CostTokens: 0, RequiredTier: 1, Description: "Clean terminal border.", ASCIIGlyph: "─"},
		{Key: "aura_matrix", Name: "Phosphor Signal Field", Category: "aura", SlotValue: "phosphor", CostTokens: 160, RequiredTier: 1, Description: "Subtle emerald telemetry glyphs framing your avatar.", ASCIIGlyph: "░"},
		{Key: "aura_plasma", Name: " High-Voltage Arc", Category: "aura", SlotValue: "arc", CostTokens: 420, RequiredTier: 2, Description: "Crackling cyan potential energy.", ASCIIGlyph: "⚡"},
		{Key: "aura_sovereign", Name: "Golden Singularity Halo", Category: "aura", SlotValue: "singularity", CostTokens: 1100, RequiredTier: 4, RelicOnly: true, Description: "Radiant gold-and-violet aura unlocked by peak execution.", ASCIIGlyph: "✦"},

		// ── 8. Lipgloss TUI Color Themes (75 → 500 ◈) ────────────────────────
		{Key: "theme_pico8", Name: "Rebel Sky PICO-8 (Arcade)", Category: "theme", SlotValue: "pico8_rebel", CostTokens: 0, RequiredTier: 1, Description: "Vibrant 16-bit space-pirate & Pokédex pixel palette.", ASCIIGlyph: "🎨"},
		{Key: "theme_raibis", Name: "Raibis Deep (Classic)", Category: "theme", SlotValue: "raibis_deep", CostTokens: 0, RequiredTier: 1, Description: "Signature deep-ocean slate & steel blue.", ASCIIGlyph: "🎨"},
		{Key: "theme_tokyo", Name: "Tokyo Night", Category: "theme", SlotValue: "tokyo_night", CostTokens: 120, RequiredTier: 1, Description: "Indigo dusk with electric lavender & cyan accents.", ASCIIGlyph: "🎨"},
		{Key: "theme_catppuccin", Name: "Catppuccin Mocha", Category: "theme", SlotValue: "catppuccin_mocha", CostTokens: 150, RequiredTier: 1, Description: "Warm espresso dark palette with pastel mauve & peach.", ASCIIGlyph: "🎨"},
		{Key: "theme_phosphor", Name: "Phosphor CRT Green", Category: "theme", SlotValue: "phosphor_green", CostTokens: 180, RequiredTier: 1, Description: "Retro P1 phosphor green terminal glow on obsidian.", ASCIIGlyph: "🎨"},
		{Key: "theme_cyberpunk", Name: "Cyberpunk Gold", Category: "theme", SlotValue: "cyberpunk_gold", CostTokens: 350, RequiredTier: 2, Description: "High-contrast chrome yellow, neon magenta, and night black.", ASCIIGlyph: "🎨"},
		{Key: "theme_zen", Name: "Monochrome Zen", Category: "theme", SlotValue: "monochrome_zen", CostTokens: 240, RequiredTier: 2, Description: "Distraction-free alabaster ink on sumi charcoal.", ASCIIGlyph: "🎨"},

		// ── 9. Bounded Tactical Utility Items ────────────────────────────────
		{Key: "util_cryo_pass", Name: "Deload / Travel Cryo-Pass", Category: "utility", SlotValue: "cryo_5d", CostTokens: 150, RequiredTier: 1, Description: "Max 1 per 30 days: freezes habit decay for 5 days during planned rest or travel.", ASCIIGlyph: "❄"},
		{Key: "util_respec_codex", Name: "Skill Respec Codex", Category: "utility", SlotValue: "respec", CostTokens: 200, RequiredTier: 1, Description: "Unlocks a full skill-mapping weight recalibration token.", ASCIIGlyph: "📜"},
	}
}

// FindCatalogItem looks up an item in SanctuaryCatalog by key.
func FindCatalogItem(key string) (CatalogItem, bool) {
	for _, it := range SanctuaryCatalog() {
		if it.Key == key {
			return it, true
		}
	}
	return CatalogItem{}, false
}
