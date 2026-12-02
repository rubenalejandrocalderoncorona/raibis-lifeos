package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/tui/pixel"
	st "github.com/raibis/raibis-go/internal/tui/styles"
)

var kanbanColumns = [5]struct {
	Status domain.Status
	Title  string
}{
	{domain.StatusBacklog, "BACKLOG"},
	{domain.StatusTodo, "TODO"},
	{domain.StatusInProgress, "ACTIVE"},
	{domain.StatusReview, "REVIEW"},
	{domain.StatusDone, "CLEARED"},
}

var fibonacciPoints = []int{1, 2, 3, 5, 8, 13}

func nextFibonacci(cur int, dir int) int {
	idx := 0
	for i, v := range fibonacciPoints {
		if v == cur {
			idx = i
			break
		}
	}
	next := (idx + dir + len(fibonacciPoints)) % len(fibonacciPoints)
	return fibonacciPoints[next]
}

// ── TAB 1: COMMAND DECK (MINI AVATAR + QUESTS + RITUALS + TELEMETRY) ──────────

func (a *App) renderCommandDeck(w, h int) string {
	todayTasks := a.deckTasks()
	colW := (w - 4) / 2
	if colW < 38 {
		colW = w - 2
	}

	// Left Pane: Daily Quest Log + Daily Rituals inside TitledPanels
	var qLines []string
	if len(todayTasks) == 0 {
		qLines = append(qLines, st.StyleDim.Render("No open quests. Press [Space] to capture or [2] for Quest Log."))
	} else {
		maxRows := maxIntVal(4, (h-12)/2)
		startIdx := scrollWindowStart(a.deckTaskIdx, len(todayTasks), maxRows)
		for i := startIdx; i < len(todayTasks) && i < startIdx+maxRows; i++ {
			t := todayTasks[i]
			cursor := "  "
			selected := a.deckPane == 0 && i == a.deckTaskIdx
			if selected {
				cursor = st.StyleGold.Render("▶ ")
			}
			sp := 1
			if t.StoryPoints != nil && *t.StoryPoints > 0 {
				sp = *t.StoryPoints
			}
			chk := st.StyleDim.Render("◻")
			if t.Status == domain.StatusDone {
				chk = st.StyleSuccess.Render("◼")
			} else if t.Status == domain.StatusInProgress {
				chk = st.StyleAccent.Render("◈")
			}
			spTag := st.Pill(fmt.Sprintf("%dSP", sp), st.ColCard, st.ColGold)
			prio := st.PriorityPill(string(t.Priority))
			title := st.Truncate(t.Title, maxIntVal(14, colW-26))
			if a.deckPane == 0 && i == a.deckTaskIdx {
				title = st.StyleBold.Render(title)
			}
			qLines = append(qLines, st.SelectedRow(fmt.Sprintf("%s%s %s %s %s", cursor, chk, spTag, prio, title), st.PanelContentWidth(colW), selected))
		}
	}
	questPanel := st.TitledPanel("⚔ DAILY QUEST LOG", fmt.Sprintf("%d OPEN", len(todayTasks)), strings.Join(qLines, "\n"), colW, a.deckPane == 0, false)

	var rLines []string
	if len(a.habits) == 0 {
		rLines = append(rLines, st.StyleDim.Render("No rituals forged yet. Press [5] → [n] to create one."))
	} else {
		maxH := maxIntVal(4, (h-12)/2)
		startIdx := scrollWindowStart(a.deckHabitIdx, len(a.habits), maxH)
		for i := startIdx; i < len(a.habits) && i < startIdx+maxH; i++ {
			hb := a.habits[i]
			cursor := "  "
			selected := a.deckPane == 1 && i == a.deckHabitIdx
			if selected {
				cursor = st.StyleGold.Render("▶ ")
			}
			chk := st.StyleDim.Render("◻")
			if hb.DoneToday {
				chk = st.StyleSuccess.Render("◼")
			}
			risk := ""
			if hb.AtRisk {
				risk = " " + st.Pill("AT RISK", st.ColDanger, lipgloss.Color("#fff1e8"))
			}
			rLines = append(rLines, st.SelectedRow(fmt.Sprintf("%s%s %-24s %s%s",
				cursor, chk, st.Truncate(hb.Title, 24),
				st.Pill(fmt.Sprintf("🔥%d", hb.Streak), st.ColCard, st.ColWarning), risk), st.PanelContentWidth(colW), selected))
		}
	}
	ritualPanel := st.TitledPanel("🕯 DAILY RITUALS", fmt.Sprintf("%d ACTIVE", len(a.habits)), strings.Join(rLines, "\n"), colW, a.deckPane == 1, false)
	leftCol := questPanel + "\n" + ritualPanel

	// Right Pane: Sprint Velocity + Weekly Capacity Guardrail + Entropy Radar
	var sLines []string
	if a.hud != nil && a.hud.ActiveSprint != nil {
		sp := a.hud.ActiveSprint
		sLines = append(sLines, st.StyleBold.Render(sp.Title)+"  "+st.Pill(fmt.Sprintf("%dd LEFT", sp.DaysRemaining), st.ColCard, st.ColAccent))
		sLines = append(sLines, fmt.Sprintf("Velocity  %s  %s",
			st.SmoothBar(float64(sp.CompletionPct), maxIntVal(12, colW-28), st.ColAccent),
			st.StyleGold.Render(fmt.Sprintf("%d/%d SP (%d%%)", sp.CompletedSP, sp.CommittedSP, sp.CompletionPct)),
		))
		if sp.EligibleForBuff {
			sLines = append(sLines, st.StyleSuccess.Render("✦ Overdrive Armed: 70% Bronze · 85% Silver · 100% GOLD + Relic"))
		} else {
			sLines = append(sLines, st.StyleDim.Render("· Overdrive threshold: >=5d span, >=8 SP, >=3 quests"))
		}
	} else {
		sLines = append(sLines, st.StyleDim.Render("No active Campaign Sprint. Press [3] → [n] to launch one."))
	}
	sprintPanel := st.TitledPanel("⚡ SPRINT TELEMETRY", "CAMPAIGN", strings.Join(sLines, "\n"), colW, false, false)

	var cLines []string
	if a.hud != nil {
		wc := a.hud.WeeklyCapacity
		fillCol := st.ColSuccess
		statusPill := st.Pill("SUSTAINABLE", st.ColSuccess, lipgloss.Color("#071a0e"))
		if wc.Overloaded {
			fillCol = st.ColDanger
			statusPill = st.Pill("OVERLOADED!", st.ColDanger, lipgloss.Color("#fff1e8"))
		} else if wc.UtilizationPct >= 85 {
			fillCol = st.ColWarning
			statusPill = st.Pill("NEAR CAP", st.ColWarning, lipgloss.Color("#120824"))
		}
		cLines = append(cLines, fmt.Sprintf("%s  %.1f / %.1fh/wk  %s",
			st.SmoothBar(float64(wc.UtilizationPct), maxIntVal(10, colW-32), fillCol),
			wc.GoalHoursCommitted, wc.GoalBudgetCap, statusPill))
		cLines = append(cLines, st.StyleMuted.Render(fmt.Sprintf("Total Commitment (%.0fh work + %.1fh goals) = %.1fh/wk",
			wc.WorkBaselineHours, wc.GoalHoursCommitted, wc.TotalWeeklyLoad)))
	}
	capPanel := st.TitledPanel("🛡 WEEKLY CAPACITY GUARDRAIL", "BUDGET", strings.Join(cLines, "\n"), colW, false, false)

	var eLines []string
	if a.hud != nil && a.hud.Character != nil && a.hud.Character.BurnoutActive {
		ch := a.hud.Character
		eLines = append(eLines, st.Pill("🔥 BURNOUT 0.85x", st.ColDanger, lipgloss.Color("#fff1e8"))+" "+st.StyleWarning.Render("Overdrive suspended"))
		eLines = append(eLines, st.StyleGold.Render(fmt.Sprintf("Comeback Reboot: %d/3 SP or %d/3 Habits → Restores +50 HP!",
			ch.ComebackProgressSP, ch.ComebackProgressHabit)))
	} else if a.hud != nil && len(a.hud.AtRiskHabits) > 0 {
		for _, hr := range a.hud.AtRiskHabits {
			eLines = append(eLines, st.StyleWarning.Render(fmt.Sprintf("⚠ %s — Miss #%d (Check today to prevent -8 HP / Rust!)", hr.Title, hr.ConsecutiveMisses)))
		}
	} else {
		eLines = append(eLines, st.StyleSuccess.Render("✦ All systems nominal. Zero skill rust or streak fractures."))
	}
	entropyPanel := st.TitledPanel("📡 ENTROPY & MOMENTUM RADAR", "LIVE", strings.Join(eLines, "\n"), colW, false, false)
	rightCol := sprintPanel + "\n" + capPanel + "\n" + entropyPanel

	var main string
	if w >= 88 {
		main = st.JoinPanels(leftCol, rightCol)
	} else {
		main = leftCol + "\n" + rightCol
	}
	keys := st.KeyBar("h/l", "Pane", "j/k", "Select", "x", "Complete/Check", "p", "Pomodoro", "6→c", "Customize Avatar", "Space", "Capture")
	return main + "\n" + keys
}

func (a *App) deckTasks() []*domain.Task {
	var out []*domain.Task
	for _, t := range a.filteredTasks() {
		if t.Status != domain.StatusDone {
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Status == domain.StatusInProgress) != (out[j].Status == domain.StatusInProgress) {
			return out[i].Status == domain.StatusInProgress
		}
		return out[i].Priority.Order() < out[j].Priority.Order()
	})
	return out
}

// ── TAB 2: QUESTS & KANBAN ────────────────────────────────────────────────────

type flatQuestRow struct {
	Task  *domain.Task
	Depth int
}

func (a *App) flatQuestTree() []flatQuestRow {
	all := a.filteredTasks()
	children := make(map[int64][]*domain.Task)
	var roots []*domain.Task
	byID := make(map[int64]*domain.Task)
	for _, t := range all {
		byID[t.ID] = t
	}
	for _, t := range all {
		if t.ParentTaskID != nil && byID[*t.ParentTaskID] != nil {
			children[*t.ParentTaskID] = append(children[*t.ParentTaskID], t)
		} else {
			roots = append(roots, t)
		}
	}
	var out []flatQuestRow
	var walk func(list []*domain.Task, depth int)
	walk = func(list []*domain.Task, depth int) {
		for _, item := range list {
			out = append(out, flatQuestRow{Task: item, Depth: depth})
			if kids := children[item.ID]; len(kids) > 0 {
				walk(kids, depth+1)
			}
		}
	}
	walk(roots, 0)
	return out
}

func (a *App) filteredTasks() []*domain.Task {
	q := strings.ToLower(strings.TrimSpace(a.filterQuery))
	var out []*domain.Task
	for _, t := range a.allTasks {
		if a.activeWorkspaceID != nil {
			if t.WorkspaceID == nil || *t.WorkspaceID != *a.activeWorkspaceID {
				continue
			}
		}
		if a.questSprintOnly && a.hud != nil && a.hud.ActiveSprint != nil {
			if t.SprintID == nil || *t.SprintID != a.hud.ActiveSprint.SprintID {
				continue
			}
		}
		if a.questProjectIdx > 0 && a.questProjectIdx <= len(a.projects) {
			pid := a.projects[a.questProjectIdx-1].ID
			if t.ProjectID == nil || *t.ProjectID != pid {
				continue
			}
		}
		if q != "" && !strings.Contains(strings.ToLower(t.Title+" "+t.Category+" "+t.Description), q) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func (a *App) renderQuestsAndKanban(w, h int) string {
	var pills []string
	if a.questKanbanMode {
		pills = append(pills, st.Pill("▦ 5-COL KANBAN [v]", st.ColAccent, lipgloss.Color("#071224")))
	} else {
		pills = append(pills, st.Pill("🌳 QUEST TREE [v]", st.ColGold, lipgloss.Color("#120824")))
	}
	if a.questSprintOnly {
		pills = append(pills, st.Pill("⚡ SPRINT ONLY [s]", st.ColSuccess, lipgloss.Color("#071a0e")))
	} else {
		pills = append(pills, st.Pill("ALL SPRINTS [s]", st.ColCard, st.ColMuted))
	}
	if a.questProjectIdx > 0 && a.questProjectIdx <= len(a.projects) {
		pills = append(pills, st.Pill("BOSS: "+strings.ToUpper(st.Truncate(a.projects[a.questProjectIdx-1].Title, 16))+" [f]", st.ColWarning, lipgloss.Color("#120824")))
	}
	if a.filterQuery != "" {
		pills = append(pills, st.Pill("🔍 "+a.filterQuery, st.ColDanger, lipgloss.Color("#fff1e8")))
	}
	topBar := strings.Join(pills, " ")

	if a.questKanbanMode {
		return topBar + "\n" + a.renderKanbanBoard(w, h-3)
	}
	return topBar + "\n" + a.renderQuestTree(w, h-3)
}

func (a *App) renderQuestTree(w, h int) string {
	rows := a.flatQuestTree()
	if a.questIdx >= len(rows) {
		a.questIdx = maxIntVal(0, len(rows)-1)
	}

	listW := (w * 60) / 100
	detailW := w - listW - 3
	if w < 94 {
		listW = w - 2
		detailW = 0
	}

	var listLines []string
	maxRows := maxIntVal(6, h-5)
	start := scrollWindowStart(a.questIdx, len(rows), maxRows)
	for i := start; i < len(rows) && i < start+maxRows; i++ {
		r := rows[i]
		t := r.Task
		cur := "  "
		selected := i == a.questIdx
		if selected {
			cur = st.StyleGold.Render("▶ ")
		}
		indent := ""
		if r.Depth > 0 {
			indent = strings.Repeat("  ", r.Depth-1) + "└─ "
		}
		sp := 1
		if t.StoryPoints != nil && *t.StoryPoints > 0 {
			sp = *t.StoryPoints
		}
		chk := st.StyleDim.Render("◻")
		switch t.Status {
		case domain.StatusDone:
			chk = st.StyleSuccess.Render("◼")
		case domain.StatusInProgress:
			chk = st.StyleAccent.Render("◈")
		case domain.StatusReview:
			chk = st.StyleGold.Render("✦")
		}
		title := st.Truncate(t.Title, maxIntVal(14, listW-30-len(indent)))
		if i == a.questIdx {
			title = st.StyleBold.Render(title)
		}
		listLines = append(listLines, st.SelectedRow(fmt.Sprintf("%s%s%s %s %s %s",
			cur, indent, chk,
			st.Pill(fmt.Sprintf("%2dSP", sp), st.ColCard, st.ColGold),
			st.PriorityPill(string(t.Priority)),
			title,
		), st.PanelContentWidth(listW), selected))
	}
	if len(rows) == 0 {
		listLines = append(listLines, st.StyleDim.Render("Quest Log empty. Press [n] to create or [Space] to Quick Capture."))
	}
	listPanel := st.TitledPanel("📜 QUEST LOG & SUBTASK TREE", fmt.Sprintf("%d QUESTS", len(rows)), strings.Join(listLines, "\n"), listW, true, false)

	keys := st.KeyBar("j/k", "Nav", "x", "Done", "[/]", "SP", "</>", "Status", "n/N", "New/Sub", "e/E", "Edit/$EDITOR", "p", "Pomo", "v", "Kanban")
	if detailW <= 0 || len(rows) == 0 {
		return listPanel + "\n" + keys
	}

	sel := rows[a.questIdx].Task
	sp := 1
	if sel.StoryPoints != nil && *sel.StoryPoints > 0 {
		sp = *sel.StoryPoints
	}
	var det []string
	det = append(det, st.StyleBold.Render(wordWrap(sel.Title, detailW-6)))
	det = append(det, fmt.Sprintf("%s  %s  %s",
		st.Pill(strings.ToUpper(string(sel.Status)), st.ColCard, st.ColAccent),
		st.PriorityPill(string(sel.Priority)),
		st.Pill(fmt.Sprintf("+%d XP", sp*12), st.ColGold, lipgloss.Color("#120824")),
	))
	if sel.DueDate != nil {
		det = append(det, st.StyleMuted.Render("📅 Due: "+sel.DueDate.Format("2006-01-02")))
	}
	if sel.FocusBlock != nil && *sel.FocusBlock != "" {
		det = append(det, st.StyleAccent.Render("🎯 Focus Block: "+*sel.FocusBlock))
	}
	pomoDone := 0
	if sel.PomodorosFinished != nil {
		pomoDone = *sel.PomodorosFinished
	}
	det = append(det, st.StyleMuted.Render(fmt.Sprintf("🍅 Pomodoros: %d  ·  Logged: %dm", pomoDone, sel.LoggedMins)))
	if len(sel.Tags) > 0 {
		var chips []string
		for _, tg := range sel.Tags {
			chips = append(chips, st.Pill("%"+tg.Name, st.ColCard, st.ColAccent))
		}
		det = append(det, strings.Join(chips, " "))
	}
	if sel.Description != "" {
		det = append(det, "", st.StyleMuted.Render(wordWrap(sel.Description, detailW-6)))
	}
	comments, _ := a.store.ListComments("task", sel.ID)
	if len(comments) > 0 {
		det = append(det, "", st.StyleGold.Render(fmt.Sprintf("💬 Comments (%d):", len(comments))))
		for i, cm := range comments {
			if i >= 3 {
				break
			}
			det = append(det, st.StyleDim.Render("• "+st.Truncate(cm.Body, detailW-8)))
		}
	}
	detPanel := st.TitledPanel(fmt.Sprintf("🔍 QUEST #%d DOSSIER", sel.ID), fmt.Sprintf("%d SP", sp), strings.Join(det, "\n"), detailW, false, false)
	return st.JoinPanels(listPanel, detPanel) + "\n" + keys
}

func (a *App) kanbanTasksForCol(colIdx int) []*domain.Task {
	target := kanbanColumns[colIdx].Status
	var out []*domain.Task
	for _, t := range a.filteredTasks() {
		stVal := t.Status
		if stVal == domain.StatusBlocked && target == domain.StatusReview {
			out = append(out, t)
			continue
		}
		if stVal == target {
			out = append(out, t)
		}
	}
	return out
}

func (a *App) renderKanbanBoard(w, h int) string {
	colW := (w - (len(kanbanColumns)-1)*st.CellInset - 1) / len(kanbanColumns)
	if colW < 15 {
		colW = 15
	}
	maxCards := maxIntVal(5, h-6)
	var cols []string
	for cIdx, colDef := range kanbanColumns {
		cards := a.kanbanTasksForCol(cIdx)
		activeCol := cIdx == a.kanbanCol
		rowIdx := a.kanbanRow[cIdx]
		if rowIdx >= len(cards) {
			rowIdx = maxIntVal(0, len(cards)-1)
		}
		start := scrollWindowStart(rowIdx, len(cards), maxCards)
		var lines []string
		for i := start; i < len(cards) && i < start+maxCards; i++ {
			t := cards[i]
			sp := 1
			if t.StoryPoints != nil && *t.StoryPoints > 0 {
				sp = *t.StoryPoints
			}
			title := st.Truncate(t.Title, maxIntVal(7, colW-9))
			prefix := " "
			selected := activeCol && i == rowIdx
			if selected {
				prefix = st.StyleGold.Render("▶")
				title = st.StyleBold.Render(title)
			}
			lines = append(lines, st.SelectedRow(fmt.Sprintf("%s%s %s", prefix, st.StyleGold.Render(fmt.Sprintf("%dsp", sp)), title), st.PanelContentWidth(colW), selected))
		}
		if len(cards) == 0 {
			lines = append(lines, st.StyleDim.Render("· empty"))
		}
		cols = append(cols, st.TitledPanel(colDef.Title, fmt.Sprintf("%d", len(cards)), strings.Join(lines, "\n"), colW, activeCol, false))
	}
	board := st.JoinPanels(cols...)
	if lipgloss.Width(board) > w {
		// Wrap column panels on terminals that cannot fit all five on one row.
		var row []string
		var rows []string
		for _, col := range cols {
			if len(row) > 0 && lipgloss.Width(st.JoinPanels(append(row, col)...)) > w {
				rows = append(rows, st.JoinPanels(row...))
				row = row[:0]
			}
			row = append(row, col)
		}
		rows = append(rows, st.JoinPanels(row...))
		board = strings.Join(rows, "\n")
	}
	keys := st.KeyBar("h/l", "Column", "j/k", "Card", "</>", "Shift Status", "x", "Complete", "n", "New", "v", "Tree View")
	return board + "\n" + keys
}

// ── TAB 3: SPRINTS ("CAMPAIGN QUESTS") ────────────────────────────────────────

func (a *App) renderSprintsView(w, h int) string {
	leftW := (w * 35) / 100
	if leftW < 30 {
		leftW = 30
	}
	rightW := w - leftW - 3

	var left []string
	if a.sprintIdx >= len(a.sprints) {
		a.sprintIdx = maxIntVal(0, len(a.sprints)-1)
	}
	for i, sp := range a.sprints {
		cur := "  "
		selected := i == a.sprintIdx && a.sprintPane == 0
		if selected {
			cur = st.StyleGold.Render("▶ ")
		}
		pill := st.Pill(strings.ToUpper(string(sp.Status)), st.ColCard, st.ColMuted)
		if sp.Status == domain.StatusActive {
			pill = st.Pill("ACTIVE", st.ColSuccess, lipgloss.Color("#071a0e"))
		}
		left = append(left, st.SelectedRow(fmt.Sprintf("%s%s %s", cur, pill, st.Truncate(sp.Title, maxIntVal(10, leftW-16))), st.PanelContentWidth(leftW), selected))
	}
	if len(a.sprints) == 0 {
		left = append(left, st.StyleDim.Render("No sprints planned. Press [n] to create."))
	}
	leftPanel := st.TitledPanel("🏁 SPRINT ROSTER", fmt.Sprintf("%d TOTAL", len(a.sprints)), strings.Join(left, "\n"), leftW, a.sprintPane == 0, false)

	var right []string
	if len(a.sprints) > 0 {
		sel := a.sprints[a.sprintIdx]
		bd, _ := a.rpg.GetSprintBurndown(sel.ID)
		right = append(right, st.StyleBold.Render(sel.Title)+"  "+st.StyleMuted.Render(sel.Goal))
		if bd != nil {
			right = append(right, fmt.Sprintf("Velocity  %s  %s  %s",
				st.SmoothBar(float64(bd.CompletionPct), maxIntVal(14, rightW-40), st.ColGold),
				st.StyleGold.Render(fmt.Sprintf("%d/%d SP (%d%%)", bd.CompletedSP, bd.CommittedSP, bd.CompletionPct)),
				st.Pill(fmt.Sprintf("%dd LEFT", bd.DaysRemaining), st.ColCard, st.ColAccent),
			))
			if bd.EligibleForBuff {
				right = append(right, st.StyleSuccess.Render("✦ Overdrive Eligible: 100% On-Time = 1.35x FLOW OVERDRIVE (7d) + 75 ◈ + Relic!"))
			} else {
				right = append(right, st.StyleWarning.Render("○ Needs >=5d span, >=8 committed SP, and >=3 quests to unlock Overdrive"))
			}
			right = append(right, renderASCIIBurndown(bd, maxIntVal(28, rightW-8)))
		}

		right = append(right, st.StyleAccent.Copy().Bold(true).Render("── SPRINT QUEST BOARD ──"))
		var sTasks []*domain.Task
		for _, t := range a.allTasks {
			if t.SprintID != nil && *t.SprintID == sel.ID {
				sTasks = append(sTasks, t)
			}
		}
		if a.sprintTaskIdx >= len(sTasks) {
			a.sprintTaskIdx = maxIntVal(0, len(sTasks)-1)
		}
		if len(sTasks) == 0 {
			right = append(right, st.StyleDim.Render("Press [+] to pull unassigned Todo quests into this Sprint."))
		} else {
			maxT := maxIntVal(4, h-16)
			stStart := scrollWindowStart(a.sprintTaskIdx, len(sTasks), maxT)
			for i := stStart; i < len(sTasks) && i < stStart+maxT; i++ {
				t := sTasks[i]
				cur := "  "
				selected := a.sprintPane == 1 && i == a.sprintTaskIdx
				if selected {
					cur = st.StyleGold.Render("▶ ")
				}
				spPts := 1
				if t.StoryPoints != nil && *t.StoryPoints > 0 {
					spPts = *t.StoryPoints
				}
				chk := st.StyleDim.Render("◻")
				if t.Status == domain.StatusDone {
					chk = st.StyleSuccess.Render("◼")
				}
				right = append(right, st.SelectedRow(fmt.Sprintf("%s%s %s %s", cur, chk, st.Pill(fmt.Sprintf("%2dSP", spPts), st.ColCard, st.ColGold), st.Truncate(t.Title, maxIntVal(16, rightW-18))), st.PanelContentWidth(maxIntVal(36, rightW)), selected))
			}
		}
	} else {
		right = append(right, st.StyleDim.Render("Press [n] to launch a time-boxed Sprint Campaign."))
	}
	rightPanel := st.TitledPanel("📈 BURNDOWN & VELOCITY DECK", "OVERDRIVE", strings.Join(right, "\n"), maxIntVal(36, rightW), a.sprintPane == 1, false)

	keys := st.KeyBar("h/l", "Pane", "j/k", "Select", "n/e", "New/Edit", "a", "Activate", "+", "Assign Quest", "C", "Close Sprint Ritual")
	if w >= 90 {
		return st.JoinPanels(leftPanel, rightPanel) + "\n" + keys
	}
	return leftPanel + "\n" + rightPanel + "\n" + keys
}

func renderASCIIBurndown(bd *domain.SprintBurndownSummary, width int) string {
	if bd == nil || len(bd.DailyPoints) == 0 || bd.CommittedSP == 0 {
		return st.StyleDim.Render("  [Commit Story Points to generate Burndown curve]")
	}
	rows := 4
	var lines []string
	maxSP := bd.CommittedSP
	for r := rows; r >= 0; r-- {
		thresh := maxSP * r / rows
		var row strings.Builder
		row.WriteString(st.StyleDim.Render(fmt.Sprintf("%3d│", thresh)))
		for _, pt := range bd.DailyPoints {
			remBucket := pt.RemainingSP * rows / maxIntVal(1, maxSP)
			idealBucket := pt.IdealSP * rows / maxIntVal(1, maxSP)
			switch {
			case remBucket == r:
				row.WriteString(st.StyleGold.Render(" ◈ "))
			case idealBucket == r:
				row.WriteString(st.StyleDim.Render(" · "))
			default:
				row.WriteString("   ")
			}
		}
		lines = append(lines, row.String())
	}
	return strings.Join(lines, "\n")
}

// ── TAB 4: CAMPAIGNS & ARCS (PIXEL BOSS MONSTERS + GOALS CAPACITY) ────────────

func (a *App) renderCampaignsAndArcs(w, h int) string {
	colW := (w - 4) / 2
	if colW < 40 {
		colW = w - 2
	}

	// Left: Projects ("Boss Campaigns") WITH Live Half-Block Pixel Boss Monster!
	var pLines []string
	if a.projectIdx >= len(a.projects) {
		a.projectIdx = maxIntVal(0, len(a.projects)-1)
	}
	if len(a.projects) == 0 {
		pLines = append(pLines, st.StyleDim.Render("No Boss Campaigns active. Press [n] to spawn a Project Boss!"))
	} else {
		selProj := a.projects[a.projectIdx]
		selTot, selDone := a.projectStoryPoints(selProj.ID)
		selPct := 0
		if selTot > 0 {
			selPct = selDone * 100 / selTot
		}
		if selProj.Status == domain.StatusCompleted {
			selPct = 100
		}
		selBossHP := 100 - selPct

		// Render Pixel Boss Encounter Showcase at top of Projects panel!
		bossSprite := pixel.RenderBossPixelSprite(selProj.ID, selBossHP, a.animTick)
		bossInfo := strings.Join([]string{
			st.Pill(fmt.Sprintf("BOSS #%d", selProj.ID), st.ColDanger, lipgloss.Color("#fff1e8")),
			st.StyleBold.Render(st.Truncate(selProj.Title, maxIntVal(14, colW-24))),
			fmt.Sprintf("HP %s %d%%", st.SmoothBar(float64(selBossHP), maxIntVal(8, colW-32), st.ColDanger), selBossHP),
			st.StyleMuted.Render(fmt.Sprintf("Damage Dealt: %d / %d SP", selDone, selTot)),
			st.StyleGold.Render("Loot: +250 XP · +50..150 ◈"),
		}, "\n")
		pLines = append(pLines, lipgloss.JoinHorizontal(lipgloss.Top, bossSprite, "  ", bossInfo))
		pLines = append(pLines, st.StyleDim.Render(strings.Repeat("─", maxIntVal(10, colW-6))))

		for i, p := range a.projects {
			cur := "  "
			selected := a.campaignPane == 0 && i == a.projectIdx
			if selected {
				cur = st.StyleGold.Render("▶ ")
			}
			tot, dn := a.projectStoryPoints(p.ID)
			pct := 0
			if tot > 0 {
				pct = dn * 100 / tot
			}
			if p.Status == domain.StatusCompleted {
				pct = 100
			}
			bhp := 100 - pct
			pLines = append(pLines, st.SelectedRow(fmt.Sprintf("%s%-20s %s %s",
				cur, st.Truncate(p.Title, 20),
				st.SmoothBar(float64(bhp), 10, st.ColDanger),
				st.StyleMuted.Render(fmt.Sprintf("%3d%% HP", bhp)),
			), st.PanelContentWidth(colW), selected))
		}
	}
	projPanel := st.TitledPanel("👾 BOSS CAMPAIGNS (PROJECTS)", fmt.Sprintf("%d BOSSES", len(a.projects)), strings.Join(pLines, "\n"), colW, a.campaignPane == 0, false)

	// Right: Grand Arcs (Goals) + Weekly Capacity Meter
	var gLines []string
	if a.hud != nil {
		wc := a.hud.WeeklyCapacity
		col := st.ColSuccess
		badge := st.Pill("WITHIN CAP", st.ColSuccess, lipgloss.Color("#071a0e"))
		if wc.Overloaded {
			col = st.ColDanger
			badge = st.Pill("OVERLOADED!", st.ColDanger, lipgloss.Color("#fff1e8"))
		}
		gLines = append(gLines, fmt.Sprintf("Budget %s %.1f/%.1fh  %s",
			st.SmoothBar(float64(wc.UtilizationPct), 10, col), wc.GoalHoursCommitted, wc.GoalBudgetCap, badge))
		gLines = append(gLines, st.StyleDim.Render(strings.Repeat("─", maxIntVal(10, colW-6))))
	}
	if a.goalIdx >= len(a.goals) {
		a.goalIdx = maxIntVal(0, len(a.goals)-1)
	}
	if len(a.goals) == 0 {
		gLines = append(gLines, st.StyleDim.Render("No Grand Arcs yet. Press [l] → [n] to declare a 5-Year or 12-Month Arc."))
	} else {
		for i, g := range a.goals {
			cur := "  "
			selected := a.campaignPane == 1 && i == a.goalIdx
			if selected {
				cur = st.StyleGold.Render("▶ ")
			}
			pct := goalProgressPct(g)
			gLines = append(gLines, st.SelectedRow(fmt.Sprintf("%s%s %s",
				cur, st.PadRight(st.StyleBold.Render(st.Truncate(g.Title, 22)), 22),
				st.Pill(fmt.Sprintf("%.1fh/wk", g.WeeklyHours), st.ColCard, st.ColAccent),
			), st.PanelContentWidth(colW), selected))
			gLines = append(gLines, st.SelectedRow(fmt.Sprintf("    %s %3d%%  %s",
				st.SmoothBar(float64(pct), 14, st.ColGold), pct,
				st.StyleGold.Render("Loot: +1000XP · +300..600◈ + 🏆"),
			), st.PanelContentWidth(colW), selected))
		}
	}
	goalPanel := st.TitledPanel("👑 GRAND ARCS (GOALS)", fmt.Sprintf("%d ARCS", len(a.goals)), strings.Join(gLines, "\n"), colW, a.campaignPane == 1, false)

	keys := st.KeyBar("h/l", "Bosses/Arcs", "j/k", "Select", "n/e", "New/Edit", "+/-", "Goal Metric", "C", "Defeat Boss / Clear Arc", "d", "Delete")
	if w >= 88 {
		return st.JoinPanels(projPanel, goalPanel) + "\n" + keys
	}
	return projPanel + "\n" + goalPanel + "\n" + keys
}

func (a *App) projectStoryPoints(projectID int64) (totalSP int, doneSP int) {
	for _, t := range a.allTasks {
		if t.ProjectID != nil && *t.ProjectID == projectID {
			sp := 1
			if t.StoryPoints != nil && *t.StoryPoints > 0 {
				sp = *t.StoryPoints
			}
			totalSP += sp
			if t.Status == domain.StatusDone {
				doneSP += sp
			}
		}
	}
	return totalSP, doneSP
}

func goalProgressPct(g *domain.Goal) int {
	if g.Status == domain.StatusCompleted {
		return 100
	}
	start := 0.0
	if g.StartValue != nil {
		start = *g.StartValue
	}
	cur := 0.0
	if g.CurrentValue != nil {
		cur = *g.CurrentValue
	}
	target := 100.0
	if g.Target != nil && *g.Target != start {
		target = *g.Target
	}
	if target <= start {
		return 0
	}
	pct := int((cur - start) / (target - start) * 100.0)
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return pct
}

func scrollWindowStart(cursor, total, window int) int {
	if total <= window || cursor < window/2 {
		return 0
	}
	start := cursor - window/2
	if start+window > total {
		start = total - window
	}
	return maxIntVal(0, start)
}

func formatDatePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}
