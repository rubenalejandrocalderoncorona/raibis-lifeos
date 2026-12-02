package domain

import "time"

// Resource represents a reference link, document, or vault-synced resource.
type Resource struct {
	ID           int64     `json:"id"`
	Title        string    `json:"title"`
	URL          string    `json:"url,omitempty"`
	FilePath     *string   `json:"file_path,omitempty"`
	ResourceType string    `json:"resource_type"` // link | book | paper | repo | doc
	Body         string    `json:"body,omitempty"`
	GoalID       *int64    `json:"goal_id,omitempty"`
	ProjectID    *int64    `json:"project_id,omitempty"`
	TaskID       *int64    `json:"task_id,omitempty"`
	WorkspaceID  *int64    `json:"workspace_id,omitempty"`
	ContentJSON  string    `json:"content_json,omitempty"`
	Tags         []Tag     `json:"tags,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// PomodoroSession logs a focused deep-work interval linked to an optional task.
type PomodoroSession struct {
	ID           int64     `json:"id"`
	TaskID       *int64    `json:"task_id,omitempty"`
	DurationMins int       `json:"duration_mins"`
	Completed    bool      `json:"completed"`
	StartedAt    time.Time `json:"started_at"`
}
