package domain

import "time"

// HabitType defines the category of a Habit.
// The "learning" type requires a valid StudyTrack reference.
type HabitType string

const (
	HabitTypeLearning   HabitType = "learning"
	HabitTypeFitness    HabitType = "fitness"
	HabitTypeMeditation HabitType = "meditation"
	HabitTypeGeneral    HabitType = "general"
)

// Habit represents a trackable recurring behaviour.
//
// When Type == HabitTypeLearning, ReferenceID must be set to a valid
// StudyTrack objective ID.  The service layer validates this via the
// StudyTrack REST API before persisting.
type Habit struct {
	// ID is the SQLite primary key.
	ID int64 `json:"id"`

	// Title is a short human-readable label.
	Title string `json:"title"`

	// Type categorises the habit.
	Type HabitType `json:"type"`

	// ReferenceID is an optional pointer to an external entity.
	// For Type=="learning" this is a StudyTrack objective ID.
	ReferenceID *string `json:"reference_id,omitempty"`

	// WorkspaceID assigns this specific record to a workspace; nil means
	// unassigned (visible only in the "All workspaces" view).
	WorkspaceID *int64 `json:"workspace_id,omitempty"`

	// RPG & Cadence fields (Schema v4)
	CadenceType   string `json:"cadence_type"`    // "daily" | "weekly" (e.g. 2x/week, 3x/week)
	TargetPerWeek int    `json:"target_per_week"` // 7 for daily, or 1..7 for weekly
	MaxGapDays    int    `json:"max_gap_days"`    // 0 = none, e.g. 10 = never >10 days gap
	SkillID       *int64 `json:"skill_id,omitempty"`
	IsDeepSession bool   `json:"is_deep_session"` // true = +25 XP athletic/deep study habit

	// CreatedAt is set by the database on insert.
	CreatedAt time.Time `json:"created_at"`

	// Computed fields — populated by list endpoints, not stored.
	Streak            int    `json:"streak"`
	DoneToday         bool   `json:"done_today"`
	DoneThisWeek      int    `json:"done_this_week"`
	DaysSinceLast     int    `json:"days_since_last"`
	AtRisk            bool   `json:"at_risk"`
	ConsecutiveMisses int    `json:"consecutive_misses"`
	SkillName         string `json:"skill_name,omitempty"`
}

// HabitCompletion records that a habit was performed on a given date.
type HabitCompletion struct {
	HabitID int64  `json:"habit_id"`
	Date    string `json:"date"` // YYYY-MM-DD
}
