package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/raibis/raibis-go/internal/cmdutil"
	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/harness"
	"github.com/raibis/raibis-go/internal/service"
	"github.com/raibis/raibis-go/internal/storage"
)

func runAgent(args []string) {
	// Extract global --db and --json flags anywhere in args so both
	// `lifeos agent status --json` and `lifeos agent --db x task list --json` work smoothly.
	dbPath := cmdutil.DefaultDBPath()
	jsonOut := false
	var clean []string

	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--json":
			jsonOut = true
		case args[i] == "--db" && i+1 < len(args):
			dbPath = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--db="):
			dbPath = strings.TrimPrefix(args[i], "--db=")
		default:
			clean = append(clean, args[i])
		}
	}

	if len(clean) == 0 || clean[0] == "help" || clean[0] == "--help" {
		printAgentUsage()
		return
	}

	store, err := storage.Open(dbPath)
	if err != nil {
		agentFail(jsonOut, fmt.Errorf("open db %s: %w", dbPath, err))
	}
	defer store.Close()

	rpg := service.NewRPGService(store)
	taskSvc := service.New(store)
	habitSvc := service.NewHabitService(store)

	dom := clean[0]
	rest := clean[1:]

	switch dom {
	case "status", "hud":
		hud, err := rpg.GetHUD()
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, hud, func() {
			ch := hud.Character
			fmt.Printf("═══ RAIBIS LIFEOS HUD [%s · Tier %s %s] ═══\n", hud.Tier.BadgeSymbol, hud.Tier.Roman, hud.Tier.Title)
			fmt.Printf("Operator: %s (Season %d)  |  Lv %d (%d/%d XP)  |  Mastery: %.2f / %.0f MP (Today: %.2f/%.2f)\n",
				ch.CharacterName, ch.Season, ch.Level, ch.CurrentLevelXP, ch.NextLevelXP,
				ch.MasteryPoints, domain.MaxMasteryPoints, hud.EarnedMPToday, hud.DailyMPCap)
			fmt.Printf("HP: %d/%d  |  Tokens: %d ◈  |  XP Mult: %.2fx  |  Goal Load: %.1fh/%.1fh\n",
				ch.HP, ch.MaxHP, ch.SovereignTokens, hud.EffectiveXPMult,
				hud.WeeklyCapacity.GoalHoursCommitted, hud.WeeklyCapacity.GoalBudgetCap)
			if hud.ActiveSprint != nil {
				fmt.Printf("Active Sprint: %s [%d/%d SP · %d%% · %dd left]\n",
					hud.ActiveSprint.Title, hud.ActiveSprint.CompletedSP, hud.ActiveSprint.CommittedSP,
					hud.ActiveSprint.CompletionPct, hud.ActiveSprint.DaysRemaining)
			}
			if len(hud.AtRiskHabits) > 0 {
				fmt.Printf("⚠ At-Risk Rituals (%d):\n", len(hud.AtRiskHabits))
				for _, h := range hud.AtRiskHabits {
					fmt.Printf("  - #%d %s (misses: %d)\n", h.ID, h.Title, h.ConsecutiveMisses)
				}
			}
		})

	case "goal", "goals":
		handleAgentGoal(rest, jsonOut, store, rpg)

	case "project", "projects":
		handleAgentProject(rest, jsonOut, store, rpg)

	case "sprint", "sprints":
		handleAgentSprint(rest, jsonOut, store, rpg)

	case "task", "tasks":
		handleAgentTask(rest, jsonOut, store, taskSvc, rpg)

	case "habit", "habits":
		handleAgentHabit(rest, jsonOut, store, habitSvc, rpg)

	case "character", "char", "profile":
		handleAgentCharacter(rest, jsonOut, store, rpg)

	case "sanctuary", "shop":
		handleAgentSanctuary(rest, jsonOut, store, rpg)

	case "harness":
		handleAgentHarness(rest, jsonOut, store)

	default:
		agentFail(jsonOut, fmt.Errorf("unknown agent domain %q (try: status, goal, project, sprint, task, habit, character, sanctuary, harness)", dom))
	}
}

func handleAgentGoal(args []string, jsonOut bool, store storage.Storage, rpg *service.RPGService) {
	action := "list"
	if len(args) > 0 {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		fs := flag.NewFlagSet("goal list", flag.ContinueOnError)
		stFlag := fs.String("status", "", "Filter status (active|completed|all)")
		_ = fs.Parse(args)
		st := domain.Status(*stFlag)
		if *stFlag == "all" {
			st = ""
		}
		goals, err := store.ListGoals(st)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, goals, func() {
			for _, g := range goals {
				fmt.Printf("#%d [%s] %s  (%.1fh/wk)\n", g.ID, g.Status, g.Title, g.WeeklyHours)
			}
		})

	case "create", "add":
		fs := flag.NewFlagSet("goal create", flag.ContinueOnError)
		title := fs.String("title", "", "Goal title")
		desc := fs.String("desc", "", "Description")
		typ := fs.String("type", "12 Months", "Horizon type")
		due := fs.String("due", "", "Due date YYYY-MM-DD")
		wh := fs.Float64("weekly-hours", 0, "Committed weekly hours")
		startVal := fs.Float64("start-val", 0, "Start numeric value")
		curVal := fs.Float64("cur-val", 0, "Current numeric value")
		target := fs.Float64("target", 100, "Target numeric value")
		_ = fs.Parse(args)
		if *title == "" && fs.NArg() > 0 {
			*title = strings.Join(fs.Args(), " ")
		}
		if *title == "" {
			agentFail(jsonOut, fmt.Errorf("--title is required"))
		}
		g := &domain.Goal{
			Title:        *title,
			Description:  *desc,
			Status:       domain.StatusActive,
			Type:         *typ,
			WeeklyHours:  *wh,
			StartValue:   startVal,
			CurrentValue: curVal,
			Target:       target,
		}
		if *due != "" {
			g.DueDate = due
		}
		id, err := store.CreateGoal(g)
		if err != nil {
			agentFail(jsonOut, err)
		}
		created, _ := store.GetGoal(id)
		agentEmit(jsonOut, created, func() {
			fmt.Printf("Created Goal #%d: %s (%.1fh/wk)\n", created.ID, created.Title, created.WeeklyHours)
		})

	case "update":
		fs := flag.NewFlagSet("goal update", flag.ContinueOnError)
		id := fs.Int64("id", 0, "Goal ID")
		title := fs.String("title", "", "New title")
		desc := fs.String("desc", "", "Description")
		wh := fs.Float64("weekly-hours", -1, "Committed weekly hours")
		curVal := fs.Float64("cur-val", -1, "Current value")
		target := fs.Float64("target", -1, "Target value")
		due := fs.String("due", "", "Due date YYYY-MM-DD")
		_ = fs.Parse(args)
		if *id <= 0 {
			agentFail(jsonOut, fmt.Errorf("--id is required"))
		}
		g, err := store.GetGoal(*id)
		if err != nil {
			agentFail(jsonOut, err)
		}
		if *title != "" {
			g.Title = *title
		}
		if *desc != "" {
			g.Description = *desc
		}
		if *wh >= 0 {
			g.WeeklyHours = *wh
		}
		if *curVal >= 0 {
			v := *curVal
			g.CurrentValue = &v
		}
		if *target >= 0 {
			v := *target
			g.Target = &v
		}
		if *due != "" {
			d := *due
			g.DueDate = &d
		}
		if err := store.UpdateGoal(g); err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, g, func() { fmt.Printf("Updated Goal #%d: %s\n", g.ID, g.Title) })

	case "complete":
		id := parseIDArg(args, jsonOut)
		toast, err := rpg.CompleteGoal(id)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, toast, func() { fmt.Println(toast.Summary) })

	case "delete":
		id := parseIDArg(args, jsonOut)
		if err := store.DeleteGoal(id); err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, map[string]any{"deleted_goal_id": id}, func() { fmt.Printf("Deleted Goal #%d\n", id) })

	default:
		agentFail(jsonOut, fmt.Errorf("unknown goal action %q", action))
	}
}

func handleAgentProject(args []string, jsonOut bool, store storage.Storage, rpg *service.RPGService) {
	action := "list"
	if len(args) > 0 {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		fs := flag.NewFlagSet("project list", flag.ContinueOnError)
		stFlag := fs.String("status", "", "Status filter")
		_ = fs.Parse(args)
		projects, err := store.ListProjects(domain.Status(*stFlag))
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, projects, func() {
			for _, p := range projects {
				fmt.Printf("#%d [%s] %s  (Goal: %s)\n", p.ID, p.Status, p.Title, p.GoalTitle)
			}
		})

	case "create", "add":
		fs := flag.NewFlagSet("project create", flag.ContinueOnError)
		title := fs.String("title", "", "Project title")
		desc := fs.String("desc", "", "Description")
		goalID := fs.Int64("goal", 0, "Parent Goal ID")
		area := fs.String("area", "", "Macro area")
		due := fs.String("due", "", "Due date YYYY-MM-DD")
		_ = fs.Parse(args)
		if *title == "" && fs.NArg() > 0 {
			*title = strings.Join(fs.Args(), " ")
		}
		if *title == "" {
			agentFail(jsonOut, fmt.Errorf("--title is required"))
		}
		p := &domain.Project{
			Title:       *title,
			Description: *desc,
			Status:      domain.StatusActive,
			MacroArea:   *area,
		}
		if *goalID > 0 {
			gid := *goalID
			p.GoalID = &gid
		}
		if *due != "" {
			if dt, err := time.Parse("2006-01-02", *due); err == nil {
				p.DueDate = &dt
			}
		}
		id, err := store.CreateProject(p)
		if err != nil {
			agentFail(jsonOut, err)
		}
		created, _ := store.GetProject(id)
		agentEmit(jsonOut, created, func() { fmt.Printf("Created Project #%d: %s\n", created.ID, created.Title) })

	case "update":
		fs := flag.NewFlagSet("project update", flag.ContinueOnError)
		id := fs.Int64("id", 0, "Project ID")
		title := fs.String("title", "", "Title")
		desc := fs.String("desc", "", "Description")
		goalID := fs.Int64("goal", -1, "Goal ID")
		status := fs.String("status", "", "Status")
		_ = fs.Parse(args)
		if *id <= 0 {
			agentFail(jsonOut, fmt.Errorf("--id is required"))
		}
		p, err := store.GetProject(*id)
		if err != nil {
			agentFail(jsonOut, err)
		}
		if *title != "" {
			p.Title = *title
		}
		if *desc != "" {
			p.Description = *desc
		}
		if *goalID > 0 {
			gid := *goalID
			p.GoalID = &gid
		}
		if *status != "" {
			p.Status = domain.Status(*status)
		}
		if err := store.UpdateProject(p); err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, p, func() { fmt.Printf("Updated Project #%d: %s\n", p.ID, p.Title) })

	case "complete":
		id := parseIDArg(args, jsonOut)
		toast, err := rpg.CompleteProject(id)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, toast, func() { fmt.Println(toast.Summary) })

	case "delete":
		id := parseIDArg(args, jsonOut)
		if err := store.DeleteProject(id); err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, map[string]any{"deleted_project_id": id}, func() { fmt.Printf("Deleted Project #%d\n", id) })

	default:
		agentFail(jsonOut, fmt.Errorf("unknown project action %q", action))
	}
}

func handleAgentSprint(args []string, jsonOut bool, store storage.Storage, rpg *service.RPGService) {
	action := "list"
	if len(args) > 0 {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		sprints, err := store.ListAllSprints()
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, sprints, func() {
			for _, sp := range sprints {
				fmt.Printf("#%d [%s] %s  (Goal: %s)\n", sp.ID, sp.Status, sp.Title, sp.Goal)
			}
		})

	case "create", "add":
		fs := flag.NewFlagSet("sprint create", flag.ContinueOnError)
		title := fs.String("title", "", "Sprint title")
		goal := fs.String("goal", "", "Sprint goal")
		projID := fs.Int64("project", 0, "Optional project ID")
		startStr := fs.String("start", time.Now().Local().Format("2006-01-02"), "Start YYYY-MM-DD")
		endStr := fs.String("end", time.Now().Local().AddDate(0, 0, 7).Format("2006-01-02"), "End YYYY-MM-DD")
		pts := fs.Int("story-points", 0, "Target story points")
		active := fs.Bool("active", true, "Start immediately")
		_ = fs.Parse(args)
		if *title == "" && fs.NArg() > 0 {
			*title = strings.Join(fs.Args(), " ")
		}
		if *title == "" {
			agentFail(jsonOut, fmt.Errorf("--title is required"))
		}
		st := domain.StatusPlanned
		if *active {
			st = domain.StatusActive
		}
		sp := &domain.Sprint{
			ProjectID: *projID,
			Title:     *title,
			Goal:      *goal,
			Status:    st,
		}
		if dt, err := time.Parse("2006-01-02", *startStr); err == nil {
			sp.StartDate = &dt
		}
		if dt, err := time.Parse("2006-01-02", *endStr); err == nil {
			sp.EndDate = &dt
		}
		if *pts > 0 {
			v := *pts
			sp.StoryPoints = &v
		}
		id, err := store.CreateSprint(sp)
		if err != nil {
			agentFail(jsonOut, err)
		}
		created, _ := store.GetSprint(id)
		agentEmit(jsonOut, created, func() { fmt.Printf("Created Sprint #%d [%s]: %s\n", created.ID, created.Status, created.Title) })

	case "start":
		id := parseIDArg(args, jsonOut)
		if err := store.UpdateSprintStatus(id, string(domain.StatusActive)); err != nil {
			agentFail(jsonOut, err)
		}
		sp, _ := store.GetSprint(id)
		agentEmit(jsonOut, sp, func() { fmt.Printf("Started Sprint #%d: %s\n", sp.ID, sp.Title) })

	case "burndown":
		id := parseIDArg(args, jsonOut)
		bd, err := rpg.GetSprintBurndown(id)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, bd, func() {
			fmt.Printf("Sprint #%d %s: %d/%d SP (%d%%) | %d/%d tasks | %d days remaining\n",
				bd.SprintID, bd.Title, bd.CompletedSP, bd.CommittedSP, bd.CompletionPct,
				bd.DoneTaskCount, bd.TaskCount, bd.DaysRemaining)
		})

	case "close", "complete":
		id := parseIDArg(args, jsonOut)
		res, err := rpg.CloseSprint(id)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, res, func() {
			fmt.Printf("Sprint Closed [%s]: %s (%d%% · %d/%d SP) → +%d ◈ Tokens, %.2fx XP (%dd)\n",
				res.Tier, res.Title, res.CompletionPct, res.CompletedSP, res.CommittedSP,
				res.TokensGranted, res.BuffMultiplier, res.BuffDays)
			if res.UnlockedRelic != "" {
				fmt.Printf("  ✦ RELIC UNLOCKED: %s\n", res.UnlockedRelic)
			}
			if res.AdvisoryMessage != "" {
				fmt.Printf("  ℹ %s\n", res.AdvisoryMessage)
			}
		})

	case "delete":
		id := parseIDArg(args, jsonOut)
		if err := store.DeleteSprint(id); err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, map[string]any{"deleted_sprint_id": id}, func() { fmt.Printf("Deleted Sprint #%d\n", id) })

	default:
		agentFail(jsonOut, fmt.Errorf("unknown sprint action %q", action))
	}
}

func handleAgentTask(args []string, jsonOut bool, store storage.Storage, taskSvc service.TaskService, rpg *service.RPGService) {
	action := "list"
	if len(args) > 0 {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		fs := flag.NewFlagSet("task list", flag.ContinueOnError)
		sprintID := fs.Int64("sprint", 0, "Filter by Sprint ID")
		projID := fs.Int64("project", 0, "Filter by Project ID")
		goalID := fs.Int64("goal", 0, "Filter by Goal ID")
		parentID := fs.Int64("parent", 0, "Filter by Parent Task ID")
		statusStr := fs.String("status", "", "Filter by status")
		_ = fs.Parse(args)

		f := domain.TaskFilter{}
		if *sprintID > 0 {
			f.SprintID = sprintID
		}
		if *projID > 0 {
			f.ProjectID = projID
		}
		if *goalID > 0 {
			f.GoalID = goalID
		}
		if *parentID > 0 {
			f.ParentTaskID = parentID
		}
		if *statusStr != "" {
			st := domain.Status(*statusStr)
			f.Status = &st
		}
		tasks, err := taskSvc.List(f)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, tasks, func() {
			for _, t := range tasks {
				sp := 1
				if t.StoryPoints != nil {
					sp = *t.StoryPoints
				}
				fmt.Printf("#%d [%s] (%d SP · %s) %s\n", t.ID, t.Status, sp, t.Priority, t.Title)
			}
		})

	case "capture":
		raw := strings.Join(args, " ")
		created, err := taskSvc.QuickCapture(raw)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, created, func() { fmt.Printf("Captured Task #%d: %s\n", created.ID, created.Title) })

	case "create", "add":
		fs := flag.NewFlagSet("task create", flag.ContinueOnError)
		title := fs.String("title", "", "Task title")
		desc := fs.String("desc", "", "Description")
		sp := fs.Int("story-points", 0, "Fibonacci story points (1,2,3,5,8,13)")
		prio := fs.String("priority", "medium", "Priority (low|medium|high|urgent)")
		status := fs.String("status", "todo", "Status (backlog|todo|in_progress|review|done)")
		sprintID := fs.Int64("sprint", 0, "Sprint ID")
		projID := fs.Int64("project", 0, "Project ID")
		goalID := fs.Int64("goal", 0, "Goal ID")
		parentID := fs.Int64("parent", 0, "Parent Task ID")
		pomoPlanned := fs.Int("pomodoro", 0, "Planned pomodoros")
		due := fs.String("due", "", "Due date YYYY-MM-DD")
		tag := fs.String("tag", "", "Comma-separated tags (e.g. agentic,go)")
		cat := fs.String("category", "", "Category / skill domain")
		_ = fs.Parse(args)
		if *title == "" && fs.NArg() > 0 {
			*title = strings.Join(fs.Args(), " ")
		}
		if *title == "" {
			agentFail(jsonOut, fmt.Errorf("--title is required"))
		}
		t := &domain.Task{
			Title:       *title,
			Description: *desc,
			Status:      domain.Status(*status),
			Priority:    domain.ParsePriority(*prio),
			Category:    *cat,
		}
		if *sp > 0 {
			v := *sp
			t.StoryPoints = &v
		}
		if *sprintID > 0 {
			v := *sprintID
			t.SprintID = &v
		}
		if *projID > 0 {
			v := *projID
			t.ProjectID = &v
		}
		if *goalID > 0 {
			v := *goalID
			t.GoalID = &v
		}
		if *parentID > 0 {
			v := *parentID
			t.ParentTaskID = &v
		}
		if *pomoPlanned > 0 {
			v := *pomoPlanned
			t.PomodorosPlanned = &v
			t.Pomodoro = true
		}
		if *due != "" {
			if dt, pErr := time.Parse("2006-01-02", *due); pErr == nil {
				t.DueDate = &dt
			}
		}
		created, err := taskSvc.Create(t)
		if err != nil {
			agentFail(jsonOut, err)
		}
		if *tag != "" {
			attachTagsByName(store, "task", created.ID, strings.Split(*tag, ","))
			created.Tags, _ = store.GetEntityTags("task", created.ID)
		}
		agentEmit(jsonOut, created, func() { fmt.Printf("Created Task #%d: %s\n", created.ID, created.Title) })

	case "update":
		fs := flag.NewFlagSet("task update", flag.ContinueOnError)
		id := fs.Int64("id", 0, "Task ID")
		title := fs.String("title", "", "Title")
		desc := fs.String("desc", "", "Description")
		sp := fs.Int("story-points", -1, "Story points")
		prio := fs.String("priority", "", "Priority")
		status := fs.String("status", "", "Status")
		sprintID := fs.Int64("sprint", -1, "Sprint ID (0 to clear)")
		projID := fs.Int64("project", -1, "Project ID")
		parentID := fs.Int64("parent", -1, "Parent Task ID")
		due := fs.String("due", "", "Due date YYYY-MM-DD")
		_ = fs.Parse(args)
		if *id <= 0 {
			agentFail(jsonOut, fmt.Errorf("--id is required"))
		}
		t, err := taskSvc.Get(*id)
		if err != nil {
			agentFail(jsonOut, err)
		}
		if *title != "" {
			t.Title = *title
		}
		if *desc != "" {
			t.Description = *desc
		}
		if *sp > 0 {
			v := *sp
			t.StoryPoints = &v
		}
		if *prio != "" {
			t.Priority = domain.ParsePriority(*prio)
		}
		if *status != "" {
			t.Status = domain.Status(*status)
		}
		if *sprintID == 0 {
			t.SprintID = nil
		} else if *sprintID > 0 {
			v := *sprintID
			t.SprintID = &v
		}
		if *projID > 0 {
			v := *projID
			t.ProjectID = &v
		}
		if *parentID > 0 {
			v := *parentID
			t.ParentTaskID = &v
		}
		if *due != "" {
			if dt, pErr := time.Parse("2006-01-02", *due); pErr == nil {
				t.DueDate = &dt
			}
		}
		if err := taskSvc.Update(t); err != nil {
			agentFail(jsonOut, err)
		}
		updated, _ := taskSvc.Get(*id)
		agentEmit(jsonOut, updated, func() { fmt.Printf("Updated Task #%d [%s]: %s\n", updated.ID, updated.Status, updated.Title) })

	case "complete", "done":
		id := parseIDArg(args, jsonOut)
		t, err := taskSvc.Get(id)
		if err != nil {
			agentFail(jsonOut, err)
		}
		t.Status = domain.StatusDone
		if err := store.UpdateTask(t); err != nil {
			agentFail(jsonOut, err)
		}
		toast, err := rpg.OnTaskCompleted(t)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, map[string]any{"task": t, "reward": toast}, func() {
			fmt.Printf("Completed Task #%d: %s → %s\n", t.ID, t.Title, toast.Summary)
		})

	case "pomodoro", "pomo":
		fs := flag.NewFlagSet("task pomodoro", flag.ContinueOnError)
		id := fs.Int64("id", 0, "Task ID")
		mins := fs.Int("mins", 25, "Duration minutes")
		_ = fs.Parse(args)
		if *id == 0 && fs.NArg() > 0 {
			*id, _ = strconv.ParseInt(fs.Arg(0), 10, 64)
		}
		var tid *int64
		if *id > 0 {
			v := *id
			tid = &v
		}
		toast, err := rpg.AwardPomodoro(tid, *mins)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, toast, func() { fmt.Printf("Logged %dm Pomodoro → %s\n", *mins, toast.Summary) })

	case "delete":
		id := parseIDArg(args, jsonOut)
		if err := taskSvc.Delete(id); err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, map[string]any{"deleted_task_id": id}, func() { fmt.Printf("Deleted Task #%d\n", id) })

	default:
		agentFail(jsonOut, fmt.Errorf("unknown task action %q", action))
	}
}

func handleAgentHabit(args []string, jsonOut bool, store storage.Storage, habitSvc *service.HabitService, rpg *service.RPGService) {
	action := "list"
	if len(args) > 0 {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		habits, err := habitSvc.ListWithStats()
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, habits, func() {
			for _, h := range habits {
				mark := "[ ]"
				if h.DoneToday {
					mark = "[✓]"
				}
				risk := ""
				if h.AtRisk {
					risk = " ⚠ AT RISK"
				}
				fmt.Printf("#%d %s %s (%s · streak:%d · %d/%d wk)%s\n",
					h.ID, mark, h.Title, h.CadenceType, h.Streak, h.DoneThisWeek, h.TargetPerWeek, risk)
			}
		})

	case "create", "add":
		fs := flag.NewFlagSet("habit create", flag.ContinueOnError)
		title := fs.String("title", "", "Habit title")
		typ := fs.String("type", "general", "Type (general|fitness|meditation)")
		cadence := fs.String("cadence", "daily", "Cadence (daily|weekly)")
		targetPW := fs.Int("target-per-week", 7, "Target completions per week")
		maxGap := fs.Int("max-gap", 0, "Max gap days before breach (e.g. 10)")
		deep := fs.Bool("deep", false, "Deep athletic/study session (+25 XP)")
		skillID := fs.Int64("skill", 0, "Linked RPG Skill ID")
		_ = fs.Parse(args)
		if *title == "" && fs.NArg() > 0 {
			*title = strings.Join(fs.Args(), " ")
		}
		if *title == "" {
			agentFail(jsonOut, fmt.Errorf("--title is required"))
		}
		h := &domain.Habit{
			Title:         *title,
			Type:          domain.HabitType(*typ),
			CadenceType:   *cadence,
			TargetPerWeek: *targetPW,
			MaxGapDays:    *maxGap,
			IsDeepSession: *deep,
		}
		if *skillID > 0 {
			v := *skillID
			h.SkillID = &v
		}
		id, err := store.CreateHabit(h)
		if err != nil {
			agentFail(jsonOut, err)
		}
		created, _ := store.GetHabit(id)
		agentEmit(jsonOut, created, func() { fmt.Printf("Created Habit #%d: %s\n", created.ID, created.Title) })

	case "check", "log":
		fs := flag.NewFlagSet("habit check", flag.ContinueOnError)
		id := fs.Int64("id", 0, "Habit ID")
		date := fs.String("date", time.Now().Local().Format("2006-01-02"), "YYYY-MM-DD")
		_ = fs.Parse(args)
		if *id == 0 && fs.NArg() > 0 {
			*id, _ = strconv.ParseInt(fs.Arg(0), 10, 64)
		}
		if *id <= 0 {
			agentFail(jsonOut, fmt.Errorf("habit ID is required"))
		}
		toast, err := rpg.AwardHabitCompletion(*id, *date)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, toast, func() { fmt.Printf("Checked Habit #%d (%s) → %s\n", *id, *date, toast.Summary) })

	case "uncheck":
		fs := flag.NewFlagSet("habit uncheck", flag.ContinueOnError)
		id := fs.Int64("id", 0, "Habit ID")
		date := fs.String("date", time.Now().Local().Format("2006-01-02"), "YYYY-MM-DD")
		_ = fs.Parse(args)
		if *id == 0 && fs.NArg() > 0 {
			*id, _ = strconv.ParseInt(fs.Arg(0), 10, 64)
		}
		if *id <= 0 {
			agentFail(jsonOut, fmt.Errorf("habit ID is required"))
		}
		if err := rpg.RevokeHabitCompletion(*id, *date); err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, map[string]any{"unchecked_habit_id": *id, "date": *date}, func() {
			fmt.Printf("Unchecked Habit #%d for %s\n", *id, *date)
		})

	case "delete":
		id := parseIDArg(args, jsonOut)
		if err := store.DeleteHabit(id); err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, map[string]any{"deleted_habit_id": id}, func() { fmt.Printf("Deleted Habit #%d\n", id) })

	default:
		agentFail(jsonOut, fmt.Errorf("unknown habit action %q", action))
	}
}

func handleAgentCharacter(args []string, jsonOut bool, store storage.Storage, rpg *service.RPGService) {
	action := "stats"
	if len(args) > 0 {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "stats", "sheet":
		hud, err := rpg.GetHUD()
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, hud, func() {
			ch := hud.Character
			fmt.Printf("%s — Lv %d %s (Season %d) | %.2f / %.0f MP | HP %d/%d | %d ◈\n",
				ch.CharacterName, ch.Level, hud.Tier.Title, ch.Season, ch.MasteryPoints, domain.MaxMasteryPoints, ch.HP, ch.MaxHP, ch.SovereignTokens)
			for _, a := range hud.Attributes {
				fmt.Printf("  %s %-11s [%s] %6.2f MP (%d XP)\n", a.Icon, a.Code, a.Rank, a.MasteryPoints, a.TotalXP)
				for _, sk := range a.Skills {
					fmt.Printf("      └─ %-38s [%s · Lv %d] %d XP (%.2f MP)\n", sk.Name, sk.Rank, sk.Level, sk.CurrentXP, sk.MasteryPoints)
				}
			}
		})

	case "equip":
		fs := flag.NewFlagSet("character equip", flag.ContinueOnError)
		slot := fs.String("slot", "", "Slot (headgear|outfit|tool|companion|aura|theme)")
		item := fs.String("item", "", "Item key or slot value")
		_ = fs.Parse(args)
		if *slot == "" && fs.NArg() >= 2 {
			*slot = fs.Arg(0)
			*item = fs.Arg(1)
		}
		if err := rpg.EquipCosmetic(*slot, *item); err != nil {
			agentFail(jsonOut, err)
		}
		ch, _ := store.GetCharacterState()
		agentEmit(jsonOut, ch, func() { fmt.Printf("Equipped %s → %s\n", *slot, *item) })

	case "decay":
		rep, err := rpg.EvaluateDailyDecay()
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, rep, func() {
			fmt.Printf("Evaluated decay through %s: -%d HP, -%.2f MP, %d at-risk habits\n",
				rep.EvaluatedThrough, rep.HPLost, rep.MPLost, len(rep.AtRiskHabits))
		})

	case "prestige":
		if err := rpg.PrestigeSeason(); err != nil {
			agentFail(jsonOut, err)
		}
		ch, _ := store.GetCharacterState()
		agentEmit(jsonOut, ch, func() { fmt.Printf("★ Prestiged into Season %d (%d Stars)!\n", ch.Season, ch.PrestigeStars) })

	case "profile":
		sub := "list"
		if len(args) > 0 {
			sub = args[0]
			args = args[1:]
		}
		switch sub {
		case "list":
			profs, err := store.ListRPGProfiles()
			if err != nil {
				agentFail(jsonOut, err)
			}
			agentEmit(jsonOut, profs, func() {
				for _, p := range profs {
					act := " "
					if p.IsActive {
						act = "*"
					}
					fmt.Printf("%s #%d %-24s %s (%.0fh/wk cap)\n", act, p.ID, p.Slug, p.Name, p.WeeklyCapacityHours)
				}
			})
		case "switch", "use":
			if len(args) == 0 {
				agentFail(jsonOut, fmt.Errorf("provide profile slug or ID"))
			}
			var target *domain.RPGProfile
			if id, err := strconv.ParseInt(args[0], 10, 64); err == nil {
				profs, _ := store.ListRPGProfiles()
				for _, p := range profs {
					if p.ID == id {
						target = p
					}
				}
			} else {
				target, _ = store.GetRPGProfileBySlug(args[0])
			}
			if target == nil {
				agentFail(jsonOut, fmt.Errorf("profile %q not found", args[0]))
			}
			if err := store.SetActiveRPGProfile(target.ID); err != nil {
				agentFail(jsonOut, err)
			}
			agentEmit(jsonOut, target, func() { fmt.Printf("Switched active profile to %s (%s)\n", target.Name, target.Slug) })
		case "export":
			fs := flag.NewFlagSet("profile export", flag.ContinueOnError)
			format := fs.String("format", "yaml", "yaml or json")
			outFile := fs.String("out", "", "Optional output file path")
			_ = fs.Parse(args)
			bundle, err := rpg.ExportProfile(0)
			if err != nil {
				agentFail(jsonOut, err)
			}
			var content []byte
			if *format == "json" || jsonOut {
				content, _ = json.MarshalIndent(bundle, "", "  ")
			} else {
				content = []byte(service.FormatProfileYAML(bundle))
			}
			if *outFile != "" {
				if err := os.WriteFile(*outFile, content, 0o644); err != nil {
					agentFail(jsonOut, err)
				}
				agentEmit(jsonOut, map[string]any{"exported_to": *outFile, "slug": bundle.Slug}, func() {
					fmt.Printf("Exported profile %q to %s\n", bundle.Slug, *outFile)
				})
				return
			}
			fmt.Println(string(content))
		case "import":
			fs := flag.NewFlagSet("profile import", flag.ContinueOnError)
			file := fs.String("file", "", "Path to YAML/JSON profile file")
			activate := fs.Bool("activate", true, "Set imported profile active")
			_ = fs.Parse(args)
			if *file == "" && fs.NArg() > 0 {
				*file = fs.Arg(0)
			}
			if *file == "" {
				agentFail(jsonOut, fmt.Errorf("--file is required"))
			}
			raw, err := os.ReadFile(*file)
			if err != nil {
				agentFail(jsonOut, err)
			}
			bundle, err := service.ParseProfileData(raw)
			if err != nil {
				agentFail(jsonOut, err)
			}
			prof, err := rpg.ImportProfile(bundle, *activate)
			if err != nil {
				agentFail(jsonOut, err)
			}
			agentEmit(jsonOut, prof, func() { fmt.Printf("Imported profile %s (%s)\n", prof.Name, prof.Slug) })
		default:
			agentFail(jsonOut, fmt.Errorf("unknown profile subcommand %q (list|switch|export|import)", sub))
		}

	default:
		agentFail(jsonOut, fmt.Errorf("unknown character action %q", action))
	}
}

func handleAgentSanctuary(args []string, jsonOut bool, store storage.Storage, rpg *service.RPGService) {
	action := "status"
	if len(args) > 0 {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "status":
		sanc, err := store.GetSanctuaryState()
		if err != nil {
			agentFail(jsonOut, err)
		}
		ch, _ := store.GetCharacterState()
		inv, _ := store.ListInventory()
		rewards, _ := store.ListCustomRewards()
		payload := map[string]any{
			"sanctuary":        sanc,
			"sovereign_tokens": ch.SovereignTokens,
			"inventory":        inv,
			"custom_rewards":   rewards,
		}
		agentEmit(jsonOut, payload, func() {
			fmt.Printf("Sanctuary: %s (Architecture Tier %d) | Balance: %d ◈ Tokens | Owned Items: %d\n",
				sanc.CitadelName, sanc.ArchitectureTier, ch.SovereignTokens, len(inv))
		})

	case "catalog", "shop":
		cat := domain.SanctuaryCatalog()
		agentEmit(jsonOut, cat, func() {
			for _, it := range cat {
				fmt.Printf("%-20s [%-12s · T%d] %5d ◈  %s\n", it.Key, it.Category, it.RequiredTier, it.CostTokens, it.Name)
			}
		})

	case "buy", "upgrade":
		if len(args) == 0 {
			agentFail(jsonOut, fmt.Errorf("item key required (run `lifeos agent sanctuary catalog`)"))
		}
		itemKey := args[0]
		if action == "upgrade" && !strings.HasPrefix(itemKey, "arch_") {
			sanc, _ := store.GetSanctuaryState()
			if sanc != nil {
				itemKey = fmt.Sprintf("arch_tier_%d", sanc.ArchitectureTier+1)
			}
		}
		toast, err := rpg.BuyCatalogItem(itemKey)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, toast, func() { fmt.Println(toast.Summary) })

	case "rewards":
		rewards, err := store.ListCustomRewards()
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, rewards, func() {
			for _, r := range rewards {
				fmt.Printf("#%d (%d ◈) %s [redeemed %dx]\n", r.ID, r.CostTokens, r.Title, r.RedeemedCount)
			}
		})

	case "add-reward":
		fs := flag.NewFlagSet("sanctuary add-reward", flag.ContinueOnError)
		title := fs.String("title", "", "Reward title")
		desc := fs.String("desc", "", "Description")
		cost := fs.Int64("cost", 100, "Sovereign Token cost")
		_ = fs.Parse(args)
		if *title == "" {
			agentFail(jsonOut, fmt.Errorf("--title is required"))
		}
		id, err := store.CreateCustomReward(&domain.RPGCustomReward{Title: *title, Description: *desc, CostTokens: *cost})
		if err != nil {
			agentFail(jsonOut, err)
		}
		rw, _ := store.GetCustomReward(id)
		agentEmit(jsonOut, rw, func() { fmt.Printf("Added Custom Reward #%d: %s (%d ◈)\n", rw.ID, rw.Title, rw.CostTokens) })

	case "redeem":
		id := parseIDArg(args, jsonOut)
		toast, err := rpg.RedeemCustomReward(id)
		if err != nil {
			agentFail(jsonOut, err)
		}
		agentEmit(jsonOut, toast, func() { fmt.Println(toast.Summary) })

	default:
		agentFail(jsonOut, fmt.Errorf("unknown sanctuary action %q", action))
	}
}

func handleAgentHarness(args []string, jsonOut bool, store storage.Storage) {
	action := "status"
	if len(args) > 0 {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "status":
		h := harness.Resolve("", store)
		home, _ := os.UserHomeDir()
		payload := map[string]any{
			"id":           h.ID(),
			"display_name": h.DisplayName(),
			"available":    h.BinaryAvailable(),
			"tui_command":  h.TUICommand(),
			"skill_path":   h.SkillInstallPath(home),
		}
		agentEmit(jsonOut, payload, func() {
			fmt.Printf("Active Harness: %s (%s) | Installed: %v | TUI: %s\n",
				h.DisplayName(), h.ID(), h.BinaryAvailable(), strings.Join(h.TUICommand(), " "))
		})
	case "list":
		presets := harness.Presets()
		agentEmit(jsonOut, presets, func() {
			for _, p := range presets {
				fmt.Printf("%-10s %s (TUI: %s %s)\n", p.DriverID, p.Name, p.TUIBinary, strings.Join(p.TUIArgs, " "))
			}
		})
	case "set":
		if len(args) == 0 {
			agentFail(jsonOut, fmt.Errorf("usage: lifeos agent harness set <hermes|claude|codex|gemini|opencode|custom>"))
		}
		target := strings.ToLower(strings.TrimSpace(args[0]))
		if err := store.SetSetting("agent_harness", target); err != nil {
			agentFail(jsonOut, err)
		}
		h := harness.Resolve("", store)
		agentEmit(jsonOut, map[string]any{"active_harness": h.ID(), "display_name": h.DisplayName()}, func() {
			fmt.Printf("Set active AI harness to %s (%s)\n", h.DisplayName(), h.ID())
		})
	default:
		agentFail(jsonOut, fmt.Errorf("unknown harness action %q (status|list|set)", action))
	}
}

func attachTagsByName(store storage.Storage, entityType string, entityID int64, rawNames []string) {
	existing, _ := store.ListTags()
	byName := make(map[string]int64)
	for _, t := range existing {
		byName[strings.ToLower(t.Name)] = t.ID
	}
	var ids []int64
	for _, n := range rawNames {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "" {
			continue
		}
		if id, ok := byName[n]; ok {
			ids = append(ids, id)
		} else if newID, err := store.CreateTag(&domain.Tag{Name: n, Color: "blue"}); err == nil {
			byName[n] = newID
			ids = append(ids, newID)
		}
	}
	if len(ids) > 0 {
		_ = store.SetEntityTags(entityType, entityID, ids)
	}
}

func parseIDArg(args []string, jsonOut bool) int64 {
	for i := 0; i < len(args); i++ {
		if args[i] == "--id" && i+1 < len(args) {
			id, err := strconv.ParseInt(args[i+1], 10, 64)
			if err == nil && id > 0 {
				return id
			}
		}
		if id, err := strconv.ParseInt(args[i], 10, 64); err == nil && id > 0 {
			return id
		}
	}
	agentFail(jsonOut, fmt.Errorf("valid numeric ID is required"))
	return 0
}

func agentEmit(jsonOut bool, data any, textFn func()) {
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(data)
		return
	}
	textFn()
}

func agentFail(jsonOut bool, err error) {
	if jsonOut {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"error": err.Error()})
	} else {
		fmt.Fprintf(os.Stderr, "lifeos agent error: %v\n", err)
	}
	os.Exit(1)
}

func printAgentUsage() {
	fmt.Fprintln(os.Stderr, `Usage: lifeos agent <domain> <action> [flags] [--json] [--db <path>]

Domains:
  status                         Character HUD, Mastery/1825, HP, Active Buffs, Sprint & Goal Load
  goal      list|create|update|complete|delete
  project   list|create|update|complete|delete
  sprint    list|create|start|burndown|close|delete
  task      list|create|capture|update|complete|pomodoro|delete
  habit     list|create|check|uncheck|delete
  character stats|equip|decay|prestige|profile (list|switch|export|import)
  sanctuary status|catalog|buy|upgrade|rewards|add-reward|redeem
  harness   status|list|set`)
}
