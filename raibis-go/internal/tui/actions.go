package tui

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/tui/pixel"
	st "github.com/raibis/raibis-go/internal/tui/styles"
)

type editorFinishedMsg struct{ err error }

func openInExternalEditor(filePath string) tea.Cmd {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}
	c := exec.Command(editor, filePath)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return editorFinishedMsg{err: err}
	})
}

func (a *App) selectedTask() *domain.Task {
	switch a.currentTab {
	case tabDeck:
		tasks := a.deckTasks()
		if a.deckTaskIdx >= 0 && a.deckTaskIdx < len(tasks) {
			return tasks[a.deckTaskIdx]
		}
	case tabQuests:
		if a.questKanbanMode {
			cards := a.kanbanTasksForCol(a.kanbanCol)
			r := a.kanbanRow[a.kanbanCol]
			if r >= 0 && r < len(cards) {
				return cards[r]
			}
		} else {
			rows := a.flatQuestTree()
			if a.questIdx >= 0 && a.questIdx < len(rows) {
				return rows[a.questIdx].Task
			}
		}
	case tabSprints:
		if len(a.sprints) > 0 && a.sprintPane == 1 {
			sel := a.sprints[a.sprintIdx]
			var sTasks []*domain.Task
			for _, t := range a.allTasks {
				if t.SprintID != nil && *t.SprintID == sel.ID {
					sTasks = append(sTasks, t)
				}
			}
			if a.sprintTaskIdx >= 0 && a.sprintTaskIdx < len(sTasks) {
				return sTasks[a.sprintTaskIdx]
			}
		}
	}
	return nil
}

func (a *App) toggleTaskDone(t *domain.Task) tea.Cmd {
	if t == nil {
		return nil
	}
	if t.Status == domain.StatusDone {
		t.Status = domain.StatusTodo
		_ = a.svc.Update(t)
		a.showToast("Quest reopened: " + t.Title)
		return a.reloadAllCmd()
	}
	t.Status = domain.StatusDone
	_ = a.store.UpdateTask(t)
	toast, err := a.rpg.OnTaskCompleted(t)
	if err == nil && toast != nil {
		a.showToast("⚔ " + toast.Summary)
	}
	return a.reloadAllCmd()
}

func (a *App) toggleHabitToday(hb *domain.Habit) tea.Cmd {
	if hb == nil {
		return nil
	}
	today := time.Now().Local().Format("2006-01-02")
	if hb.DoneToday {
		_ = a.rpg.RevokeHabitCompletion(hb.ID, today)
		a.showToast("Unchecked ritual: " + hb.Title)
		return a.reloadAllCmd()
	}
	toast, err := a.rpg.AwardHabitCompletion(hb.ID, today)
	if err == nil && toast != nil {
		a.showToast("🕯 " + toast.Summary)
	}
	return a.reloadAllCmd()
}

func (a *App) togglePomodoro(t *domain.Task) {
	if a.pomoRunning {
		a.pomoRunning = false
		a.showToast("🍅 Pomodoro paused")
		return
	}
	if a.pomoSecondsLeft <= 0 || (t != nil && (a.pomoTaskID == nil || *a.pomoTaskID != t.ID)) {
		a.pomoSecondsLeft = 25 * 60
		if t != nil {
			id := t.ID
			a.pomoTaskID = &id
			a.pomoTaskTitle = t.Title
		} else {
			a.pomoTaskID = nil
			a.pomoTaskTitle = "Deep Focus Session"
		}
	}
	a.pomoRunning = true
	a.showToast("🍅 Focus Timer Engaged: " + a.pomoTaskTitle)
}

// ── Per-Tab Key Handling ──────────────────────────────────────────────────────

func (a *App) handleTabKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	switch a.currentTab {
	case tabDeck:
		switch k {
		case "h", "left":
			a.deckPane = 0
		case "l", "right":
			a.deckPane = 1
		case "j", "down":
			if a.deckPane == 0 {
				a.deckTaskIdx = minIntVal(maxIntVal(0, len(a.deckTasks())-1), a.deckTaskIdx+1)
			} else {
				a.deckHabitIdx = minIntVal(maxIntVal(0, len(a.habits)-1), a.deckHabitIdx+1)
			}
		case "k", "up":
			if a.deckPane == 0 {
				a.deckTaskIdx = maxIntVal(0, a.deckTaskIdx-1)
			} else {
				a.deckHabitIdx = maxIntVal(0, a.deckHabitIdx-1)
			}
		case "x", "enter":
			if a.deckPane == 0 {
				return a, a.toggleTaskDone(a.selectedTask())
			}
			if len(a.habits) > 0 && a.deckHabitIdx < len(a.habits) {
				return a, a.toggleHabitToday(a.habits[a.deckHabitIdx])
			}
		case "p":
			a.togglePomodoro(a.selectedTask())
		}

	case tabQuests:
		switch k {
		case "v":
			a.questKanbanMode = !a.questKanbanMode
		case "s":
			a.questSprintOnly = !a.questSprintOnly
		case "f":
			a.questProjectIdx = (a.questProjectIdx + 1) % (len(a.projects) + 1)
		case "j", "down":
			if a.questKanbanMode {
				cards := a.kanbanTasksForCol(a.kanbanCol)
				a.kanbanRow[a.kanbanCol] = minIntVal(maxIntVal(0, len(cards)-1), a.kanbanRow[a.kanbanCol]+1)
			} else {
				a.questIdx = minIntVal(maxIntVal(0, len(a.flatQuestTree())-1), a.questIdx+1)
			}
		case "k", "up":
			if a.questKanbanMode {
				a.kanbanRow[a.kanbanCol] = maxIntVal(0, a.kanbanRow[a.kanbanCol]-1)
			} else {
				a.questIdx = maxIntVal(0, a.questIdx-1)
			}
		case "h", "left":
			if a.questKanbanMode {
				a.kanbanCol = maxIntVal(0, a.kanbanCol-1)
			}
		case "l", "right":
			if a.questKanbanMode {
				a.kanbanCol = minIntVal(4, a.kanbanCol+1)
			}
		case "<", ",", "H":
			if t := a.selectedTask(); t != nil {
				return a, a.shiftTaskStatus(t, -1)
			}
		case ">", ".", "L":
			if t := a.selectedTask(); t != nil {
				return a, a.shiftTaskStatus(t, +1)
			}
		case "[":
			if t := a.selectedTask(); t != nil {
				cur := 1
				if t.StoryPoints != nil {
					cur = *t.StoryPoints
				}
				nv := nextFibonacci(cur, -1)
				t.StoryPoints = &nv
				_ = a.svc.Update(t)
				a.showToast(fmt.Sprintf("Sized %q → %d SP", st.Truncate(t.Title, 24), nv))
				return a, a.reloadAllCmd()
			}
		case "]":
			if t := a.selectedTask(); t != nil {
				cur := 1
				if t.StoryPoints != nil {
					cur = *t.StoryPoints
				}
				nv := nextFibonacci(cur, +1)
				t.StoryPoints = &nv
				_ = a.svc.Update(t)
				a.showToast(fmt.Sprintf("Sized %q → %d SP", st.Truncate(t.Title, 24), nv))
				return a, a.reloadAllCmd()
			}
		case "x":
			return a, a.toggleTaskDone(a.selectedTask())
		case "p":
			a.togglePomodoro(a.selectedTask())
		case "n":
			a.openTaskForm(nil, 0)
		case "N":
			if t := a.selectedTask(); t != nil {
				a.openTaskForm(nil, t.ID)
			}
		case "e":
			if t := a.selectedTask(); t != nil {
				a.openTaskForm(t, 0)
			}
		case "E":
			if t := a.selectedTask(); t != nil && a.vlt != nil {
				fp := a.vlt.EntityFilePath("task", t.ID)
				if content, _ := a.vlt.ReadFile(fp); content == "" {
					_ = a.vlt.WriteEntityMD("task", t.ID, map[string]any{"id": t.ID, "title": t.Title, "status": string(t.Status)}, t.Description)
				}
				return a, openInExternalEditor(fp)
			}
		case "c":
			if t := a.selectedTask(); t != nil {
				a.form = OpenFormModal("comment_task", "Add Comment to Quest #"+strconv.FormatInt(t.ID, 10), t.ID, 0, []FormField{
					{Key: "body", Label: "Comment", Placeholder: "Implementation notes or progress log...", Multiline: true},
				}, a.width)
			}
		case "d":
			if t := a.selectedTask(); t != nil {
				_ = a.svc.Delete(t.ID)
				a.showToast("Deleted Quest #" + strconv.FormatInt(t.ID, 10))
				return a, a.reloadAllCmd()
			}
		}

	case tabSprints:
		switch k {
		case "h", "left":
			a.sprintPane = 0
		case "l", "right":
			a.sprintPane = 1
		case "j", "down":
			if a.sprintPane == 0 {
				a.sprintIdx = minIntVal(maxIntVal(0, len(a.sprints)-1), a.sprintIdx+1)
			} else {
				a.sprintTaskIdx++
			}
		case "k", "up":
			if a.sprintPane == 0 {
				a.sprintIdx = maxIntVal(0, a.sprintIdx-1)
			} else {
				a.sprintTaskIdx = maxIntVal(0, a.sprintTaskIdx-1)
			}
		case "n":
			a.openSprintForm(nil)
		case "e":
			if len(a.sprints) > 0 {
				a.openSprintForm(a.sprints[a.sprintIdx])
			}
		case "a":
			if len(a.sprints) > 0 {
				sp := a.sprints[a.sprintIdx]
				_ = a.store.UpdateSprintStatus(sp.ID, string(domain.StatusActive))
				a.showToast("Activated Sprint: " + sp.Title)
				return a, a.reloadAllCmd()
			}
		case "+":
			if len(a.sprints) > 0 {
				sp := a.sprints[a.sprintIdx]
				for _, t := range a.allTasks {
					if t.SprintID == nil && t.Status != domain.StatusDone {
						id := sp.ID
						t.SprintID = &id
						_ = a.svc.Update(t)
						a.showToast(fmt.Sprintf("Assigned %q → %s", st.Truncate(t.Title, 22), sp.Title))
						return a, a.reloadAllCmd()
					}
				}
				a.showToast("No unassigned backlog tasks found")
			}
		case "x":
			if a.sprintPane == 1 {
				return a, a.toggleTaskDone(a.selectedTask())
			}
		case "C":
			if len(a.sprints) > 0 {
				sp := a.sprints[a.sprintIdx]
				res, err := a.rpg.CloseSprint(sp.ID)
				if err != nil {
					a.showToast("Error closing sprint: " + err.Error())
				} else {
					a.sprintClearRes = res
					return a, a.reloadAllCmd()
				}
			}
		case "d":
			if len(a.sprints) > 0 && a.sprintPane == 0 {
				sp := a.sprints[a.sprintIdx]
				_ = a.store.DeleteSprint(sp.ID)
				a.showToast("Deleted Sprint: " + sp.Title)
				return a, a.reloadAllCmd()
			}
		}

	case tabCampaigns:
		switch k {
		case "h", "left":
			a.campaignPane = 0
		case "l", "right":
			a.campaignPane = 1
		case "j", "down":
			if a.campaignPane == 0 {
				a.projectIdx = minIntVal(maxIntVal(0, len(a.projects)-1), a.projectIdx+1)
			} else {
				a.goalIdx = minIntVal(maxIntVal(0, len(a.goals)-1), a.goalIdx+1)
			}
		case "k", "up":
			if a.campaignPane == 0 {
				a.projectIdx = maxIntVal(0, a.projectIdx-1)
			} else {
				a.goalIdx = maxIntVal(0, a.goalIdx-1)
			}
		case "n":
			if a.campaignPane == 0 {
				a.openProjectForm(nil)
			} else {
				a.openGoalForm(nil)
			}
		case "e":
			if a.campaignPane == 0 && len(a.projects) > 0 {
				a.openProjectForm(a.projects[a.projectIdx])
			} else if a.campaignPane == 1 && len(a.goals) > 0 {
				a.openGoalForm(a.goals[a.goalIdx])
			}
		case "+", "=":
			if a.campaignPane == 1 && len(a.goals) > 0 {
				g := a.goals[a.goalIdx]
				cur := 0.0
				if g.CurrentValue != nil {
					cur = *g.CurrentValue
				}
				step := 5.0
				if g.Target != nil && *g.Target <= 20 {
					step = 1.0
				}
				nv := cur + step
				g.CurrentValue = &nv
				_ = a.store.UpdateGoal(g)
				return a, a.reloadAllCmd()
			}
		case "-":
			if a.campaignPane == 1 && len(a.goals) > 0 {
				g := a.goals[a.goalIdx]
				cur := 0.0
				if g.CurrentValue != nil {
					cur = *g.CurrentValue
				}
				nv := cur - 5.0
				if nv < 0 {
					nv = 0
				}
				g.CurrentValue = &nv
				_ = a.store.UpdateGoal(g)
				return a, a.reloadAllCmd()
			}
		case "C":
			if a.campaignPane == 0 && len(a.projects) > 0 {
				toast, err := a.rpg.CompleteProject(a.projects[a.projectIdx].ID)
				if err == nil && toast != nil {
					a.showToast(toast.Summary)
				}
				return a, a.reloadAllCmd()
			} else if a.campaignPane == 1 && len(a.goals) > 0 {
				toast, err := a.rpg.CompleteGoal(a.goals[a.goalIdx].ID)
				if err == nil && toast != nil {
					a.showToast(toast.Summary)
				}
				return a, a.reloadAllCmd()
			}
		case "d":
			if a.campaignPane == 0 && len(a.projects) > 0 {
				_ = a.store.DeleteProject(a.projects[a.projectIdx].ID)
				a.showToast("Deleted Project")
				return a, a.reloadAllCmd()
			} else if a.campaignPane == 1 && len(a.goals) > 0 {
				_ = a.store.DeleteGoal(a.goals[a.goalIdx].ID)
				a.showToast("Deleted Goal")
				return a, a.reloadAllCmd()
			}
		}

	case tabRituals:
		switch k {
		case "j", "down":
			a.habitIdx = minIntVal(maxIntVal(0, len(a.habits)-1), a.habitIdx+1)
		case "k", "up":
			a.habitIdx = maxIntVal(0, a.habitIdx-1)
		case "x", "enter":
			if len(a.habits) > 0 {
				return a, a.toggleHabitToday(a.habits[a.habitIdx])
			}
		case "n":
			a.openHabitForm(nil)
		case "e":
			if len(a.habits) > 0 {
				a.openHabitForm(a.habits[a.habitIdx])
			}
		case "d":
			if len(a.habits) > 0 {
				_ = a.store.DeleteHabit(a.habits[a.habitIdx].ID)
				a.showToast("Deleted Ritual")
				return a, a.reloadAllCmd()
			}
		}

	case tabCharacter:
		toggleMode := func(target int) {
			if a.charSubMode == target {
				a.charSubMode = 0
			} else {
				a.charSubMode = target
			}
		}
		switch k {
		case "c":
			toggleMode(1)
		case "w":
			toggleMode(2)
		case "v":
			toggleMode(3)
		case "S":
			toggleMode(4)
		case "P":
			toggleMode(5)
		case "r":
			return a, a.randomizeCharacterAvatar()
		case "[":
			a.charSubMode = (a.charSubMode + charSubModeCount - 1) % charSubModeCount
		case "]":
			a.charSubMode = (a.charSubMode + 1) % charSubModeCount
		case "j", "down":
			switch a.charSubMode {
			case 0, 4:
				if a.hud != nil {
					a.charAttrIdx = minIntVal(maxIntVal(0, len(a.hud.Attributes)-1), a.charAttrIdx+1)
				}
			case 1:
				a.creatorRowIdx = (a.creatorRowIdx + 1) % 11
			case 2:
				a.wardrobeSlotIdx = (a.wardrobeSlotIdx + 1) % len(wardrobeSlots)
			case 5:
				profs, _ := a.store.ListRPGProfiles()
				a.profileIdx = minIntVal(maxIntVal(0, len(profs)-1), a.profileIdx+1)
			}
		case "k", "up":
			switch a.charSubMode {
			case 0, 4:
				a.charAttrIdx = maxIntVal(0, a.charAttrIdx-1)
			case 1:
				a.creatorRowIdx = (a.creatorRowIdx + 10) % 11
			case 2:
				a.wardrobeSlotIdx = (a.wardrobeSlotIdx - 1 + len(wardrobeSlots)) % len(wardrobeSlots)
			case 5:
				a.profileIdx = maxIntVal(0, a.profileIdx-1)
			}
		case "enter", "l", "right":
			switch a.charSubMode {
			case 0:
				if k == "enter" && a.hud != nil && len(a.hud.Attributes) > 0 {
					id := a.hud.Attributes[a.charAttrIdx].ID
					a.expandedAttrs[id] = !a.expandedAttrs[id]
				}
			case 1:
				if a.creatorRowIdx == 0 && k == "enter" && a.hud != nil && a.hud.Character != nil {
					a.form = OpenFormModal("char_rename", "Rename Operator Callsign", 0, 0, []FormField{
						{Key: "name", Label: "Callsign", Value: a.hud.Character.CharacterName},
					}, a.width)
					return a, nil
				}
				return a, a.cycleCreatorTrait(+1)
			case 2:
				return a, a.cycleWardrobeItem(+1)
			case 5:
				if k == "enter" {
					profs, _ := a.store.ListRPGProfiles()
					if a.profileIdx < len(profs) {
						_ = a.store.SetActiveRPGProfile(profs[a.profileIdx].ID)
						a.showToast("Switched Profile → " + profs[a.profileIdx].Name)
						return a, a.reloadAllCmd()
					}
				}
			}
		case "h", "left":
			switch a.charSubMode {
			case 1:
				return a, a.cycleCreatorTrait(-1)
			case 2:
				return a, a.cycleWardrobeItem(-1)
			}
		case "a":
			if a.charSubMode == 4 && a.hud != nil {
				a.form = OpenFormModal("rpg_attr_new", "Add Custom Core Attribute", 0, a.hud.Profile.ID, []FormField{
					{Key: "code", Label: "Short Code", Placeholder: "MUSIC"},
					{Key: "name", Label: "Display Name", Placeholder: "Music & Composition"},
					{Key: "icon", Label: "Emoji Icon", Value: "🎵"},
					{Key: "color", Label: "Hex Color", Value: "#29adff"},
					{Key: "description", Label: "Description", Placeholder: "Theory, ear training, performance"},
				}, a.width)
			}
		case "e":
			if a.charSubMode == 4 && a.hud != nil && len(a.hud.Attributes) > 0 {
				at := a.hud.Attributes[a.charAttrIdx]
				a.form = OpenFormModal("rpg_attr_edit", "Edit Attribute "+at.Code, at.ID, a.hud.Profile.ID, []FormField{
					{Key: "code", Label: "Short Code", Value: at.Code},
					{Key: "name", Label: "Display Name", Value: at.Name},
					{Key: "icon", Label: "Emoji Icon", Value: at.Icon},
					{Key: "color", Label: "Hex Color", Value: at.Color},
					{Key: "description", Label: "Description", Value: at.Description},
				}, a.width)
			}
		case "s":
			if a.charSubMode == 4 && a.hud != nil && len(a.hud.Attributes) > 0 {
				at := a.hud.Attributes[a.charAttrIdx]
				a.form = OpenFormModal("rpg_skill_new", "Add Sub-Skill under "+at.Code, 0, at.ID, []FormField{
					{Key: "code", Label: "Skill Slug", Placeholder: "jazz_improv"},
					{Key: "name", Label: "Sub-Skill Name", Placeholder: "Jazz Improvisation"},
					{Key: "description", Label: "Description", Placeholder: "Voicings & sight-reading"},
				}, a.width)
			}
		case "m":
			if a.charSubMode == 4 && a.hud != nil {
				a.form = OpenFormModal("rpg_link_new", "Map Category/Tag/Habit → Sub-Skill Weight", 0, a.hud.Profile.ID, []FormField{
					{Key: "entity_type", Label: "Entity Type (tag|category|habit|project|goal)", Value: "tag"},
					{Key: "entity_ref", Label: "Tag/Category Name or Entity ID", Placeholder: "climbing"},
					{Key: "skill_id", Label: "Target Sub-Skill ID (shown in Stat Editor)", Placeholder: "10"},
					{Key: "weight_pct", Label: "Percentage Weight (1–100)", Value: "70"},
				}, a.width)
			}
		case "n":
			if a.charSubMode == 5 {
				a.form = OpenFormModal("rpg_profile_new", "Create New LifeGame Profile", 0, 0, []FormField{
					{Key: "slug", Label: "Slug", Placeholder: "creative_polymath"},
					{Key: "name", Label: "Profile Name", Placeholder: "Creative Polymath"},
					{Key: "weekly_hours", Label: "Sustainable Side-Goal Hours/Wk", Value: "18"},
					{Key: "description", Label: "Description", Placeholder: "Custom multi-domain stat tree"},
				}, a.width)
			}
		case "G":
			if err := a.rpg.PrestigeSeason(); err != nil {
				a.showToast(err.Error())
			} else {
				a.showToast("★ ASCENDED TO NEW FIVE-YEAR PRESTIGE SEASON!")
				return a, a.reloadAllCmd()
			}
		}

	case tabSanctuary:
		switch k {
		case "v":
			a.sancShowShop = !a.sancShowShop
		case "h", "left", "[":
			a.sancSubTab = (a.sancSubTab + 3) % 4
		case "l", "right", "]":
			a.sancSubTab = (a.sancSubTab + 1) % 4
		case "j", "down":
			switch a.sancSubTab {
			case 0:
				a.shopIdx = minIntVal(maxIntVal(0, len(a.shopItems(false))-1), a.shopIdx+1)
			case 2:
				rws, _ := a.store.ListCustomRewards()
				a.rewardIdx = minIntVal(maxIntVal(0, len(rws)-1), a.rewardIdx+1)
			case 3:
				a.themeIdx = minIntVal(maxIntVal(0, len(a.shopItems(true))-1), a.themeIdx+1)
			}
		case "k", "up":
			switch a.sancSubTab {
			case 0:
				a.shopIdx = maxIntVal(0, a.shopIdx-1)
			case 2:
				a.rewardIdx = maxIntVal(0, a.rewardIdx-1)
			case 3:
				a.themeIdx = maxIntVal(0, a.themeIdx-1)
			}
		case "b", "enter":
			if a.preview {
				a.showToast("Preview mode: purchases are disabled. Press D to exit.")
				return a, nil
			}
			switch a.sancSubTab {
			case 0:
				items := a.shopItems(false)
				if a.shopIdx < len(items) {
					it := items[a.shopIdx]
					toast, err := a.rpg.BuyCatalogItem(it.Key)
					if err != nil {
						// If already owned cosmetic, equip it!
						if eqErr := a.rpg.EquipCosmetic(it.Category, it.Key); eqErr == nil {
							a.showToast("Equipped " + it.Name)
							return a, a.reloadAllCmd()
						}
						a.showToast(err.Error())
					} else if toast != nil {
						a.showToast("🏛 " + toast.Summary)
						return a, a.reloadAllCmd()
					}
				}
			case 2:
				rws, _ := a.store.ListCustomRewards()
				if a.rewardIdx < len(rws) {
					toast, err := a.rpg.RedeemCustomReward(rws[a.rewardIdx].ID)
					if err != nil {
						a.showToast(err.Error())
					} else {
						a.showToast("🎁 " + toast.Summary)
						return a, a.reloadAllCmd()
					}
				}
			case 3:
				themes := a.shopItems(true)
				if a.themeIdx < len(themes) {
					th := themes[a.themeIdx]
					if err := a.rpg.EquipCosmetic("theme", th.Key); err == nil {
						a.applySavedTheme(th.SlotValue)
						a.showToast("🎨 Equipped Theme: " + th.Name)
						return a, a.reloadAllCmd()
					}
					toast, err := a.rpg.BuyCatalogItem(th.Key)
					if err != nil {
						a.showToast(err.Error())
					} else {
						a.applySavedTheme(th.SlotValue)
						a.showToast("🎨 " + toast.Summary)
						return a, a.reloadAllCmd()
					}
				}
			}
		case "n":
			a.sancSubTab = 2
			a.form = OpenFormModal("reward_new", "Add Real-World Sovereign Token Reward", 0, 0, []FormField{
				{Key: "title", Label: "Reward Title", Placeholder: "New Climbing Shoes"},
				{Key: "cost", Label: "Token Cost (◈)", Value: "500"},
				{Key: "description", Label: "Notes", Placeholder: "Earned after clearing campaign"},
			}, a.width)
		case "d":
			if a.sancSubTab == 2 {
				rws, _ := a.store.ListCustomRewards()
				if a.rewardIdx < len(rws) {
					_ = a.store.DeleteCustomReward(rws[a.rewardIdx].ID)
					a.showToast("Removed Custom Reward")
					return a, a.reloadAllCmd()
				}
			}
		}

	case tabHarness:
		switch k {
		case "h", "left", "[":
			a.harnessSubTab = (a.harnessSubTab + 4) % 5
			a.harnessIdx = 0
		case "l", "right", "]":
			a.harnessSubTab = (a.harnessSubTab + 1) % 5
			a.harnessIdx = 0
		case "j", "down":
			a.harnessIdx++
		case "k", "up":
			a.harnessIdx = maxIntVal(0, a.harnessIdx-1)
		case "<", ",":
			if a.harnessSubTab == 4 {
				a.customTypeIdx = maxIntVal(0, a.customTypeIdx-1)
			}
		case ">", ".":
			if a.harnessSubTab == 4 {
				a.customTypeIdx++
			}
		case "n":
			a.openHarnessCreateForm()
		case "T":
			if a.harnessSubTab == 4 {
				a.form = OpenFormModal("custom_type_new", "Create Custom Entity Schema", 0, 0, []FormField{
					{Key: "name", Label: "Slug", Placeholder: "certification"},
					{Key: "display_name", Label: "Display Name", Placeholder: "Certification"},
					{Key: "icon", Label: "Emoji Icon", Value: "📜"},
				}, a.width)
			}
		case "e":
			a.openHarnessEditForm()
		case "E":
			if a.harnessSubTab == 0 && a.vlt != nil {
				notes, _ := a.store.ListNotes(nil, nil, nil)
				if a.harnessIdx < len(notes) {
					n := notes[a.harnessIdx]
					fp := ""
					if n.FilePath != nil {
						fp = *n.FilePath
					} else {
						fp = a.vlt.NoteFilePath(n.Title)
						n.FilePath = &fp
						_ = a.store.UpdateNote(n)
						_ = a.vlt.WriteFile(fp, "# "+n.Title+"\n\n"+n.Body)
					}
					return a, openInExternalEditor(fp)
				}
			}
		case "x", "enter":
			if a.harnessSubTab == 2 {
				wsList, _ := a.store.ListWorkspaces()
				if a.harnessIdx == 0 {
					a.activeWorkspaceID = nil
					a.showToast("Workspace Filter: All Workspaces")
				} else if a.harnessIdx-1 < len(wsList) {
					id := wsList[a.harnessIdx-1].ID
					a.activeWorkspaceID = &id
					a.showToast("Workspace Filter: " + wsList[a.harnessIdx-1].Name)
				}
			} else if a.harnessSubTab == 3 && k == "x" {
				autos, _ := a.store.ListAutomations("")
				if a.harnessIdx < len(autos) {
					au := autos[a.harnessIdx]
					au.Enabled = !au.Enabled
					_ = a.store.UpdateAutomation(au)
					a.showToast("Toggled Automation: " + au.Name)
				}
			}
		case "d":
			a.deleteHarnessSelected()
			return a, a.reloadAllCmd()
		}
	}

	return a, nil
}

func (a *App) shiftTaskStatus(t *domain.Task, delta int) tea.Cmd {
	order := []domain.Status{domain.StatusBacklog, domain.StatusTodo, domain.StatusInProgress, domain.StatusReview, domain.StatusDone}
	idx := 1
	for i, s := range order {
		if t.Status == s {
			idx = i
			break
		}
	}
	next := idx + delta
	if next < 0 {
		next = 0
	}
	if next >= len(order) {
		next = len(order) - 1
	}
	if order[next] == domain.StatusDone {
		return a.toggleTaskDone(t)
	}
	t.Status = order[next]
	_ = a.svc.Update(t)
	a.showToast(fmt.Sprintf("Moved %q → %s", st.Truncate(t.Title, 22), t.Status))
	return a.reloadAllCmd()
}

func (a *App) cycleWardrobeItem(dir int) tea.Cmd {
	sl := wardrobeSlots[a.wardrobeSlotIdx].Slot
	inv, _ := a.store.ListInventory()
	owned := make(map[string]bool)
	for _, it := range inv {
		if it.Quantity > 0 {
			owned[it.ItemKey] = true
		}
	}
	var choices []domain.CatalogItem
	for _, cat := range domain.SanctuaryCatalog() {
		if cat.Category == sl && (a.preview || cat.CostTokens == 0 || owned[cat.Key]) {
			choices = append(choices, cat)
		}
	}
	if len(choices) == 0 || a.hud == nil {
		return nil
	}
	ch := a.previewCharacter(a.hud.Character)
	curVal := map[string]string{
		"headgear": ch.EquippedHeadgear, "outfit": ch.EquippedOutfit,
		"tool": ch.EquippedTool, "companion": ch.EquippedCompanion,
		"aura": ch.EquippedAura, "theme": ch.ActiveTheme,
	}[sl]
	curIdx := 0
	for i, c := range choices {
		if c.SlotValue == curVal {
			curIdx = i
			break
		}
	}
	next := choices[(curIdx+dir+len(choices))%len(choices)]
	if a.preview {
		if a.previewGear == nil {
			a.previewGear = make(map[string]string)
		}
		a.previewGear[sl] = next.SlotValue
		a.showToast("Previewing " + next.Name)
		return nil
	}
	if err := a.rpg.EquipCosmetic(sl, next.Key); err == nil {
		if sl == "theme" {
			a.applySavedTheme(next.SlotValue)
		}
		a.showToast("Equipped " + next.Name)
	}
	return a.reloadAllCmd()
}

// ── Form Openers & Submission Router ──────────────────────────────────────────

func (a *App) openTaskForm(existing *domain.Task, parentID int64) {
	titleLabel := "Create New Quest"
	var eid int64
	fTitle, fSP, fPrio, fStatus, fDue, fFocus, fRecur, fPomo, fSprint, fProj, fDesc := "", "3", "medium", "todo", "", "", "", "2", "", "", ""
	if parentID > 0 {
		titleLabel = fmt.Sprintf("Create Subtask under #%d", parentID)
		fSP = "1"
	}
	if existing != nil {
		titleLabel = fmt.Sprintf("Edit Quest #%d", existing.ID)
		eid = existing.ID
		fTitle = existing.Title
		if existing.StoryPoints != nil {
			fSP = strconv.Itoa(*existing.StoryPoints)
		}
		fPrio = string(existing.Priority)
		fStatus = string(existing.Status)
		fDue = formatDatePtr(existing.DueDate)
		if existing.FocusBlock != nil {
			fFocus = *existing.FocusBlock
		}
		if existing.RecurInterval != nil && *existing.RecurInterval > 0 {
			fRecur = fmt.Sprintf("%d %s", *existing.RecurInterval, existing.RecurUnit)
		}
		if existing.PomodorosPlanned != nil {
			fPomo = strconv.Itoa(*existing.PomodorosPlanned)
		}
		if existing.SprintID != nil {
			fSprint = strconv.FormatInt(*existing.SprintID, 10)
		}
		if existing.ProjectID != nil {
			fProj = strconv.FormatInt(*existing.ProjectID, 10)
		}
		fDesc = existing.Description
	}
	a.form = OpenFormModal("task", titleLabel, eid, parentID, []FormField{
		{Key: "title", Label: "Quest Title", Value: fTitle, Placeholder: "Implement OAuth 2.1 guardrails"},
		{Key: "story_points", Label: "Fibonacci Story Points (1,2,3,5,8,13)", Value: fSP},
		{Key: "priority", Label: "Priority (low|medium|high|urgent)", Value: fPrio},
		{Key: "status", Label: "Status (backlog|todo|in_progress|review|done)", Value: fStatus},
		{Key: "due_date", Label: "Due Date (YYYY-MM-DD)", Value: fDue},
		{Key: "focus_block", Label: "Focus Block Date (YYYY-MM-DD)", Value: fFocus},
		{Key: "recur", Label: "Recurring (e.g. '1 week' or '2 day')", Value: fRecur},
		{Key: "pomodoros", Label: "Planned Pomodoros", Value: fPomo},
		{Key: "sprint_id", Label: "Sprint ID (optional)", Value: fSprint},
		{Key: "project_id", Label: "Project ID (optional)", Value: fProj},
		{Key: "description", Label: "Markdown Notes / Acceptance Criteria", Value: fDesc, Multiline: true},
	}, a.width)
}

func (a *App) openSprintForm(ex *domain.Sprint) {
	now := time.Now().Local()
	fTitle, fGoal, fStart, fEnd, fSP, fProj := "", "", now.Format("2006-01-02"), now.AddDate(0, 0, 7).Format("2006-01-02"), "13", "0"
	var eid int64
	lbl := "Plan New Campaign Sprint"
	if ex != nil {
		eid = ex.ID
		lbl = "Edit Sprint #" + strconv.FormatInt(ex.ID, 10)
		fTitle = ex.Title
		fGoal = ex.Goal
		fStart = formatDatePtr(ex.StartDate)
		fEnd = formatDatePtr(ex.EndDate)
		if ex.StoryPoints != nil {
			fSP = strconv.Itoa(*ex.StoryPoints)
		}
		fProj = strconv.FormatInt(ex.ProjectID, 10)
	}
	a.form = OpenFormModal("sprint", lbl, eid, 0, []FormField{
		{Key: "title", Label: "Sprint Title", Value: fTitle, Placeholder: "Sprint 14: Agent Trace Linter"},
		{Key: "goal", Label: "Sprint Objective", Value: fGoal, Placeholder: "Ship v1 CLI + 90% test coverage"},
		{Key: "start_date", Label: "Start Date (YYYY-MM-DD)", Value: fStart},
		{Key: "end_date", Label: "End Date (YYYY-MM-DD, >=5 days for Overdrive)", Value: fEnd},
		{Key: "story_points", Label: "Target Velocity (SP)", Value: fSP},
		{Key: "project_id", Label: "Project ID (0 for cross-project sprint)", Value: fProj},
	}, a.width)
}

func (a *App) openProjectForm(ex *domain.Project) {
	fTitle, fGoalID, fArea, fDue, fDesc := "", "", "Output", "", ""
	var eid int64
	lbl := "Spawn New Boss Campaign (Project)"
	if ex != nil {
		eid = ex.ID
		lbl = "Edit Project #" + strconv.FormatInt(ex.ID, 10)
		fTitle = ex.Title
		if ex.GoalID != nil {
			fGoalID = strconv.FormatInt(*ex.GoalID, 10)
		}
		fArea = ex.MacroArea
		fDue = formatDatePtr(ex.DueDate)
		fDesc = ex.Description
	}
	a.form = OpenFormModal("project", lbl, eid, 0, []FormField{
		{Key: "title", Label: "Project Title", Value: fTitle, Placeholder: "Agent Governance Gateway"},
		{Key: "goal_id", Label: "Parent Goal ID (optional)", Value: fGoalID},
		{Key: "macro_area", Label: "Macro Area (Output|Growth|Body|Soul)", Value: fArea},
		{Key: "due_date", Label: "Target Completion Date (YYYY-MM-DD)", Value: fDue},
		{Key: "description", Label: "Boss Milestones & Scope", Value: fDesc, Multiline: true},
	}, a.width)
}

func (a *App) openGoalForm(ex *domain.Goal) {
	fTitle, fType, fWH, fStart, fCur, fTarget, fDue, fDesc := "", "12 Months", "6.0", "0", "0", "100", "", ""
	var eid int64
	lbl := "Declare New Grand Arc (Goal)"
	if ex != nil {
		eid = ex.ID
		lbl = "Edit Goal #" + strconv.FormatInt(ex.ID, 10)
		fTitle = ex.Title
		fType = ex.Type
		fWH = fmt.Sprintf("%.1f", ex.WeeklyHours)
		if ex.StartValue != nil {
			fStart = fmt.Sprintf("%g", *ex.StartValue)
		}
		if ex.CurrentValue != nil {
			fCur = fmt.Sprintf("%g", *ex.CurrentValue)
		}
		if ex.Target != nil {
			fTarget = fmt.Sprintf("%g", *ex.Target)
		}
		if ex.DueDate != nil {
			fDue = *ex.DueDate
		}
		fDesc = ex.Description
	}
	a.form = OpenFormModal("goal", lbl, eid, 0, []FormField{
		{Key: "title", Label: "Grand Arc Title", Value: fTitle, Placeholder: "Send V5 Boulder & Zero Tendon Tweaks"},
		{Key: "weekly_hours", Label: "Committed Weekly Hours (Capacity Guardrail)", Value: fWH},
		{Key: "type", Label: "Horizon (12 Weeks|12 Months|3 Years|5 Years)", Value: fType},
		{Key: "start_value", Label: "Start Metric Value", Value: fStart},
		{Key: "current_value", Label: "Current Metric Value", Value: fCur},
		{Key: "target", Label: "Target Metric Value", Value: fTarget},
		{Key: "due_date", Label: "Deadline (YYYY-MM-DD)", Value: fDue},
		{Key: "description", Label: "Why & Quantified Definition of Done", Value: fDesc, Multiline: true},
	}, a.width)
}

func (a *App) openHabitForm(ex *domain.Habit) {
	fTitle, fType, fCad, fTPW, fGap, fDeep := "", "fitness", "daily", "7", "0", "y"
	var eid int64
	lbl := "Forge New Daily / Weekly Ritual"
	if ex != nil {
		eid = ex.ID
		lbl = "Edit Ritual #" + strconv.FormatInt(ex.ID, 10)
		fTitle = ex.Title
		fType = string(ex.Type)
		fCad = ex.CadenceType
		fTPW = strconv.Itoa(ex.TargetPerWeek)
		fGap = strconv.Itoa(ex.MaxGapDays)
		if !ex.IsDeepSession {
			fDeep = "n"
		}
	}
	a.form = OpenFormModal("habit", lbl, eid, 0, []FormField{
		{Key: "title", Label: "Ritual Title", Value: fTitle, Placeholder: "Indoor Bouldering Session"},
		{Key: "type", Label: "Domain Type (general|fitness|meditation)", Value: fType},
		{Key: "cadence", Label: "Cadence (daily|weekly)", Value: fCad},
		{Key: "target_per_week", Label: "Target Sessions / Week (1–7)", Value: fTPW},
		{Key: "max_gap_days", Label: "Hard Max-Gap Days (0=none, e.g. 10)", Value: fGap},
		{Key: "deep", Label: "Deep Multi-Session (+25 XP vs +15 XP) (y/n)", Value: fDeep},
	}, a.width)
}

func (a *App) openHarnessCreateForm() {
	switch a.harnessSubTab {
	case 0:
		a.form = OpenFormModal("note", "New Vault-Synced Markdown Note", 0, 0, []FormField{
			{Key: "title", Label: "Note Title", Placeholder: "Decision Log: Agent Architecture"},
			{Key: "body", Label: "Markdown Body", Placeholder: "# Summary\n\n...", Multiline: true},
		}, a.width)
	case 1:
		a.form = OpenFormModal("resource", "New Knowledge Resource", 0, 0, []FormField{
			{Key: "title", Label: "Resource Title", Placeholder: "MCP Specification"},
			{Key: "resource_type", Label: "Type (link|paper|book|repo)", Value: "link"},
			{Key: "url", Label: "URL", Placeholder: "https://modelcontextprotocol.io"},
			{Key: "body", Label: "Key Takeaways", Multiline: true},
		}, a.width)
	case 2:
		a.form = OpenFormModal("workspace", "New Workspace", 0, 0, []FormField{
			{Key: "name", Label: "Workspace Name", Placeholder: "Principal AI"},
			{Key: "icon", Label: "Icon", Value: "⚡"},
		}, a.width)
	case 3:
		a.form = OpenFormModal("automation", "New Trigger→Action Automation", 0, 0, []FormField{
			{Key: "name", Label: "Rule Name", Placeholder: "Auto-tag urgent tasks"},
			{Key: "entity_type", Label: "Entity Type", Value: "task"},
			{Key: "trigger_type", Label: "Trigger", Value: "status_changed"},
			{Key: "action_type", Label: "Action", Value: "add_comment"},
		}, a.width)
	case 4:
		cTypes, _ := a.store.ListCustomEntityTypes()
		if len(cTypes) > 0 && a.customTypeIdx < len(cTypes) {
			ct := cTypes[a.customTypeIdx]
			a.form = OpenFormModal("custom_entity", "New "+ct.DisplayName, 0, 0, []FormField{
				{Key: "type_name", Label: "Schema", Value: ct.Name},
				{Key: "title", Label: "Title", Placeholder: "NVIDIA NCP-AII"},
			}, a.width)
		}
	}
}

func (a *App) openHarnessEditForm() {
	switch a.harnessSubTab {
	case 0:
		notes, _ := a.store.ListNotes(nil, nil, nil)
		if a.harnessIdx < len(notes) {
			n := notes[a.harnessIdx]
			body := n.Body
			if n.FilePath != nil && a.vlt != nil {
				if c, err := a.vlt.ReadFile(*n.FilePath); err == nil && c != "" {
					body = c
				}
			}
			a.form = OpenFormModal("note", "Edit Note #"+strconv.FormatInt(n.ID, 10), n.ID, 0, []FormField{
				{Key: "title", Label: "Note Title", Value: n.Title},
				{Key: "body", Label: "Markdown Body", Value: body, Multiline: true},
			}, a.width)
		}
	case 1:
		res, _ := a.store.ListResources()
		if a.harnessIdx < len(res) {
			r := res[a.harnessIdx]
			a.form = OpenFormModal("resource", "Edit Resource #"+strconv.FormatInt(r.ID, 10), r.ID, 0, []FormField{
				{Key: "title", Label: "Resource Title", Value: r.Title},
				{Key: "resource_type", Label: "Type", Value: r.ResourceType},
				{Key: "url", Label: "URL", Value: r.URL},
				{Key: "body", Label: "Body", Value: r.Body, Multiline: true},
			}, a.width)
		}
	}
}

func (a *App) deleteHarnessSelected() {
	switch a.harnessSubTab {
	case 0:
		notes, _ := a.store.ListNotes(nil, nil, nil)
		if a.harnessIdx < len(notes) {
			if notes[a.harnessIdx].FilePath != nil && a.vlt != nil {
				_ = a.vlt.DeleteFile(*notes[a.harnessIdx].FilePath)
			}
			_ = a.store.DeleteNote(notes[a.harnessIdx].ID)
			a.showToast("Deleted Note")
		}
	case 1:
		res, _ := a.store.ListResources()
		if a.harnessIdx < len(res) {
			_ = a.store.DeleteResource(res[a.harnessIdx].ID)
			a.showToast("Deleted Resource")
		}
	case 2:
		wsList, _ := a.store.ListWorkspaces()
		if a.harnessIdx > 0 && a.harnessIdx-1 < len(wsList) {
			_ = a.store.DeleteWorkspace(wsList[a.harnessIdx-1].ID)
			a.activeWorkspaceID = nil
			a.showToast("Deleted Workspace")
		}
	case 3:
		autos, _ := a.store.ListAutomations("")
		if a.harnessIdx < len(autos) {
			_ = a.store.DeleteAutomation(autos[a.harnessIdx].ID)
			a.showToast("Deleted Automation")
		}
	case 4:
		cTypes, _ := a.store.ListCustomEntityTypes()
		if len(cTypes) > 0 && a.customTypeIdx < len(cTypes) {
			ct := cTypes[a.customTypeIdx]
			recs, _ := a.store.ListCustomEntities(ct.Name)
			if a.harnessIdx < len(recs) {
				_ = a.store.DeleteCustomEntity(ct.Name, recs[a.harnessIdx].ID)
				a.showToast("Deleted Custom Entity")
			}
		}
	}
}

func (a *App) handleFormSubmit(msg FormSubmitMsg) tea.Cmd {
	v := msg.Values
	switch msg.Kind {
	case "task":
		var t *domain.Task
		if msg.EntityID > 0 {
			t, _ = a.svc.Get(msg.EntityID)
		}
		if t == nil {
			t = &domain.Task{WorkspaceID: a.activeWorkspaceID}
		}
		if v["title"] == "" {
			return nil
		}
		t.Title = v["title"]
		t.Description = v["description"]
		t.Priority = domain.ParsePriority(v["priority"])
		if v["status"] != "" {
			t.Status = domain.Status(v["status"])
		}
		if sp, err := strconv.Atoi(v["story_points"]); err == nil && sp > 0 {
			t.StoryPoints = &sp
		}
		if dt, err := time.Parse("2006-01-02", v["due_date"]); err == nil {
			t.DueDate = &dt
		}
		if v["focus_block"] != "" {
			fb := v["focus_block"]
			t.FocusBlock = &fb
		}
		if parts := strings.Fields(v["recur"]); len(parts) >= 2 {
			if iv, err := strconv.Atoi(parts[0]); err == nil && iv > 0 {
				t.RecurInterval = &iv
				t.RecurUnit = parts[1]
			}
		}
		if pm, err := strconv.Atoi(v["pomodoros"]); err == nil && pm > 0 {
			t.PomodorosPlanned = &pm
			t.Pomodoro = true
		}
		if sid, err := strconv.ParseInt(v["sprint_id"], 10, 64); err == nil && sid > 0 {
			t.SprintID = &sid
		}
		if pid, err := strconv.ParseInt(v["project_id"], 10, 64); err == nil && pid > 0 {
			t.ProjectID = &pid
		}
		if msg.ParentID > 0 {
			pid := msg.ParentID
			t.ParentTaskID = &pid
		}
		if msg.EntityID > 0 {
			_ = a.svc.Update(t)
			a.showToast("Updated Quest: " + t.Title)
		} else {
			_, _ = a.svc.Create(t)
			a.showToast("Created Quest: " + t.Title)
		}

	case "comment_task":
		if v["body"] != "" {
			_, _ = a.store.CreateComment(&domain.Comment{EntityType: "task", EntityID: msg.EntityID, Author: "operator", Body: v["body"]})
			a.showToast("Added comment")
		}

	case "sprint":
		if v["title"] == "" {
			return nil
		}
		var sp *domain.Sprint
		if msg.EntityID > 0 {
			sp, _ = a.store.GetSprint(msg.EntityID)
		}
		if sp == nil {
			sp = &domain.Sprint{Status: domain.StatusActive, WorkspaceID: a.activeWorkspaceID}
		}
		sp.Title = v["title"]
		sp.Goal = v["goal"]
		if dt, err := time.Parse("2006-01-02", v["start_date"]); err == nil {
			sp.StartDate = &dt
		}
		if dt, err := time.Parse("2006-01-02", v["end_date"]); err == nil {
			sp.EndDate = &dt
		}
		if pts, err := strconv.Atoi(v["story_points"]); err == nil && pts > 0 {
			sp.StoryPoints = &pts
		}
		sp.ProjectID, _ = strconv.ParseInt(v["project_id"], 10, 64)
		if msg.EntityID > 0 {
			_ = a.store.UpdateSprint(sp)
			a.showToast("Updated Sprint: " + sp.Title)
		} else {
			_, _ = a.store.CreateSprint(sp)
			a.showToast("Launched Sprint: " + sp.Title)
		}

	case "project":
		if v["title"] == "" {
			return nil
		}
		var p *domain.Project
		if msg.EntityID > 0 {
			p, _ = a.store.GetProject(msg.EntityID)
		}
		if p == nil {
			p = &domain.Project{Status: domain.StatusActive, WorkspaceID: a.activeWorkspaceID}
		}
		p.Title = v["title"]
		p.Description = v["description"]
		p.MacroArea = v["macro_area"]
		if gid, err := strconv.ParseInt(v["goal_id"], 10, 64); err == nil && gid > 0 {
			p.GoalID = &gid
		}
		if dt, err := time.Parse("2006-01-02", v["due_date"]); err == nil {
			p.DueDate = &dt
		}
		if msg.EntityID > 0 {
			_ = a.store.UpdateProject(p)
			a.showToast("Updated Project: " + p.Title)
		} else {
			_, _ = a.store.CreateProject(p)
			a.showToast("Spawned Boss Campaign: " + p.Title)
		}

	case "goal":
		if v["title"] == "" {
			return nil
		}
		var g *domain.Goal
		if msg.EntityID > 0 {
			g, _ = a.store.GetGoal(msg.EntityID)
		}
		if g == nil {
			g = &domain.Goal{Status: domain.StatusActive, WorkspaceID: a.activeWorkspaceID}
		}
		g.Title = v["title"]
		g.Type = v["type"]
		g.Description = v["description"]
		g.WeeklyHours, _ = strconv.ParseFloat(v["weekly_hours"], 64)
		if sv, err := strconv.ParseFloat(v["start_value"], 64); err == nil {
			g.StartValue = &sv
		}
		if cv, err := strconv.ParseFloat(v["current_value"], 64); err == nil {
			g.CurrentValue = &cv
		}
		if tv, err := strconv.ParseFloat(v["target"], 64); err == nil {
			g.Target = &tv
		}
		if v["due_date"] != "" {
			d := v["due_date"]
			g.DueDate = &d
		}
		if msg.EntityID > 0 {
			_ = a.store.UpdateGoal(g)
			a.showToast("Updated Grand Arc: " + g.Title)
		} else {
			_, _ = a.store.CreateGoal(g)
			a.showToast("Declared Grand Arc: " + g.Title)
		}

	case "habit":
		if v["title"] == "" {
			return nil
		}
		var h *domain.Habit
		if msg.EntityID > 0 {
			h, _ = a.store.GetHabit(msg.EntityID)
		}
		if h == nil {
			h = &domain.Habit{WorkspaceID: a.activeWorkspaceID}
		}
		h.Title = v["title"]
		h.Type = domain.HabitType(v["type"])
		if h.Type == "" || h.Type == domain.HabitTypeLearning {
			h.Type = domain.HabitTypeGeneral
		}
		h.CadenceType = v["cadence"]
		h.TargetPerWeek, _ = strconv.Atoi(v["target_per_week"])
		h.MaxGapDays, _ = strconv.Atoi(v["max_gap_days"])
		h.IsDeepSession = strings.HasPrefix(strings.ToLower(v["deep"]), "y")
		if msg.EntityID > 0 {
			_ = a.store.UpdateHabit(h)
			a.showToast("Updated Ritual: " + h.Title)
		} else {
			_, _ = a.store.CreateHabit(h)
			a.showToast("Forged Ritual: " + h.Title)
		}

	case "rpg_attr_new":
		_, _ = a.store.CreateRPGAttribute(&domain.RPGAttribute{
			ProfileID: msg.ParentID, Code: v["code"], Name: v["name"],
			Icon: v["icon"], Color: v["color"], Description: v["description"],
		})
		a.showToast("Added Attribute: " + v["name"])

	case "rpg_attr_edit":
		if at, err := a.store.GetRPGAttribute(msg.EntityID); err == nil {
			at.Code = v["code"]
			at.Name = v["name"]
			at.Icon = v["icon"]
			at.Color = v["color"]
			at.Description = v["description"]
			_ = a.store.UpdateRPGAttribute(at)
			a.showToast("Updated Attribute: " + at.Name)
		}

	case "rpg_skill_new":
		if a.hud != nil {
			_, _ = a.store.CreateRPGSkill(&domain.RPGSkill{
				AttributeID: msg.ParentID, ProfileID: a.hud.Profile.ID,
				Code: v["code"], Name: v["name"], Description: v["description"],
			})
			a.showToast("Added Sub-Skill: " + v["name"])
		}

	case "rpg_link_new":
		skID, _ := strconv.ParseInt(v["skill_id"], 10, 64)
		wt, _ := strconv.Atoi(v["weight_pct"])
		if skID > 0 && v["entity_ref"] != "" {
			_, _ = a.store.UpsertEntitySkillLink(&domain.RPGEntitySkillLink{
				ProfileID: msg.ParentID, EntityType: v["entity_type"],
				EntityRef: v["entity_ref"], SkillID: skID, WeightPct: wt,
			})
			a.showToast("Saved Skill Weight Mapping")
		}

	case "rpg_profile_new":
		wh, _ := strconv.ParseFloat(v["weekly_hours"], 64)
		if wh <= 0 {
			wh = 18
		}
		bundle := domain.CustomBlankSlatePreset()
		bundle.Slug = v["slug"]
		bundle.Name = v["name"]
		bundle.Description = v["description"]
		bundle.WeeklyCapacityHours = wh
		if prof, err := a.rpg.ImportProfile(&bundle, true); err == nil {
			a.showToast("Activated New Profile: " + prof.Name)
		}

	case "reward_new":
		cost, _ := strconv.ParseInt(v["cost"], 10, 64)
		if v["title"] != "" && cost > 0 {
			_, _ = a.store.CreateCustomReward(&domain.RPGCustomReward{
				Title: v["title"], Description: v["description"], CostTokens: cost,
			})
			a.showToast("Added Real-World Reward: " + v["title"])
		}

	case "note":
		if v["title"] == "" {
			return nil
		}
		if msg.EntityID > 0 {
			if n, err := a.store.GetNote(msg.EntityID); err == nil {
				n.Title = v["title"]
				n.Body = v["body"]
				if n.FilePath != nil && a.vlt != nil {
					_ = a.vlt.WriteFile(*n.FilePath, v["body"])
				}
				_ = a.store.UpdateNote(n)
				a.showToast("Saved Note to Vault")
			}
		} else {
			var fp *string
			if a.vlt != nil {
				p := a.vlt.NoteFilePath(v["title"])
				_ = a.vlt.WriteFile(p, "# "+v["title"]+"\n\n"+v["body"])
				fp = &p
			}
			_, _ = a.store.CreateNote(&domain.Note{Title: v["title"], Body: v["body"], FilePath: fp, WorkspaceID: a.activeWorkspaceID})
			a.showToast("Created Vault Note: " + v["title"])
		}

	case "resource":
		if v["title"] == "" {
			return nil
		}
		if msg.EntityID > 0 {
			if r, err := a.store.GetResource(msg.EntityID); err == nil {
				r.Title = v["title"]
				r.ResourceType = v["resource_type"]
				r.URL = v["url"]
				r.Body = v["body"]
				_ = a.store.UpdateResource(r)
			}
		} else {
			_, _ = a.store.CreateResource(&domain.Resource{
				Title: v["title"], ResourceType: v["resource_type"], URL: v["url"], Body: v["body"], WorkspaceID: a.activeWorkspaceID,
			})
		}
		a.showToast("Saved Resource: " + v["title"])

	case "workspace":
		if v["name"] != "" {
			_, _ = a.store.CreateWorkspace(&domain.Workspace{Name: v["name"], Icon: v["icon"]})
			a.showToast("Created Workspace: " + v["name"])
		}

	case "automation":
		if v["name"] != "" {
			_, _ = a.store.CreateAutomation(&domain.Automation{
				Name: v["name"], EntityType: v["entity_type"], TriggerType: v["trigger_type"], ActionType: v["action_type"], Enabled: true,
			})
			a.showToast("Created Automation: " + v["name"])
		}

	case "custom_type_new":
		if v["name"] != "" {
			_, _ = a.store.CreateCustomEntityType(&domain.CustomEntityType{
				Name: v["name"], DisplayName: v["display_name"], Icon: v["icon"],
			})
			a.showToast("Created Schema: " + v["display_name"])
		}

	case "custom_entity":
		if v["title"] != "" && v["type_name"] != "" {
			_, _ = a.store.CreateCustomEntity(&domain.CustomEntity{
				TypeName: v["type_name"], Title: v["title"], Props: map[string]string{},
			})
			a.showToast("Created " + v["title"])
		}

	case "char_rename":
		if v["name"] != "" && a.store != nil {
			if ch, err := a.store.GetCharacterState(); err == nil && ch != nil {
				ch.CharacterName = v["name"]
				_ = a.store.SaveCharacterState(ch)
				a.showToast("Renamed Callsign → " + v["name"])
			}
		}
	}
	return a.reloadAllCmd()
}

func (a *App) cycleCreatorTrait(dir int) tea.Cmd {
	if a.store == nil {
		return nil
	}
	ch, err := a.store.GetCharacterState()
	if err != nil || ch == nil {
		return nil
	}
	av := ch.ParseAvatar()
	wrap := func(cur, n int) int {
		return (cur + dir + n*10) % n
	}
	switch a.creatorRowIdx {
	case 1:
		av.Archetype = wrap(av.Archetype, len(pixel.ArchetypeNames))
	case 2:
		av.SkinTone = wrap(av.SkinTone, len(pixel.SkinPalettes))
	case 3:
		av.HairStyle = wrap(av.HairStyle, len(pixel.HairStyleNames))
	case 4:
		av.HairColor = wrap(av.HairColor, len(pixel.HairPalettes))
	case 5:
		av.EyeStyle = wrap(av.EyeStyle, len(pixel.EyeStyleNames))
	case 6:
		av.EyeColor = wrap(av.EyeColor, len(pixel.EyeColors))
	case 7:
		av.PrimaryDye = wrap(av.PrimaryDye, len(pixel.DyePalettes))
	case 8:
		av.AccentDye = wrap(av.AccentDye, len(pixel.DyePalettes))
	case 9:
		av.FacialMark = wrap(av.FacialMark, len(pixel.FacialMarkNames))
	case 10:
		av.BackdropIdx = wrap(av.BackdropIdx, len(pixel.BackdropNames))
	default:
		return nil
	}
	ch.SetAvatar(av)
	_ = a.store.SaveCharacterState(ch)
	if a.hud != nil {
		a.hud.Character = ch
	}
	return nil
}

func (a *App) randomizeCharacterAvatar() tea.Cmd {
	if a.store == nil {
		return nil
	}
	ch, err := a.store.GetCharacterState()
	if err != nil || ch == nil {
		return nil
	}
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	av := domain.AvatarConfig{
		Archetype:   rng.Intn(len(pixel.ArchetypeNames)),
		SkinTone:    rng.Intn(len(pixel.SkinPalettes)),
		HairStyle:   rng.Intn(len(pixel.HairStyleNames)),
		HairColor:   rng.Intn(len(pixel.HairPalettes)),
		EyeStyle:    rng.Intn(len(pixel.EyeStyleNames)),
		EyeColor:    rng.Intn(len(pixel.EyeColors)),
		PrimaryDye:  rng.Intn(len(pixel.DyePalettes)),
		AccentDye:   rng.Intn(len(pixel.DyePalettes)),
		FacialMark:  rng.Intn(len(pixel.FacialMarkNames)),
		BackdropIdx: rng.Intn(len(pixel.BackdropNames)),
	}
	ch.SetAvatar(av)
	_ = a.store.SaveCharacterState(ch)
	if a.hud != nil {
		a.hud.Character = ch
	}
	a.charSubMode = 1
	a.showToast("🎲 Rolled New Space-Rebel Appearance!")
	return nil
}

func minIntVal(a, b int) int {
	if a < b {
		return a
	}
	return b
}
