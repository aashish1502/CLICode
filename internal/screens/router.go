package screens

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/aashish1502/clicode/internal/catalog"
	"github.com/aashish1502/clicode/internal/config"
	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/editor"
	"github.com/aashish1502/clicode/internal/languages"
	"github.com/aashish1502/clicode/internal/layout"
	"github.com/aashish1502/clicode/internal/models"
	tea "github.com/charmbracelet/bubbletea"
)

type screenID int

const (
	titleScreenID screenID = iota
	menuScreenID
	listScreenID
	problemScreenID
	settingsScreenID
	themeScreenID
	completionScreenID
	recoveryScreenID
)

// refresher is implemented by screens whose displayed data can go stale while
// they sit lower in the stack or in the cache — the menu's last-worked-on
// marker, for instance. The router calls Refresh when the screen becomes
// visible again, so the screen keeps its cursor while its data catches up.
type refresher interface {
	Refresh(lastProblemID int) tea.Model
}

// Router is the top-level tea.Model. It owns the screen stack and translates
// navigation messages into pushes and pops.
//
// Navigation is a stack rather than a set of hardcoded transitions: every screen
// knows how to say "go back" without knowing what is behind it, and the app's
// lifecycle is exactly the stack's — when the last screen pops, the app exits.
type Router struct {
	stack         stack
	lastProblemID int
	cfg           config.Config
	cfgErr        error // why config.json could not be read, if it could not
	width         int
	height        int

	// data is the only way the router reaches problems or saved work. It is an
	// interface so the store, and later the API, stay invisible to screens.
	data catalog.Catalog

	// stored is what the database last held for each open problem, so that an
	// autosave with nothing new to write does nothing.
	stored map[int]storedWork

	// interrupted is work left by a run that crashed, until the user has said
	// what to do with it.
	interrupted []models.DraftInfo

	// losing is non-empty while the quit prompt is up.
	losing []string

	// supported is the set of languages the editor may open a buffer in,
	// resolved once at startup. It is static today; when the API supplies it
	// this becomes a refreshable snapshot rather than a constant.
	supported []languages.Language

	// syncing is on while the server is being asked for changes, and syncAnswer
	// while the user is waiting to hear how that went.
	syncing    bool
	syncAnswer bool
	syncedAt   time.Time
}

// autosaveInterval is the most work an unexpected exit can lose.
const autosaveInterval = 10 * time.Second

// storedWork is the unsaved work, language and positions the database has for a
// problem.
type storedWork struct {
	drafts    models.Drafts
	language  string
	positions map[string]models.Position
}

// problemKey identifies the screen for one problem.
func problemKey(id int) Key {
	return Key{ID: problemScreenID, Arg: strconv.Itoa(id)}
}

func NewRouter() Router {
	cfg, cfgErr := config.Load()
	if cfgErr != nil {
		log.Printf("using default settings: %v", cfgErr)
	}
	design.Use(cfg.Theme)
	data := catalog.Open(cfg.APIURL)

	// "Continue where you left off" is now derived from the progress table --
	// the most recently opened problem -- rather than a separately stored id
	// that could disagree with it.
	last, err := data.LastOpened(context.Background())
	if err != nil {
		log.Printf("could not read the last opened problem: %v", err)
	}

	supported, err := languages.NewStatic(cfg.Languages).Supported(context.Background())
	if err != nil {
		// A static catalog cannot fail; an API-backed one can, and when it
		// does the editor still needs something to open.
		log.Printf("language catalog unavailable, falling back to defaults: %v", err)
		supported, _ = languages.NewStatic(nil).Supported(context.Background())
	}

	r := Router{
		lastProblemID: last,
		cfg:           cfg,
		cfgErr:        cfgErr,
		supported:     supported,
		data:          data,
		stored:        map[int]storedWork{},
	}
	if r.interrupted, err = data.Interrupted(context.Background()); err != nil {
		log.Printf("could not check for work left by a crash: %v", err)
	}
	r.stack.reset(Key{ID: titleScreenID}, NewTitleScreen(r.bootReport(), 0, 0))
	return r
}

// bootReport is what the splash screen types out: the state the app actually
// started in.
func (r Router) bootReport() []bootLine {
	settings := bootLine{label: "SETTINGS", value: "OK"}
	if r.cfgErr != nil {
		settings.value, settings.bad = "UNREADABLE, DEFAULTS", true
	}
	database := bootLine{label: "DATABASE", value: "OK"}
	if !r.data.Writable() {
		database.value, database.bad = "UNAVAILABLE, READ ONLY", true
	}

	problems, solved := bootLine{label: "PROBLEMS"}, 0
	last := "NONE"
	items, err := r.data.List(context.Background())
	if err != nil {
		log.Printf("could not list problems at startup: %v", err)
		problems.value, problems.bad = "UNREADABLE", true
	} else {
		for _, p := range items {
			if p.Solved {
				solved++
			}
			if p.Id == r.lastProblemID {
				last = p.Title
			}
		}
		problems.value = fmt.Sprintf("%d LOADED, %d SOLVED", len(items), solved)
	}

	exit := bootLine{label: "LAST EXIT", value: "OK"}
	if len(r.interrupted) > 0 {
		exit.value, exit.bad = "UNEXPECTED", true
	}

	return []bootLine{
		settings,
		database,
		problems,
		{label: "LANGUAGES", value: strconv.Itoa(len(r.supported))},
		{label: "DISPLAY", value: strings.ToUpper(design.Current().Name)},
		{label: "LAST SESSION", value: last},
		exit,
	}
}

// Close releases the catalog. Bubble Tea has no teardown hook, so main calls
// this once the program loop has returned.
func (r Router) Close() error {
	if r.data == nil {
		return nil
	}
	return r.data.Close()
}

func (r Router) Init() tea.Cmd {
	timers := tea.Batch(cursorBlink(), autosaveTick())
	if r.data.Online() {
		timers = tea.Batch(timers, func() tea.Msg { return SyncMsg{} })
	}
	if m, ok := r.stack.current(); ok {
		return tea.Batch(m.Init(), timers)
	}
	return timers
}

func autosaveTick() tea.Cmd {
	return tea.Tick(autosaveInterval, func(time.Time) tea.Msg { return autosaveTickMsg{} })
}

// autosave stores the unsaved work of every open problem, and tells their
// screens if there was anything new to store.
func (r Router) autosave() {
	if !r.data.Writable() {
		return
	}
	ctx := context.Background()
	stored, failed := false, error(nil)
	for _, p := range r.stack.problems() {
		id, drafts := p.problem.ID, p.drafts()
		last := r.stored[id]
		if drafts.Equal(last.drafts) {
			continue
		}
		if err := r.data.SaveDrafts(ctx, id, drafts); err != nil {
			log.Printf("autosave: %v", err)
			failed = err
			continue
		}
		last.drafts = drafts
		r.stored[id] = last
		stored = true
	}
	if stored || failed != nil {
		r.stack.deliverAll(autosavedMsg{At: time.Now(), Err: failed})
	}

	r.savePositions(ctx)

	// Come back in the language being worked in, saved or not. Only the visible
	// problem: recording the others would make them the last one opened.
	if p, ok := r.visibleProblem(); ok && p.language != r.stored[p.problem.ID].language {
		if err := r.data.MarkOpened(ctx, p.problem.ID, p.language); err != nil {
			log.Printf("could not record the language for problem %d: %v", p.problem.ID, err)
			return
		}
		last := r.stored[p.problem.ID]
		last.language = p.language
		r.stored[p.problem.ID] = last
	}
}

// savePositions records where the cursor is in every open problem. Nothing the
// user wrote depends on it, so a failure is only logged.
func (r Router) savePositions(ctx context.Context) {
	for _, p := range r.stack.problems() {
		id := p.problem.ID
		last := r.stored[id]
		moved := map[string]models.Position{}
		for language, position := range p.positions() {
			if position != last.positions[language] {
				moved[language] = position
			}
		}
		if len(moved) == 0 {
			continue
		}
		if err := r.data.SavePositions(ctx, id, moved); err != nil {
			log.Printf("could not record the cursor position: %v", err)
			continue
		}
		last.positions = p.positions()
		r.stored[id] = last
	}
}

func (r Router) visibleProblem() (ProblemScreen, bool) {
	m, _ := r.stack.current()
	p, ok := m.(ProblemScreen)
	return p, ok && p.problem != nil
}

// Shutdown stores unsaved work and records a normal exit. Call it once the
// program has stopped by itself, before Close.
func (r Router) Shutdown() error {
	r.autosave()
	return r.data.EndRun(context.Background())
}

// saveConfig writes the settings and reports how that went. A config file that
// could not be read is left alone: saving would replace whatever is in it with
// defaults.
func (r Router) saveConfig() tea.Cmd {
	err := r.cfgErr
	if err == nil {
		err = config.Save(r.cfg)
	}
	if err != nil {
		log.Printf("could not save settings: %v", err)
	}
	return func() tea.Msg { return SettingSavedMsg{Err: err} }
}

// cursorBlink schedules the next blink. The router keeps the only timer, so
// opening several problems cannot start several.
func cursorBlink() tea.Cmd {
	return tea.Tick(530*time.Millisecond, func(time.Time) tea.Msg { return cursorBlinkMsg{} })
}

func (r Router) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Leaving a screen stores its work first. This runs ahead of everything
	// below because opening the next problem records it as the latest one.
	switch msg.(type) {
	case NavigateToMenuMsg, NavigateToProblemListMsg, NavigateToProblemMsg, NavigateToSettingsMsg, NavigateBackMsg:
		r.autosave()
	}

	switch m := msg.(type) {

	case tea.KeyMsg:
		if len(r.losing) > 0 {
			return r.updateQuitPrompt(m)
		}
		// Deliberately global and handled before anything else, so it still
		// works if a screen stops responding to everything else.
		if m.String() == "ctrl+q" {
			return r.requestQuit()
		}

	case tea.MouseMsg:
		if len(r.losing) > 0 {
			return r, nil // the quit prompt covers what would scroll
		}

	case RequestQuitMsg:
		return r.requestQuit()

	case ResolveRecoveryMsg:
		if err := r.data.ResolveInterrupted(context.Background(), m.Keep); err != nil {
			log.Printf("recovery: %v", err)
			if !m.Keep {
				return r, r.stack.deliver(Key{ID: recoveryScreenID}, recoveryFailedMsg{Err: err})
			}
			// Keeping needs nothing to happen, so failing at it loses nothing.
		}
		r.interrupted = nil
		return r, func() tea.Msg { return NavigateToMenuMsg{} }

	// ── Window resize: every screen on the stack, not just the visible one ────

	case tea.WindowSizeMsg:
		r.width, r.height = m.Width, m.Height
		return r, r.stack.broadcast(m)

	// ── Navigation ───────────────────────────────────────────────────────────

	case NavigateToMenuMsg:
		if len(r.interrupted) > 0 {
			return r.navigate(Key{ID: recoveryScreenID}, Root, func() tea.Model {
				return NewRecoveryScreen(r.interrupted, r.width, r.height)
			})
		}
		// Root: the menu is the bottom of the stack, so reaching it from any
		// depth collapses back to a single frame rather than stacking copies.
		return r.navigate(Key{ID: menuScreenID}, Root, func() tea.Model {
			return NewMenuScreen(r.lastProblemID, r.width, r.height)
		})

	case NavigateToProblemListMsg:
		open := r.stack.push(Key{ID: listScreenID}, Single, func() tea.Model {
			items, err := r.data.List(context.Background())
			s := NewProblemListScreen(items, err, r.lastProblemID, r.width, r.height)
			s.online, s.syncing = r.data.Online(), r.syncing
			return s
		})
		r.reveal()
		if time.Since(r.syncedAt) > syncEvery {
			open = tea.Batch(open, r.startSync(false))
		}
		return r, open

	case SyncMsg:
		cmd := r.startSync(m.Manual)
		return r, cmd

	case syncedMsg:
		r.synced(m)
		return r, nil

	case problemDownloadedMsg:
		return r, r.stack.deliver(problemKey(m.ProblemID), m)

	case ReloadProblemMsg:
		r.autosave()
		p, ok := r.visibleProblem()
		if !ok || p.problem.ID != m.ProblemID || !r.data.Online() {
			return r, nil
		}
		if !p.drafts().Equal(r.stored[m.ProblemID].drafts) {
			return r, nil // it cannot be stored, and the footer says so
		}
		screen := r.problemScreen(m.ProblemID)
		r.stack.replace(problemKey(m.ProblemID), screen)
		return r, screen.Init()

	case NavigateToProblemMsg:
		r.lastProblemID = m.ProblemID
		id := m.ProblemID

		// Recorded here rather than in the build function below, which is
		// skipped when the screen is reused from the stack or the cache.
		if err := r.data.MarkOpened(context.Background(), id, ""); err != nil {
			log.Printf("could not record problem %d as opened: %v", id, err)
		}

		r.forgetOutdated(id)
		return r.navigate(problemKey(id), Single, func() tea.Model { return r.problemScreen(id) })

	case NavigateToSettingsMsg:
		return r.navigate(Key{ID: settingsScreenID}, Single, func() tea.Model {
			return NewSettingsScreen(editor.ParseCompletion(r.cfg.Completion, r.cfg.CompletionWords), r.width, r.height)
		})

	case NavigateToThemeMsg:
		return r.navigate(Key{ID: themeScreenID}, Single, func() tea.Model {
			return NewThemeScreen(r.width, r.height)
		})

	case NavigateToCompletionMsg:
		return r.navigate(Key{ID: completionScreenID}, Single, func() tea.Model {
			return NewCompletionScreen(editor.ParseCompletion(r.cfg.Completion, r.cfg.CompletionWords), r.width, r.height)
		})

	case autosaveTickMsg:
		r.autosave()
		if len(r.losing) > 0 {
			// Still asking. If storing has started to work, there is no longer
			// anything to ask about.
			if r.losing = r.unstored(); len(r.losing) == 0 {
				return r, tea.Quit
			}
		}
		return r, autosaveTick()

	case cursorBlinkMsg:
		cmd := cursorBlink()
		if current, ok := r.stack.current(); ok {
			updated, c := current.Update(m)
			r.stack.replaceCurrent(updated)
			cmd = tea.Batch(cmd, c)
		}
		return r, cmd

	case SetThemeMsg:
		design.Use(m.ID)
		r.cfg.Theme = m.ID
		// Panes keep text that is already coloured. A resize makes every screen
		// on the stack redraw it, and cached ones get one when they return.
		cmd := r.stack.broadcast(tea.WindowSizeMsg{Width: r.width, Height: r.height})
		return r, tea.Batch(cmd, r.saveConfig())

	case SetCompletionMsg:
		r.cfg.Completion = string(m.Value.When)
		r.cfg.CompletionWords = string(m.Value.Words)
		r.stack.deliverAll(m)
		return r, r.saveConfig()

	case SaveSolutionMsg:
		// Screens stay pure: ":w" asks, the router writes, and the outcome
		// comes back as a message the screen can render.
		//
		// The write happens here rather than in the returned command, which
		// would run in the background and could still be going when the app
		// quits. It is one local statement, like the reads done on navigation.
		ctx := context.Background()
		err := r.data.SaveSolution(ctx, m.ProblemID, m.Language, m.Code)
		if err != nil {
			log.Printf("saving problem %d (%s): %v", m.ProblemID, m.Language, err)
		} else {
			// The save removed this draft from the database.
			delete(r.stored[m.ProblemID].drafts.Code, m.Language)
			if merr := r.data.MarkOpened(ctx, m.ProblemID, m.Language); merr != nil {
				log.Printf("could not record the language for problem %d: %v", m.ProblemID, merr)
			}
		}
		saved := SolutionSavedMsg{ProblemID: m.ProblemID, Language: m.Language, Code: m.Code, Err: err}
		return r, func() tea.Msg { return saved }

	case SolutionSavedMsg:
		return r, r.stack.deliver(problemKey(m.ProblemID), m)

	case NavigateBackMsg:
		if r.stack.depth() <= 1 {
			// Nothing behind this screen, so going back means quitting. Checked
			// before popping: the user may yet decide to stay.
			return r.requestQuit()
		}
		cmd, _ := r.stack.pop()
		r.reveal()
		return r, cmd
	}

	// ── Delegate to the visible screen ───────────────────────────────────────

	if m, ok := r.stack.current(); ok {
		updated, cmd := m.Update(msg)
		r.stack.replaceCurrent(updated)
		return r, cmd
	}
	return r, nil
}

// problemScreen builds the screen for a problem from what is stored. If the
// server has a better copy, the screen first waits for that.
func (r *Router) problemScreen(id int) ProblemScreen {
	ctx := context.Background()

	problem, err := r.data.Problem(ctx, id)

	// Reopen in the language this problem was last worked in, and with
	// whatever was saved in each language. Both are best-effort: a
	// failure here costs the convenience, not the problem.
	language := r.cfg.DefaultLanguage
	if last, lerr := r.data.LastLanguage(ctx, id); lerr != nil {
		log.Printf("could not read the last language for problem %d: %v", id, lerr)
	} else if last != "" {
		language = last
	}

	have := models.CopyCurrent
	if err == nil {
		have = r.copyOf(id)
	}
	wait := r.data.Online() && (have == models.CopyOutdated || have == models.CopyMissing)

	saved, serr := r.data.Solutions(ctx, id)
	if serr != nil {
		log.Printf("could not read saved solutions for problem %d: %v", id, serr)
		saved = nil
	}

	drafts, derr := r.data.Drafts(ctx, id)
	if derr != nil {
		log.Printf("could not read drafts for problem %d: %v", id, derr)
	}

	positions, perr := r.data.Positions(ctx, id)
	if perr != nil {
		log.Printf("could not read positions for problem %d: %v", id, perr)
	}

	screen := NewProblemScreen(ProblemArgs{
		Completion: editor.ParseCompletion(r.cfg.Completion, r.cfg.CompletionWords),
		Problem:    problem,
		Err:        err,
		Width:      r.width,
		Height:     r.height,
		Language:   language,
		Supported:  r.supported,
		Saved:      saved,
		Drafts:     drafts,
		Positions:  positions,
		Writable:   r.data.Writable(),
		Clipboard:  editor.SystemClipboard{},
		Have:       have,
		Waiting:    wait,
	})
	if wait {
		screen.start = r.download(id, have)
	}
	r.stored[id] = storedWork{drafts: drafts, language: screen.language, positions: positions}
	return screen
}

func (r Router) View() string {
	m, ok := r.stack.current()
	if !ok || r.width == 0 {
		return "Loading..."
	}
	view := ""
	if len(r.losing) > 0 {
		view = r.quitPromptView()
	} else {
		view = m.View()
	}
	return design.PaintWindow(design.PaintScreen(layout.Fit(view, r.width, r.height)))
}

// navigate pushes a screen and brings it up to date before it is drawn.
func (r Router) navigate(k Key, mode Mode, build func() tea.Model) (tea.Model, tea.Cmd) {
	cmd := r.stack.push(k, mode, build)
	r.reveal()
	return r, cmd
}

// reveal prepares the now-visible screen: refreshes data that may have gone
// stale while it was hidden, and hands it the current terminal size, which it
// will have missed if it was restored from the cache after a resize.
func (r *Router) reveal() {
	m, ok := r.stack.current()
	if !ok {
		return
	}
	if ref, isRefresher := m.(refresher); isRefresher {
		m = ref.Refresh(r.lastProblemID)
	}
	if r.width > 0 && r.height > 0 {
		m, _ = m.Update(tea.WindowSizeMsg{Width: r.width, Height: r.height})
	}
	r.stack.replaceCurrent(m)
}
