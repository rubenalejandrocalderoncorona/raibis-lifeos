package storage

import "github.com/raibis/raibis-go/internal/domain"

// Storage is the single persistence interface.
// Neither the TUI nor the HTTP server touch SQL directly — they go through this.
type Storage interface {
	// ── Tasks ────────────────────────────────────────────────────────────────
	CreateTask(t *domain.Task) (int64, error)
	GetTask(id int64) (*domain.Task, error)
	ListTasks(f domain.TaskFilter) ([]*domain.Task, error)
	UpdateTask(t *domain.Task) error
	DeleteTask(id int64) error

	// ── Goals ────────────────────────────────────────────────────────────────
	CreateGoal(g *domain.Goal) (int64, error)
	GetGoal(id int64) (*domain.Goal, error)
	ListGoals(status domain.Status) ([]*domain.Goal, error)
	UpdateGoal(g *domain.Goal) error
	DeleteGoal(id int64) error

	// ── Projects ─────────────────────────────────────────────────────────────
	CreateProject(p *domain.Project) (int64, error)
	GetProject(id int64) (*domain.Project, error)
	ListProjects(status domain.Status) ([]*domain.Project, error)
	UpdateProject(p *domain.Project) error
	DeleteProject(id int64) error

	// ── Sprints ──────────────────────────────────────────────────────────────
	CreateSprint(s *domain.Sprint) (int64, error)
	GetSprint(id int64) (*domain.Sprint, error)
	ListSprints(projectID int64) ([]*domain.Sprint, error)
	ListAllSprints() ([]*domain.Sprint, error)
	GetActiveSprint(projectID int64) (*domain.Sprint, error)
	GetAnyActiveSprint() (*domain.Sprint, error)
	UpdateSprint(s *domain.Sprint) error
	UpdateSprintStatus(id int64, status string) error
	UpdateSprintStoryPoints(id int64, pts *int) error
	DeleteSprint(id int64) error

	// ── Notes ────────────────────────────────────────────────────────────────
	CreateNote(n *domain.Note) (int64, error)
	GetNote(id int64) (*domain.Note, error)
	ListNotes(goalID, taskID, projectID *int64) ([]*domain.Note, error)
	UpdateNote(n *domain.Note) error
	DeleteNote(id int64) error

	// ── Categories ───────────────────────────────────────────────────────────
	CreateCategory(c *domain.Category) (int64, error)
	ListCategories() ([]*domain.Category, error)
	UpdateCategory(c *domain.Category) error
	DeleteCategory(id int64) error

	// ── Tags ─────────────────────────────────────────────────────────────────
	CreateTag(t *domain.Tag) (int64, error)
	ListTags() ([]*domain.Tag, error)
	UpdateTag(t *domain.Tag) error
	DeleteTag(id int64) error
	// SetEntityTags replaces all tags for an entity atomically.
	SetEntityTags(entityType string, entityID int64, tagIDs []int64) error
	// GetEntityTags returns all tags attached to an entity.
	GetEntityTags(entityType string, entityID int64) ([]domain.Tag, error)

	// ── Properties ───────────────────────────────────────────────────────────
	// SetProperty creates or updates a single key-value property on an entity.
	SetProperty(entityType string, entityID int64, key, value string) error
	// DeleteProperty removes a property key from an entity.
	DeleteProperty(entityType string, entityID int64, key string) error
	// DeletePropertyKey removes a property key from ALL records of an entity type.
	DeletePropertyKey(entityType, key string) error
	// ListProperties returns all properties for an entity as a map.
	ListProperties(entityType string, entityID int64) (map[string]string, error)

	// Close releases the database connection.
	Close() error

	// ── Habits ───────────────────────────────────────────────────────────────
	CreateHabit(h *domain.Habit) (int64, error)
	GetHabit(id int64) (*domain.Habit, error)
	ListHabits() ([]*domain.Habit, error)
	UpdateHabit(h *domain.Habit) error
	DeleteHabit(id int64) error
	// LogHabitCompletion marks a habit done on date (YYYY-MM-DD). Idempotent.
	LogHabitCompletion(habitID int64, date string) error
	// RemoveHabitCompletion removes a completion for date. Idempotent.
	RemoveHabitCompletion(habitID int64, date string) error
	// ListHabitCompletions returns all completion dates for a habit in [from, to].
	ListHabitCompletions(habitID int64, from, to string) ([]string, error)
	// GetHabitStreak returns the current consecutive-day streak and whether today is done.
	GetHabitStreak(habitID int64) (streak int, doneToday bool, err error)

	// ── Comments ─────────────────────────────────────────────────────────────
	CreateComment(c *domain.Comment) (int64, error)
	ListComments(entityType string, entityID int64) ([]*domain.Comment, error)
	CountComments(entityType string, entityID int64) (int, error)

	// ── Entity children (generic parent→child hierarchy) ──────────────────
	GetEntityChildren(parentType string, parentID int64) ([]*domain.EntityChild, error)
	GetEntityParents(childType string, childID int64) ([]*domain.EntityChild, error)
	AddEntityChild(parentType string, parentID int64, childType string, childID int64) error
	RemoveEntityChild(parentType string, parentID int64, childType string, childID int64) error

	// ── Entity relations (bidirectional peer links) ───────────────────────
	GetEntityRelations(entityType string, entityID int64) ([]*domain.EntityRelation, error)
	AddEntityRelation(typeA string, idA int64, typeB string, idB int64) error
	RemoveEntityRelation(typeA string, idA int64, typeB string, idB int64) error

	// ── Resources (lightweight, for vault link generation + full CRUD) ────
	ListResourcesByTask(taskID int64) ([]*domain.ResourceLink, error)
	CreateResource(r *domain.Resource) (int64, error)
	GetResource(id int64) (*domain.Resource, error)
	ListResources() ([]*domain.Resource, error)
	UpdateResource(r *domain.Resource) error
	DeleteResource(id int64) error

	// ── Pomodoro Sessions ─────────────────────────────────────────────────
	LogPomodoroSession(p *domain.PomodoroSession) (int64, error)
	ListPomodoroSessions(limit int) ([]*domain.PomodoroSession, error)

	// ── Automations ───────────────────────────────────────────────────────
	CreateAutomation(a *domain.Automation) (int64, error)
	GetAutomation(id int64) (*domain.Automation, error)
	ListAutomations(entityType string) ([]*domain.Automation, error)
	UpdateAutomation(a *domain.Automation) error
	DeleteAutomation(id int64) error

	// ── Custom Entity Types ───────────────────────────────────────────────────
	CreateCustomEntityType(t *domain.CustomEntityType) (int64, error)
	GetCustomEntityType(name string) (*domain.CustomEntityType, error)
	ListCustomEntityTypes() ([]*domain.CustomEntityType, error)
	UpdateCustomEntityType(t *domain.CustomEntityType) error
	DeleteCustomEntityType(name string) error

	// ── Custom Entities ───────────────────────────────────────────────────────
	CreateCustomEntity(e *domain.CustomEntity) (int64, error)
	GetCustomEntity(typeName string, id int64) (*domain.CustomEntity, error)
	ListCustomEntities(typeName string) ([]*domain.CustomEntity, error)
	UpdateCustomEntity(e *domain.CustomEntity) error
	DeleteCustomEntity(typeName string, id int64) error

	// ── Workspaces ──────────────────────────────────────────────────────────
	CreateWorkspace(w *domain.Workspace) (int64, error)
	GetWorkspace(id int64) (*domain.Workspace, error)
	ListWorkspaces() ([]*domain.Workspace, error)
	UpdateWorkspace(w *domain.Workspace) error
	DeleteWorkspace(id int64) error
	// SetWorkspaceEntityTypes replaces the full set of entity types assigned
	// to a workspace. Since an entity type belongs to at most one workspace,
	// assigning a type here steals it from whatever workspace (if any)
	// currently holds it.
	SetWorkspaceEntityTypes(workspaceID int64, entityTypes []string) error

	// ── App settings (generic key/value store) ─────────────────────────────
	GetSetting(key string) (string, bool, error)
	SetSetting(key, value string) error
	ListSettings() (map[string]string, error)

	// ── Data management ───────────────────────────────────────────────────
	// PurgeAll deletes all user data from every entity table.
	PurgeAll() error
	// GetDataVersion returns SQLite PRAGMA data_version for live cross-process TUI reactivity.
	GetDataVersion() (int64, error)

	// ── RPG / LifeGame Progression (Schema v4) ────────────────────────────
	ListRPGProfiles() ([]*domain.RPGProfile, error)
	GetActiveRPGProfile() (*domain.RPGProfile, error)
	GetRPGProfileBySlug(slug string) (*domain.RPGProfile, error)
	CreateRPGProfile(p *domain.RPGProfile) (int64, error)
	UpdateRPGProfile(p *domain.RPGProfile) error
	SetActiveRPGProfile(profileID int64) error

	GetCharacterState() (*domain.RPGCharacterState, error)
	SaveCharacterState(c *domain.RPGCharacterState) error

	ListRPGAttributes(profileID int64, includeArchived bool) ([]*domain.RPGAttribute, error)
	GetRPGAttribute(id int64) (*domain.RPGAttribute, error)
	CreateRPGAttribute(a *domain.RPGAttribute) (int64, error)
	UpdateRPGAttribute(a *domain.RPGAttribute) error

	ListRPGSkills(profileID int64, includeArchived bool) ([]*domain.RPGSkill, error)
	GetRPGSkill(id int64) (*domain.RPGSkill, error)
	CreateRPGSkill(sk *domain.RPGSkill) (int64, error)
	UpdateRPGSkill(sk *domain.RPGSkill) error

	ListEntitySkillLinks(profileID int64) ([]*domain.RPGEntitySkillLink, error)
	UpsertEntitySkillLink(l *domain.RPGEntitySkillLink) (int64, error)
	DeleteEntitySkillLink(id int64) error
	ClearEntitySkillLinksForRef(profileID int64, entityType, entityRef string) error

	HasXPLedgerEvent(eventKey string) (bool, error)
	InsertXPLedger(entry *domain.RPGXPLedger) (int64, error)
	DeleteXPLedgerByEventKey(eventKey string) (*domain.RPGXPLedger, error)
	ListXPLedgerByEventPrefix(prefix string) ([]*domain.RPGXPLedger, error)
	DeleteXPLedgerByEventPrefix(prefix string) ([]*domain.RPGXPLedger, error)
	ListRecentXPLedger(limit int) ([]*domain.RPGXPLedger, error)
	SumDailyPositiveMP(date string) (float64, error)

	HasTokenLedgerEvent(eventKey string) (bool, error)
	InsertTokenLedger(entry *domain.RPGTokenLedger) (int64, error)
	ListRecentTokenLedger(limit int) ([]*domain.RPGTokenLedger, error)

	ListActiveBuffs(now string) ([]*domain.RPGActiveBuff, error)
	UpsertActiveBuff(b *domain.RPGActiveBuff) error
	DeleteActiveBuff(buffKey string) error

	ListInventory() ([]*domain.RPGInventoryItem, error)
	GetInventoryItem(itemKey string) (*domain.RPGInventoryItem, error)
	UpsertInventoryItem(it *domain.RPGInventoryItem) error
	ConsumeInventoryItem(itemKey string, qty int) error

	GetSanctuaryState() (*domain.RPGSanctuaryState, error)
	SaveSanctuaryState(st *domain.RPGSanctuaryState) error

	ListCustomRewards() ([]*domain.RPGCustomReward, error)
	CreateCustomReward(r *domain.RPGCustomReward) (int64, error)
	GetCustomReward(id int64) (*domain.RPGCustomReward, error)
	UpdateCustomReward(r *domain.RPGCustomReward) error
	DeleteCustomReward(id int64) error

	GetHabitDecayState(habitID int64) (*domain.HabitDecayState, error)
	SaveHabitDecayState(st *domain.HabitDecayState) error
}
