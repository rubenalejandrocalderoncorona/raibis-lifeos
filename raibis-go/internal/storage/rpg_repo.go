package storage

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/raibis/raibis-go/internal/domain"
)

// ── Cross-process SQLite Data Version ─────────────────────────────────────────

func (s *sqliteStorage) GetDataVersion() (int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var ver int64
	if err := s.db.QueryRow(`PRAGMA data_version`).Scan(&ver); err != nil {
		return 0, err
	}
	return ver, nil
}

// ── Global Sprint Helpers ─────────────────────────────────────────────────────

func (s *sqliteStorage) ListAllSprints() ([]*domain.Sprint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, project_id, title, COALESCE(goal,''), start_date, end_date, status, created_at, story_points, COALESCE(content_json,''), workspace_id
		 FROM sprints ORDER BY CASE WHEN status='active' THEN 0 WHEN status='planned' THEN 1 ELSE 2 END, created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Sprint
	for rows.Next() {
		sp, err := scanSprint(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	if out == nil {
		out = []*domain.Sprint{}
	}
	return out, rows.Err()
}

func (s *sqliteStorage) GetAnyActiveSprint() (*domain.Sprint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, project_id, title, COALESCE(goal,''), start_date, end_date, status, created_at, story_points, COALESCE(content_json,''), workspace_id
		 FROM sprints WHERE status='active' ORDER BY created_at DESC LIMIT 1`,
	)
	sp, err := scanSprint(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return sp, err
}

// ── Full Resources CRUD & Pomodoro Sessions ──────────────────────────────────

func (s *sqliteStorage) CreateResource(r *domain.Resource) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rt := r.ResourceType
	if rt == "" {
		rt = "link"
	}
	res, err := s.db.Exec(
		`INSERT INTO resources (title, url, file_path, resource_type, body, goal_id, project_id, task_id, workspace_id, content_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Title, emptyToNil(r.URL), nullableStr(r.FilePath), rt, emptyToNil(r.Body),
		r.GoalID, r.ProjectID, r.TaskID, r.WorkspaceID, emptyToNil(r.ContentJSON),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) GetResource(id int64) (*domain.Resource, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, title, COALESCE(url,''), file_path, COALESCE(resource_type,'link'), COALESCE(body,''),
		 goal_id, project_id, task_id, workspace_id, COALESCE(content_json,''), created_at, updated_at
		 FROM resources WHERE id=?`, id,
	)
	return scanResource(row)
}

func (s *sqliteStorage) ListResources() ([]*domain.Resource, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, title, COALESCE(url,''), file_path, COALESCE(resource_type,'link'), COALESCE(body,''),
		 goal_id, project_id, task_id, workspace_id, COALESCE(content_json,''), created_at, updated_at
		 FROM resources ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Resource
	for rows.Next() {
		r, err := scanResource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if out == nil {
		out = []*domain.Resource{}
	}
	return out, rows.Err()
}

func (s *sqliteStorage) UpdateResource(r *domain.Resource) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rt := r.ResourceType
	if rt == "" {
		rt = "link"
	}
	_, err := s.db.Exec(
		`UPDATE resources SET title=?, url=?, file_path=?, resource_type=?, body=?,
		 goal_id=?, project_id=?, task_id=?, workspace_id=?, updated_at=CURRENT_TIMESTAMP
		 WHERE id=?`,
		r.Title, emptyToNil(r.URL), nullableStr(r.FilePath), rt, emptyToNil(r.Body),
		r.GoalID, r.ProjectID, r.TaskID, r.WorkspaceID, r.ID,
	)
	return err
}

func (s *sqliteStorage) DeleteResource(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM resources WHERE id=?`, id)
	return err
}

func scanResource(sc scannerRow) (*domain.Resource, error) {
	var (
		r                    domain.Resource
		fp                   sql.NullString
		goalID, projID, tID  sql.NullInt64
		wsID                 sql.NullInt64
		createdAt, updatedAt string
	)
	if err := sc.Scan(
		&r.ID, &r.Title, &r.URL, &fp, &r.ResourceType, &r.Body,
		&goalID, &projID, &tID, &wsID, &r.ContentJSON, &createdAt, &updatedAt,
	); err != nil {
		return nil, err
	}
	if fp.Valid {
		r.FilePath = &fp.String
	}
	if goalID.Valid {
		r.GoalID = &goalID.Int64
	}
	if projID.Valid {
		r.ProjectID = &projID.Int64
	}
	if tID.Valid {
		r.TaskID = &tID.Int64
	}
	if wsID.Valid {
		r.WorkspaceID = &wsID.Int64
	}
	r.CreatedAt, _ = parseTime(createdAt)
	r.UpdatedAt, _ = parseTime(updatedAt)
	return &r, nil
}

func (s *sqliteStorage) LogPomodoroSession(p *domain.PomodoroSession) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dur := p.DurationMins
	if dur <= 0 {
		dur = 25
	}
	comp := 1
	if !p.Completed {
		comp = 0
	}
	started := time.Now().UTC().Format("2006-01-02 15:04:05")
	if !p.StartedAt.IsZero() {
		started = p.StartedAt.UTC().Format("2006-01-02 15:04:05")
	}
	res, err := s.db.Exec(
		`INSERT INTO pomodoro_sessions (task_id, duration_mins, completed, started_at) VALUES (?, ?, ?, ?)`,
		p.TaskID, dur, comp, started,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) ListPomodoroSessions(limit int) ([]*domain.PomodoroSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, task_id, duration_mins, completed, started_at FROM pomodoro_sessions ORDER BY id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.PomodoroSession
	for rows.Next() {
		var p domain.PomodoroSession
		var tid sql.NullInt64
		var comp int
		var started string
		if err := rows.Scan(&p.ID, &tid, &p.DurationMins, &comp, &started); err != nil {
			return nil, err
		}
		if tid.Valid {
			p.TaskID = &tid.Int64
		}
		p.Completed = comp != 0
		p.StartedAt, _ = parseTime(started)
		out = append(out, &p)
	}
	if out == nil {
		out = []*domain.PomodoroSession{}
	}
	return out, rows.Err()
}

// ── Seed Default RPG Profiles, Character & Sanctuary ─────────────────────────

func (s *sqliteStorage) seedDefaultRPGData() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	presets := domain.StarterProfilePresets()
	var defaultProfileID int64

	for idx, bundle := range presets {
		var existingID int64
		err := s.db.QueryRow(`SELECT id FROM rpg_profiles WHERE slug = ?`, bundle.Slug).Scan(&existingID)
		if err == nil {
			if idx == 0 {
				defaultProfileID = existingID
			}
			continue
		}
		isActive := 0
		if idx == 0 {
			// Activate default only if no profile is currently active
			var activeCount int
			_ = s.db.QueryRow(`SELECT COUNT(*) FROM rpg_profiles WHERE is_active = 1`).Scan(&activeCount)
			if activeCount == 0 {
				isActive = 1
			}
		}
		res, err := s.db.Exec(
			`INSERT INTO rpg_profiles (slug, name, description, is_active, weekly_capacity_hours, work_baseline_hours)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			bundle.Slug, bundle.Name, bundle.Description, isActive, bundle.WeeklyCapacityHours, bundle.WorkBaselineHours,
		)
		if err != nil {
			return fmt.Errorf("seed profile %s: %w", bundle.Slug, err)
		}
		profID, _ := res.LastInsertId()
		if idx == 0 {
			defaultProfileID = profID
		}

		skillCodeToID := make(map[string]int64)
		for aPos, attr := range bundle.Attributes {
			aRes, err := s.db.Exec(
				`INSERT INTO rpg_attributes (profile_id, code, name, description, color, icon, position)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				profID, attr.Code, attr.Name, attr.Description, attr.Color, attr.Icon, aPos,
			)
			if err != nil {
				return fmt.Errorf("seed attribute %s: %w", attr.Code, err)
			}
			attrID, _ := aRes.LastInsertId()

			for sPos, sk := range attr.Skills {
				sRes, err := s.db.Exec(
					`INSERT INTO rpg_skills (attribute_id, profile_id, code, name, description, position)
					 VALUES (?, ?, ?, ?, ?, ?)`,
					attrID, profID, sk.Code, sk.Name, sk.Description, sPos,
				)
				if err != nil {
					return fmt.Errorf("seed skill %s: %w", sk.Code, err)
				}
				skID, _ := sRes.LastInsertId()
				skillCodeToID[sk.Code] = skID
			}
		}

		for _, lnk := range bundle.Links {
			if skID, ok := skillCodeToID[lnk.SkillCode]; ok {
				_, _ = s.db.Exec(
					`INSERT OR IGNORE INTO rpg_entity_skill_links (profile_id, entity_type, entity_ref, skill_id, weight_pct)
					 VALUES (?, ?, ?, ?, ?)`,
					profID, lnk.EntityType, strings.ToLower(lnk.EntityRef), skID, lnk.WeightPct,
				)
			}
		}
	}

	// Ensure at least one profile is active
	var activeProfID int64
	if err := s.db.QueryRow(`SELECT id FROM rpg_profiles WHERE is_active = 1 LIMIT 1`).Scan(&activeProfID); err != nil {
		activeProfID = defaultProfileID
		_, _ = s.db.Exec(`UPDATE rpg_profiles SET is_active = 1 WHERE id = ?`, activeProfID)
	}

	// Ensure singleton character state exists
	today := time.Now().Local().Format("2006-01-02")
	_, err := s.db.Exec(
		`INSERT OR IGNORE INTO rpg_character_state (
			id, profile_id, character_name, title, season, prestige_stars,
			level, total_xp, current_level_xp, next_level_xp, mastery_points,
			hp, max_hp, sovereign_tokens, equipped_headgear, equipped_outfit,
			equipped_tool, equipped_companion, equipped_aura, active_theme,
			last_decay_eval_date
		) VALUES (1, ?, 'Sovereign', 'Initiate', 1, 0, 1, 0, 0, 120, 0.0, 100, 100, 0, 'none', 'hoodie', 'keyboard', 'none', 'standard', 'raibis_deep', ?)`,
		activeProfID, today,
	)
	if err != nil {
		return fmt.Errorf("seed character state: %w", err)
	}

	// Ensure singleton sanctuary state exists
	_, err = s.db.Exec(
		`INSERT OR IGNORE INTO rpg_sanctuary_state (id, architecture_tier, citadel_name, layout_json)
		 VALUES (1, 1, 'The Sovereign Citadel', '{}')`,
	)
	if err != nil {
		return fmt.Errorf("seed sanctuary state: %w", err)
	}

	// Seed baseline free items into inventory
	for _, cat := range domain.SanctuaryCatalog() {
		if cat.CostTokens == 0 && !cat.RelicOnly {
			_, _ = s.db.Exec(
				`INSERT OR IGNORE INTO rpg_inventory (item_key, category, name, quantity) VALUES (?, ?, ?, 1)`,
				cat.Key, cat.Category, cat.Name,
			)
		}
	}

	// Seed starter custom real-world rewards if table is empty so user sees examples right away
	var rwCount int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM rpg_custom_rewards`).Scan(&rwCount)
	if rwCount == 0 {
		starterRewards := []struct {
			title string
			desc  string
			cost  int64
		}{
			{"Specialty Pour-Over / Cafe Session", "Guilt-free artisan coffee & pastry reward", 80},
			{"Guilt-Free Gaming / Cinema Evening", "Full evening unplugged entertainment pass", 250},
			{"New Bouldering Shoes / Chalk Upgrade", "Performance climbing gear upgrade", 800},
			{"Weekend Mountain / Adventure Retreat", "Cleared major milestone celebration trip", 1500},
		}
		for _, rw := range starterRewards {
			_, _ = s.db.Exec(
				`INSERT INTO rpg_custom_rewards (title, description, cost_tokens) VALUES (?, ?, ?)`,
				rw.title, rw.desc, rw.cost,
			)
		}
	}

	return nil
}

// ── RPG Profiles ──────────────────────────────────────────────────────────────

func (s *sqliteStorage) ListRPGProfiles() ([]*domain.RPGProfile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, slug, name, description, is_active, weekly_capacity_hours, work_baseline_hours, created_at
		 FROM rpg_profiles ORDER BY id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.RPGProfile
	for rows.Next() {
		p, err := scanRPGProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *sqliteStorage) GetActiveRPGProfile() (*domain.RPGProfile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, slug, name, description, is_active, weekly_capacity_hours, work_baseline_hours, created_at
		 FROM rpg_profiles WHERE is_active = 1 LIMIT 1`,
	)
	return scanRPGProfile(row)
}

func (s *sqliteStorage) GetRPGProfileBySlug(slug string) (*domain.RPGProfile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, slug, name, description, is_active, weekly_capacity_hours, work_baseline_hours, created_at
		 FROM rpg_profiles WHERE slug = ?`, slug,
	)
	return scanRPGProfile(row)
}

func (s *sqliteStorage) CreateRPGProfile(p *domain.RPGProfile) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	capH := p.WeeklyCapacityHours
	if capH <= 0 {
		capH = 18.0
	}
	baseH := p.WorkBaselineHours
	if baseH <= 0 {
		baseH = 40.0
	}
	res, err := s.db.Exec(
		`INSERT INTO rpg_profiles (slug, name, description, is_active, weekly_capacity_hours, work_baseline_hours)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		p.Slug, p.Name, p.Description, boolToInt(p.IsActive), capH, baseH,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) UpdateRPGProfile(p *domain.RPGProfile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`UPDATE rpg_profiles SET name=?, description=?, weekly_capacity_hours=?, work_baseline_hours=? WHERE id=?`,
		p.Name, p.Description, p.WeeklyCapacityHours, p.WorkBaselineHours, p.ID,
	)
	return err
}

func (s *sqliteStorage) SetActiveRPGProfile(profileID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(`UPDATE rpg_profiles SET is_active = 0`); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE rpg_profiles SET is_active = 1 WHERE id = ?`, profileID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE rpg_character_state SET profile_id = ?, updated_at = CURRENT_TIMESTAMP WHERE id = 1`, profileID); err != nil {
		return err
	}
	return tx.Commit()
}

func scanRPGProfile(sc scannerRow) (*domain.RPGProfile, error) {
	var p domain.RPGProfile
	var active int
	var rawAt string
	if err := sc.Scan(&p.ID, &p.Slug, &p.Name, &p.Description, &active, &p.WeeklyCapacityHours, &p.WorkBaselineHours, &rawAt); err != nil {
		return nil, err
	}
	p.IsActive = active != 0
	p.CreatedAt, _ = parseTime(rawAt)
	return &p, nil
}

// ── Character State ───────────────────────────────────────────────────────────

func (s *sqliteStorage) GetCharacterState() (*domain.RPGCharacterState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, profile_id, character_name, title, season, prestige_stars,
		 level, total_xp, current_level_xp, next_level_xp, mastery_points,
		 hp, max_hp, sovereign_tokens,
		 equipped_headgear, equipped_outfit, equipped_tool, equipped_companion, equipped_aura, active_theme,
		 last_decay_eval_date, burnout_active, comeback_progress_sp, comeback_progress_habit, comeback_start_date,
		 cryo_freeze_until, last_cryo_used_at, COALESCE(avatar_json, '{}'), updated_at
		 FROM rpg_character_state WHERE id = 1`,
	)
	var c domain.RPGCharacterState
	var burnout int
	var rawAt string
	if err := row.Scan(
		&c.ID, &c.ProfileID, &c.CharacterName, &c.Title, &c.Season, &c.PrestigeStars,
		&c.Level, &c.TotalXP, &c.CurrentLevelXP, &c.NextLevelXP, &c.MasteryPoints,
		&c.HP, &c.MaxHP, &c.SovereignTokens,
		&c.EquippedHeadgear, &c.EquippedOutfit, &c.EquippedTool, &c.EquippedCompanion, &c.EquippedAura, &c.ActiveTheme,
		&c.LastDecayEvalDate, &burnout, &c.ComebackProgressSP, &c.ComebackProgressHabit, &c.ComebackStartDate,
		&c.CryoFreezeUntil, &c.LastCryoUsedAt, &c.AvatarJSON, &rawAt,
	); err != nil {
		return nil, err
	}
	c.BurnoutActive = burnout != 0
	c.UpdatedAt, _ = parseTime(rawAt)
	return &c, nil
}

func (s *sqliteStorage) SaveCharacterState(c *domain.RPGCharacterState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	avJSON := c.AvatarJSON
	if avJSON == "" {
		avJSON = "{}"
	}
	_, err := s.db.Exec(
		`UPDATE rpg_character_state SET
		 profile_id=?, character_name=?, title=?, season=?, prestige_stars=?,
		 level=?, total_xp=?, current_level_xp=?, next_level_xp=?, mastery_points=?,
		 hp=?, max_hp=?, sovereign_tokens=?,
		 equipped_headgear=?, equipped_outfit=?, equipped_tool=?, equipped_companion=?, equipped_aura=?, active_theme=?,
		 last_decay_eval_date=?, burnout_active=?, comeback_progress_sp=?, comeback_progress_habit=?, comeback_start_date=?,
		 cryo_freeze_until=?, last_cryo_used_at=?, avatar_json=?, updated_at=CURRENT_TIMESTAMP
		 WHERE id = 1`,
		c.ProfileID, c.CharacterName, c.Title, c.Season, c.PrestigeStars,
		c.Level, c.TotalXP, c.CurrentLevelXP, c.NextLevelXP, c.MasteryPoints,
		c.HP, c.MaxHP, c.SovereignTokens,
		c.EquippedHeadgear, c.EquippedOutfit, c.EquippedTool, c.EquippedCompanion, c.EquippedAura, c.ActiveTheme,
		c.LastDecayEvalDate, boolToInt(c.BurnoutActive), c.ComebackProgressSP, c.ComebackProgressHabit, c.ComebackStartDate,
		c.CryoFreezeUntil, c.LastCryoUsedAt, avJSON,
	)
	return err
}

// ── Attributes & Sub-Skills ───────────────────────────────────────────────────

func (s *sqliteStorage) ListRPGAttributes(profileID int64, includeArchived bool) ([]*domain.RPGAttribute, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q := `SELECT id, profile_id, code, name, description, color, icon, position, archived, mastery_points, total_xp, rust_active
	      FROM rpg_attributes WHERE profile_id = ?`
	if !includeArchived {
		q += ` AND archived = 0`
	}
	q += ` ORDER BY position ASC, id ASC`
	rows, err := s.db.Query(q, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.RPGAttribute
	for rows.Next() {
		a, err := scanRPGAttribute(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *sqliteStorage) GetRPGAttribute(id int64) (*domain.RPGAttribute, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, profile_id, code, name, description, color, icon, position, archived, mastery_points, total_xp, rust_active
		 FROM rpg_attributes WHERE id = ?`, id,
	)
	return scanRPGAttribute(row)
}

func (s *sqliteStorage) CreateRPGAttribute(a *domain.RPGAttribute) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	col := a.Color
	if col == "" {
		col = "#7aa2f7"
	}
	icon := a.Icon
	if icon == "" {
		icon = "◈"
	}
	res, err := s.db.Exec(
		`INSERT INTO rpg_attributes (profile_id, code, name, description, color, icon, position, archived, mastery_points, total_xp, rust_active)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ProfileID, strings.ToUpper(a.Code), a.Name, a.Description, col, icon, a.Position,
		boolToInt(a.Archived), a.MasteryPoints, a.TotalXP, boolToInt(a.RustActive),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) UpdateRPGAttribute(a *domain.RPGAttribute) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`UPDATE rpg_attributes SET code=?, name=?, description=?, color=?, icon=?, position=?, archived=?,
		 mastery_points=?, total_xp=?, rust_active=? WHERE id=?`,
		strings.ToUpper(a.Code), a.Name, a.Description, a.Color, a.Icon, a.Position, boolToInt(a.Archived),
		a.MasteryPoints, a.TotalXP, boolToInt(a.RustActive), a.ID,
	)
	return err
}

func scanRPGAttribute(sc scannerRow) (*domain.RPGAttribute, error) {
	var a domain.RPGAttribute
	var arch, rust int
	if err := sc.Scan(&a.ID, &a.ProfileID, &a.Code, &a.Name, &a.Description, &a.Color, &a.Icon, &a.Position, &arch, &a.MasteryPoints, &a.TotalXP, &rust); err != nil {
		return nil, err
	}
	a.Archived = arch != 0
	a.RustActive = rust != 0
	a.Rank, a.RankPct = domain.RankForAttributeMP(a.MasteryPoints)
	return &a, nil
}

func (s *sqliteStorage) ListRPGSkills(profileID int64, includeArchived bool) ([]*domain.RPGSkill, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q := `SELECT sk.id, sk.attribute_id, sk.profile_id, sk.code, sk.name, sk.description, sk.position, sk.archived,
	             sk.total_xp, sk.current_xp, sk.mastery_points, sk.rust_active, COALESCE(a.code,'')
	      FROM rpg_skills sk
	      LEFT JOIN rpg_attributes a ON a.id = sk.attribute_id
	      WHERE sk.profile_id = ?`
	if !includeArchived {
		q += ` AND sk.archived = 0`
	}
	q += ` ORDER BY a.position ASC, sk.position ASC, sk.id ASC`
	rows, err := s.db.Query(q, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.RPGSkill
	for rows.Next() {
		sk, err := scanRPGSkill(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sk)
	}
	return out, rows.Err()
}

func (s *sqliteStorage) GetRPGSkill(id int64) (*domain.RPGSkill, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT sk.id, sk.attribute_id, sk.profile_id, sk.code, sk.name, sk.description, sk.position, sk.archived,
		        sk.total_xp, sk.current_xp, sk.mastery_points, sk.rust_active, COALESCE(a.code,'')
		 FROM rpg_skills sk
		 LEFT JOIN rpg_attributes a ON a.id = sk.attribute_id
		 WHERE sk.id = ?`, id,
	)
	return scanRPGSkill(row)
}

func (s *sqliteStorage) CreateRPGSkill(sk *domain.RPGSkill) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`INSERT INTO rpg_skills (attribute_id, profile_id, code, name, description, position, archived, total_xp, current_xp, mastery_points, rust_active)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sk.AttributeID, sk.ProfileID, strings.ToLower(sk.Code), sk.Name, sk.Description, sk.Position,
		boolToInt(sk.Archived), sk.TotalXP, sk.CurrentXP, sk.MasteryPoints, boolToInt(sk.RustActive),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) UpdateRPGSkill(sk *domain.RPGSkill) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`UPDATE rpg_skills SET attribute_id=?, code=?, name=?, description=?, position=?, archived=?,
		 total_xp=?, current_xp=?, mastery_points=?, rust_active=? WHERE id=?`,
		sk.AttributeID, strings.ToLower(sk.Code), sk.Name, sk.Description, sk.Position, boolToInt(sk.Archived),
		sk.TotalXP, sk.CurrentXP, sk.MasteryPoints, boolToInt(sk.RustActive), sk.ID,
	)
	return err
}

func scanRPGSkill(sc scannerRow) (*domain.RPGSkill, error) {
	var sk domain.RPGSkill
	var arch, rust int
	if err := sc.Scan(
		&sk.ID, &sk.AttributeID, &sk.ProfileID, &sk.Code, &sk.Name, &sk.Description, &sk.Position, &arch,
		&sk.TotalXP, &sk.CurrentXP, &sk.MasteryPoints, &rust, &sk.AttributeCode,
	); err != nil {
		return nil, err
	}
	sk.Archived = arch != 0
	sk.RustActive = rust != 0
	sk.Rank, sk.Level, sk.RankPct = domain.RankForSkillXP(sk.CurrentXP)
	return &sk, nil
}

// ── Entity Skill Links ────────────────────────────────────────────────────────

func (s *sqliteStorage) ListEntitySkillLinks(profileID int64) ([]*domain.RPGEntitySkillLink, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT l.id, l.profile_id, l.entity_type, l.entity_ref, l.skill_id, l.weight_pct, COALESCE(sk.name,'')
		 FROM rpg_entity_skill_links l
		 LEFT JOIN rpg_skills sk ON sk.id = l.skill_id
		 WHERE l.profile_id = ?
		 ORDER BY l.entity_type, l.entity_ref, l.weight_pct DESC`, profileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.RPGEntitySkillLink
	for rows.Next() {
		var l domain.RPGEntitySkillLink
		if err := rows.Scan(&l.ID, &l.ProfileID, &l.EntityType, &l.EntityRef, &l.SkillID, &l.WeightPct, &l.SkillName); err != nil {
			return nil, err
		}
		out = append(out, &l)
	}
	return out, rows.Err()
}

func (s *sqliteStorage) UpsertEntitySkillLink(l *domain.RPGEntitySkillLink) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := l.WeightPct
	if w <= 0 {
		w = 100
	}
	res, err := s.db.Exec(
		`INSERT INTO rpg_entity_skill_links (profile_id, entity_type, entity_ref, skill_id, weight_pct)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(profile_id, entity_type, entity_ref, skill_id) DO UPDATE SET weight_pct = excluded.weight_pct`,
		l.ProfileID, strings.ToLower(l.EntityType), strings.ToLower(l.EntityRef), l.SkillID, w,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) DeleteEntitySkillLink(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM rpg_entity_skill_links WHERE id = ?`, id)
	return err
}

func (s *sqliteStorage) ClearEntitySkillLinksForRef(profileID int64, entityType, entityRef string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`DELETE FROM rpg_entity_skill_links WHERE profile_id = ? AND entity_type = ? AND entity_ref = ?`,
		profileID, strings.ToLower(entityType), strings.ToLower(entityRef),
	)
	return err
}

// ── XP & Token Ledgers ────────────────────────────────────────────────────────

func (s *sqliteStorage) HasXPLedgerEvent(eventKey string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var cnt int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM rpg_xp_ledger WHERE event_key = ?`, eventKey).Scan(&cnt)
	return cnt > 0, err
}

func (s *sqliteStorage) InsertXPLedger(entry *domain.RPGXPLedger) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`INSERT INTO rpg_xp_ledger (event_key, source_type, source_id, skill_id, attribute_id, raw_xp, final_xp, raw_mp, final_mp, note, date)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.EventKey, entry.SourceType, entry.SourceID, entry.SkillID, entry.AttributeID,
		entry.RawXP, entry.FinalXP, entry.RawMP, entry.FinalMP, entry.Note, entry.Date,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) DeleteXPLedgerByEventKey(eventKey string) (*domain.RPGXPLedger, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.db.QueryRow(
		`SELECT id, event_key, source_type, source_id, skill_id, attribute_id, raw_xp, final_xp, raw_mp, final_mp, note, date, created_at
		 FROM rpg_xp_ledger WHERE event_key = ?`, eventKey,
	)
	entry, err := scanXPLedger(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(`DELETE FROM rpg_xp_ledger WHERE id = ?`, entry.ID); err != nil {
		return nil, err
	}
	return entry, nil
}

func (s *sqliteStorage) ListXPLedgerByEventPrefix(prefix string) ([]*domain.RPGXPLedger, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, event_key, source_type, source_id, skill_id, attribute_id, raw_xp, final_xp, raw_mp, final_mp, note, date, created_at
		 FROM rpg_xp_ledger WHERE event_key LIKE ? ORDER BY id ASC`, prefix+"%",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.RPGXPLedger
	for rows.Next() {
		e, err := scanXPLedger(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *sqliteStorage) DeleteXPLedgerByEventPrefix(prefix string) ([]*domain.RPGXPLedger, error) {
	entries, err := s.ListXPLedgerByEventPrefix(prefix)
	if err != nil || len(entries) == 0 {
		return entries, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.Exec(`DELETE FROM rpg_xp_ledger WHERE event_key LIKE ?`, prefix+"%")
	return entries, err
}

func (s *sqliteStorage) ListRecentXPLedger(limit int) ([]*domain.RPGXPLedger, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.Query(
		`SELECT id, event_key, source_type, source_id, skill_id, attribute_id, raw_xp, final_xp, raw_mp, final_mp, note, date, created_at
		 FROM rpg_xp_ledger ORDER BY id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.RPGXPLedger
	for rows.Next() {
		e, err := scanXPLedger(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *sqliteStorage) SumDailyPositiveMP(date string) (float64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var sum sql.NullFloat64
	err := s.db.QueryRow(
		`SELECT COALESCE(SUM(final_mp), 0) FROM rpg_xp_ledger WHERE date = ? AND final_mp > 0`, date,
	).Scan(&sum)
	if err != nil {
		return 0, err
	}
	return sum.Float64, nil
}

func scanXPLedger(sc scannerRow) (*domain.RPGXPLedger, error) {
	var e domain.RPGXPLedger
	var skID, attrID sql.NullInt64
	var rawAt string
	if err := sc.Scan(
		&e.ID, &e.EventKey, &e.SourceType, &e.SourceID, &skID, &attrID,
		&e.RawXP, &e.FinalXP, &e.RawMP, &e.FinalMP, &e.Note, &e.Date, &rawAt,
	); err != nil {
		return nil, err
	}
	if skID.Valid {
		e.SkillID = &skID.Int64
	}
	if attrID.Valid {
		e.AttributeID = &attrID.Int64
	}
	e.CreatedAt, _ = parseTime(rawAt)
	return &e, nil
}

func (s *sqliteStorage) HasTokenLedgerEvent(eventKey string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var cnt int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM rpg_token_ledger WHERE event_key = ?`, eventKey).Scan(&cnt)
	return cnt > 0, err
}

func (s *sqliteStorage) InsertTokenLedger(entry *domain.RPGTokenLedger) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`INSERT INTO rpg_token_ledger (event_key, delta, balance_after, reason, source_type, source_id)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		entry.EventKey, entry.Delta, entry.BalanceAfter, entry.Reason, entry.SourceType, entry.SourceID,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) ListRecentTokenLedger(limit int) ([]*domain.RPGTokenLedger, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.Query(
		`SELECT id, event_key, delta, balance_after, reason, source_type, source_id, created_at
		 FROM rpg_token_ledger ORDER BY id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.RPGTokenLedger
	for rows.Next() {
		var t domain.RPGTokenLedger
		var rawAt string
		if err := rows.Scan(&t.ID, &t.EventKey, &t.Delta, &t.BalanceAfter, &t.Reason, &t.SourceType, &t.SourceID, &rawAt); err != nil {
			return nil, err
		}
		t.CreatedAt, _ = parseTime(rawAt)
		out = append(out, &t)
	}
	return out, rows.Err()
}

// ── Active Buffs ──────────────────────────────────────────────────────────────

func (s *sqliteStorage) ListActiveBuffs(nowISO string) ([]*domain.RPGActiveBuff, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, buff_key, name, kind, xp_multiplier, description, activated_at, expires_at
		 FROM rpg_active_buffs WHERE expires_at >= ? ORDER BY expires_at ASC`, nowISO,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.RPGActiveBuff
	for rows.Next() {
		var b domain.RPGActiveBuff
		var act, exp string
		if err := rows.Scan(&b.ID, &b.BuffKey, &b.Name, &b.Kind, &b.XPMultiplier, &b.Description, &act, &exp); err != nil {
			return nil, err
		}
		b.ActivatedAt, _ = parseTime(act)
		b.ExpiresAt, _ = parseTime(exp)
		out = append(out, &b)
	}
	if out == nil {
		out = []*domain.RPGActiveBuff{}
	}
	return out, rows.Err()
}

func (s *sqliteStorage) UpsertActiveBuff(b *domain.RPGActiveBuff) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	act := b.ActivatedAt.UTC().Format("2006-01-02 15:04:05")
	exp := b.ExpiresAt.UTC().Format("2006-01-02 15:04:05")
	_, err := s.db.Exec(
		`INSERT INTO rpg_active_buffs (buff_key, name, kind, xp_multiplier, description, activated_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(buff_key) DO UPDATE SET
		 name=excluded.name, kind=excluded.kind, xp_multiplier=excluded.xp_multiplier,
		 description=excluded.description, activated_at=excluded.activated_at, expires_at=excluded.expires_at`,
		b.BuffKey, b.Name, b.Kind, b.XPMultiplier, b.Description, act, exp,
	)
	return err
}

func (s *sqliteStorage) DeleteActiveBuff(buffKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM rpg_active_buffs WHERE buff_key = ?`, buffKey)
	return err
}

// ── Inventory, Sanctuary & Custom Rewards ─────────────────────────────────────

func (s *sqliteStorage) ListInventory() ([]*domain.RPGInventoryItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, item_key, category, name, quantity, metadata, acquired_at FROM rpg_inventory ORDER BY id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.RPGInventoryItem
	for rows.Next() {
		var it domain.RPGInventoryItem
		var rawAt string
		if err := rows.Scan(&it.ID, &it.ItemKey, &it.Category, &it.Name, &it.Quantity, &it.Metadata, &rawAt); err != nil {
			return nil, err
		}
		it.AcquiredAt, _ = parseTime(rawAt)
		out = append(out, &it)
	}
	if out == nil {
		out = []*domain.RPGInventoryItem{}
	}
	return out, rows.Err()
}

func (s *sqliteStorage) GetInventoryItem(itemKey string) (*domain.RPGInventoryItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var it domain.RPGInventoryItem
	var rawAt string
	err := s.db.QueryRow(
		`SELECT id, item_key, category, name, quantity, metadata, acquired_at FROM rpg_inventory WHERE item_key = ?`, itemKey,
	).Scan(&it.ID, &it.ItemKey, &it.Category, &it.Name, &it.Quantity, &it.Metadata, &rawAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	it.AcquiredAt, _ = parseTime(rawAt)
	return &it, nil
}

func (s *sqliteStorage) UpsertInventoryItem(it *domain.RPGInventoryItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	qty := it.Quantity
	if qty <= 0 {
		qty = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO rpg_inventory (item_key, category, name, quantity, metadata)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(item_key) DO UPDATE SET quantity = rpg_inventory.quantity + excluded.quantity, metadata = COALESCE(NULLIF(excluded.metadata,''), rpg_inventory.metadata)`,
		it.ItemKey, it.Category, it.Name, qty, it.Metadata,
	)
	return err
}

func (s *sqliteStorage) ConsumeInventoryItem(itemKey string, qty int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE rpg_inventory SET quantity = MAX(0, quantity - ?) WHERE item_key = ?`, qty, itemKey)
	return err
}

func (s *sqliteStorage) GetSanctuaryState() (*domain.RPGSanctuaryState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var st domain.RPGSanctuaryState
	var rawAt string
	err := s.db.QueryRow(
		`SELECT id, architecture_tier, citadel_name, layout_json, updated_at FROM rpg_sanctuary_state WHERE id = 1`,
	).Scan(&st.ID, &st.ArchitectureTier, &st.CitadelName, &st.LayoutJSON, &rawAt)
	if err != nil {
		return nil, err
	}
	st.UpdatedAt, _ = parseTime(rawAt)
	return &st, nil
}

func (s *sqliteStorage) SaveSanctuaryState(st *domain.RPGSanctuaryState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`UPDATE rpg_sanctuary_state SET architecture_tier=?, citadel_name=?, layout_json=?, updated_at=CURRENT_TIMESTAMP WHERE id = 1`,
		st.ArchitectureTier, st.CitadelName, st.LayoutJSON,
	)
	return err
}

func (s *sqliteStorage) ListCustomRewards() ([]*domain.RPGCustomReward, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, title, description, cost_tokens, redeemed_count, last_redeemed_at, created_at
		 FROM rpg_custom_rewards ORDER BY cost_tokens ASC, id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.RPGCustomReward
	for rows.Next() {
		r, err := scanCustomReward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if out == nil {
		out = []*domain.RPGCustomReward{}
	}
	return out, rows.Err()
}

func (s *sqliteStorage) CreateCustomReward(r *domain.RPGCustomReward) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`INSERT INTO rpg_custom_rewards (title, description, cost_tokens) VALUES (?, ?, ?)`,
		r.Title, r.Description, r.CostTokens,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) GetCustomReward(id int64) (*domain.RPGCustomReward, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, title, description, cost_tokens, redeemed_count, last_redeemed_at, created_at
		 FROM rpg_custom_rewards WHERE id = ?`, id,
	)
	return scanCustomReward(row)
}

func (s *sqliteStorage) UpdateCustomReward(r *domain.RPGCustomReward) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var lastRed any
	if r.LastRedeemedAt != nil {
		lastRed = r.LastRedeemedAt.UTC().Format("2006-01-02 15:04:05")
	}
	_, err := s.db.Exec(
		`UPDATE rpg_custom_rewards SET title=?, description=?, cost_tokens=?, redeemed_count=?, last_redeemed_at=? WHERE id=?`,
		r.Title, r.Description, r.CostTokens, r.RedeemedCount, lastRed, r.ID,
	)
	return err
}

func (s *sqliteStorage) DeleteCustomReward(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM rpg_custom_rewards WHERE id = ?`, id)
	return err
}

func scanCustomReward(sc scannerRow) (*domain.RPGCustomReward, error) {
	var r domain.RPGCustomReward
	var lastRed sql.NullString
	var rawAt string
	if err := sc.Scan(&r.ID, &r.Title, &r.Description, &r.CostTokens, &r.RedeemedCount, &lastRed, &rawAt); err != nil {
		return nil, err
	}
	if lastRed.Valid && lastRed.String != "" {
		t, _ := parseTime(lastRed.String)
		r.LastRedeemedAt = &t
	}
	r.CreatedAt, _ = parseTime(rawAt)
	return &r, nil
}

// ── Habit Decay State ─────────────────────────────────────────────────────────

func (s *sqliteStorage) GetHabitDecayState(habitID int64) (*domain.HabitDecayState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var st domain.HabitDecayState
	var atRisk int
	err := s.db.QueryRow(
		`SELECT habit_id, consecutive_misses, at_risk, last_evaluated_date FROM rpg_habit_decay_state WHERE habit_id = ?`, habitID,
	).Scan(&st.HabitID, &st.ConsecutiveMisses, &atRisk, &st.LastEvaluatedDate)
	if err == sql.ErrNoRows {
		return &domain.HabitDecayState{HabitID: habitID}, nil
	}
	if err != nil {
		return nil, err
	}
	st.AtRisk = atRisk != 0
	return &st, nil
}

func (s *sqliteStorage) SaveHabitDecayState(st *domain.HabitDecayState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`INSERT INTO rpg_habit_decay_state (habit_id, consecutive_misses, at_risk, last_evaluated_date)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(habit_id) DO UPDATE SET
		 consecutive_misses=excluded.consecutive_misses, at_risk=excluded.at_risk, last_evaluated_date=excluded.last_evaluated_date`,
		st.HabitID, st.ConsecutiveMisses, boolToInt(st.AtRisk), st.LastEvaluatedDate,
	)
	return err
}
