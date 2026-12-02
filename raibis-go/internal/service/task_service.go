package service

import (
	"fmt"
	"strings"

	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/storage"
)

type taskService struct {
	store storage.Storage
	rpg   *RPGService
}

// New creates a TaskService backed by the given Storage (with integrated RPGService hooks).
func New(store storage.Storage) TaskService {
	return &taskService{
		store: store,
		rpg:   NewRPGService(store),
	}
}

func (s *taskService) Create(t *domain.Task) (*domain.Task, error) {
	if t.Status == "" {
		t.Status = domain.StatusTodo
	}
	if t.Priority == "" {
		t.Priority = domain.PriorityMedium
	}
	id, err := s.store.CreateTask(t)
	if err != nil {
		return nil, fmt.Errorf("create task: %w", err)
	}
	created, err := s.store.GetTask(id)
	if err != nil {
		return nil, err
	}
	if created.Status == domain.StatusDone {
		_, _ = s.rpg.OnTaskCompleted(created)
	}
	return created, nil
}

func (s *taskService) Get(id int64) (*domain.Task, error) {
	return s.store.GetTask(id)
}

func (s *taskService) List(f domain.TaskFilter) ([]*domain.Task, error) {
	return s.store.ListTasks(f)
}

func (s *taskService) Update(t *domain.Task) error {
	prev, _ := s.store.GetTask(t.ID)
	if err := s.store.UpdateTask(t); err != nil {
		return err
	}
	if t.Status == domain.StatusDone && (prev == nil || prev.Status != domain.StatusDone) {
		updated, err := s.store.GetTask(t.ID)
		if err == nil {
			_, _ = s.rpg.OnTaskCompleted(updated)
		}
	}
	return nil
}

func (s *taskService) Delete(id int64) error {
	return s.store.DeleteTask(id)
}

func (s *taskService) QuickCapture(input string) (*domain.Task, error) {
	projects, _ := s.store.ListProjects(domain.StatusActive)
	sprints, _ := s.store.ListAllSprints()
	goals, _ := s.store.ListGoals(domain.StatusActive)

	meta, err := ParseCaptureRich(input, projects, sprints, goals)
	if err != nil {
		return nil, err
	}
	created, err := s.Create(meta.Task)
	if err != nil {
		return nil, err
	}

	// Attach %tags (auto-creating missing tags) so skill routing picks them up cleanly
	if len(meta.TagHints) > 0 {
		existingTags, _ := s.store.ListTags()
		tagByName := make(map[string]int64)
		for _, tg := range existingTags {
			tagByName[strings.ToLower(tg.Name)] = tg.ID
		}
		var tagIDs []int64
		for _, th := range meta.TagHints {
			if id, ok := tagByName[th]; ok {
				tagIDs = append(tagIDs, id)
			} else if newID, cErr := s.store.CreateTag(&domain.Tag{Name: th, Color: "blue"}); cErr == nil {
				tagByName[th] = newID
				tagIDs = append(tagIDs, newID)
			}
		}
		if len(tagIDs) > 0 {
			_ = s.store.SetEntityTags("task", created.ID, tagIDs)
			created.Tags, _ = s.store.GetEntityTags("task", created.ID)
		}
	}
	return created, nil
}

func (s *taskService) Goals() ([]*domain.Goal, error) {
	return s.store.ListGoals(domain.StatusActive)
}

func (s *taskService) Projects() ([]*domain.Project, error) {
	return s.store.ListProjects(domain.StatusActive)
}

func (s *taskService) CreateGoal(title, desc string) (*domain.Goal, error) {
	g := &domain.Goal{Title: title, Description: desc, Status: domain.StatusActive}
	id, err := s.store.CreateGoal(g)
	if err != nil {
		return nil, err
	}
	return s.store.GetGoal(id)
}

func (s *taskService) CreateProject(title string, goalID *int64) (*domain.Project, error) {
	p := &domain.Project{Title: title, GoalID: goalID, Status: domain.StatusActive}
	id, err := s.store.CreateProject(p)
	if err != nil {
		return nil, err
	}
	return s.store.GetProject(id)
}
