package storage

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/raibis/raibis-go/internal/domain"
)

//go:embed schema.sql
var schemaSQL string

type sqliteStorage struct {
	db *sql.DB
	mu sync.RWMutex
}

// Open opens (or creates) the SQLite database at dbPath.
// It sets WAL + foreign_keys, runs the embedded schema, and returns a Storage.
func Open(dbPath string) (Storage, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("mkdir %s: %w", filepath.Dir(dbPath), err)
	}
	dsn := fmt.Sprintf(
		"file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)",
		dbPath,
	)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Single connection: WAL lets multiple readers run concurrently but only
	// one writer at a time. Pinning MaxOpenConns=1 means Go's connection pool
	// never opens a second connection that would race on the write lock.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	if _, err := db.Exec(schemaSQL); err != nil {
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	if err := applyMigrations(db); err != nil {
		return nil, fmt.Errorf("apply migrations: %w", err)
	}
	st := &sqliteStorage{db: db}
	if err := st.seedDefaultRPGData(); err != nil {
		return nil, fmt.Errorf("seed rpg defaults: %w", err)
	}
	return st, nil
}

// applyMigrations runs each DDL statement individually, ignoring errors that
// indicate the change is already applied (duplicate column, no such column for
// renames that already ran, etc.). Safe to call on both fresh and existing DBs.
func applyMigrations(db *sql.DB) error {
	stmts := []string{
		// ── categories table (new) ──────────────────────────────────────────
		`CREATE TABLE IF NOT EXISTS categories (
			id    INTEGER PRIMARY KEY AUTOINCREMENT,
			name  TEXT NOT NULL UNIQUE,
			color TEXT NOT NULL DEFAULT 'blue'
		)`,

		// ── goals: Notion fields ────────────────────────────────────────────
		`ALTER TABLE goals ADD COLUMN type          TEXT`,
		`ALTER TABLE goals ADD COLUMN year          TEXT`,
		`ALTER TABLE goals ADD COLUMN start_date    DATE`,
		`ALTER TABLE goals ADD COLUMN due_date      DATE`,
		`ALTER TABLE goals ADD COLUMN start_value   REAL`,
		`ALTER TABLE goals ADD COLUMN current_value REAL`,
		`ALTER TABLE goals ADD COLUMN target        REAL`,
		`ALTER TABLE goals ADD COLUMN category_id   INTEGER REFERENCES categories(id) ON DELETE SET NULL`,

		// ── projects: Notion fields ─────────────────────────────────────────
		`ALTER TABLE projects ADD COLUMN macro_area  TEXT`,
		`ALTER TABLE projects ADD COLUMN kanban_col  TEXT`,
		`ALTER TABLE projects ADD COLUMN archived    INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE projects ADD COLUMN category_id INTEGER REFERENCES categories(id) ON DELETE SET NULL`,

		// ── tasks: legacy text category + new FK + pomodoro rename ─────────
		`ALTER TABLE tasks ADD COLUMN category        TEXT`,
		`ALTER TABLE tasks ADD COLUMN category_id     INTEGER REFERENCES categories(id) ON DELETE SET NULL`,
		`ALTER TABLE tasks ADD COLUMN focus_block      DATE`,
		`ALTER TABLE tasks ADD COLUMN focus_block_start DATE`,
		`ALTER TABLE tasks ADD COLUMN recur_interval   INTEGER`,
		`ALTER TABLE tasks ADD COLUMN recur_unit       TEXT`,
		`ALTER TABLE tasks ADD COLUMN story_points     INTEGER`,
		// Rename planned/finished → pomodoros_planned/pomodoros_finished
		// (RENAME COLUMN supported SQLite 3.25+; modernc bundles 3.46+)
		`ALTER TABLE tasks RENAME COLUMN planned  TO pomodoros_planned`,
		`ALTER TABLE tasks RENAME COLUMN finished TO pomodoros_finished`,
		// Fallback: add if DB never had planned/finished at all
		`ALTER TABLE tasks ADD COLUMN pomodoros_planned  INTEGER`,
		`ALTER TABLE tasks ADD COLUMN pomodoros_finished INTEGER`,
		// ── tasks: start_date for timeline/gantt view ───────────────────────
		`ALTER TABLE tasks ADD COLUMN start_date DATE`,

		// ── projects: date range support ────────────────────────────────────
		`ALTER TABLE projects ADD COLUMN start_date DATE`,
		`ALTER TABLE projects ADD COLUMN due_date   DATE`,

		// ── entity_properties: custom key-value pairs for any entity ───────
		`CREATE TABLE IF NOT EXISTS entity_properties (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id   INTEGER NOT NULL,
			key         TEXT NOT NULL,
			value       TEXT NOT NULL DEFAULT '',
			created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_entity_props ON entity_properties(entity_type, entity_id, key)`,

		// ── notes: category + Notion fields ────────────────────────────────
		`ALTER TABLE notes ADD COLUMN category_id INTEGER REFERENCES categories(id) ON DELETE SET NULL`,
		`ALTER TABLE notes ADD COLUMN archived    INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE notes ADD COLUMN note_date   DATE`,
		`ALTER TABLE notes ADD COLUMN goal_id     INTEGER REFERENCES goals(id) ON DELETE SET NULL`,

		// ── tasks: goal FK (v3) ─────────────────────────────────────────────
		`ALTER TABLE tasks ADD COLUMN goal_id INTEGER REFERENCES goals(id) ON DELETE SET NULL`,

		// ── notes: vault file path (hybrid file-only) ───────────────────────
		`ALTER TABLE notes ADD COLUMN file_path TEXT`,

		// ── goal_id / resource goal indexes (added after goal_id columns exist) ─
		`CREATE INDEX IF NOT EXISTS idx_tasks_goal    ON tasks(goal_id)`,
		`CREATE INDEX IF NOT EXISTS idx_notes_goal    ON notes(goal_id)`,
		`CREATE INDEX IF NOT EXISTS idx_resources_goal ON resources(goal_id)`,

		// ── indexes ─────────────────────────────────────────────────────────
		`CREATE INDEX IF NOT EXISTS idx_tasks_category    ON tasks(category_id)`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_goal        ON tasks(goal_id)`,
		`CREATE INDEX IF NOT EXISTS idx_notes_goal        ON notes(goal_id)`,
		`CREATE INDEX IF NOT EXISTS idx_goals_category    ON goals(category_id)`,
		`CREATE INDEX IF NOT EXISTS idx_projects_category ON projects(category_id)`,

		// ── sprints: story_points capacity ─────────────────────────────────
		`ALTER TABLE sprints ADD COLUMN story_points INTEGER`,

		// ── comments: threaded notes on any entity ──────────────────────────
		`CREATE TABLE IF NOT EXISTS comments (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT    NOT NULL,
			entity_id   INTEGER NOT NULL,
			author      TEXT    NOT NULL DEFAULT 'me',
			body        TEXT    NOT NULL,
			created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_comments_entity ON comments(entity_type, entity_id)`,

		// ── entity_children: generic parent→child hierarchy ─────────────────
		`CREATE TABLE IF NOT EXISTS entity_children (
			id                 INTEGER PRIMARY KEY AUTOINCREMENT,
			parent_entity_type TEXT NOT NULL,
			parent_entity_id   INTEGER NOT NULL,
			child_entity_type  TEXT NOT NULL,
			child_entity_id    INTEGER NOT NULL,
			position           INTEGER NOT NULL DEFAULT 0,
			created_at         DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(parent_entity_type, parent_entity_id, child_entity_type, child_entity_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_entity_children_parent ON entity_children(parent_entity_type, parent_entity_id)`,

		// ── entity_relations: bidirectional peer links ──────────────────────
		// Pairs are stored normalized: type_a+":"+id_a <= type_b+":"+id_b
		`CREATE TABLE IF NOT EXISTS entity_relations (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			type_a     TEXT NOT NULL,
			id_a       INTEGER NOT NULL,
			type_b     TEXT NOT NULL,
			id_b       INTEGER NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(type_a, id_a, type_b, id_b)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_entity_relations_a ON entity_relations(type_a, id_a)`,
		`CREATE INDEX IF NOT EXISTS idx_entity_relations_b ON entity_relations(type_b, id_b)`,

		// ── tasks: pomodoro checkbox ────────────────────────────────────────
		`ALTER TABLE tasks ADD COLUMN pomodoro INTEGER NOT NULL DEFAULT 0`,

		// ── automations ─────────────────────────────────────────────────────
		`CREATE TABLE IF NOT EXISTS automations (
			id             INTEGER PRIMARY KEY AUTOINCREMENT,
			name           TEXT    NOT NULL,
			description    TEXT    NOT NULL DEFAULT '',
			entity_type    TEXT    NOT NULL DEFAULT 'task',
			enabled        INTEGER NOT NULL DEFAULT 1,
			trigger_logic  TEXT    NOT NULL DEFAULT 'all',
			trigger_type   TEXT    NOT NULL DEFAULT '',
			trigger_config TEXT    NOT NULL DEFAULT '[]',
			action_type    TEXT    NOT NULL DEFAULT '',
			action_config  TEXT    NOT NULL DEFAULT '[]',
			created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_automations_entity ON automations(entity_type)`,
		// Migration: add trigger_logic to existing automations table
		`ALTER TABLE automations ADD COLUMN trigger_logic TEXT NOT NULL DEFAULT 'all'`,

		// ── custom_entity_types: user-defined entity schemas ──────────────────
		`CREATE TABLE IF NOT EXISTS custom_entity_types (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			name         TEXT NOT NULL UNIQUE,
			display_name TEXT NOT NULL,
			icon         TEXT NOT NULL DEFAULT '📁',
			prop_defs    TEXT NOT NULL DEFAULT '[]',
			created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`ALTER TABLE custom_entity_types ADD COLUMN has_detail_view INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE custom_entity_types ADD COLUMN has_subentities INTEGER NOT NULL DEFAULT 0`,

		// ── custom_entities: records for user-defined types ───────────────────
		`CREATE TABLE IF NOT EXISTS custom_entities (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			type_name    TEXT NOT NULL REFERENCES custom_entity_types(name) ON DELETE CASCADE,
			title        TEXT NOT NULL,
			created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_custom_entities_type ON custom_entities(type_name)`,

		// ── content_json: EditorJS rich content dual-storage ──────────────────
		`ALTER TABLE tasks     ADD COLUMN content_json TEXT`,
		`ALTER TABLE notes     ADD COLUMN content_json TEXT`,
		`ALTER TABLE projects  ADD COLUMN content_json TEXT`,
		`ALTER TABLE goals     ADD COLUMN content_json TEXT`,
		`ALTER TABLE sprints   ADD COLUMN content_json TEXT`,
		`ALTER TABLE resources ADD COLUMN content_json TEXT`,

		// ── habit_completions: daily check-in log ─────────────────────────────
		`CREATE TABLE IF NOT EXISTS habit_completions (
			id       INTEGER PRIMARY KEY AUTOINCREMENT,
			habit_id INTEGER NOT NULL REFERENCES habits(id) ON DELETE CASCADE,
			date     TEXT    NOT NULL,
			UNIQUE(habit_id, date)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_habit_completions_habit ON habit_completions(habit_id, date)`,

		// ── workspaces: higher-level grouping of entity types ─────────────────
		`CREATE TABLE IF NOT EXISTS workspaces (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			name       TEXT NOT NULL,
			icon       TEXT NOT NULL DEFAULT '🗂️',
			position   INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		// A (workspace_id, entity_type) pair is unique — the same entity type
		// (e.g. "task") can be assigned to multiple workspaces at once, so
		// each one shows a Tasks nav section; a type absent from this table
		// entirely is always visible (top-level / General).
		// NOTE: this table's entity_type column was globally UNIQUE prior to
		// the multi-workspace change — migrateWorkspaceEntityTypesMultiWorkspace
		// rebuilds it if that old constraint is still present.
		`CREATE TABLE IF NOT EXISTS workspace_entity_types (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
			entity_type  TEXT NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_wet_ws_type ON workspace_entity_types(workspace_id, entity_type)`,

		// ── workspace_id: which specific workspace a RECORD belongs to (not
		// just its entity type). NULL means unassigned — visible only in the
		// "All workspaces" view, not inside any specific workspace's filtered
		// list. This is what makes "Work" and "School" both show a Tasks
		// section while displaying a different subset of task records.
		`ALTER TABLE tasks ADD COLUMN workspace_id INTEGER REFERENCES workspaces(id) ON DELETE SET NULL`,
		`ALTER TABLE goals ADD COLUMN workspace_id INTEGER REFERENCES workspaces(id) ON DELETE SET NULL`,
		`ALTER TABLE projects ADD COLUMN workspace_id INTEGER REFERENCES workspaces(id) ON DELETE SET NULL`,
		`ALTER TABLE sprints ADD COLUMN workspace_id INTEGER REFERENCES workspaces(id) ON DELETE SET NULL`,
		`ALTER TABLE habits ADD COLUMN workspace_id INTEGER REFERENCES workspaces(id) ON DELETE SET NULL`,
		`ALTER TABLE resources ADD COLUMN workspace_id INTEGER REFERENCES workspaces(id) ON DELETE SET NULL`,
		`ALTER TABLE custom_entities ADD COLUMN workspace_id INTEGER REFERENCES workspaces(id) ON DELETE SET NULL`,
		`ALTER TABLE notes ADD COLUMN workspace_id INTEGER REFERENCES workspaces(id) ON DELETE SET NULL`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_workspace ON tasks(workspace_id)`,
		`CREATE INDEX IF NOT EXISTS idx_goals_workspace ON goals(workspace_id)`,
		`CREATE INDEX IF NOT EXISTS idx_projects_workspace ON projects(workspace_id)`,
		`CREATE INDEX IF NOT EXISTS idx_sprints_workspace ON sprints(workspace_id)`,
		`CREATE INDEX IF NOT EXISTS idx_habits_workspace ON habits(workspace_id)`,
		`CREATE INDEX IF NOT EXISTS idx_resources_workspace ON resources(workspace_id)`,
		`CREATE INDEX IF NOT EXISTS idx_custom_entities_workspace ON custom_entities(workspace_id)`,
		`CREATE INDEX IF NOT EXISTS idx_notes_workspace ON notes(workspace_id)`,

		// ── vault_sync_state: last-reconciled field values per entity, so a
		// two-way vault sync can tell "changed since last sync" apart from
		// "always was this way" per field, and detect real conflicts (both
		// sides changed the same field to different values).
		`CREATE TABLE IF NOT EXISTS vault_sync_state (
			entity_type  TEXT NOT NULL,
			entity_id    INTEGER NOT NULL,
			fields_json  TEXT NOT NULL DEFAULT '{}',
			synced_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (entity_type, entity_id)
		)`,

		// ── app_settings: generic key/value store for small app-wide
		// preferences (e.g. what the menu-bar tray dropdown shows) that need
		// to be readable by the Tauri shell's native code, not just the web
		// UI's localStorage.
		`CREATE TABLE IF NOT EXISTS app_settings (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,

		// ── Schema v4: RPG / LifeGame TUI + Habit Cadence + Goal Weekly Capacity ──
		`ALTER TABLE goals ADD COLUMN weekly_hours REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE habits ADD COLUMN cadence_type TEXT NOT NULL DEFAULT 'daily'`,
		`ALTER TABLE habits ADD COLUMN target_per_week INTEGER NOT NULL DEFAULT 7`,
		`ALTER TABLE habits ADD COLUMN max_gap_days INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE habits ADD COLUMN skill_id INTEGER`,
		`ALTER TABLE habits ADD COLUMN is_deep_session INTEGER NOT NULL DEFAULT 0`,

		`CREATE TABLE IF NOT EXISTS rpg_profiles (
			id                    INTEGER PRIMARY KEY AUTOINCREMENT,
			slug                  TEXT    NOT NULL UNIQUE,
			name                  TEXT    NOT NULL,
			description           TEXT    NOT NULL DEFAULT '',
			is_active             INTEGER NOT NULL DEFAULT 0,
			weekly_capacity_hours REAL    NOT NULL DEFAULT 18.0,
			work_baseline_hours   REAL    NOT NULL DEFAULT 40.0,
			created_at            DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,

		`CREATE TABLE IF NOT EXISTS rpg_character_state (
			id                      INTEGER PRIMARY KEY CHECK (id = 1),
			profile_id              INTEGER NOT NULL REFERENCES rpg_profiles(id),
			character_name          TEXT    NOT NULL DEFAULT 'Operator',
			title                   TEXT    NOT NULL DEFAULT 'Initiate',
			season                  INTEGER NOT NULL DEFAULT 1,
			prestige_stars          INTEGER NOT NULL DEFAULT 0,
			level                   INTEGER NOT NULL DEFAULT 1,
			total_xp                INTEGER NOT NULL DEFAULT 0,
			current_level_xp        INTEGER NOT NULL DEFAULT 0,
			next_level_xp           INTEGER NOT NULL DEFAULT 120,
			mastery_points          REAL    NOT NULL DEFAULT 0.0,
			hp                      INTEGER NOT NULL DEFAULT 100,
			max_hp                  INTEGER NOT NULL DEFAULT 100,
			sovereign_tokens        INTEGER NOT NULL DEFAULT 0,
			equipped_headgear       TEXT    NOT NULL DEFAULT 'none',
			equipped_outfit         TEXT    NOT NULL DEFAULT 'hoodie',
			equipped_tool           TEXT    NOT NULL DEFAULT 'keyboard',
			equipped_companion      TEXT    NOT NULL DEFAULT 'none',
			equipped_aura           TEXT    NOT NULL DEFAULT 'standard',
			active_theme            TEXT    NOT NULL DEFAULT 'raibis_deep',
			last_decay_eval_date    TEXT    NOT NULL DEFAULT '',
			burnout_active          INTEGER NOT NULL DEFAULT 0,
			comeback_progress_sp    INTEGER NOT NULL DEFAULT 0,
			comeback_progress_habit INTEGER NOT NULL DEFAULT 0,
			comeback_start_date     TEXT    NOT NULL DEFAULT '',
			cryo_freeze_until       TEXT    NOT NULL DEFAULT '',
			last_cryo_used_at       TEXT    NOT NULL DEFAULT '',
			updated_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,

		`CREATE TABLE IF NOT EXISTS rpg_attributes (
			id             INTEGER PRIMARY KEY AUTOINCREMENT,
			profile_id     INTEGER NOT NULL REFERENCES rpg_profiles(id) ON DELETE CASCADE,
			code           TEXT    NOT NULL,
			name           TEXT    NOT NULL,
			description    TEXT    NOT NULL DEFAULT '',
			color          TEXT    NOT NULL DEFAULT '#7aa2f7',
			icon           TEXT    NOT NULL DEFAULT '◈',
			position       INTEGER NOT NULL DEFAULT 0,
			archived       INTEGER NOT NULL DEFAULT 0,
			mastery_points REAL    NOT NULL DEFAULT 0.0,
			total_xp       INTEGER NOT NULL DEFAULT 0,
			rust_active    INTEGER NOT NULL DEFAULT 0,
			UNIQUE(profile_id, code)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_rpg_attrs_profile ON rpg_attributes(profile_id)`,

		`CREATE TABLE IF NOT EXISTS rpg_skills (
			id             INTEGER PRIMARY KEY AUTOINCREMENT,
			attribute_id   INTEGER NOT NULL REFERENCES rpg_attributes(id) ON DELETE CASCADE,
			profile_id     INTEGER NOT NULL REFERENCES rpg_profiles(id) ON DELETE CASCADE,
			code           TEXT    NOT NULL,
			name           TEXT    NOT NULL,
			description    TEXT    NOT NULL DEFAULT '',
			position       INTEGER NOT NULL DEFAULT 0,
			archived       INTEGER NOT NULL DEFAULT 0,
			total_xp       INTEGER NOT NULL DEFAULT 0,
			current_xp     INTEGER NOT NULL DEFAULT 0,
			mastery_points REAL    NOT NULL DEFAULT 0.0,
			rust_active    INTEGER NOT NULL DEFAULT 0,
			UNIQUE(profile_id, code)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_rpg_skills_attr ON rpg_skills(attribute_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rpg_skills_profile ON rpg_skills(profile_id)`,

		`CREATE TABLE IF NOT EXISTS rpg_entity_skill_links (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			profile_id  INTEGER NOT NULL REFERENCES rpg_profiles(id) ON DELETE CASCADE,
			entity_type TEXT    NOT NULL,
			entity_ref  TEXT    NOT NULL,
			skill_id    INTEGER NOT NULL REFERENCES rpg_skills(id) ON DELETE CASCADE,
			weight_pct  INTEGER NOT NULL DEFAULT 100,
			UNIQUE(profile_id, entity_type, entity_ref, skill_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_rpg_links_lookup ON rpg_entity_skill_links(profile_id, entity_type, entity_ref)`,

		`CREATE TABLE IF NOT EXISTS rpg_xp_ledger (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			event_key    TEXT    NOT NULL UNIQUE,
			source_type  TEXT    NOT NULL,
			source_id    INTEGER NOT NULL DEFAULT 0,
			skill_id     INTEGER REFERENCES rpg_skills(id) ON DELETE SET NULL,
			attribute_id INTEGER REFERENCES rpg_attributes(id) ON DELETE SET NULL,
			raw_xp       INTEGER NOT NULL DEFAULT 0,
			final_xp     INTEGER NOT NULL DEFAULT 0,
			raw_mp       REAL    NOT NULL DEFAULT 0.0,
			final_mp     REAL    NOT NULL DEFAULT 0.0,
			note         TEXT    NOT NULL DEFAULT '',
			date         TEXT    NOT NULL,
			created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_rpg_xp_date ON rpg_xp_ledger(date)`,

		`CREATE TABLE IF NOT EXISTS rpg_token_ledger (
			id            INTEGER PRIMARY KEY AUTOINCREMENT,
			event_key     TEXT    NOT NULL UNIQUE,
			delta         INTEGER NOT NULL,
			balance_after INTEGER NOT NULL,
			reason        TEXT    NOT NULL,
			source_type   TEXT    NOT NULL DEFAULT '',
			source_id     INTEGER NOT NULL DEFAULT 0,
			created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,

		`CREATE TABLE IF NOT EXISTS rpg_active_buffs (
			id            INTEGER PRIMARY KEY AUTOINCREMENT,
			buff_key      TEXT    NOT NULL UNIQUE,
			name          TEXT    NOT NULL,
			kind          TEXT    NOT NULL DEFAULT 'buff',
			xp_multiplier REAL    NOT NULL DEFAULT 1.0,
			description   TEXT    NOT NULL DEFAULT '',
			activated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			expires_at    DATETIME NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS rpg_inventory (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			item_key    TEXT    NOT NULL UNIQUE,
			category    TEXT    NOT NULL,
			name        TEXT    NOT NULL,
			quantity    INTEGER NOT NULL DEFAULT 1,
			metadata    TEXT    NOT NULL DEFAULT '',
			acquired_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,

		`CREATE TABLE IF NOT EXISTS rpg_sanctuary_state (
			id                INTEGER PRIMARY KEY CHECK (id = 1),
			architecture_tier INTEGER NOT NULL DEFAULT 1,
			citadel_name      TEXT    NOT NULL DEFAULT 'The Citadel',
			layout_json       TEXT    NOT NULL DEFAULT '{}',
			updated_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,

		`CREATE TABLE IF NOT EXISTS rpg_custom_rewards (
			id               INTEGER PRIMARY KEY AUTOINCREMENT,
			title            TEXT    NOT NULL,
			description      TEXT    NOT NULL DEFAULT '',
			cost_tokens      INTEGER NOT NULL,
			redeemed_count   INTEGER NOT NULL DEFAULT 0,
			last_redeemed_at DATETIME,
			created_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,

		`CREATE TABLE IF NOT EXISTS rpg_habit_decay_state (
			habit_id            INTEGER PRIMARY KEY REFERENCES habits(id) ON DELETE CASCADE,
			consecutive_misses  INTEGER NOT NULL DEFAULT 0,
			at_risk             INTEGER NOT NULL DEFAULT 0,
			last_evaluated_date TEXT    NOT NULL DEFAULT ''
		)`,
		`ALTER TABLE rpg_character_state ADD COLUMN avatar_json TEXT NOT NULL DEFAULT '{}'`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			e := err.Error()
			if strings.Contains(e, "duplicate column") ||
				strings.Contains(e, "no such column") ||
				strings.Contains(e, "already exists") {
				continue
			}
			preview := stmt
			if len(preview) > 60 {
				preview = preview[:60]
			}
			return fmt.Errorf("migration failed %q: %w", preview, err)
		}
	}
	if err := migrateSprintsProjectIdNullable(db); err != nil {
		return err
	}
	migratedWET, err := migrateWorkspaceEntityTypesMultiWorkspace(db)
	if err != nil {
		return err
	}
	if migratedWET {
		return backfillEntityWorkspaceIDs(db)
	}
	return nil
}

// migrateWorkspaceEntityTypesMultiWorkspace rebuilds workspace_entity_types
// to drop its old "entity_type globally UNIQUE" constraint, so the same
// entity type can be assigned to more than one workspace. Idempotent: checks
// for that specific single-column unique index first and skips (returning
// migrated=false) if it's already gone. Returns migrated=true only the one
// time it actually performs the rebuild, so callers can trigger one-time
// follow-up work (the per-record workspace_id backfill) off that signal.
func migrateWorkspaceEntityTypesMultiWorkspace(db *sql.DB) (migrated bool, err error) {
	rows, err := db.Query(`PRAGMA index_list(workspace_entity_types)`)
	if err != nil {
		return false, nil // table may not exist yet
	}
	var idxNames []string
	for rows.Next() {
		var seq, unique, partial int
		var name, origin string
		if rows.Scan(&seq, &name, &unique, &origin, &partial) != nil {
			continue
		}
		if unique == 1 {
			idxNames = append(idxNames, name)
		}
	}
	rows.Close()

	needsMigration := false
	for _, name := range idxNames {
		infoRows, err := db.Query(fmt.Sprintf(`PRAGMA index_info(%q)`, name))
		if err != nil {
			continue
		}
		var cols []string
		for infoRows.Next() {
			var seqno, cid int
			var colName string
			if infoRows.Scan(&seqno, &cid, &colName) == nil {
				cols = append(cols, colName)
			}
		}
		infoRows.Close()
		if len(cols) == 1 && cols[0] == "entity_type" {
			needsMigration = true
			break
		}
	}
	if !needsMigration {
		return false, nil
	}

	stmts := []string{
		`CREATE TABLE workspace_entity_types_v2 (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
			entity_type  TEXT NOT NULL
		)`,
		`INSERT INTO workspace_entity_types_v2 (workspace_id, entity_type) SELECT workspace_id, entity_type FROM workspace_entity_types`,
		`DROP TABLE workspace_entity_types`,
		`ALTER TABLE workspace_entity_types_v2 RENAME TO workspace_entity_types`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_wet_ws_type ON workspace_entity_types(workspace_id, entity_type)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return false, fmt.Errorf("workspace_entity_types multi-workspace migration: %w", err)
		}
	}
	return true, nil
}

// backfillEntityWorkspaceIDs is a one-time migration: for every entity type
// that was exclusively assigned to a workspace under the old model, back-
// fill workspace_id onto all of its existing records so they keep showing
// up under that workspace once per-record filtering ships, instead of
// silently falling back to "unassigned". Only ever called once, right after
// migrateWorkspaceEntityTypesMultiWorkspace performs its one-time rebuild —
// never on ordinary startup, so it can't re-stamp workspace_id onto records
// a user has since deliberately unassigned.
func backfillEntityWorkspaceIDs(db *sql.DB) error {
	rows, err := db.Query(`SELECT workspace_id, entity_type FROM workspace_entity_types`)
	if err != nil {
		return nil
	}
	type assignment struct {
		workspaceID int64
		entityType  string
	}
	var assignments []assignment
	for rows.Next() {
		var a assignment
		if rows.Scan(&a.workspaceID, &a.entityType) == nil {
			assignments = append(assignments, a)
		}
	}
	rows.Close()

	tableFor := map[string]string{
		"task": "tasks", "goal": "goals", "project": "projects",
		"sprint": "sprints", "habit": "habits", "resource": "resources", "note": "notes",
	}
	for _, a := range assignments {
		if table, ok := tableFor[a.entityType]; ok {
			_, _ = db.Exec(fmt.Sprintf(`UPDATE %s SET workspace_id=? WHERE workspace_id IS NULL`, table), a.workspaceID)
			continue
		}
		if strings.HasPrefix(a.entityType, "custom_") {
			typeName := strings.TrimPrefix(a.entityType, "custom_")
			_, _ = db.Exec(`UPDATE custom_entities SET workspace_id=? WHERE type_name=? AND workspace_id IS NULL`, a.workspaceID, typeName)
		}
	}
	return nil
}

// migrateSprintsProjectIdNullable rebuilds the sprints table so that
// project_id is nullable. This lets sprints exist without a parent project.
// Idempotent: checks the NOT NULL flag first and skips if already nullable.
func migrateSprintsProjectIdNullable(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(sprints)`)
	if err != nil {
		return nil // non-fatal; table may not exist yet
	}
	defer rows.Close()
	needsMigration := false
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var dflt, pk sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			continue
		}
		if name == "project_id" && notNull == 1 {
			needsMigration = true
			break
		}
	}
	rows.Close()
	if !needsMigration {
		return nil
	}
	stmts := []string{
		`CREATE TABLE sprints_proj_nullable (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id   INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			title        TEXT    NOT NULL,
			goal         TEXT,
			start_date   DATE,
			end_date     DATE,
			status       TEXT    NOT NULL DEFAULT 'planned',
			created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			story_points INTEGER
		)`,
		`INSERT INTO sprints_proj_nullable
		    SELECT id, project_id, title, goal, start_date, end_date, status, created_at,
		           CASE WHEN typeof(story_points)='integer' THEN story_points ELSE NULL END
		    FROM sprints`,
		`DROP TABLE sprints`,
		`ALTER TABLE sprints_proj_nullable RENAME TO sprints`,
		`CREATE INDEX IF NOT EXISTS idx_sprints_project ON sprints(project_id)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("sprints nullable migration: %w", err)
		}
	}
	return nil
}

func (s *sqliteStorage) Close() error { return s.db.Close() }

// ── Tasks ─────────────────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateTask(t *domain.Task) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`INSERT INTO tasks
		    (goal_id, project_id, sprint_id, parent_task_id, title, description,
		     status, priority, start_date, due_date, estimated_mins, logged_mins,
		     category, category_id, focus_block, focus_block_start, recur_interval, recur_unit,
		     story_points, pomodoros_planned, pomodoros_finished, pomodoro, workspace_id)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.GoalID, t.ProjectID, t.SprintID, t.ParentTaskID,
		t.Title, t.Description,
		string(t.Status), string(t.Priority),
		nullTime(t.StartDate), nullTime(t.DueDate), t.EstimatedMin, t.LoggedMins,
		t.Category, t.CategoryID, t.FocusBlock, t.FocusBlockStart, t.RecurInterval, t.RecurUnit,
		t.StoryPoints, t.PomodorosPlanned, t.PomodorosFinished, t.Pomodoro, t.WorkspaceID,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) GetTask(id int64) (*domain.Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(taskSelectCols+` WHERE t.id = ?`, id)
	return scanTask(row)
}

func (s *sqliteStorage) ListTasks(f domain.TaskFilter) ([]*domain.Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	q := taskSelectCols + ` WHERE 1=1`
	args := []any{}

	if f.GoalID != nil {
		q += ` AND t.goal_id = ?`
		args = append(args, *f.GoalID)
	}
	if f.ProjectID != nil {
		q += ` AND t.project_id = ?`
		args = append(args, *f.ProjectID)
	}
	if f.SprintID != nil {
		q += ` AND t.sprint_id = ?`
		args = append(args, *f.SprintID)
	}
	if f.Status != nil {
		q += ` AND t.status = ?`
		args = append(args, string(*f.Status))
	}
	if f.CategoryID != nil {
		q += ` AND t.category_id = ?`
		args = append(args, *f.CategoryID)
	}
	if f.ParentTaskID != nil {
		q += ` AND t.parent_task_id = ?`
		args = append(args, *f.ParentTaskID)
	}
	if f.TopLevelOnly {
		q += ` AND t.parent_task_id IS NULL`
	}
	q += ` ORDER BY
	    CASE t.priority
	        WHEN 'urgent' THEN 0
	        WHEN 'high'   THEN 1
	        WHEN 'medium' THEN 2
	        WHEN 'low'    THEN 3
	        ELSE 2
	    END,
	    COALESCE(t.due_date, '9999-12-31') ASC`

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []*domain.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func (s *sqliteStorage) UpdateTask(t *domain.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var contentJSON interface{}
	if t.ContentJSON != "" {
		contentJSON = t.ContentJSON
	}
	_, err := s.db.Exec(
		`UPDATE tasks SET
		    goal_id=?, project_id=?, sprint_id=?, parent_task_id=?,
		    title=?, description=?, status=?, priority=?,
		    start_date=?, due_date=?, estimated_mins=?, logged_mins=?,
		    category=?, category_id=?, focus_block=?, focus_block_start=?, recur_interval=?, recur_unit=?,
		    story_points=?, pomodoros_planned=?, pomodoros_finished=?, pomodoro=?, workspace_id=?,
		    content_json=COALESCE(?,content_json),
		    updated_at=datetime('now')
		 WHERE id=?`,
		t.GoalID, t.ProjectID, t.SprintID, t.ParentTaskID,
		t.Title, t.Description,
		string(t.Status), string(t.Priority),
		nullTime(t.StartDate), nullTime(t.DueDate), t.EstimatedMin, t.LoggedMins,
		t.Category, t.CategoryID, t.FocusBlock, t.FocusBlockStart, t.RecurInterval, t.RecurUnit,
		t.StoryPoints, t.PomodorosPlanned, t.PomodorosFinished, t.Pomodoro, t.WorkspaceID,
		contentJSON,
		t.ID,
	)
	return err
}

// pruneRelationReferences removes any reference to (entityType, entityID)
// from every OTHER entity's relation-type custom property values, so a
// deleted record never lingers in some other entity's relation chips (e.g.
// a deleted task still listed in a project's "Tasks" property) even after
// that entity's own entity_children/entity_relations rows are cleaned.
// Relation values are free-form JSON ([{"id":"..","label":".."}]) with no
// declared target type in the row itself, so this only touches property
// keys that conventionally and unambiguously name the deleted entity's
// type — its bare singular name (task.project) or the auto-generated
// plural (project.tasks) — never arbitrary custom key names.
func (s *sqliteStorage) pruneRelationReferences(entityType string, entityID int64) error {
	needle := strconv.FormatInt(entityID, 10)
	rows, err := s.db.Query(
		`SELECT entity_type, entity_id, key, value FROM entity_properties WHERE key=? OR key=?`,
		entityType, entityType+"s",
	)
	if err != nil {
		return err
	}
	type propRow struct {
		et, key, val string
		eid          int64
	}
	var toCheck []propRow
	for rows.Next() {
		var r propRow
		if err := rows.Scan(&r.et, &r.eid, &r.key, &r.val); err == nil {
			toCheck = append(toCheck, r)
		}
	}
	rows.Close()
	for _, r := range toCheck {
		var items []map[string]any
		if err := json.Unmarshal([]byte(r.val), &items); err != nil {
			continue
		}
		changed := false
		filtered := make([]map[string]any, 0, len(items))
		for _, it := range items {
			if fmt.Sprintf("%v", it["id"]) == needle {
				changed = true
				continue
			}
			filtered = append(filtered, it)
		}
		if !changed {
			continue
		}
		newVal, _ := json.Marshal(filtered)
		if _, err := s.db.Exec(
			`UPDATE entity_properties SET value=? WHERE entity_type=? AND entity_id=? AND key=?`,
			string(newVal), r.et, r.eid, r.key,
		); err != nil {
			return err
		}
	}
	return nil
}

// DeleteTask removes the task and every generic-relation row that
// references it — entity_children (both as parent and as child),
// entity_relations (both sides), entity_properties, entity_tags — so a
// deleted task never lingers as a broken "## Sub-items"/"## Relations"
// wikilink in some OTHER entity's Obsidian file (see DeleteSprint, the
// original instance of this pattern).
func (s *sqliteStorage) DeleteTask(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stmts := []struct {
		q    string
		args []any
	}{
		{`DELETE FROM entity_children   WHERE (parent_entity_type='task' AND parent_entity_id=?) OR (child_entity_type='task' AND child_entity_id=?)`, []any{id, id}},
		{`DELETE FROM entity_relations  WHERE (type_a='task' AND id_a=?) OR (type_b='task' AND id_b=?)`, []any{id, id}},
		{`DELETE FROM entity_properties WHERE entity_type='task' AND entity_id=?`, []any{id}},
		{`DELETE FROM entity_tags       WHERE entity_type='task' AND entity_id=?`, []any{id}},
		{`DELETE FROM tasks             WHERE id=?`, []any{id}},
	}
	for _, st := range stmts {
		if _, err := s.db.Exec(st.q, st.args...); err != nil {
			return err
		}
	}
	return s.pruneRelationReferences("task", id)
}

// taskSelectCols is the shared SELECT + JOIN for GetTask and ListTasks.
const taskSelectCols = `
SELECT t.id, t.goal_id, t.project_id, t.sprint_id, t.parent_task_id,
       t.title, COALESCE(t.description,''), t.status, t.priority, t.start_date, t.due_date,
       t.estimated_mins, t.logged_mins, t.created_at, t.updated_at,
       COALESCE(t.category,''), t.category_id, t.focus_block, t.focus_block_start,
       t.recur_interval, t.recur_unit, t.story_points,
       t.pomodoros_planned, t.pomodoros_finished,
       COALESCE(c.name,'') AS category_name,
       COALESCE(t.pomodoro, 0),
       COALESCE(t.content_json,''),
       COALESCE(g.title,'') AS goal_title,
       t.workspace_id
FROM tasks t
LEFT JOIN categories c ON t.category_id = c.id
LEFT JOIN goals g ON t.goal_id = g.id`

// ── Goals ─────────────────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateGoal(g *domain.Goal) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`INSERT INTO goals (title, description, status, type, year, start_date, due_date,
		  start_value, current_value, target, category_id, workspace_id, weekly_hours)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		g.Title, g.Description, string(g.Status),
		emptyToNil(g.Type), emptyToNil(g.Year),
		g.StartDate, g.DueDate,
		g.StartValue, g.CurrentValue, g.Target, g.CategoryID, g.WorkspaceID, g.WeeklyHours,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) ListGoals(status domain.Status) ([]*domain.Goal, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var rows *sql.Rows
	var err error
	if status == "" {
		rows, err = s.db.Query(goalSelectCols + ` ORDER BY g.created_at DESC`)
	} else {
		rows, err = s.db.Query(goalSelectCols+` WHERE g.status=? ORDER BY g.created_at DESC`, string(status))
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var goals []*domain.Goal
	for rows.Next() {
		g, err := scanGoal(rows)
		if err != nil {
			return nil, err
		}
		goals = append(goals, g)
	}
	return goals, rows.Err()
}

func (s *sqliteStorage) GetGoal(id int64) (*domain.Goal, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(goalSelectCols+` WHERE g.id=?`, id)
	return scanGoal(row)
}

func (s *sqliteStorage) UpdateGoal(g *domain.Goal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var contentJSON interface{}
	if g.ContentJSON != "" {
		contentJSON = g.ContentJSON
	}
	_, err := s.db.Exec(
		`UPDATE goals SET title=?, description=?, status=?, type=?, year=?,
		  start_date=?, due_date=?, start_value=?, current_value=?, target=?,
		  category_id=?, workspace_id=?, weekly_hours=?, content_json=COALESCE(?,content_json)
		 WHERE id=?`,
		g.Title, g.Description, string(g.Status),
		emptyToNil(g.Type), emptyToNil(g.Year),
		g.StartDate, g.DueDate,
		g.StartValue, g.CurrentValue, g.Target, g.CategoryID, g.WorkspaceID, g.WeeklyHours,
		contentJSON, g.ID,
	)
	return err
}

// DeleteGoal removes the goal and every generic-relation row referencing
// it — see DeleteTask for why.
func (s *sqliteStorage) DeleteGoal(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stmts := []struct {
		q    string
		args []any
	}{
		{`DELETE FROM entity_children   WHERE (parent_entity_type='goal' AND parent_entity_id=?) OR (child_entity_type='goal' AND child_entity_id=?)`, []any{id, id}},
		{`DELETE FROM entity_relations  WHERE (type_a='goal' AND id_a=?) OR (type_b='goal' AND id_b=?)`, []any{id, id}},
		{`DELETE FROM entity_properties WHERE entity_type='goal' AND entity_id=?`, []any{id}},
		{`DELETE FROM entity_tags       WHERE entity_type='goal' AND entity_id=?`, []any{id}},
		{`DELETE FROM goals             WHERE id=?`, []any{id}},
	}
	for _, st := range stmts {
		if _, err := s.db.Exec(st.q, st.args...); err != nil {
			return err
		}
	}
	return s.pruneRelationReferences("goal", id)
}

const goalSelectCols = `
SELECT g.id, g.title, COALESCE(g.description,''), g.status, g.created_at,
       COALESCE(g.type,''), COALESCE(g.year,''),
       g.start_date, g.due_date, g.start_value, g.current_value, g.target,
       g.category_id, COALESCE(c.name,'') AS category_name,
       COALESCE(g.content_json,''), g.workspace_id, COALESCE(g.weekly_hours, 0)
FROM goals g
LEFT JOIN categories c ON g.category_id = c.id`

// ── Projects ──────────────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateProject(p *domain.Project) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	archived := 0
	if p.Archived {
		archived = 1
	}
	res, err := s.db.Exec(
		`INSERT INTO projects (goal_id, title, description, status, macro_area, kanban_col, archived, category_id, workspace_id)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		p.GoalID, p.Title, p.Description, string(p.Status),
		emptyToNil(p.MacroArea), emptyToNil(p.KanbanCol), archived, p.CategoryID, p.WorkspaceID,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) ListProjects(status domain.Status) ([]*domain.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var rows *sql.Rows
	var err error
	if status == "" {
		rows, err = s.db.Query(projSelectCols + ` ORDER BY p.created_at DESC`)
	} else {
		rows, err = s.db.Query(projSelectCols+` WHERE p.status=? ORDER BY p.created_at DESC`, string(status))
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []*domain.Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

func (s *sqliteStorage) GetProject(id int64) (*domain.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(projSelectCols+` WHERE p.id=?`, id)
	return scanProject(row)
}

func (s *sqliteStorage) UpdateProject(p *domain.Project) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	archived := 0
	if p.Archived {
		archived = 1
	}
	var contentJSON interface{}
	if p.ContentJSON != "" {
		contentJSON = p.ContentJSON
	}
	_, err := s.db.Exec(
		`UPDATE projects SET goal_id=?, title=?, description=?, status=?,
		  macro_area=?, kanban_col=?, archived=?, category_id=?, workspace_id=?,
		  start_date=?, due_date=?, content_json=COALESCE(?,content_json)
		 WHERE id=?`,
		p.GoalID, p.Title, p.Description, string(p.Status),
		emptyToNil(p.MacroArea), emptyToNil(p.KanbanCol), archived, p.CategoryID, p.WorkspaceID,
		nullTime(p.StartDate), nullTime(p.DueDate),
		contentJSON, p.ID,
	)
	return err
}

// DeleteProject removes the project and every generic-relation row
// referencing it — see DeleteTask for why.
func (s *sqliteStorage) DeleteProject(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stmts := []struct {
		q    string
		args []any
	}{
		{`DELETE FROM entity_children   WHERE (parent_entity_type='project' AND parent_entity_id=?) OR (child_entity_type='project' AND child_entity_id=?)`, []any{id, id}},
		{`DELETE FROM entity_relations  WHERE (type_a='project' AND id_a=?) OR (type_b='project' AND id_b=?)`, []any{id, id}},
		{`DELETE FROM entity_properties WHERE entity_type='project' AND entity_id=?`, []any{id}},
		{`DELETE FROM entity_tags       WHERE entity_type='project' AND entity_id=?`, []any{id}},
		{`DELETE FROM projects          WHERE id=?`, []any{id}},
	}
	for _, st := range stmts {
		if _, err := s.db.Exec(st.q, st.args...); err != nil {
			return err
		}
	}
	return s.pruneRelationReferences("project", id)
}

const projSelectCols = `
SELECT p.id, p.goal_id, p.title, COALESCE(p.description,''), p.status, p.created_at,
       COALESCE(g.title,'') AS goal_title,
       COALESCE(p.macro_area,''), COALESCE(p.kanban_col,''), p.archived,
       p.category_id, COALESCE(c.name,'') AS category_name,
       p.start_date, p.due_date, COALESCE(p.content_json,''), p.workspace_id
FROM projects p
LEFT JOIN goals g      ON p.goal_id     = g.id
LEFT JOIN categories c ON p.category_id = c.id`

// ── Sprints ───────────────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateSprint(sp *domain.Sprint) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var projID interface{}
	if sp.ProjectID != 0 {
		projID = sp.ProjectID
	}
	res, err := s.db.Exec(
		`INSERT INTO sprints (project_id, title, goal, start_date, end_date, status, story_points, workspace_id)
		 VALUES (?,?,?,?,?,?,?,?)`,
		projID, sp.Title, sp.Goal,
		nullTime(sp.StartDate), nullTime(sp.EndDate), string(sp.Status), sp.StoryPoints, sp.WorkspaceID,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) GetSprint(id int64) (*domain.Sprint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, project_id, title, COALESCE(goal,''), start_date, end_date, status, created_at, story_points, COALESCE(content_json,''), workspace_id
		 FROM sprints WHERE id=?`, id)
	return scanSprint(row)
}

func (s *sqliteStorage) ListSprints(projectID int64) ([]*domain.Sprint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, project_id, title, COALESCE(goal,''), start_date, end_date, status, created_at, story_points, COALESCE(content_json,''), workspace_id
		 FROM sprints WHERE project_id=? ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sprints []*domain.Sprint
	for rows.Next() {
		sp, err := scanSprint(rows)
		if err != nil {
			return nil, err
		}
		sprints = append(sprints, sp)
	}
	return sprints, rows.Err()
}

func (s *sqliteStorage) GetActiveSprint(projectID int64) (*domain.Sprint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, project_id, title, COALESCE(goal,''), start_date, end_date, status, created_at, story_points, COALESCE(content_json,''), workspace_id
		 FROM sprints WHERE project_id=? AND status='active' LIMIT 1`, projectID)
	return scanSprint(row)
}

func (s *sqliteStorage) UpdateSprint(sp *domain.Sprint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var projID interface{}
	if sp.ProjectID != 0 {
		projID = sp.ProjectID
	}
	_, err := s.db.Exec(
		`UPDATE sprints SET project_id=?, title=?, goal=?, start_date=?, end_date=?, status=?, story_points=?, workspace_id=?
		 WHERE id=?`,
		projID, sp.Title, sp.Goal, nullTime(sp.StartDate), nullTime(sp.EndDate), string(sp.Status), sp.StoryPoints, sp.WorkspaceID,
		sp.ID,
	)
	return err
}

func (s *sqliteStorage) UpdateSprintStatus(id int64, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE sprints SET status=? WHERE id=?`, status, id)
	return err
}

func (s *sqliteStorage) UpdateSprintStoryPoints(id int64, pts *int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE sprints SET story_points=? WHERE id=?`, pts, id)
	return err
}

func (s *sqliteStorage) DeleteSprint(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stmts := []struct {
		q    string
		args []any
	}{
		{`DELETE FROM entity_children   WHERE (parent_entity_type='sprint' AND parent_entity_id=?) OR (child_entity_type='sprint' AND child_entity_id=?)`, []any{id, id}},
		{`DELETE FROM entity_relations  WHERE (type_a='sprint' AND id_a=?) OR (type_b='sprint' AND id_b=?)`, []any{id, id}},
		{`DELETE FROM entity_properties WHERE entity_type='sprint' AND entity_id=?`, []any{id}},
		{`DELETE FROM entity_tags       WHERE entity_type='sprint' AND entity_id=?`, []any{id}},
		{`DELETE FROM sprints           WHERE id=?`, []any{id}},
	}
	for _, st := range stmts {
		if _, err := s.db.Exec(st.q, st.args...); err != nil {
			return err
		}
	}
	return s.pruneRelationReferences("sprint", id)
}

// ── Notes ─────────────────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateNote(n *domain.Note) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	archived := 0
	if n.Archived {
		archived = 1
	}
	res, err := s.db.Exec(
		`INSERT INTO notes (title, file_path, goal_id, task_id, project_id, category_id, archived, note_date, workspace_id)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		n.Title, n.FilePath, n.GoalID, n.TaskID, n.ProjectID, n.CategoryID, archived, n.NoteDate, n.WorkspaceID,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) GetNote(id int64) (*domain.Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(noteSelectCols+` WHERE n.id=?`, id)
	return scanNote(row)
}

func (s *sqliteStorage) ListNotes(goalID, taskID, projectID *int64) ([]*domain.Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q := noteSelectCols + ` WHERE 1=1`
	args := []any{}
	if goalID != nil {
		q += ` AND n.goal_id=?`
		args = append(args, *goalID)
	}
	if taskID != nil {
		q += ` AND n.task_id=?`
		args = append(args, *taskID)
	}
	if projectID != nil {
		q += ` AND n.project_id=?`
		args = append(args, *projectID)
	}
	q += ` ORDER BY n.created_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var notes []*domain.Note
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

func (s *sqliteStorage) UpdateNote(n *domain.Note) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	archived := 0
	if n.Archived {
		archived = 1
	}
	var contentJSON interface{}
	if n.ContentJSON != "" {
		contentJSON = n.ContentJSON
	}
	_, err := s.db.Exec(
		`UPDATE notes SET title=?, file_path=?, goal_id=?, task_id=?, project_id=?,
		  category_id=?, archived=?, note_date=?, workspace_id=?, content_json=COALESCE(?,content_json),
		  updated_at=datetime('now')
		 WHERE id=?`,
		n.Title, n.FilePath, n.GoalID, n.TaskID, n.ProjectID, n.CategoryID, archived, n.NoteDate, n.WorkspaceID,
		contentJSON, n.ID,
	)
	return err
}

// DeleteNote removes the note and every generic-relation row referencing
// it — see DeleteTask for why.
func (s *sqliteStorage) DeleteNote(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stmts := []struct {
		q    string
		args []any
	}{
		{`DELETE FROM entity_children   WHERE (parent_entity_type='note' AND parent_entity_id=?) OR (child_entity_type='note' AND child_entity_id=?)`, []any{id, id}},
		{`DELETE FROM entity_relations  WHERE (type_a='note' AND id_a=?) OR (type_b='note' AND id_b=?)`, []any{id, id}},
		{`DELETE FROM entity_properties WHERE entity_type='note' AND entity_id=?`, []any{id}},
		{`DELETE FROM entity_tags       WHERE entity_type='note' AND entity_id=?`, []any{id}},
		{`DELETE FROM notes             WHERE id=?`, []any{id}},
	}
	for _, st := range stmts {
		if _, err := s.db.Exec(st.q, st.args...); err != nil {
			return err
		}
	}
	return s.pruneRelationReferences("note", id)
}

const noteSelectCols = `
SELECT n.id, COALESCE(n.title,''), n.file_path, n.goal_id, n.task_id, n.project_id, n.created_at, n.updated_at,
       n.category_id, COALESCE(c.name,'') AS category_name,
       n.archived, n.note_date, COALESCE(n.body,''), COALESCE(n.content_json,''), n.workspace_id
FROM notes n
LEFT JOIN categories c ON n.category_id = c.id`

// ── Categories ────────────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateCategory(c *domain.Category) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`INSERT INTO categories (name, color) VALUES (?,?)`, c.Name, c.Color)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) ListCategories() ([]*domain.Category, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(`SELECT id, name, color FROM categories ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cats []*domain.Category
	for rows.Next() {
		c := &domain.Category{}
		if err := rows.Scan(&c.ID, &c.Name, &c.Color); err != nil {
			return nil, err
		}
		cats = append(cats, c)
	}
	return cats, rows.Err()
}

func (s *sqliteStorage) UpdateCategory(c *domain.Category) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE categories SET name=?, color=? WHERE id=?`, c.Name, c.Color, c.ID)
	return err
}

func (s *sqliteStorage) DeleteCategory(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM categories WHERE id=?`, id)
	return err
}

// ── Tags ──────────────────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateTag(t *domain.Tag) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`INSERT INTO tags (name, color) VALUES (?,?)`, t.Name, t.Color)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) ListTags() ([]*domain.Tag, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(`SELECT id, name, color FROM tags ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tags []*domain.Tag
	for rows.Next() {
		t := &domain.Tag{}
		if err := rows.Scan(&t.ID, &t.Name, &t.Color); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}

func (s *sqliteStorage) UpdateTag(t *domain.Tag) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE tags SET name=?, color=? WHERE id=?`, t.Name, t.Color, t.ID)
	return err
}

func (s *sqliteStorage) DeleteTag(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM tags WHERE id=?`, id)
	return err
}

func (s *sqliteStorage) SetEntityTags(entityType string, entityID int64, tagIDs []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(
		`DELETE FROM entity_tags WHERE entity_type=? AND entity_id=?`,
		entityType, entityID,
	); err != nil {
		return err
	}
	for _, tid := range tagIDs {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO entity_tags (tag_id, entity_type, entity_id) VALUES (?,?,?)`,
			tid, entityType, entityID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *sqliteStorage) GetEntityTags(entityType string, entityID int64) ([]domain.Tag, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT t.id, t.name, t.color
		 FROM tags t
		 JOIN entity_tags et ON et.tag_id = t.id
		 WHERE et.entity_type=? AND et.entity_id=?
		 ORDER BY t.name ASC`,
		entityType, entityID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tags []domain.Tag
	for rows.Next() {
		var t domain.Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Color); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}

// ── Properties ────────────────────────────────────────────────────────────────

func (s *sqliteStorage) SetProperty(entityType string, entityID int64, key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`INSERT INTO entity_properties (entity_type, entity_id, key, value)
		 VALUES (?,?,?,?)
		 ON CONFLICT(entity_type, entity_id, key) DO UPDATE SET value=excluded.value`,
		entityType, entityID, key, value,
	)
	return err
}

func (s *sqliteStorage) DeleteProperty(entityType string, entityID int64, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`DELETE FROM entity_properties WHERE entity_type=? AND entity_id=? AND key=?`,
		entityType, entityID, key,
	)
	return err
}

// DeletePropertyKey removes a custom property key from ALL records of an entity type.
func (s *sqliteStorage) DeletePropertyKey(entityType, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`DELETE FROM entity_properties WHERE entity_type=? AND key=?`,
		entityType, key,
	)
	return err
}

func (s *sqliteStorage) ListProperties(entityType string, entityID int64) (map[string]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT key, value FROM entity_properties WHERE entity_type=? AND entity_id=? ORDER BY created_at ASC`,
		entityType, entityID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	props := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		props[k] = v
	}
	return props, rows.Err()
}

// scanner abstracts *sql.Row and *sql.Rows so scan functions serve both.
type scanner interface {
	Scan(dest ...any) error
}

func scanTask(sc scanner) (*domain.Task, error) {
	t := &domain.Task{}
	var (
		createdAt, updatedAt  string
		startDate             sql.NullString
		dueDate               sql.NullString
		focusBlock            sql.NullString
		focusBlockStart       sql.NullString
		status, priority      string
		recurInterval         sql.NullInt64
		recurUnit             sql.NullString
		storyPoints           sql.NullInt64
		pomodorosPlanned      sql.NullInt64
		pomodorosFinished     sql.NullInt64
		categoryID            sql.NullInt64
		goalID                sql.NullInt64
		workspaceID           sql.NullInt64
		pomodoro              int
		contentJSON           string
	)
	err := sc.Scan(
		&t.ID, &goalID, &t.ProjectID, &t.SprintID, &t.ParentTaskID,
		&t.Title, &t.Description, &status, &priority,
		&startDate, &dueDate, &t.EstimatedMin, &t.LoggedMins,
		&createdAt, &updatedAt,
		&t.Category, &categoryID, &focusBlock, &focusBlockStart,
		&recurInterval, &recurUnit, &storyPoints,
		&pomodorosPlanned, &pomodorosFinished,
		&t.CategoryName, &pomodoro, &contentJSON,
		&t.GoalTitle, &workspaceID,
	)
	if err != nil {
		return nil, err
	}
	if workspaceID.Valid {
		t.WorkspaceID = &workspaceID.Int64
	}
	t.Status = domain.Status(status)
	t.Priority = domain.Priority(priority)
	if goalID.Valid {
		t.GoalID = &goalID.Int64
	}
	if startDate.Valid {
		tt, _ := parseTime(startDate.String)
		t.StartDate = &tt
	}
	if dueDate.Valid {
		tt, _ := parseTime(dueDate.String)
		t.DueDate = &tt
	}
	if categoryID.Valid {
		t.CategoryID = &categoryID.Int64
	}
	if focusBlock.Valid {
		t.FocusBlock = &focusBlock.String
	}
	if focusBlockStart.Valid {
		t.FocusBlockStart = &focusBlockStart.String
	}
	if recurInterval.Valid {
		v := int(recurInterval.Int64)
		t.RecurInterval = &v
	}
	if recurUnit.Valid {
		t.RecurUnit = recurUnit.String
	}
	if storyPoints.Valid {
		v := int(storyPoints.Int64)
		t.StoryPoints = &v
	}
	if pomodorosPlanned.Valid {
		v := int(pomodorosPlanned.Int64)
		t.PomodorosPlanned = &v
	}
	if pomodorosFinished.Valid {
		v := int(pomodorosFinished.Int64)
		t.PomodorosFinished = &v
	}
	t.Pomodoro = pomodoro != 0
	t.ContentJSON = contentJSON
	t.CreatedAt, _ = parseTime(createdAt)
	t.UpdatedAt, _ = parseTime(updatedAt)
	return t, nil
}

func scanGoal(sc scanner) (*domain.Goal, error) {
	g := &domain.Goal{}
	var (
		createdAt            string
		startDate, dueDate   sql.NullString
		startVal, curVal, target sql.NullFloat64
		categoryID           sql.NullInt64
		workspaceID          sql.NullInt64
		contentJSON          string
	)
	if err := sc.Scan(
		&g.ID, &g.Title, &g.Description, &g.Status, &createdAt,
		&g.Type, &g.Year, &startDate, &dueDate, &startVal, &curVal, &target,
		&categoryID, &g.CategoryName, &contentJSON, &workspaceID, &g.WeeklyHours,
	); err != nil {
		return nil, err
	}
	if workspaceID.Valid {
		g.WorkspaceID = &workspaceID.Int64
	}
	g.CreatedAt, _ = parseTime(createdAt)
	if startDate.Valid {
		g.StartDate = &startDate.String
	}
	if dueDate.Valid {
		g.DueDate = &dueDate.String
	}
	if startVal.Valid {
		g.StartValue = &startVal.Float64
	}
	if curVal.Valid {
		g.CurrentValue = &curVal.Float64
	}
	if target.Valid {
		g.Target = &target.Float64
	}
	if categoryID.Valid {
		g.CategoryID = &categoryID.Int64
	}
	g.ContentJSON = contentJSON
	return g, nil
}

func scanProject(sc scanner) (*domain.Project, error) {
	p := &domain.Project{}
	var (
		createdAt   string
		archived    int
		categoryID  sql.NullInt64
		startDate   sql.NullString
		dueDate     sql.NullString
		contentJSON string
		workspaceID sql.NullInt64
	)
	if err := sc.Scan(
		&p.ID, &p.GoalID, &p.Title, &p.Description, &p.Status, &createdAt,
		&p.GoalTitle, &p.MacroArea, &p.KanbanCol, &archived,
		&categoryID, &p.CategoryName, &startDate, &dueDate, &contentJSON, &workspaceID,
	); err != nil {
		return nil, err
	}
	p.CreatedAt, _ = parseTime(createdAt)
	p.Archived = archived == 1
	if categoryID.Valid {
		p.CategoryID = &categoryID.Int64
	}
	if workspaceID.Valid {
		p.WorkspaceID = &workspaceID.Int64
	}
	if startDate.Valid && startDate.String != "" {
		if t, err := time.Parse("2006-01-02", startDate.String[:10]); err == nil {
			p.StartDate = &t
		}
	}
	if dueDate.Valid && dueDate.String != "" {
		if t, err := time.Parse("2006-01-02", dueDate.String[:10]); err == nil {
			p.DueDate = &t
		}
	}
	p.ContentJSON = contentJSON
	return p, nil
}

func scanNote(sc scanner) (*domain.Note, error) {
	n := &domain.Note{}
	var (
		createdAt, updatedAt string
		archived             int
		filePath             sql.NullString
		goalID               sql.NullInt64
		taskID               sql.NullInt64
		projectID            sql.NullInt64
		categoryID           sql.NullInt64
		dbBody               string
		contentJSON          string
		workspaceID          sql.NullInt64
	)
	if err := sc.Scan(
		&n.ID, &n.Title, &filePath, &goalID, &taskID, &projectID,
		&createdAt, &updatedAt,
		&categoryID, &n.CategoryName,
		&archived, &n.NoteDate, &dbBody, &contentJSON, &workspaceID,
	); err != nil {
		return nil, err
	}
	if workspaceID.Valid {
		n.WorkspaceID = &workspaceID.Int64
	}
	n.CreatedAt, _ = parseTime(createdAt)
	n.UpdatedAt, _ = parseTime(updatedAt)
	n.Archived = archived == 1
	if filePath.Valid {
		n.FilePath = &filePath.String
	}
	// Use inline body from DB as fallback (for notes created before vault migration)
	if dbBody != "" {
		n.Body = dbBody
	}
	if goalID.Valid {
		n.GoalID = &goalID.Int64
	}
	if taskID.Valid {
		n.TaskID = &taskID.Int64
	}
	if projectID.Valid {
		n.ProjectID = &projectID.Int64
	}
	if categoryID.Valid {
		n.CategoryID = &categoryID.Int64
	}
	n.ContentJSON = contentJSON
	return n, nil
}

func scanSprint(sc scanner) (*domain.Sprint, error) {
	sp := &domain.Sprint{}
	var createdAt, status string
	var projectID sql.NullInt64
	var startDate, endDate sql.NullString
	var storyPoints sql.NullInt64
	var contentJSON string
	var workspaceID sql.NullInt64
	err := sc.Scan(&sp.ID, &projectID, &sp.Title, &sp.Goal,
		&startDate, &endDate, &status, &createdAt, &storyPoints, &contentJSON, &workspaceID)
	if projectID.Valid {
		sp.ProjectID = projectID.Int64
	}
	if err != nil {
		return nil, err
	}
	if workspaceID.Valid {
		sp.WorkspaceID = &workspaceID.Int64
	}
	sp.Status = domain.Status(status)
	if startDate.Valid {
		t, _ := parseTime(startDate.String)
		sp.StartDate = &t
	}
	if endDate.Valid {
		t, _ := parseTime(endDate.String)
		sp.EndDate = &t
	}
	if storyPoints.Valid {
		v := int(storyPoints.Int64)
		sp.StoryPoints = &v
	}
	sp.ContentJSON = contentJSON
	sp.CreatedAt, _ = parseTime(createdAt)
	return sp, nil
}

// ── Time helpers ──────────────────────────────────────────────────────────────

var timeFormats = []string{
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05Z",
	"2006-01-02",
}

func parseTime(s string) (time.Time, error) {
	for _, f := range timeFormats {
		if t, err := time.Parse(f, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse time %q", s)
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}

func emptyToNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ── Comments ──────────────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateComment(c *domain.Comment) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`INSERT INTO comments (entity_type, entity_id, author, body, created_at)
		 VALUES (?, ?, ?, ?, datetime('now'))`,
		c.EntityType, c.EntityID, c.Author, c.Body,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) ListComments(entityType string, entityID int64) ([]*domain.Comment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, entity_type, entity_id, author, body, created_at
		 FROM comments WHERE entity_type=? AND entity_id=? ORDER BY created_at ASC`,
		entityType, entityID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var comments []*domain.Comment
	for rows.Next() {
		c := &domain.Comment{}
		var createdAt string
		if err := rows.Scan(&c.ID, &c.EntityType, &c.EntityID, &c.Author, &c.Body, &createdAt); err != nil {
			return nil, err
		}
		c.CreatedAt, _ = parseTime(createdAt)
		comments = append(comments, c)
	}
	return comments, rows.Err()
}

func (s *sqliteStorage) CountComments(entityType string, entityID int64) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM comments WHERE entity_type=? AND entity_id=?`,
		entityType, entityID,
	).Scan(&n)
	return n, err
}

func (s *sqliteStorage) GetEntityChildren(parentType string, parentID int64) ([]*domain.EntityChild, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, child_entity_type, child_entity_id, position FROM entity_children
		 WHERE parent_entity_type=? AND parent_entity_id=? ORDER BY position, id`,
		parentType, parentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var children []*domain.EntityChild
	for rows.Next() {
		c := &domain.EntityChild{ParentEntityType: parentType, ParentEntityID: parentID}
		if err := rows.Scan(&c.ID, &c.ChildEntityType, &c.ChildEntityID, &c.Position); err != nil {
			return nil, err
		}
		children = append(children, c)
	}
	return children, rows.Err()
}

func (s *sqliteStorage) GetEntityParents(childType string, childID int64) ([]*domain.EntityChild, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, parent_entity_type, parent_entity_id, position FROM entity_children
		 WHERE child_entity_type=? AND child_entity_id=? ORDER BY id`,
		childType, childID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var parents []*domain.EntityChild
	for rows.Next() {
		c := &domain.EntityChild{ChildEntityType: childType, ChildEntityID: childID}
		if err := rows.Scan(&c.ID, &c.ParentEntityType, &c.ParentEntityID, &c.Position); err != nil {
			return nil, err
		}
		parents = append(parents, c)
	}
	return parents, rows.Err()
}

func (s *sqliteStorage) AddEntityChild(parentType string, parentID int64, childType string, childID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`INSERT OR IGNORE INTO entity_children(parent_entity_type, parent_entity_id, child_entity_type, child_entity_id)
		 VALUES(?,?,?,?)`,
		parentType, parentID, childType, childID,
	)
	return err
}

func (s *sqliteStorage) RemoveEntityChild(parentType string, parentID int64, childType string, childID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`DELETE FROM entity_children WHERE parent_entity_type=? AND parent_entity_id=? AND child_entity_type=? AND child_entity_id=?`,
		parentType, parentID, childType, childID,
	)
	return err
}

// normalizeRelPair returns the pair sorted so type_a:id_a <= type_b:id_b.
func normalizeRelPair(ta string, ia int64, tb string, ib int64) (string, int64, string, int64) {
	keyA := fmt.Sprintf("%s:%d", ta, ia)
	keyB := fmt.Sprintf("%s:%d", tb, ib)
	if keyA <= keyB {
		return ta, ia, tb, ib
	}
	return tb, ib, ta, ia
}

func (s *sqliteStorage) GetEntityRelations(entityType string, entityID int64) ([]*domain.EntityRelation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id,
		        CASE WHEN type_a=? AND id_a=? THEN type_b ELSE type_a END,
		        CASE WHEN type_a=? AND id_a=? THEN id_b   ELSE id_a  END
		 FROM entity_relations
		 WHERE (type_a=? AND id_a=?) OR (type_b=? AND id_b=?)
		 ORDER BY id`,
		entityType, entityID, entityType, entityID,
		entityType, entityID, entityType, entityID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rels []*domain.EntityRelation
	for rows.Next() {
		r := &domain.EntityRelation{}
		if err := rows.Scan(&r.ID, &r.RelatedType, &r.RelatedID); err != nil {
			return nil, err
		}
		rels = append(rels, r)
	}
	return rels, rows.Err()
}

func (s *sqliteStorage) AddEntityRelation(typeA string, idA int64, typeB string, idB int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ta, ia, tb, ib := normalizeRelPair(typeA, idA, typeB, idB)
	_, err := s.db.Exec(
		`INSERT OR IGNORE INTO entity_relations(type_a, id_a, type_b, id_b) VALUES(?,?,?,?)`,
		ta, ia, tb, ib,
	)
	return err
}

func (s *sqliteStorage) RemoveEntityRelation(typeA string, idA int64, typeB string, idB int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ta, ia, tb, ib := normalizeRelPair(typeA, idA, typeB, idB)
	_, err := s.db.Exec(
		`DELETE FROM entity_relations WHERE type_a=? AND id_a=? AND type_b=? AND id_b=?`,
		ta, ia, tb, ib,
	)
	return err
}

func (s *sqliteStorage) ListResourcesByTask(taskID int64) ([]*domain.ResourceLink, error) {
	rows, err := s.db.Query(
		`SELECT id, title, COALESCE(url,'') FROM resources WHERE task_id=? ORDER BY created_at DESC`,
		taskID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.ResourceLink
	for rows.Next() {
		r := &domain.ResourceLink{}
		if err := rows.Scan(&r.ID, &r.Title, &r.URL); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ── Automations ───────────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateAutomation(a *domain.Automation) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tl := a.TriggerLogic
	if tl == "" {
		tl = "all"
	}
	res, err := s.db.Exec(
		`INSERT INTO automations (name, description, entity_type, enabled, trigger_logic, trigger_type, trigger_config, action_type, action_config)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		a.Name, a.Description, a.EntityType, boolToInt(a.Enabled),
		tl, a.TriggerType, a.TriggerConfig, a.ActionType, a.ActionConfig,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) GetAutomation(id int64) (*domain.Automation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, name, description, entity_type, enabled, trigger_logic, trigger_type, trigger_config, action_type, action_config, created_at, updated_at
		 FROM automations WHERE id = ?`, id)
	return scanAutomation(row)
}

func (s *sqliteStorage) ListAutomations(entityType string) ([]*domain.Automation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q := `SELECT id, name, description, entity_type, enabled, trigger_logic, trigger_type, trigger_config, action_type, action_config, created_at, updated_at
	      FROM automations`
	var args []any
	if entityType != "" {
		q += ` WHERE entity_type = ?`
		args = append(args, entityType)
	}
	q += ` ORDER BY id ASC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Automation
	for rows.Next() {
		a, err := scanAutomation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *sqliteStorage) UpdateAutomation(a *domain.Automation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tl := a.TriggerLogic
	if tl == "" {
		tl = "all"
	}
	_, err := s.db.Exec(
		`UPDATE automations SET name=?, description=?, entity_type=?, enabled=?, trigger_logic=?, trigger_type=?, trigger_config=?, action_type=?, action_config=?, updated_at=CURRENT_TIMESTAMP
		 WHERE id=?`,
		a.Name, a.Description, a.EntityType, boolToInt(a.Enabled),
		tl, a.TriggerType, a.TriggerConfig, a.ActionType, a.ActionConfig, a.ID,
	)
	return err
}

func (s *sqliteStorage) DeleteAutomation(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM automations WHERE id=?`, id)
	return err
}

type automationScanner interface {
	Scan(dest ...any) error
}

func scanAutomation(row automationScanner) (*domain.Automation, error) {
	a := &domain.Automation{}
	var enabled int
	err := row.Scan(&a.ID, &a.Name, &a.Description, &a.EntityType, &enabled,
		&a.TriggerLogic, &a.TriggerType, &a.TriggerConfig, &a.ActionType, &a.ActionConfig,
		&a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	a.Enabled = enabled != 0
	return a, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ── Custom Entity Types ────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateCustomEntityType(t *domain.CustomEntityType) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	hdv := 0
	if t.HasDetailView {
		hdv = 1
	}
	hsub := 0
	if t.HasSubentities {
		hsub = 1
	}
	res, err := s.db.Exec(
		`INSERT INTO custom_entity_types (name, display_name, icon, prop_defs, has_detail_view, has_subentities) VALUES (?,?,?,?,?,?)`,
		t.Name, t.DisplayName, t.Icon, t.PropDefs, hdv, hsub,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *sqliteStorage) ListCustomEntityTypes() ([]*domain.CustomEntityType, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(
		`SELECT id, name, display_name, icon, prop_defs, has_detail_view, has_subentities, created_at FROM custom_entity_types ORDER BY id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.CustomEntityType
	for rows.Next() {
		t := &domain.CustomEntityType{}
		var hdv, hsub int
		if err := rows.Scan(&t.ID, &t.Name, &t.DisplayName, &t.Icon, &t.PropDefs, &hdv, &hsub, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.HasDetailView = hdv != 0
		t.HasSubentities = hsub != 0
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *sqliteStorage) GetCustomEntityType(name string) (*domain.CustomEntityType, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, name, display_name, icon, prop_defs, has_detail_view, has_subentities, created_at FROM custom_entity_types WHERE name=?`,
		name,
	)
	t := &domain.CustomEntityType{}
	var hdv, hsub int
	if err := row.Scan(&t.ID, &t.Name, &t.DisplayName, &t.Icon, &t.PropDefs, &hdv, &hsub, &t.CreatedAt); err != nil {
		return nil, err
	}
	t.HasDetailView = hdv != 0
	t.HasSubentities = hsub != 0
	return t, nil
}

func (s *sqliteStorage) UpdateCustomEntityType(t *domain.CustomEntityType) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	hdv := 0
	if t.HasDetailView {
		hdv = 1
	}
	hsub := 0
	if t.HasSubentities {
		hsub = 1
	}
	_, err := s.db.Exec(
		`UPDATE custom_entity_types SET display_name=?, icon=?, prop_defs=?, has_detail_view=?, has_subentities=? WHERE name=?`,
		t.DisplayName, t.Icon, t.PropDefs, hdv, hsub, t.Name,
	)
	return err
}

func (s *sqliteStorage) DeleteCustomEntityType(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM custom_entity_types WHERE name=?`, name)
	return err
}

// ── Workspaces ──────────────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateWorkspace(w *domain.Workspace) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`INSERT INTO workspaces (name, icon, position) VALUES (?,?,?)`,
		w.Name, w.Icon, w.Position,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// listWorkspaceEntityTypes must be called with s.mu already held (read or write).
func (s *sqliteStorage) listWorkspaceEntityTypes(workspaceID int64) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT entity_type FROM workspace_entity_types WHERE workspace_id=? ORDER BY entity_type ASC`,
		workspaceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var et string
		if err := rows.Scan(&et); err != nil {
			return nil, err
		}
		out = append(out, et)
	}
	return out, rows.Err()
}

func (s *sqliteStorage) GetWorkspace(id int64) (*domain.Workspace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(`SELECT id, name, icon, position, created_at FROM workspaces WHERE id=?`, id)
	w := &domain.Workspace{}
	if err := row.Scan(&w.ID, &w.Name, &w.Icon, &w.Position, &w.CreatedAt); err != nil {
		return nil, err
	}
	types, err := s.listWorkspaceEntityTypes(id)
	if err != nil {
		return nil, err
	}
	w.EntityTypes = types
	return w, nil
}

func (s *sqliteStorage) ListWorkspaces() ([]*domain.Workspace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(`SELECT id, name, icon, position, created_at FROM workspaces ORDER BY position ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Workspace
	for rows.Next() {
		w := &domain.Workspace{}
		if err := rows.Scan(&w.ID, &w.Name, &w.Icon, &w.Position, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, w := range out {
		types, err := s.listWorkspaceEntityTypes(w.ID)
		if err != nil {
			return nil, err
		}
		w.EntityTypes = types
	}
	return out, nil
}

func (s *sqliteStorage) UpdateWorkspace(w *domain.Workspace) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE workspaces SET name=?, icon=? WHERE id=?`, w.Name, w.Icon, w.ID)
	return err
}

func (s *sqliteStorage) DeleteWorkspace(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM workspaces WHERE id=?`, id)
	return err
}

// SetWorkspaceEntityTypes replaces the full set of entity types assigned to
// workspaceID. A type may be assigned to more than one workspace at once
// (e.g. both "Work" and "School" show a Tasks section) — which workspace a
// given record belongs to is tracked per-record via workspace_id, not by
// this table, so there's no exclusivity to enforce here.
func (s *sqliteStorage) SetWorkspaceEntityTypes(workspaceID int64, entityTypes []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM workspace_entity_types WHERE workspace_id=?`, workspaceID); err != nil {
		return err
	}
	for _, et := range entityTypes {
		if _, err := tx.Exec(`INSERT INTO workspace_entity_types (workspace_id, entity_type) VALUES (?,?)`, workspaceID, et); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ── Custom Entities ────────────────────────────────────────────────────────────

func (s *sqliteStorage) CreateCustomEntity(e *domain.CustomEntity) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`INSERT INTO custom_entities (type_name, title, workspace_id) VALUES (?,?,?)`,
		e.TypeName, e.Title, e.WorkspaceID,
	)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	// Save props via entity_properties
	for k, v := range e.Props {
		_, perr := s.db.Exec(
			`INSERT INTO entity_properties (entity_type, entity_id, key, value)
			 VALUES (?,?,?,?)
			 ON CONFLICT(entity_type, entity_id, key) DO UPDATE SET value=excluded.value`,
			e.TypeName, id, k, v,
		)
		if perr != nil {
			return id, perr
		}
	}
	return id, nil
}

func (s *sqliteStorage) GetCustomEntity(typeName string, id int64) (*domain.CustomEntity, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	row := s.db.QueryRow(
		`SELECT id, type_name, title, created_at, updated_at, workspace_id FROM custom_entities WHERE type_name=? AND id=?`,
		typeName, id,
	)
	e := &domain.CustomEntity{}
	var workspaceID sql.NullInt64
	if err := row.Scan(&e.ID, &e.TypeName, &e.Title, &e.CreatedAt, &e.UpdatedAt, &workspaceID); err != nil {
		return nil, err
	}
	if workspaceID.Valid {
		e.WorkspaceID = &workspaceID.Int64
	}
	// Load props
	props, err := s.listPropsNoLock(typeName, id)
	if err != nil {
		return nil, err
	}
	e.Props = props
	return e, nil
}

func (s *sqliteStorage) ListCustomEntities(typeName string) ([]*domain.CustomEntity, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Collect entities first, then load all props in one pass to avoid nested
	// queries on the same connection (MaxOpenConns=1 would deadlock otherwise).
	rows, err := s.db.Query(
		`SELECT id, type_name, title, created_at, updated_at, workspace_id FROM custom_entities WHERE type_name=? ORDER BY id ASC`,
		typeName,
	)
	if err != nil {
		return nil, err
	}
	var out []*domain.CustomEntity
	for rows.Next() {
		e := &domain.CustomEntity{Props: map[string]string{}}
		var workspaceID sql.NullInt64
		if err := rows.Scan(&e.ID, &e.TypeName, &e.Title, &e.CreatedAt, &e.UpdatedAt, &workspaceID); err != nil {
			rows.Close()
			return nil, err
		}
		if workspaceID.Valid {
			e.WorkspaceID = &workspaceID.Int64
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close() // release connection before loading props

	// Load all props for this type in one query, then distribute to entities.
	propRows, err := s.db.Query(
		`SELECT entity_id, key, value FROM entity_properties WHERE entity_type=? ORDER BY entity_id ASC`,
		typeName,
	)
	if err != nil {
		return out, nil // props unavailable; return entities without props
	}
	for propRows.Next() {
		var eid int64
		var k, v string
		if err := propRows.Scan(&eid, &k, &v); err != nil {
			continue
		}
		for _, e := range out {
			if e.ID == eid {
				e.Props[k] = v
				break
			}
		}
	}
	propErr := propRows.Err()
	propRows.Close()

	// Load tags for all entities of this type
	tagRows, err := s.db.Query(
		`SELECT et.entity_id, t.id, t.name, t.color FROM entity_tags et JOIN tags t ON t.id=et.tag_id WHERE et.entity_type=?`,
		"custom_"+typeName,
	)
	if err == nil {
		for tagRows.Next() {
			var eid int64
			var tag domain.Tag
			if err := tagRows.Scan(&eid, &tag.ID, &tag.Name, &tag.Color); err != nil {
				continue
			}
			for _, e := range out {
				if e.ID == eid {
					e.Tags = append(e.Tags, tag)
					break
				}
			}
		}
		tagRows.Close()
	}

	return out, propErr
}

func (s *sqliteStorage) UpdateCustomEntity(e *domain.CustomEntity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`UPDATE custom_entities SET title=?, workspace_id=?, updated_at=CURRENT_TIMESTAMP WHERE type_name=? AND id=?`,
		e.Title, e.WorkspaceID, e.TypeName, e.ID,
	)
	if err != nil {
		return err
	}
	// Replace props
	if _, err := s.db.Exec(
		`DELETE FROM entity_properties WHERE entity_type=? AND entity_id=?`,
		e.TypeName, e.ID,
	); err != nil {
		return err
	}
	for k, v := range e.Props {
		if _, perr := s.db.Exec(
			`INSERT INTO entity_properties (entity_type, entity_id, key, value)
			 VALUES (?,?,?,?)
			 ON CONFLICT(entity_type, entity_id, key) DO UPDATE SET value=excluded.value`,
			e.TypeName, e.ID, k, v,
		); perr != nil {
			return perr
		}
	}
	return nil
}

// DeleteCustomEntity removes the record and every generic-relation row
// referencing it — see DeleteTask for why. entity_properties is keyed by
// the bare type name (matching ListCustomEntities' lookup), while
// entity_children/entity_relations/entity_tags use the "custom_"-prefixed
// key (matching how children/relations/tags are recorded elsewhere for
// custom entities) — both conventions have to be cleaned here.
func (s *sqliteStorage) DeleteCustomEntity(typeName string, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prefixed := "custom_" + typeName
	stmts := []struct {
		q    string
		args []any
	}{
		{`DELETE FROM entity_children   WHERE (parent_entity_type=? AND parent_entity_id=?) OR (child_entity_type=? AND child_entity_id=?)`, []any{prefixed, id, prefixed, id}},
		{`DELETE FROM entity_relations  WHERE (type_a=? AND id_a=?) OR (type_b=? AND id_b=?)`, []any{prefixed, id, prefixed, id}},
		{`DELETE FROM entity_tags       WHERE entity_type=? AND entity_id=?`, []any{prefixed, id}},
		{`DELETE FROM entity_properties WHERE entity_type=? AND entity_id=?`, []any{typeName, id}},
		{`DELETE FROM custom_entities   WHERE type_name=? AND id=?`, []any{typeName, id}},
	}
	for _, st := range stmts {
		if _, err := s.db.Exec(st.q, st.args...); err != nil {
			return err
		}
	}
	return s.pruneRelationReferences(typeName, id)
}

// listPropsNoLock queries entity_properties without acquiring the lock (caller must hold it).
func (s *sqliteStorage) listPropsNoLock(entityType string, entityID int64) (map[string]string, error) {
	rows, err := s.db.Query(
		`SELECT key, value FROM entity_properties WHERE entity_type=? AND entity_id=?`,
		entityType, entityID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

// ── App settings ─────────────────────────────────────────────────────────────

func (s *sqliteStorage) GetSetting(key string) (string, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var value string
	err := s.db.QueryRow(`SELECT value FROM app_settings WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (s *sqliteStorage) SetSetting(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`INSERT INTO app_settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	return err
}

func (s *sqliteStorage) ListSettings() (map[string]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(`SELECT key, value FROM app_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

func (s *sqliteStorage) PurgeAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Delete in dependency order (children before parents) to avoid FK issues.
	tables := []string{
		"entity_tags", "entity_properties", "entity_children", "entity_relations",
		"comments", "automations", "pomodoro_sessions",
		"habits", "notes", "resources",
		"tasks", "sprints", "projects", "goals",
		"tags", "categories",
		"custom_entities", "custom_entity_types",
		"workspace_entity_types", "workspaces", "vault_sync_state",
	}
	for _, t := range tables {
		if _, err := s.db.Exec("DELETE FROM " + t); err != nil { //nolint:gosec — table name is a hardcoded string literal
			if !strings.Contains(err.Error(), "no such table") {
				return fmt.Errorf("purge %s: %w", t, err)
			}
		}
	}
	// Best-effort: reset AUTOINCREMENT counters so IDs restart from 1.
	// sqlite_sequence only exists after the first AUTOINCREMENT insert,
	// so ignore "no such table" errors.
	s.db.Exec("DELETE FROM sqlite_sequence") //nolint:errcheck
	return nil
}
