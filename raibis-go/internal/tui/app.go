package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/raibis/raibis-go/internal/domain"
	"github.com/raibis/raibis-go/internal/harness"
	"github.com/raibis/raibis-go/internal/service"
	"github.com/raibis/raibis-go/internal/storage"
	"github.com/raibis/raibis-go/internal/tui/overlay"
	st "github.com/raibis/raibis-go/internal/tui/styles"
	"github.com/raibis/raibis-go/internal/vault"
)

const (
	tabDeck = iota
	tabQuests
	tabSprints
	tabCampaigns
	tabRituals
	tabCharacter
	tabSanctuary
	tabHarness
	tabCount
)

var tabNames = [tabCount]string{
	"Command Deck",
	"Quests & Kanban",
	"Sprints",
	"Campaigns & Arcs",
	"Rituals",
	"Character",
	"Sanctuary",
	"Harness",
}

type tickSecondMsg time.Time

type fullStateMsg struct {
	hud         *domain.CharacterHUD
	tasks       []*domain.Task
	goals       []*domain.Goal
	projects    []*domain.Project
	sprints     []*domain.Sprint
	habits      []*domain.Habit
	dataVersion int64
	external    bool
	err         error
}

// App is the root Raibis LifeGame RPG Bubble Tea model.
type App struct {
	store    storage.Storage
	svc      service.TaskService
	habitSvc *service.HabitService
	rpg      *service.RPGService
	vlt      *vault.Vault
	harness  harness.Harness
	dbPath   string

	width         int
	height        int
	currentTab    int
	err           error
	themeOverride string
	fullscreen    bool
	preview       bool
	previewGear   map[string]string
	scrollOffset  int

	// Live HUD & Cached Entities
	hud               *domain.CharacterHUD
	allTasks          []*domain.Task
	goals             []*domain.Goal
	projects          []*domain.Project
	sprints           []*domain.Sprint
	habits            []*domain.Habit
	lastDataVersion   int64
	activeWorkspaceID *int64

	// Overlays & Modals
	capture        overlay.Model
	form           FormModal
	copilot        CoPilotDrawer
	filterActive   bool
	filterInput    textinput.Model
	filterQuery    string
	showHelp       bool
	sprintClearRes *domain.SprintClearResult

	// Floating Toast Banner & Smooth Pixel Animation Clock
	toastMsg string
	toastTTL int
	pulseBit bool
	animTick int

	// Live Pomodoro State
	pomoRunning     bool
	pomoSecondsLeft int
	pomoTaskID      *int64
	pomoTaskTitle   string

	// Per-Tab Cursors & Sub-States
	deckPane        int
	deckTaskIdx     int
	deckHabitIdx    int
	questKanbanMode bool
	questSprintOnly bool
	questProjectIdx int
	questIdx        int
	kanbanCol       int
	kanbanRow       [5]int
	sprintPane      int
	sprintIdx       int
	sprintTaskIdx   int
	campaignPane    int
	projectIdx      int
	goalIdx         int
	habitIdx        int
	charSubMode     int
	charAttrIdx     int
	creatorRowIdx   int
	expandedAttrs   map[int64]bool
	wardrobeSlotIdx int
	profileIdx      int
	sancSubTab      int
	sancShowShop    bool
	shopIdx         int
	rewardIdx       int
	themeIdx        int
	harnessSubTab   int
	harnessIdx      int
	customTypeIdx   int
}

// NewGame constructs the full Raibis LifeGame TUI backed by SQLite WAL, Vault, and any Agent Harness.
func NewGame(store storage.Storage, vlt *vault.Vault, dbPath, harnessFlag string) *App {
	fi := textinput.New()
	fi.Placeholder = "Fuzzy filter quests..."
	fi.CharLimit = 100
	fi.Width = 40

	h := harness.Resolve(harnessFlag, store)
	rpg := service.NewRPGService(store)

	// Apply saved character theme immediately on boot
	if ch, err := store.GetCharacterState(); err == nil && ch != nil && ch.ActiveTheme != "" {
		st.ApplyTheme(ch.ActiveTheme)
	}

	return &App{
		store:         store,
		svc:           service.New(store),
		habitSvc:      service.NewHabitService(store),
		rpg:           rpg,
		vlt:           vlt,
		harness:       h,
		dbPath:        dbPath,
		width:         110,
		height:        34,
		capture:       overlay.New(),
		copilot:       NewCoPilotDrawer(),
		filterInput:   fi,
		expandedAttrs: make(map[int64]bool),
	}
}

// New preserves compatibility with callers passing only a TaskService.
func New(svc service.TaskService) *App {
	return &App{
		svc:           svc,
		width:         110,
		height:        34,
		capture:       overlay.New(),
		copilot:       NewCoPilotDrawer(),
		expandedAttrs: make(map[int64]bool),
	}
}

// SetThemeOverride applies a launch-time palette without changing the saved loadout.
func (a *App) SetThemeOverride(key string) {
	a.themeOverride = key
	if key != "" {
		st.ApplyTheme(key)
	}
}

func (a *App) applySavedTheme(key string) {
	if a.themeOverride == "" && key != "" {
		st.ApplyTheme(key)
	}
}

func (a *App) Init() tea.Cmd {
	return tea.Batch(a.reloadAllCmd(), a.tickCmd())
}

func (a *App) tickCmd() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(t time.Time) tea.Msg {
		return tickSecondMsg(t)
	})
}

func (a *App) reloadAllCmd() tea.Cmd {
	return a.loadStateCmd(false)
}

func (a *App) loadStateCmd(external bool) tea.Cmd {
	return func() tea.Msg {
		if a.store == nil {
			tasks, err := a.svc.List(domain.TaskFilter{})
			goals, _ := a.svc.Goals()
			projs, _ := a.svc.Projects()
			return fullStateMsg{tasks: tasks, goals: goals, projects: projs, err: err}
		}
		dv, _ := a.store.GetDataVersion()
		hud, err := a.rpg.GetHUD()
		if err != nil {
			return fullStateMsg{err: err}
		}
		tasks, _ := a.store.ListTasks(domain.TaskFilter{})
		for _, t := range tasks {
			t.Tags, _ = a.store.GetEntityTags("task", t.ID)
		}
		goals, _ := a.store.ListGoals("")
		projs, _ := a.store.ListProjects("")
		sprints, _ := a.store.ListAllSprints()
		habits, _ := a.habitSvc.ListWithStats()

		return fullStateMsg{
			hud:         hud,
			tasks:       tasks,
			goals:       goals,
			projects:    projs,
			sprints:     sprints,
			habits:      habits,
			dataVersion: dv,
			external:    external,
		}
	}
}

func (a *App) showToast(msg string) {
	a.toastMsg = msg
	a.toastTTL = 6
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// 1. Async messages always processed regardless of active modal
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = m.Width
		a.height = m.Height
		a.capture = a.capture.SetWidth(maxIntVal(40, m.Width-6))
		return a, nil

	case fullStateMsg:
		if m.err != nil {
			a.err = m.err
			return a, nil
		}
		// Detect external XP / Token / Quest changes from Agent Harness (Hermes / MCP / CLI)
		if m.external && a.hud != nil && m.hud != nil && a.hud.Character != nil && m.hud.Character != nil {
			xpDiff := m.hud.Character.TotalXP - a.hud.Character.TotalXP
			tokDiff := m.hud.Character.SovereignTokens - a.hud.Character.SovereignTokens
			mpDiff := m.hud.Character.MasteryPoints - a.hud.Character.MasteryPoints
			switch {
			case xpDiff > 0 && tokDiff > 0:
				a.showToast(fmt.Sprintf("⚡ %s Sync: +%d XP  +%.2f MP  +%d ◈!", a.harness.DisplayName(), xpDiff, mpDiff, tokDiff))
			case xpDiff > 0:
				a.showToast(fmt.Sprintf("⚡ %s Sync: +%d XP  +%.2f MP!", a.harness.DisplayName(), xpDiff, mpDiff))
			case tokDiff != 0:
				a.showToast(fmt.Sprintf("⚡ %s Sync: %+d ◈ Tokens!", a.harness.DisplayName(), tokDiff))
			default:
				a.showToast(fmt.Sprintf("⚡ Quest State Updated via %s", a.harness.DisplayName()))
			}
		}
		a.hud = m.hud
		a.allTasks = m.tasks
		a.goals = m.goals
		a.projects = m.projects
		a.sprints = m.sprints
		a.habits = m.habits
		if m.dataVersion > 0 {
			a.lastDataVersion = m.dataVersion
		}
		if a.hud != nil && a.hud.Character != nil && a.hud.Character.ActiveTheme != "" {
			a.applySavedTheme(a.hud.Character.ActiveTheme)
		}
		return a, nil

	case tickSecondMsg:
		a.animTick++
		var cmds []tea.Cmd
		cmds = append(cmds, a.tickCmd())

		// Run 1-second logic (Pomodoro countdown, Toast TTL, SQLite PRAGMA data_version poll) every 4th 250ms frame
		if a.animTick%4 == 0 {
			a.pulseBit = !a.pulseBit
			if a.toastTTL > 0 {
				a.toastTTL--
				if a.toastTTL == 0 {
					a.toastMsg = ""
				}
			}

			// Tick live Pomodoro timer
			if a.pomoRunning && a.pomoSecondsLeft > 0 {
				a.pomoSecondsLeft--
				if a.pomoSecondsLeft <= 0 {
					a.pomoRunning = false
					if a.rpg != nil {
						toast, err := a.rpg.AwardPomodoro(a.pomoTaskID, 25)
						if err == nil && toast != nil {
							a.showToast("🍅 25m Focus Complete! " + toast.Summary)
						}
						cmds = append(cmds, a.reloadAllCmd())
					}
				}
			}

			// Poll PRAGMA data_version for <1s live cross-process reactivity with Hermes / MCP
			if a.store != nil {
				if dv, err := a.store.GetDataVersion(); err == nil && a.lastDataVersion != 0 && dv != a.lastDataVersion {
					a.lastDataVersion = dv
					cmds = append(cmds, a.loadStateCmd(true))
				} else if a.lastDataVersion == 0 {
					a.lastDataVersion = dv
				}
			}
		}
		return a, tea.Batch(cmds...)

	case CoPilotReplyMsg:
		a.copilot.Busy = false
		if m.Err != nil {
			a.copilot.Response = "⚠ " + m.Err.Error()
		} else {
			a.copilot.Response = m.Reply
		}
		return a, a.reloadAllCmd()

	case CoPilotSwitchHarnessMsg:
		if a.store != nil {
			_ = a.store.SetSetting("agent_harness", m.NextDriverID)
		}
		a.harness = harness.Resolve(m.NextDriverID, a.store)
		a.showToast(fmt.Sprintf("🤖 Switched Co-Pilot Harness → %s (%s)", a.harness.DisplayName(), a.harness.ID()))
		return a, nil

	case editorFinishedMsg:
		if m.err != nil {
			a.showToast("Editor error: " + m.err.Error())
		} else {
			a.showToast("✓ Synced Markdown changes from $EDITOR")
		}
		return a, a.reloadAllCmd()
	}

	// 2. Intercept Overlays & Modals in priority order
	if a.sprintClearRes != nil {
		if km, ok := msg.(tea.KeyMsg); ok {
			if km.String() == "enter" || km.String() == "esc" || km.String() == " " {
				a.sprintClearRes = nil
			}
		}
		return a, nil
	}

	if a.showHelp {
		if km, ok := msg.(tea.KeyMsg); ok {
			switch km.String() {
			case "?", "esc", "q":
				a.showHelp = false
				a.scrollOffset = 0
			case "pgdown", "down":
				a.scrollOffset += maxIntVal(1, a.height-6)
			case "pgup", "up":
				a.scrollOffset = maxIntVal(0, a.scrollOffset-maxIntVal(1, a.height-6))
			}
		}
		return a, nil
	}

	if a.form.Visible {
		var cmd tea.Cmd
		a.form, cmd = a.form.Update(msg)
		if sub, ok := msg.(FormSubmitMsg); ok {
			return a, tea.Batch(cmd, a.handleFormSubmit(sub))
		}
		return a, cmd
	}
	if sub, ok := msg.(FormSubmitMsg); ok {
		return a, a.handleFormSubmit(sub)
	}

	if a.copilot.Visible {
		var cmd tea.Cmd
		a.copilot, cmd = a.copilot.Update(msg, a.harness, a.hud, a.dbPath)
		return a, cmd
	}

	if a.capture.Visible() {
		var cmd tea.Cmd
		a.capture, cmd = a.capture.Update(msg)
		switch m := msg.(type) {
		case overlay.SubmitMsg:
			created, err := a.svc.QuickCapture(m.Input)
			if err != nil {
				a.showToast("Capture error: " + err.Error())
			} else {
				sp := 1
				if created.StoryPoints != nil {
					sp = *created.StoryPoints
				}
				a.showToast(fmt.Sprintf("Captured Quest #%d (%d SP): %s", created.ID, sp, created.Title))
			}
			return a, tea.Batch(cmd, a.reloadAllCmd())
		}
		return a, cmd
	}

	if a.filterActive {
		if km, ok := msg.(tea.KeyMsg); ok {
			switch km.String() {
			case "enter", "esc":
				if km.String() == "esc" {
					a.filterQuery = ""
					a.filterInput.SetValue("")
				} else {
					a.filterQuery = a.filterInput.Value()
				}
				a.filterActive = false
				a.filterInput.Blur()
				return a, nil
			}
		}
		var cmd tea.Cmd
		a.filterInput, cmd = a.filterInput.Update(msg)
		a.filterQuery = a.filterInput.Value()
		return a, cmd
	}

	// 3. Global Keybindings
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "pgdown":
			a.scrollOffset += maxIntVal(1, a.height-6)
			return a, nil
		case "pgup":
			a.scrollOffset = maxIntVal(0, a.scrollOffset-maxIntVal(1, a.height-6))
			return a, nil
		case "f":
			if a.currentTab == tabCharacter || a.currentTab == tabSanctuary {
				a.fullscreen = !a.fullscreen
				a.scrollOffset = 0
				return a, nil
			}
		case "esc":
			if a.fullscreen {
				a.fullscreen = false
				a.scrollOffset = 0
				return a, nil
			}
		case "D":
			if a.currentTab == tabCharacter || a.currentTab == tabSanctuary {
				a.SetDesignPreview(!a.preview)
				return a, nil
			}
		}
		switch {
		case key.Matches(km, Keys.Quit):
			return a, tea.Quit
		case key.Matches(km, Keys.CoPilot):
			a.copilot = a.copilot.Toggle()
			return a, nil
		case key.Matches(km, Keys.Help):
			a.scrollOffset = 0
			a.showHelp = true
			return a, nil
		case key.Matches(km, Keys.Capture):
			a.capture = a.capture.Open()
			return a, nil
		case key.Matches(km, Keys.Filter):
			a.filterActive = true
			a.filterInput.Focus()
			return a, nil
		case key.Matches(km, Keys.TabNext):
			a.scrollOffset = 0
			a.fullscreen = false
			a.currentTab = (a.currentTab + 1) % tabCount
			return a, nil
		case key.Matches(km, Keys.TabPrev):
			a.scrollOffset = 0
			a.fullscreen = false
			a.currentTab = (a.currentTab - 1 + tabCount) % tabCount
			return a, nil
		case key.Matches(km, Keys.View1):
			a.currentTab = tabDeck
			a.fullscreen = false
			a.scrollOffset = 0
			return a, nil
		case key.Matches(km, Keys.View2):
			a.currentTab = tabQuests
			a.fullscreen = false
			a.scrollOffset = 0
			return a, nil
		case key.Matches(km, Keys.View3):
			a.currentTab = tabSprints
			a.fullscreen = false
			a.scrollOffset = 0
			return a, nil
		case key.Matches(km, Keys.View4):
			a.currentTab = tabCampaigns
			a.fullscreen = false
			a.scrollOffset = 0
			return a, nil
		case key.Matches(km, Keys.View5):
			a.currentTab = tabRituals
			a.fullscreen = false
			a.scrollOffset = 0
			return a, nil
		case key.Matches(km, Keys.View6):
			a.currentTab = tabCharacter
			a.fullscreen = false
			a.scrollOffset = 0
			return a, nil
		case key.Matches(km, Keys.View7):
			a.currentTab = tabSanctuary
			a.fullscreen = false
			a.scrollOffset = 0
			return a, nil
		case key.Matches(km, Keys.View8):
			a.currentTab = tabHarness
			a.fullscreen = false
			a.scrollOffset = 0
			return a, nil
		default:
			return a.handleTabKey(km)
		}
	}

	return a, nil
}

// ── Persistent 3-Line Top Game HUD & View Composition ─────────────────────────

func (a *App) renderPersistentHUD() string {
	if a.hud == nil || a.hud.Character == nil {
		return st.StyleHeader.Render("⚔ RAIBIS LIFEGAME TUI — Initializing SQLite WAL Engine...")
	}
	ch := a.hud.Character
	tier := a.hud.Tier

	xpPct := 0.0
	if ch.NextLevelXP > 0 {
		xpPct = float64(ch.CurrentLevelXP) * 100.0 / float64(ch.NextLevelXP)
	}
	hpPct := float64(ch.HP) * 100.0 / float64(maxIntVal(1, ch.MaxHP))
	hpCol := st.ColSuccess
	if hpPct <= 30 {
		hpCol = st.ColDanger
	} else if hpPct <= 65 {
		hpCol = st.ColWarning
	}

	stars := ""
	if ch.PrestigeStars > 0 {
		stars = " " + strings.Repeat("★", ch.PrestigeStars)
	}

	// Line 1: PICO-8 Operator Capsule | Smooth XP Bar | Smooth HP Bar | 5-Year Mastery | Sovereign Tokens
	line1Parts := []string{
		st.Pill(fmt.Sprintf("%s %s%s", tier.BadgeSymbol, ch.CharacterName, stars), st.ColGold, lipgloss.Color("#120824")),
		fmt.Sprintf("LV.%-2d %s %s", ch.Level, st.SmoothBar(xpPct, 9, st.ColAccent), st.StyleMuted.Render(fmt.Sprintf("%d/%d", ch.CurrentLevelXP, ch.NextLevelXP))),
		fmt.Sprintf("HP %s %s", st.SmoothBar(hpPct, 7, hpCol), st.StyleBold.Render(fmt.Sprintf("%d", ch.HP))),
		st.Pill(fmt.Sprintf("◈ %.1f/1825 MP", ch.MasteryPoints), st.ColSurfaceRaised, st.ColAccent),
		st.Pill(fmt.Sprintf("◈ %d", ch.SovereignTokens), st.ColSurfaceRaised, st.ColGold),
	}
	line1 := strings.Join(line1Parts, "  ")

	// Line 2: Active Buff / Burnout | Daily MP Pacing | Weekly Goal Capacity | Live Pomodoro | Co-Pilot Harness
	buffText := st.Pill(fmt.Sprintf("⚡ %.2fx XP", a.hud.EffectiveXPMult), st.ColSurfaceRaised, st.ColMuted)
	flowOverdrive := false
	if ch.BurnoutActive || ch.HP <= 0 {
		buffText = st.Pill("🔥 BURNOUT 0.85x", st.ColDanger, lipgloss.Color("#fff1e8"))
	} else if len(a.hud.ActiveBuffs) > 0 {
		b := a.hud.ActiveBuffs[0]
		remDays := int(math.Ceil(time.Until(b.ExpiresAt).Hours() / 24.0))
		if remDays < 1 {
			remDays = 1
		}
		if b.Name == "FLOW OVERDRIVE" {
			flowOverdrive = true
			glyph := "✦"
			if a.pulseBit {
				glyph = "⚡"
			}
			buffText = st.Pill(fmt.Sprintf("%s %s %.2fx (%dd)", glyph, b.Name, b.XPMultiplier, remDays), st.ColGold, lipgloss.Color("#120824"))
		} else {
			buffText = st.Pill(fmt.Sprintf("⚡ %s %.2fx (%dd)", b.Name, b.XPMultiplier, remDays), st.ColSuccess, lipgloss.Color("#071a0e"))
		}
	}

	pomoText := st.StyleDim.Render("🍅 [p] Focus")
	if a.pomoRunning || a.pomoSecondsLeft > 0 {
		mm := a.pomoSecondsLeft / 60
		ss := a.pomoSecondsLeft % 60
		stateIcon := "⏸"
		if a.pomoRunning {
			stateIcon = "🍅"
		}
		pomoText = st.Pill(fmt.Sprintf("%s %02d:%02d %s", stateIcon, mm, ss, st.Truncate(a.pomoTaskTitle, 14)), st.ColWarning, lipgloss.Color("#120824"))
	}

	capCol := st.StyleMuted
	if a.hud.WeeklyCapacity.Overloaded {
		capCol = st.StyleDanger
	}
	capText := capCol.Render(fmt.Sprintf("Load %.1f/%.0fh", a.hud.WeeklyCapacity.GoalHoursCommitted, a.hud.WeeklyCapacity.GoalBudgetCap))
	dailyMP := st.StyleMuted.Render(fmt.Sprintf("Today %.2f/%.2f MP", a.hud.EarnedMPToday, a.hud.DailyMPCap))

	harnessName := "Hermes"
	if a.harness != nil {
		harnessName = a.harness.DisplayName()
	}
	copilotBadge := st.Pill(fmt.Sprintf("🤖 %s ^H", harnessName), st.ColSurfaceRaised, st.ColAccent)

	line2 := strings.Join([]string{buffText, dailyMP, capText, pomoText, copilotBadge}, "  ")

	return st.TitledPanel(
		fmt.Sprintf("🚀 RAIBIS LIFEGAME · TIER %s %s", tier.Roman, strings.ToUpper(tier.Title)),
		fmt.Sprintf("SEASON %d", ch.Season),
		line1+"\n"+line2,
		maxIntVal(18, a.width-1),
		true,
		flowOverdrive,
	)
}

func (a *App) renderTabBar() string {
	shortNames := [tabCount]string{"Deck", "Quests", "Sprint", "Arcs", "Rituals", "Avatar", "Citadel", "Harness"}
	width := maxIntVal(1, a.width)
	names := tabNames
	gutter := " "
	// Each tab takes one cell for the shortcut, plus a space when it has a label.
	trackWidth := func(names [tabCount]string) int {
		total := tabCount + (tabCount-1)*len(gutter)
		for _, name := range names {
			if name != "" {
				total += 1 + lipgloss.Width(name)
			}
		}
		return total
	}
	if trackWidth(names) > width {
		names = shortNames
	}
	if trackWidth(names) > width {
		names = [tabCount]string{}
		names[a.currentTab] = shortNames[a.currentTab]
		if trackWidth(names) > width {
			names[a.currentTab] = ""
		}
		if trackWidth(names) > width {
			gutter = ""
		}
	}

	keyStyle := lipgloss.NewStyle().Foreground(st.ColMuted).Background(st.ColSurfaceRaised)
	activeKey := keyStyle.Foreground(st.ColBg).Background(st.ColAccent).Bold(true)
	labelStyle := lipgloss.NewStyle().Foreground(st.ColMuted)
	profile := lipgloss.ColorProfile()
	var items []string
	for i, name := range names {
		key := fmt.Sprint(i + 1)
		item := keyStyle.Render(key)
		label := labelStyle.Render(name)
		if i == a.currentTab {
			item = activeKey.Render(key)
			// One SGR run covers the complete name, including internal spaces.
			label = profile.String(name).Bold().Underline().Foreground(profile.Color(string(st.ColText))).String()
		}
		if name != "" {
			item += " " + label
		}
		items = append(items, item)
	}
	nav := strings.Join(items, gutter)
	// When the terminal has fewer than eight columns, keep the active shortcut visible.
	if width < tabCount {
		nav = items[a.currentTab]
	}
	toast := ""
	if a.toastMsg != "" {
		label := "★ " + a.toastMsg
		pill := st.Pill(label, st.ColSurfaceRaised, st.ColGold)
		if lipgloss.Width(nav)+1+lipgloss.Width(pill) <= width {
			nav += " " + pill
		} else {
			toast = "\n" + st.Pill(ansi.Truncate(label, maxIntVal(1, width-2*st.CellInset), "…"), st.ColSurfaceRaised, st.ColGold)
		}
	}
	return st.SurfaceLine(nav, width, st.ColSurface) + toast
}

func (a *App) View() string {
	if a.err != nil {
		return st.StyleDanger.Render("Fatal Error: "+a.err.Error()) + "\n\nPress q to quit."
	}

	hudView := a.renderPersistentHUD()
	tabBar := a.renderTabBar()

	bodyH := maxIntVal(14, a.height-lipgloss.Height(hudView)-lipgloss.Height(tabBar)-2)
	var content string
	switch a.currentTab {
	case tabDeck:
		content = a.renderCommandDeck(a.width, bodyH)
	case tabQuests:
		content = a.renderQuestsAndKanban(a.width, bodyH)
	case tabSprints:
		content = a.renderSprintsView(a.width, bodyH)
	case tabCampaigns:
		content = a.renderCampaignsAndArcs(a.width, bodyH)
	case tabRituals:
		content = a.renderRitualsView(a.width, bodyH)
	case tabCharacter:
		content = a.renderCharacterView(a.width, bodyH)
	case tabSanctuary:
		content = a.renderSanctuaryView(a.width, bodyH)
	case tabHarness:
		content = a.renderHarnessView(a.width, bodyH)
	}

	if a.fullscreen && (a.currentTab == tabCharacter || a.currentTab == tabSanctuary) {
		content = a.renderArtFullscreen()
		hudView, tabBar = "", ""
	}

	// Render active modal/overlay if open
	if a.sprintClearRes != nil {
		content = RenderSprintClearModal(a.sprintClearRes, a.width)
	} else if a.showHelp {
		content = RenderHelpModal(a.width)
	} else if a.form.Visible {
		content = a.form.View()
	}

	var sections []string
	if hudView != "" {
		sections = append(sections, hudView)
	}
	if tabBar != "" {
		sections = append(sections, tabBar)
	}
	sections = append(sections, content)

	if a.filterActive {
		sections = append(sections, st.StyleActiveBorder.Copy().Padding(0, 1).Render(st.StyleAccent.Render("Filter / ")+a.filterInput.View()))
	}
	if cv := a.capture.View(); cv != "" {
		sections = append(sections, cv)
	}
	if a.copilot.Visible {
		sections = append(sections, a.copilot.View(a.harness, a.width))
	}

	screen := a.fitScreen(strings.Join(sections, "\n"))
	lines := strings.Split(screen, "\n")
	for i, line := range lines {
		surface := st.ColBg
		if i == len(lines)-1 {
			surface = st.ColSurface
		}
		lines[i] = st.SurfaceLine(line, maxIntVal(1, a.width), surface)
	}
	return strings.Join(lines, "\n")
}
