package storage

import (
	"database/sql"
	"time"

	"github.com/raibis/raibis-go/internal/domain"
)

// ── Habit completions ──────────────────────────────────────────────────────────

func (s *sqliteStorage) LogHabitCompletion(habitID int64, date string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`INSERT OR IGNORE INTO habit_completions (habit_id, date) VALUES (?, ?)`,
		habitID, date,
	)
	return err
}

func (s *sqliteStorage) RemoveHabitCompletion(habitID int64, date string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`DELETE FROM habit_completions WHERE habit_id = ? AND date = ?`,
		habitID, date,
	)
	return err
}

func (s *sqliteStorage) ListHabitCompletions(habitID int64, from, to string) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT date FROM habit_completions WHERE habit_id = ? AND date >= ? AND date <= ? ORDER BY date DESC`,
		habitID, from, to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var dates []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		dates = append(dates, d)
	}
	if dates == nil {
		dates = []string{}
	}
	return dates, rows.Err()
}

func (s *sqliteStorage) GetHabitStreak(habitID int64) (streak int, doneToday bool, err error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	now := time.Now().Local()
	today := now.Format("2006-01-02")

	var cadenceType string
	var targetPerWeek int
	_ = s.db.QueryRow(`SELECT COALESCE(cadence_type,'daily'), COALESCE(target_per_week,7) FROM habits WHERE id = ?`, habitID).
		Scan(&cadenceType, &targetPerWeek)

	rows, qErr := s.db.Query(
		`SELECT date FROM habit_completions WHERE habit_id = ? ORDER BY date DESC`,
		habitID,
	)
	if qErr != nil {
		return 0, false, qErr
	}
	defer rows.Close()

	var dates []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return 0, false, err
		}
		dates = append(dates, d)
	}
	if err := rows.Err(); err != nil {
		return 0, false, err
	}

	dateSet := make(map[string]bool, len(dates))
	for _, d := range dates {
		dateSet[d] = true
	}

	doneToday = dateSet[today]

	if cadenceType == "weekly" && targetPerWeek > 0 && targetPerWeek < 7 {
		// For weekly quota habits, count consecutive ISO weeks meeting quota
		// (plus current week's completions if not yet missed).
		weekStart := startOfISOWeek(now)
		curCount := countDatesInRange(dateSet, weekStart, 7)
		if curCount >= targetPerWeek {
			streak += curCount
		} else {
			streak += curCount
		}
		cursorWeek := weekStart.AddDate(0, 0, -7)
		for i := 0; i < 260; i++ {
			cnt := countDatesInRange(dateSet, cursorWeek, 7)
			if cnt < targetPerWeek {
				break
			}
			streak += cnt
			cursorWeek = cursorWeek.AddDate(0, 0, -7)
		}
		return streak, doneToday, nil
	}

	// Count consecutive days backwards from today (or from yesterday if today isn't done yet!)
	cursor := now
	if !doneToday {
		yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
		if dateSet[yesterday] {
			cursor = now.AddDate(0, 0, -1)
		}
	}
	for {
		ds := cursor.Format("2006-01-02")
		if !dateSet[ds] {
			break
		}
		streak++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return streak, doneToday, nil
}

func startOfISOWeek(t time.Time) time.Time {
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7 // Sunday = 7
	}
	d := t.AddDate(0, 0, -(wd - 1))
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, t.Location())
}

func countDatesInRange(dateSet map[string]bool, start time.Time, days int) int {
	c := 0
	for i := 0; i < days; i++ {
		if dateSet[start.AddDate(0, 0, i).Format("2006-01-02")] {
			c++
		}
	}
	return c
}

// ── SQLite implementation for Habits ─────────────────────────────────────────

const habitSelectCols = `
SELECT h.id, h.title, h.type, h.reference_id, h.created_at, h.workspace_id,
       COALESCE(h.cadence_type, 'daily'), COALESCE(h.target_per_week, 7),
       COALESCE(h.max_gap_days, 0), h.skill_id, COALESCE(h.is_deep_session, 0),
       COALESCE(ds.at_risk, 0), COALESCE(ds.consecutive_misses, 0),
       COALESCE(sk.name, '')
FROM habits h
LEFT JOIN rpg_habit_decay_state ds ON ds.habit_id = h.id
LEFT JOIN rpg_skills sk ON sk.id = h.skill_id`

// CreateHabit inserts a new Habit and returns its generated ID.
func (s *sqliteStorage) CreateHabit(h *domain.Habit) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cadence := h.CadenceType
	if cadence == "" {
		cadence = "daily"
	}
	targetPW := h.TargetPerWeek
	if targetPW <= 0 {
		if cadence == "daily" {
			targetPW = 7
		} else {
			targetPW = 3
		}
	}
	deep := 0
	if h.IsDeepSession {
		deep = 1
	}

	res, err := s.db.Exec(
		`INSERT INTO habits (title, type, reference_id, workspace_id, cadence_type, target_per_week, max_gap_days, skill_id, is_deep_session)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		h.Title, string(h.Type), nullableStr(h.ReferenceID), h.WorkspaceID,
		cadence, targetPW, h.MaxGapDays, h.SkillID, deep,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// GetHabit retrieves a single Habit by ID.
func (s *sqliteStorage) GetHabit(id int64) (*domain.Habit, error) {
	s.mu.RLock()
	row := s.db.QueryRow(habitSelectCols+` WHERE h.id = ?`, id)
	h, err := scanHabit(row)
	s.mu.RUnlock()
	if err != nil {
		return nil, err
	}
	s.hydrateHabitWindowMetrics(h)
	return h, nil
}

// ListHabits returns all habits, newest first.
func (s *sqliteStorage) ListHabits() ([]*domain.Habit, error) {
	s.mu.RLock()
	rows, err := s.db.Query(habitSelectCols + ` ORDER BY h.created_at DESC`)
	if err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	var out []*domain.Habit
	for rows.Next() {
		h, scanErr := scanHabit(rows)
		if scanErr != nil {
			rows.Close()
			s.mu.RUnlock()
			return nil, scanErr
		}
		out = append(out, h)
	}
	err = rows.Err()
	rows.Close()
	s.mu.RUnlock()
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []*domain.Habit{}
	}
	for _, h := range out {
		s.hydrateHabitWindowMetrics(h)
	}
	return out, nil
}

func (s *sqliteStorage) hydrateHabitWindowMetrics(h *domain.Habit) {
	now := time.Now().Local()
	weekStart := startOfISOWeek(now).Format("2006-01-02")
	today := now.Format("2006-01-02")

	s.mu.RLock()
	defer s.mu.RUnlock()

	var doneWeek int
	_ = s.db.QueryRow(
		`SELECT COUNT(*) FROM habit_completions WHERE habit_id = ? AND date >= ? AND date <= ?`,
		h.ID, weekStart, today,
	).Scan(&doneWeek)
	h.DoneThisWeek = doneWeek

	var lastDate sql.NullString
	_ = s.db.QueryRow(
		`SELECT MAX(date) FROM habit_completions WHERE habit_id = ?`,
		h.ID,
	).Scan(&lastDate)
	if lastDate.Valid && lastDate.String != "" {
		if lt, err := time.ParseInLocation("2006-01-02", lastDate.String, now.Location()); err == nil {
			todayDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			diff := int(todayDay.Sub(lt).Hours() / 24)
			if diff < 0 {
				diff = 0
			}
			h.DaysSinceLast = diff
		}
	} else {
		createdDay := time.Date(h.CreatedAt.Year(), h.CreatedAt.Month(), h.CreatedAt.Day(), 0, 0, 0, 0, now.Location())
		todayDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		diff := int(todayDay.Sub(createdDay).Hours() / 24)
		if diff < 0 {
			diff = 0
		}
		h.DaysSinceLast = diff
	}
}

// UpdateHabit replaces a Habit's mutable fields.
func (s *sqliteStorage) UpdateHabit(h *domain.Habit) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cadence := h.CadenceType
	if cadence == "" {
		cadence = "daily"
	}
	targetPW := h.TargetPerWeek
	if targetPW <= 0 {
		if cadence == "daily" {
			targetPW = 7
		} else {
			targetPW = 3
		}
	}
	deep := 0
	if h.IsDeepSession {
		deep = 1
	}

	_, err := s.db.Exec(
		`UPDATE habits SET title = ?, type = ?, reference_id = ?, workspace_id = ?,
		 cadence_type = ?, target_per_week = ?, max_gap_days = ?, skill_id = ?, is_deep_session = ?
		 WHERE id = ?`,
		h.Title, string(h.Type), nullableStr(h.ReferenceID), h.WorkspaceID,
		cadence, targetPW, h.MaxGapDays, h.SkillID, deep, h.ID,
	)
	return err
}

// DeleteHabit removes a Habit by ID.
func (s *sqliteStorage) DeleteHabit(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`DELETE FROM habits WHERE id = ?`, id)
	return err
}

// ── Scan helper ───────────────────────────────────────────────────────────────

type scannerRow interface {
	Scan(dest ...any) error
}

func scanHabit(sc scannerRow) (*domain.Habit, error) {
	var (
		h           domain.Habit
		refID       sql.NullString
		rawAt       string
		workspaceID sql.NullInt64
		skillID     sql.NullInt64
		isDeep      int
		atRisk      int
	)
	if err := sc.Scan(
		&h.ID, &h.Title, &h.Type, &refID, &rawAt, &workspaceID,
		&h.CadenceType, &h.TargetPerWeek, &h.MaxGapDays, &skillID, &isDeep,
		&atRisk, &h.ConsecutiveMisses, &h.SkillName,
	); err != nil {
		return nil, err
	}
	if refID.Valid {
		h.ReferenceID = &refID.String
	}
	if workspaceID.Valid {
		h.WorkspaceID = &workspaceID.Int64
	}
	if skillID.Valid {
		h.SkillID = &skillID.Int64
	}
	h.IsDeepSession = isDeep != 0
	h.AtRisk = atRisk != 0
	if t, err := time.Parse("2006-01-02 15:04:05", rawAt); err == nil {
		h.CreatedAt = t
	}
	return &h, nil
}

// nullableStr converts a *string to a SQL-compatible value (nil if pointer is nil).
func nullableStr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}
