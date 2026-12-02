package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/raibis/raibis-go/internal/cmdutil"
	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/service"
	"github.com/raibis/raibis-go/internal/storage"
)

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func runMCP(args []string) {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	dbFlag := fs.String("db", cmdutil.DefaultDBPath(), "SQLite database path")
	_ = fs.Parse(args)

	reader := bufio.NewReader(os.Stdin)
	for {
		line, err := reader.ReadBytes('\n')
		if len(strings.TrimSpace(string(line))) > 0 {
			handleMCPLine(*dbFlag, line)
		}
		if err != nil {
			if err == io.EOF {
				return
			}
			return
		}
	}
}

func handleMCPLine(dbPath string, line []byte) {
	var req jsonRPCRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return
	}
	// JSON-RPC notifications have no ID and expect no response
	isNotification := len(req.ID) == 0 || string(req.ID) == "null"

	switch req.Method {
	case "initialize":
		if isNotification {
			return
		}
		writeMCPResult(req.ID, map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities": map[string]any{
				"tools": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    "raibis-lifeos-mcp",
				"version": "4.0.0",
			},
		})

	case "notifications/initialized", "initialized":
		return

	case "ping":
		if !isNotification {
			writeMCPResult(req.ID, map[string]any{})
		}

	case "tools/list":
		writeMCPResult(req.ID, map[string]any{
			"tools": mcpToolCatalog(),
		})

	case "tools/call":
		var callParams struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &callParams); err != nil {
			writeMCPError(req.ID, -32602, "invalid tools/call params: "+err.Error())
			return
		}
		res, toolErr := executeMCPTool(dbPath, callParams.Name, callParams.Arguments)
		if toolErr != nil {
			writeMCPResult(req.ID, map[string]any{
				"isError": true,
				"content": []map[string]any{
					{"type": "text", "text": "Error: " + toolErr.Error()},
				},
			})
			return
		}
		payloadBytes, _ := json.MarshalIndent(res, "", "  ")
		writeMCPResult(req.ID, map[string]any{
			"content": []map[string]any{
				{"type": "text", "text": string(payloadBytes)},
			},
		})

	default:
		if !isNotification {
			writeMCPError(req.ID, -32601, "method not found: "+req.Method)
		}
	}
}

func writeMCPResult(id json.RawMessage, res any) {
	resp := jsonRPCResponse{JSONRPC: "2.0", ID: id, Result: res}
	b, _ := json.Marshal(resp)
	os.Stdout.Write(append(b, '\n'))
}

func writeMCPError(id json.RawMessage, code int, msg string) {
	resp := jsonRPCResponse{JSONRPC: "2.0", ID: id, Error: &jsonRPCError{Code: code, Message: msg}}
	b, _ := json.Marshal(resp)
	os.Stdout.Write(append(b, '\n'))
}

func mcpToolCatalog() []mcpToolDef {
	return []mcpToolDef{
		{
			Name:        "lifeos_get_hud",
			Description: "Returns the complete Raibis LifeGame Character HUD: Level, Mastery Points (/1825), HP (/100), Active Overdrive Buffs, Sovereign Tokens, At-Risk Habits, Active Sprint Burndown, and Weekly Goal-Hour Capacity.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "lifeos_manage_tasks",
			Description: "List, create, quick-capture, update, complete, log Pomodoro on, or delete Tasks & Subtasks with Fibonacci story points.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":       map[string]any{"type": "string", "enum": []string{"list", "create", "capture", "update", "complete", "pomodoro", "delete"}},
					"id":           map[string]any{"type": "integer"},
					"title":        map[string]any{"type": "string"},
					"description":  map[string]any{"type": "string"},
					"capture_text": map[string]any{"type": "string", "description": "Quick capture string e.g. 'Fix auth proxy ~5sp #high @gateway ^active %agentic !2026-12-15'"},
					"story_points": map[string]any{"type": "integer", "description": "Fibonacci points: 1, 2, 3, 5, 8, 13"},
					"priority":     map[string]any{"type": "string", "enum": []string{"low", "medium", "high", "urgent"}},
					"status":       map[string]any{"type": "string", "enum": []string{"backlog", "todo", "in_progress", "review", "done"}},
					"sprint_id":    map[string]any{"type": "integer"},
					"project_id":   map[string]any{"type": "integer"},
					"goal_id":      map[string]any{"type": "integer"},
					"parent_id":    map[string]any{"type": "integer"},
					"due_date":     map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"category":     map[string]any{"type": "string"},
					"mins":         map[string]any{"type": "integer", "description": "Pomodoro minutes (default 25)"},
				},
				"required": []string{"action"},
			},
		},
		{
			Name:        "lifeos_manage_sprints",
			Description: "List, create, start, inspect burndown, or close Sprints (triggers Momentum Overdrive buffs & Relic Rolls).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":       map[string]any{"type": "string", "enum": []string{"list", "create", "start", "burndown", "close", "delete"}},
					"id":           map[string]any{"type": "integer"},
					"title":        map[string]any{"type": "string"},
					"goal":         map[string]any{"type": "string"},
					"project_id":   map[string]any{"type": "integer"},
					"start_date":   map[string]any{"type": "string"},
					"end_date":     map[string]any{"type": "string"},
					"story_points": map[string]any{"type": "integer"},
				},
				"required": []string{"action"},
			},
		},
		{
			Name:        "lifeos_log_habit",
			Description: "List, create, check, uncheck, or delete Daily/Weekly Rituals (Habits) with streak & max-gap tracking.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":          map[string]any{"type": "string", "enum": []string{"list", "create", "check", "uncheck", "delete"}},
					"id":              map[string]any{"type": "integer"},
					"title":           map[string]any{"type": "string"},
					"type":            map[string]any{"type": "string", "enum": []string{"general", "fitness", "meditation"}},
					"cadence_type":    map[string]any{"type": "string", "enum": []string{"daily", "weekly"}},
					"target_per_week": map[string]any{"type": "integer"},
					"max_gap_days":    map[string]any{"type": "integer"},
					"is_deep_session": map[string]any{"type": "boolean"},
					"date":            map[string]any{"type": "string", "description": "YYYY-MM-DD (defaults to today)"},
				},
				"required": []string{"action"},
			},
		},
		{
			Name:        "lifeos_manage_goals",
			Description: "List, create, update, complete, or delete Grand Arcs (Goals) & Projects with Weekly Capacity Hour budgets.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"entity":        map[string]any{"type": "string", "enum": []string{"goal", "project"}, "description": "Defaults to goal"},
					"action":        map[string]any{"type": "string", "enum": []string{"list", "create", "update", "complete", "delete"}},
					"id":            map[string]any{"type": "integer"},
					"goal_id":       map[string]any{"type": "integer"},
					"title":         map[string]any{"type": "string"},
					"description":   map[string]any{"type": "string"},
					"weekly_hours":  map[string]any{"type": "number"},
					"current_value": map[string]any{"type": "number"},
					"target":        map[string]any{"type": "number"},
					"due_date":      map[string]any{"type": "string"},
				},
				"required": []string{"action"},
			},
		},
		{
			Name:        "lifeos_character_sheet",
			Description: "Inspect Character Sheet, Attributes & Sub-Skills, evaluate daily Entropy decay, equip cosmetics/themes, or switch/list stat profiles.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":       map[string]any{"type": "string", "enum": []string{"stats", "equip", "decay", "profiles", "switch_profile", "prestige"}},
					"slot":         map[string]any{"type": "string", "enum": []string{"headgear", "outfit", "tool", "companion", "aura", "theme"}},
					"item":         map[string]any{"type": "string"},
					"profile_slug": map[string]any{"type": "string"},
				},
				"required": []string{"action"},
			},
		},
		{
			Name:        "lifeos_sanctuary_shop",
			Description: "Inspect The Citadel Sanctuary, browse the 45+ item Sovereign Token catalog, buy upgrades/modules/cryo-passes, or manage real-world rewards.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":      map[string]any{"type": "string", "enum": []string{"status", "catalog", "buy", "rewards", "add_reward", "redeem"}},
					"item_key":    map[string]any{"type": "string"},
					"reward_id":   map[string]any{"type": "integer"},
					"title":       map[string]any{"type": "string"},
					"description": map[string]any{"type": "string"},
					"cost_tokens": map[string]any{"type": "integer"},
				},
				"required": []string{"action"},
			},
		},
	}
}

func executeMCPTool(dbPath, name string, args map[string]any) (any, error) {
	store, err := storage.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer store.Close()

	rpg := service.NewRPGService(store)
	taskSvc := service.New(store)
	habitSvc := service.NewHabitService(store)

	str := func(k string) string {
		if v, ok := args[k].(string); ok {
			return v
		}
		return ""
	}
	num := func(k string) float64 {
		switch v := args[k].(type) {
		case float64:
			return v
		case int:
			return float64(v)
		case int64:
			return float64(v)
		}
		return 0
	}
	i64 := func(k string) int64 { return int64(num(k)) }
	boolean := func(k string) bool {
		if v, ok := args[k].(bool); ok {
			return v
		}
		return false
	}

	switch name {
	case "lifeos_get_hud":
		return rpg.GetHUD()

	case "lifeos_manage_tasks":
		act := str("action")
		switch act {
		case "list":
			f := domain.TaskFilter{}
			if sid := i64("sprint_id"); sid > 0 {
				f.SprintID = &sid
			}
			if pid := i64("project_id"); pid > 0 {
				f.ProjectID = &pid
			}
			if gid := i64("goal_id"); gid > 0 {
				f.GoalID = &gid
			}
			if st := str("status"); st != "" {
				s := domain.Status(st)
				f.Status = &s
			}
			return taskSvc.List(f)
		case "capture":
			return taskSvc.QuickCapture(str("capture_text"))
		case "create":
			t := &domain.Task{
				Title:       str("title"),
				Description: str("description"),
				Status:      domain.Status(str("status")),
				Priority:    domain.ParsePriority(str("priority")),
				Category:    str("category"),
			}
			if sp := int(num("story_points")); sp > 0 {
				t.StoryPoints = &sp
			}
			if sid := i64("sprint_id"); sid > 0 {
				t.SprintID = &sid
			}
			if pid := i64("project_id"); pid > 0 {
				t.ProjectID = &pid
			}
			if gid := i64("goal_id"); gid > 0 {
				t.GoalID = &gid
			}
			if par := i64("parent_id"); par > 0 {
				t.ParentTaskID = &par
			}
			if due := str("due_date"); due != "" {
				if dt, err := time.Parse("2006-01-02", due); err == nil {
					t.DueDate = &dt
				}
			}
			return taskSvc.Create(t)
		case "update":
			t, err := taskSvc.Get(i64("id"))
			if err != nil {
				return nil, err
			}
			if v := str("title"); v != "" {
				t.Title = v
			}
			if v := str("description"); v != "" {
				t.Description = v
			}
			if v := str("status"); v != "" {
				t.Status = domain.Status(v)
			}
			if v := str("priority"); v != "" {
				t.Priority = domain.ParsePriority(v)
			}
			if sp := int(num("story_points")); sp > 0 {
				t.StoryPoints = &sp
			}
			if sid := i64("sprint_id"); sid > 0 {
				t.SprintID = &sid
			}
			if err := taskSvc.Update(t); err != nil {
				return nil, err
			}
			return taskSvc.Get(t.ID)
		case "complete":
			t, err := taskSvc.Get(i64("id"))
			if err != nil {
				return nil, err
			}
			t.Status = domain.StatusDone
			if err := store.UpdateTask(t); err != nil {
				return nil, err
			}
			toast, err := rpg.OnTaskCompleted(t)
			return map[string]any{"task": t, "reward": toast}, err
		case "pomodoro":
			var tid *int64
			if id := i64("id"); id > 0 {
				tid = &id
			}
			mins := int(num("mins"))
			if mins <= 0 {
				mins = 25
			}
			return rpg.AwardPomodoro(tid, mins)
		case "delete":
			id := i64("id")
			return map[string]any{"deleted_id": id}, taskSvc.Delete(id)
		default:
			return nil, fmt.Errorf("unknown task action %q", act)
		}

	case "lifeos_manage_sprints":
		act := str("action")
		switch act {
		case "list":
			return store.ListAllSprints()
		case "create":
			sp := &domain.Sprint{
				ProjectID: i64("project_id"),
				Title:     str("title"),
				Goal:      str("goal"),
				Status:    domain.StatusActive,
			}
			now := time.Now().Local()
			sDate := now
			if sd := str("start_date"); sd != "" {
				if dt, err := time.Parse("2006-01-02", sd); err == nil {
					sDate = dt
				}
			}
			eDate := sDate.AddDate(0, 0, 7)
			if ed := str("end_date"); ed != "" {
				if dt, err := time.Parse("2006-01-02", ed); err == nil {
					eDate = dt
				}
			}
			sp.StartDate = &sDate
			sp.EndDate = &eDate
			if pts := int(num("story_points")); pts > 0 {
				sp.StoryPoints = &pts
			}
			id, err := store.CreateSprint(sp)
			if err != nil {
				return nil, err
			}
			return store.GetSprint(id)
		case "start":
			id := i64("id")
			if err := store.UpdateSprintStatus(id, string(domain.StatusActive)); err != nil {
				return nil, err
			}
			return store.GetSprint(id)
		case "burndown":
			return rpg.GetSprintBurndown(i64("id"))
		case "close":
			return rpg.CloseSprint(i64("id"))
		case "delete":
			id := i64("id")
			return map[string]any{"deleted_id": id}, store.DeleteSprint(id)
		default:
			return nil, fmt.Errorf("unknown sprint action %q", act)
		}

	case "lifeos_log_habit":
		act := str("action")
		date := str("date")
		if date == "" {
			date = time.Now().Local().Format("2006-01-02")
		}
		switch act {
		case "list":
			return habitSvc.ListWithStats()
		case "create":
			typ := str("type")
			if typ == "" {
				typ = "general"
			}
			h := &domain.Habit{
				Title:         str("title"),
				Type:          domain.HabitType(typ),
				CadenceType:   str("cadence_type"),
				TargetPerWeek: int(num("target_per_week")),
				MaxGapDays:    int(num("max_gap_days")),
				IsDeepSession: boolean("is_deep_session"),
			}
			id, err := store.CreateHabit(h)
			if err != nil {
				return nil, err
			}
			return store.GetHabit(id)
		case "check":
			return rpg.AwardHabitCompletion(i64("id"), date)
		case "uncheck":
			err := rpg.RevokeHabitCompletion(i64("id"), date)
			return map[string]any{"unchecked_id": i64("id"), "date": date}, err
		case "delete":
			id := i64("id")
			return map[string]any{"deleted_id": id}, store.DeleteHabit(id)
		default:
			return nil, fmt.Errorf("unknown habit action %q", act)
		}

	case "lifeos_manage_goals":
		entity := str("entity")
		if entity == "project" {
			switch str("action") {
			case "list":
				return store.ListProjects("")
			case "create":
				p := &domain.Project{Title: str("title"), Description: str("description"), Status: domain.StatusActive}
				if gid := i64("goal_id"); gid > 0 {
					p.GoalID = &gid
				}
				id, err := store.CreateProject(p)
				if err != nil {
					return nil, err
				}
				return store.GetProject(id)
			case "complete":
				return rpg.CompleteProject(i64("id"))
			case "delete":
				return map[string]any{"deleted_project_id": i64("id")}, store.DeleteProject(i64("id"))
			}
		}
		switch str("action") {
		case "list":
			return store.ListGoals("")
		case "create":
			target := num("target")
			if target <= 0 {
				target = 100
			}
			cur := num("current_value")
			startV := 0.0
			g := &domain.Goal{
				Title:        str("title"),
				Description:  str("description"),
				Status:       domain.StatusActive,
				WeeklyHours:  num("weekly_hours"),
				StartValue:   &startV,
				CurrentValue: &cur,
				Target:       &target,
			}
			if due := str("due_date"); due != "" {
				g.DueDate = &due
			}
			id, err := store.CreateGoal(g)
			if err != nil {
				return nil, err
			}
			return store.GetGoal(id)
		case "update":
			g, err := store.GetGoal(i64("id"))
			if err != nil {
				return nil, err
			}
			if t := str("title"); t != "" {
				g.Title = t
			}
			if _, ok := args["weekly_hours"]; ok {
				g.WeeklyHours = num("weekly_hours")
			}
			if _, ok := args["current_value"]; ok {
				cv := num("current_value")
				g.CurrentValue = &cv
			}
			if err := store.UpdateGoal(g); err != nil {
				return nil, err
			}
			return store.GetGoal(g.ID)
		case "complete":
			return rpg.CompleteGoal(i64("id"))
		case "delete":
			return map[string]any{"deleted_goal_id": i64("id")}, store.DeleteGoal(i64("id"))
		default:
			return nil, fmt.Errorf("unknown goal action")
		}

	case "lifeos_character_sheet":
		switch str("action") {
		case "stats":
			return rpg.GetHUD()
		case "equip":
			if err := rpg.EquipCosmetic(str("slot"), str("item")); err != nil {
				return nil, err
			}
			return store.GetCharacterState()
		case "decay":
			return rpg.EvaluateDailyDecay()
		case "profiles":
			return store.ListRPGProfiles()
		case "switch_profile":
			prof, err := store.GetRPGProfileBySlug(str("profile_slug"))
			if err != nil {
				return nil, err
			}
			if err := store.SetActiveRPGProfile(prof.ID); err != nil {
				return nil, err
			}
			return rpg.GetHUD()
		case "prestige":
			if err := rpg.PrestigeSeason(); err != nil {
				return nil, err
			}
			return store.GetCharacterState()
		default:
			return nil, fmt.Errorf("unknown character action")
		}

	case "lifeos_sanctuary_shop":
		switch str("action") {
		case "status":
			sanc, _ := store.GetSanctuaryState()
			ch, _ := store.GetCharacterState()
			inv, _ := store.ListInventory()
			rws, _ := store.ListCustomRewards()
			return map[string]any{"sanctuary": sanc, "tokens": ch.SovereignTokens, "inventory": inv, "rewards": rws}, nil
		case "catalog":
			return domain.SanctuaryCatalog(), nil
		case "buy":
			return rpg.BuyCatalogItem(str("item_key"))
		case "rewards":
			return store.ListCustomRewards()
		case "add_reward":
			id, err := store.CreateCustomReward(&domain.RPGCustomReward{
				Title:       str("title"),
				Description: str("description"),
				CostTokens:  i64("cost_tokens"),
			})
			if err != nil {
				return nil, err
			}
			return store.GetCustomReward(id)
		case "redeem":
			return rpg.RedeemCustomReward(i64("reward_id"))
		default:
			return nil, fmt.Errorf("unknown sanctuary action")
		}
	}

	return nil, fmt.Errorf("unknown MCP tool %q", name)
}
