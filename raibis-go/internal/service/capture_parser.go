package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/raibis/raibis-go/internal/domain"
)

// CaptureMetadata holds extra parsed tokens from Enhanced Quick Capture
// (e.g. "Fix auth proxy ~5sp #high @gateway ^sprint-3 %agentic !2026-12-15").
type CaptureMetadata struct {
	Task        *domain.Task
	ProjectHint string
	SprintHint  string
	TagHints    []string
	GoalHint    string
}

// ParseCaptureRich parses the full RPG/Agile Quick Capture mini-syntax:
//   ~5 or ~5sp    → StoryPoints (e.g. 1, 2, 3, 5, 8, 13)
//   #priority     → Priority (low/medium/high/urgent)
//   @project      → Project fuzzy match
//   ^sprint       → Sprint fuzzy match
//   %tag          → Tag / Category / Skill domain tag (repeatable)
//   +goal         → Goal fuzzy match
//   !YYYY-MM-DD   → DueDate (also supports !today, !tomorrow)
func ParseCaptureRich(
	input string,
	projects []*domain.Project,
	sprints []*domain.Sprint,
	goals []*domain.Goal,
) (*CaptureMetadata, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, fmt.Errorf("empty input")
	}

	t := &domain.Task{
		Status:   domain.StatusTodo,
		Priority: domain.PriorityMedium,
	}
	meta := &CaptureMetadata{Task: t}

	var titleTokens []string
	now := time.Now().Local()

	for _, tok := range strings.Fields(input) {
		switch {
		case strings.HasPrefix(tok, "~") && len(tok) > 1:
			raw := strings.ToLower(strings.TrimPrefix(tok, "~"))
			raw = strings.TrimSuffix(raw, "sp")
			raw = strings.TrimSuffix(raw, "pt")
			raw = strings.TrimSuffix(raw, "pts")
			if sp, err := strconv.Atoi(raw); err == nil && sp > 0 {
				t.StoryPoints = &sp
			} else {
				titleTokens = append(titleTokens, tok)
			}
		case strings.HasPrefix(tok, "#") && len(tok) > 1:
			t.Priority = domain.ParsePriority(strings.ToLower(strings.TrimPrefix(tok, "#")))
		case strings.HasPrefix(tok, "@") && len(tok) > 1:
			meta.ProjectHint = strings.ToLower(strings.TrimPrefix(tok, "@"))
		case strings.HasPrefix(tok, "^") && len(tok) > 1:
			meta.SprintHint = strings.ToLower(strings.TrimPrefix(tok, "^"))
		case strings.HasPrefix(tok, "%") && len(tok) > 1:
			tag := strings.ToLower(strings.TrimPrefix(tok, "%"))
			if tag != "" {
				meta.TagHints = append(meta.TagHints, tag)
				if t.Category == "" {
					t.Category = tag
				}
			}
		case strings.HasPrefix(tok, "+") && len(tok) > 1:
			meta.GoalHint = strings.ToLower(strings.TrimPrefix(tok, "+"))
		case strings.HasPrefix(tok, "!") && len(tok) > 1:
			dateStr := strings.ToLower(strings.TrimPrefix(tok, "!"))
			switch dateStr {
			case "today":
				d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
				t.DueDate = &d
			case "tomorrow", "tmr":
				tm := now.AddDate(0, 0, 1)
				d := time.Date(tm.Year(), tm.Month(), tm.Day(), 0, 0, 0, 0, time.UTC)
				t.DueDate = &d
			default:
				if parsed, err := time.Parse("2006-01-02", dateStr); err == nil {
					t.DueDate = &parsed
				}
			}
		default:
			titleTokens = append(titleTokens, tok)
		}
	}

	t.Title = strings.Join(titleTokens, " ")
	if t.Title == "" {
		return nil, fmt.Errorf("title cannot be empty after parsing")
	}

	// Fuzzy-match project hint
	if meta.ProjectHint != "" && len(projects) > 0 {
		hintNorm := strings.ReplaceAll(meta.ProjectHint, "-", " ")
		for _, p := range projects {
			pLow := strings.ToLower(p.Title)
			if strings.Contains(pLow, meta.ProjectHint) || strings.Contains(pLow, hintNorm) {
				id := p.ID
				t.ProjectID = &id
				if p.GoalID != nil && t.GoalID == nil {
					gid := *p.GoalID
					t.GoalID = &gid
				}
				break
			}
		}
	}

	// Fuzzy-match sprint hint
	if meta.SprintHint != "" && len(sprints) > 0 {
		if meta.SprintHint == "active" || meta.SprintHint == "current" {
			for _, sp := range sprints {
				if sp.Status == domain.StatusActive {
					id := sp.ID
					t.SprintID = &id
					break
				}
			}
		} else {
			hintNorm := strings.ReplaceAll(meta.SprintHint, "-", " ")
			for _, sp := range sprints {
				sLow := strings.ToLower(sp.Title)
				if strings.Contains(sLow, meta.SprintHint) || strings.Contains(sLow, hintNorm) {
					id := sp.ID
					t.SprintID = &id
					break
				}
			}
		}
	}

	// Fuzzy-match goal hint
	if meta.GoalHint != "" && len(goals) > 0 {
		hintNorm := strings.ReplaceAll(meta.GoalHint, "-", " ")
		for _, g := range goals {
			gLow := strings.ToLower(g.Title)
			if strings.Contains(gLow, meta.GoalHint) || strings.Contains(gLow, hintNorm) {
				id := g.ID
				t.GoalID = &id
				break
			}
		}
	}

	return meta, nil
}

// ParseCapture preserves backwards compatibility for existing HTTP/server callers.
func ParseCapture(input string, projects []*domain.Project) (*domain.Task, error) {
	meta, err := ParseCaptureRich(input, projects, nil, nil)
	if err != nil {
		return nil, err
	}
	return meta.Task, nil
}
