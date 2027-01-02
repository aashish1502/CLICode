package screens

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"
	"time"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/editor"
	"github.com/aashish1502/clicode/internal/languages"
	"github.com/aashish1502/clicode/internal/layout"
	"github.com/aashish1502/clicode/internal/models"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type pane int

const (
	problemPane pane = iota
	editorPane
)

// tab is what the left pane is showing.
type tab int

const (
	descriptionTab tab = iota
	testsTabID
	submissionsTab
)

var tabNames = []string{"PROBLEM", "TESTS", "SUBMISSIONS"}

type ProblemScreen struct {
	activePane pane
	problem    *models.Problem

	// language is the current buffer's language id; supported is the set the
	// judge accepts, which is deliberately NOT limited to the languages this
	// problem ships starter code for.
	language  string
	supported []languages.Language

	// langEdits is the buffer for each language, except that the one on screen
	// lives in codeEditor. savedCode is what ":w" last wrote for each. Work is
	// unsaved when the two differ.
	langEdits   map[string]string
	savedCode   map[string]string
	places      map[string]models.Position // where the user was, by language; see positions
	testDrafts  map[int]models.TestCase    // restored edits, until the tab exists
	autosavedAt time.Time
	autosaveErr error

	width              int
	height             int
	tab                tab
	problemDescription viewport.Model
	tests              testsTab
	submissions        viewport.Model
	codeEditor         editor.VimEditor
	ready              bool
	err                error

	// vim-style command input (activated by ":" in normal mode)
	cmdMode bool
	cmdBuf  string

	// status is the transient line shown after a command -- "written", or why
	// it could not be. Cleared on the next keypress.
	status string

	// leaveAfterSave is set by ":wq": go back once the save is known to have
	// worked. A keypress before then cancels it.
	leaveAfterSave bool

	// writable is false when the catalog has no database behind it, so ":w"
	// can say so instead of appearing to work.
	writable bool

	// have is what this computer has of the problem's text, and why is the
	// reason a download failed.
	have models.Copy
	why  string

	// waiting is what to build the screen from once the download that start
	// began is over. The screen has no problem until then.
	waiting *ProblemArgs
	start   tea.Cmd

	// picker is the modal language list, opened with ctrl+l.
	picker languagePicker

	clipboard  editor.Clipboard
	completion editor.Completion

	// selected is the text picked out with the mouse in the left pane.
	// selecting is on while the button is down, and selectingCode says which
	// pane it went down in.
	selected      textSelection
	selecting     bool
	selectingCode bool
}

// ProblemArgs is everything the router hands a problem screen.
//
// A struct rather than positional parameters: the list grew past the point
// where NewProblemScreen(p, nil, 80, 24, "python", langs, nil, true) told a
// reader anything, and the two trailing values are exactly the kind that get
// silently transposed.
type ProblemArgs struct {
	Problem *models.Problem
	// Err is whatever the catalog returned when loading Problem. Non-nil means
	// the screen renders an error card instead of the split pane.
	Err           error
	Width, Height int

	// Language is the buffer to open in: the problem's last-used language when
	// there is one, otherwise the configured default.
	Language string
	// Supported is the set the judge accepts -- deliberately not limited to the
	// languages this problem ships starter code for.
	Supported []languages.Language

	// Saved holds buffers already persisted for this problem, keyed by
	// language. They take precedence over the code stub, so reopening returns
	// the user to their own work rather than starting over.
	Saved map[string]string

	// Drafts is work left unsaved last time. It takes precedence over Saved.
	Drafts models.Drafts

	// Positions is where the user was in each language last time.
	Positions map[string]models.Position

	// Writable is false when the catalog has no database behind it, so ":w"
	// can say so rather than appearing to work.
	Writable bool

	// Clipboard is what yy, dd, p and the mouse use. Nil keeps yanks inside the
	// editor.
	Clipboard editor.Clipboard

	// Completion says when the editor suggests words, and which.
	Completion editor.Completion

	// Have is what Problem is missing, if anything. Why says how getting the
	// rest failed, and Waiting that it is still being tried.
	Have    models.Copy
	Why     string
	Waiting bool
}

func NewProblemScreen(a ProblemArgs) ProblemScreen {
	if a.Waiting {
		return ProblemScreen{waiting: &a, width: a.Width, height: a.Height}
	}
	s := ProblemScreen{
		activePane: problemPane,
		langEdits:  make(map[string]string),
		savedCode:  make(map[string]string),
		places:     make(map[string]models.Position),
		testDrafts: a.Drafts.Tests,
		width:      a.Width,
		height:     a.Height,
		err:        a.Err,
		problem:    a.Problem,
		supported:  a.Supported,
		writable:   a.Writable,
		clipboard:  a.Clipboard,
		completion: a.Completion,
		have:       a.Have,
		why:        a.Why,
	}
	for lang, code := range a.Saved {
		s.savedCode[lang] = editor.NormalizeNewlines(code)
		s.langEdits[lang] = s.savedCode[lang]
	}
	for lang, code := range a.Drafts.Code {
		s.langEdits[lang] = editor.NormalizeNewlines(code)
	}
	maps.Copy(s.places, a.Positions)
	s.language = s.initialLanguage(a.Language)

	if a.Width > 0 && a.Height > 0 && a.Err == nil && a.Problem != nil {
		s = s.initViewports()
	}

	return s
}

// initialLanguage picks the buffer to open on: the configured default when the
// judge accepts it, otherwise a language this problem ships starter code for,
// otherwise the first supported one. Preferring a stubbed language is a
// convenience only — it never restricts what can be selected afterwards.
func (s ProblemScreen) initialLanguage(preferred string) string {
	langs := s.languageSet()

	for _, l := range langs {
		if l.ID == preferred {
			return l.ID
		}
	}
	if s.problem != nil {
		stubbed := s.problem.AvailableLanguages()
		for _, l := range langs {
			for _, id := range stubbed {
				if l.ID == id {
					return l.ID
				}
			}
		}
	}
	return langs[0].ID
}

// splitMinWidth is the narrowest terminal that fits both panes side by side.
// Below it the active pane gets the whole width and ctrl+w switches.
const splitMinWidth = 80

func (s ProblemScreen) split() bool { return s.width >= splitMinWidth }

// paneWidths returns the outer width of each pane, borders included.
func (s ProblemScreen) paneWidths() (problem, code int) {
	if !s.split() {
		return s.width, s.width
	}
	return s.width / 2, s.width - s.width/2
}

func (s ProblemScreen) initViewports() ProblemScreen {
	s.problemDescription = viewport.New(0, 0)
	s.tests = newTestsTab(s.problem.TestCases, s.testDrafts)
	s.submissions = viewport.New(0, 0)
	s.codeEditor = editor.New(0, 0).WithClipboard(s.clipboard).SetCompletion(s.completion)
	s.codeEditor = s.codeEditor.SetValue(s.stubForLang(s.language)).SetLanguage(s.language)

	s.ready = true
	s = s.resize()
	s.codeEditor = s.codeEditor.SetPosition(s.places[s.language])
	return s
}

// resize fits both panes to the terminal, rewrapping the description.
func (s ProblemScreen) resize() ProblemScreen {
	problemWidth, codeWidth := s.paneWidths()
	bodyHeight := layout.BodyHeight(s.height)

	w, h := layout.Inner(problemWidth, bodyHeight)
	s.problemDescription.Width, s.problemDescription.Height = w, h
	if s.hasText() {
		s.problemDescription.SetContent(describe(s.problem, w))
	} else {
		s.problemDescription.SetContent(s.describeMissing(w))
	}
	s.tests = s.tests.resize(w, h)
	s.submissions.Width, s.submissions.Height = w, h
	s.submissions.SetContent(describeSubmissions(s.problem.Submissions, w))

	s.codeEditor = s.codeEditor.SetSize(layout.Inner(codeWidth, bodyHeight))
	return s
}

// stubForLang is what a language's buffer opens with: work already done in it,
// or failing that a starting point.
func (s ProblemScreen) stubForLang(lang string) string {
	if edited, ok := s.langEdits[lang]; ok {
		return edited
	}
	return s.savedOrStub(lang)
}

// savedOrStub is a language's text with no unsaved changes in it.
func (s ProblemScreen) savedOrStub(lang string) string {
	if saved, ok := s.savedCode[lang]; ok {
		return saved
	}
	if s.problem == nil {
		return ""
	}
	if stub, ok := s.problem.GetCodeStub(lang); ok {
		return editor.NormalizeNewlines(stub)
	}
	// No starter code for this language — open a comment in that language
	// rather than a "//" that would be a syntax error in half of them.
	return languages.Get(lang).FallbackStub()
}

// drafts collects everything the user would lose if the app stopped now.
func (s ProblemScreen) drafts() models.Drafts {
	d := models.Drafts{Code: map[string]string{}, Tests: s.testDrafts}
	for lang, code := range s.langEdits {
		if code != s.savedOrStub(lang) {
			d.Code[lang] = code
		}
	}
	if s.ready {
		delete(d.Code, s.language)
		if s.unsaved() {
			d.Code[s.language] = s.codeEditor.Value()
		}
		// Without the test cases there is nothing to show edits to them on, but
		// they are still the user's.
		if s.hasText() {
			d.Tests = s.tests.withFields()
		}
	}
	return d
}

func (s ProblemScreen) hasDrafts() bool { return !s.drafts().Equal(models.Drafts{}) }

// unsaved reports whether the buffer on screen has changes ":w" has not written.
func (s ProblemScreen) unsaved() bool {
	return s.ready && s.codeEditor.Value() != s.savedOrStub(s.language)
}

// languageSet is what the editor can cycle through: every language the judge
// accepts, plus any this problem ships a stub for that the catalog has not heard
// of. It is never narrowed to the stubbed set — a judge that takes Kotlin takes
// it whether or not this problem has Kotlin starter code.
func (s ProblemScreen) languageSet() []languages.Language {
	set := s.supported
	if len(set) == 0 {
		set, _ = languages.NewStatic(nil).Supported(context.Background())
	}
	if s.problem != nil {
		set = languages.Union(set, s.problem.AvailableLanguages())
	}

	// Anything the user already has a buffer in belongs in the list even if the
	// configured set no longer contains it. Otherwise saving a solution in a
	// language and then narrowing config would strand that work somewhere the
	// picker cannot reach.
	return languages.Union(set, s.savedLanguages())
}

// savedLanguages is the languages this problem has a buffer for, sorted so the
// list stays stable between renders.
func (s ProblemScreen) savedLanguages() []string {
	ids := make([]string, 0, len(s.langEdits))
	for id := range s.langEdits {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// positions is where the user is in every language they have been in.
func (s ProblemScreen) positions() map[string]models.Position {
	out := maps.Clone(s.places)
	if s.ready {
		out[s.language] = s.codeEditor.Position()
	}
	return out
}

// setLanguage swaps the buffer to another language, stashing the current one's
// edits first so switching away and back does not lose work.
func (s ProblemScreen) setLanguage(id string) ProblemScreen {
	if id == "" || id == s.language {
		return s
	}
	s.langEdits[s.language] = s.codeEditor.Value()
	s.places[s.language] = s.codeEditor.Position()
	s.language = id
	s.codeEditor = s.codeEditor.SetValue(s.stubForLang(id)).SetLanguage(id).SetPosition(s.places[id])
	return s
}

// openLanguagePicker builds the modal over everything selectable, marking the
// languages this problem ships starter code for.
func (s ProblemScreen) openLanguagePicker() ProblemScreen {
	var stubbed []string
	if s.problem != nil {
		stubbed = s.problem.AvailableLanguages()
	}
	s.picker = openPicker(s.languageSet(), stubbed, s.language)
	return s
}

// runCmd processes a ":<cmd>" and returns the resulting model + command.
func (s ProblemScreen) runCmd(cmd string) (ProblemScreen, tea.Cmd) {
	cmd = strings.TrimSpace(cmd)
	switch cmd {
	case "q", "q!":
		return s, func() tea.Msg { return NavigateToMenuMsg{} }
	case "e!":
		s.langEdits[s.language] = s.savedOrStub(s.language)
		s.codeEditor = s.codeEditor.Replace(s.langEdits[s.language])
		s.status = "back to starter code"
		if _, ok := s.savedCode[s.language]; ok {
			s.status = "back to last save"
		}
		return s, nil
	case "w", "wq", "x":
		saved, save := s.save()
		if cmd == "w" {
			return saved, save
		}
		// :wq and :x leave only when SolutionSavedMsg reports success. With no
		// save under way there is nothing to wait for, so stay and show why.
		saved.leaveAfterSave = save != nil
		return saved, save
	}
	s.status = "not an editor command: :" + cmd
	return s, nil
}

// save emits a write for the current buffer. The router does the writing --
// this screen never touches the database.
func (s ProblemScreen) save() (ProblemScreen, tea.Cmd) {
	if s.problem == nil {
		s.status = "nothing to write"
		return s, nil
	}
	if !s.writable {
		s.status = "cannot write: no database (see clicode.log)"
		return s, nil
	}

	// Keep the in-memory copy in step with what was sent, so switching
	// language and back shows the same text even before the write lands.
	code := s.codeEditor.Value()
	s.langEdits[s.language] = code
	s.status = "writing..."

	id, lang := s.problem.ID, s.language
	return s, func() tea.Msg {
		return SaveSolutionMsg{ProblemID: id, Language: lang, Code: code}
	}
}

func (s ProblemScreen) Init() tea.Cmd { return s.start }

func (s ProblemScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if s.waiting != nil {
		return s.updateWaiting(msg)
	}
	switch msg := msg.(type) {
	case problemOutdatedMsg:
		if s.hasText() {
			s.have = models.CopyOutdated
		}
		return s, nil

	case tea.WindowSizeMsg:
		s.width = msg.Width
		s.height = msg.Height
		s = s.clearSelection() // the text is about to be wrapped again

		if !s.ready && s.err == nil && s.problem != nil {
			s = s.initViewports()
			return s, nil
		}
		if s.ready {
			s = s.resize()
		}
		return s, nil

	case autosavedMsg:
		s.autosavedAt, s.autosaveErr = msg.At, msg.Err
		return s, nil

	case SetCompletionMsg:
		s.completion = msg.Value
		s.codeEditor = s.codeEditor.SetCompletion(msg.Value)
		return s, nil

	case cursorBlinkMsg:
		s.codeEditor = s.codeEditor.Blink(!s.picker.open && !s.cmdMode)
		return s, nil

	case SolutionSavedMsg:
		leave := s.leaveAfterSave
		s.leaveAfterSave = false
		if msg.Err != nil {
			s.status = "write failed: " + rootCause(msg.Err)
			return s, nil
		}
		s.savedCode[msg.Language] = msg.Code
		s.status = fmt.Sprintf("written (%s)", msg.Language)
		if leave {
			return s, func() tea.Msg { return NavigateBackMsg{} }
		}
		return s, nil

	case tea.MouseMsg:
		switch lines := wheel(msg); {
		case !s.ready || s.picker.open:
			return s, nil
		case lines != 0:
			return s.scrollPane(s.overEditor(msg.X), lines), nil
		}
		return s.selectWith(msg), nil

	case tea.KeyMsg:
		// A keypress means the user has moved on; the previous result has been
		// read or is no longer relevant.
		s.status = ""
		s.leaveAfterSave = false

		// With text selected ctrl+c copies, as people expect. It would otherwise
		// leave the screen.
		if msg.String() == "ctrl+c" && s.selection() != "" {
			return s.copySelection(), nil
		}
		s = s.clearSelection()

		// ── Language picker — modal, swallows every key while open ────────────
		if s.picker.open {
			var chosen string
			s.picker, chosen = s.picker.Update(msg)
			return s.setLanguage(chosen), nil
		}

		// ── Command mode (e.g. ":q") ──────────────────────────────────────────
		if s.cmdMode {
			switch msg.Type {
			case tea.KeyEsc:
				s.cmdMode = false
				s.cmdBuf = ""
			case tea.KeyBackspace:
				if len(s.cmdBuf) > 0 {
					s.cmdBuf = s.cmdBuf[:len(s.cmdBuf)-1]
				} else {
					s.cmdMode = false
				}
			case tea.KeyEnter:
				s.cmdMode = false
				updated, cmd := s.runCmd(s.cmdBuf)
				s.cmdBuf = ""
				return updated, cmd
			case tea.KeyRunes:
				// The command line is one line: a paste stops at its first break.
				text := string(msg.Runes)
				if i := strings.IndexAny(text, "\r\n"); i >= 0 {
					text = text[:i]
				}
				s.cmdBuf += text
			}
			return s, nil
		}

		// ── Editing a test case: all keys go to its fields ────────────────────
		if s.tests.editing {
			var cmd tea.Cmd
			s.tests, cmd = s.tests.Update(msg)
			return s, cmd
		}

		// ── Editor pane — inserting, or halfway through a command ─────────────
		// Every key goes to the editor.
		if s.codeEditor.Inserting() || s.codeEditor.Pending() != "" {
			var cmd tea.Cmd
			s.codeEditor, cmd = s.codeEditor.Update(msg)
			return s, cmd
		}

		// ── Editor pane selected, but not entered ─────────────────────────────
		// Nothing here moves a cursor or types, so switching over by accident
		// costs one key to undo.
		if s.activePane == editorPane && !s.codeEditor.Focused() {
			switch msg.String() {
			case "enter":
				s.codeEditor = s.codeEditor.SetFocused(true)
			case "h", "left", "ctrl+w", "esc":
				s.activePane = problemPane
			case "t":
				s.activePane = problemPane
				s.tab = testsTabID
			case ":":
				s.cmdMode = true
				s.cmdBuf = ""
			case "ctrl+l":
				return s.openLanguagePicker(), nil
			case "m":
				return s, func() tea.Msg { return NavigateToMenuMsg{} }
			case "q", "ctrl+c":
				return s, func() tea.Msg { return NavigateBackMsg{} }
			}
			return s, nil
		}

		// ── Editor pane — NORMAL mode ─────────────────────────────────────────
		if s.activePane == editorPane {
			switch msg.String() {
			case "ctrl+c":
				return s, func() tea.Msg { return NavigateBackMsg{} }
			case ":":
				s.cmdMode = true
				s.cmdBuf = ""
				return s, nil
			case "m":
				return s, func() tea.Msg { return NavigateToMenuMsg{} }
			case "t":
				s.tab = testsTabID
				return s.leaveEditor(), nil
			case "ctrl+w":
				return s.leaveEditor(), nil
			case "ctrl+l":
				return s.openLanguagePicker(), nil
			default:
				// All other vim normal-mode keys (i, j, k, l, dd, yy, w, b…)
				var cmd tea.Cmd
				s.codeEditor, cmd = s.codeEditor.Update(msg)
				return s, cmd
			}
		}

		// ── Left pane ─────────────────────────────────────────────────────────
		switch msg.String() {
		case "ctrl+c", "q":
			return s, func() tea.Msg { return NavigateBackMsg{} }
		case "m":
			return s, func() tea.Msg { return NavigateToMenuMsg{} }
		}
		if !s.ready {
			return s, nil
		}
		switch msg.String() {
		case "t":
			// Pressed again, t returns to the description.
			if s.tab == testsTabID {
				s.tab = descriptionTab
			} else {
				s.tab = testsTabID
			}
			return s, nil
		case "tab":
			s.tab = (s.tab + 1) % tab(len(tabNames))
			return s, nil
		case "shift+tab":
			s.tab = (s.tab + tab(len(tabNames)) - 1) % tab(len(tabNames))
			return s, nil
		case "esc":
			s.tab = descriptionTab
			return s, nil
		case "l", "right", "ctrl+w":
			s.activePane = editorPane
			return s, nil
		case "ctrl+l":
			return s.openLanguagePicker(), nil
		case "R":
			if s.canReload() {
				id := s.problem.ID
				return s, func() tea.Msg { return ReloadProblemMsg{ProblemID: id} }
			}
			return s, nil
		}
		return s.updateTab(msg)

	default:
		// Anything else is for the test fields: cursor blinks and ctrl+v.
		if s.tests.editing {
			var cmd tea.Cmd
			s.tests, cmd = s.tests.Update(msg)
			return s, cmd
		}
	}
	return s, nil
}

// updateTab gives a key to whichever tab the left pane is showing.
func (s ProblemScreen) updateTab(msg tea.KeyMsg) (ProblemScreen, tea.Cmd) {
	var cmd tea.Cmd
	switch s.tab {
	case testsTabID:
		s.tests, cmd = s.tests.Update(msg)
	case submissionsTab:
		s.submissions = scroll(s.submissions, msg)
	default:
		s.problemDescription = scroll(s.problemDescription, msg)
	}
	return s, cmd
}

// scrollPane scrolls the editor or the left pane, whichever one is active. The
// editor has to have been entered first, as with keys.
func (s ProblemScreen) scrollPane(code bool, lines int) ProblemScreen {
	switch {
	case code:
		s.codeEditor = s.codeEditor.Scroll(lines)
	case s.tab == testsTabID:
		if !s.tests.editing {
			s.tests = s.tests.scrollTo(s.tests.top + lines)
		}
	case s.tab == submissionsTab:
		s.submissions.SetYOffset(s.submissions.YOffset + lines)
	default:
		s.problemDescription.SetYOffset(s.problemDescription.YOffset + lines)
	}
	return s
}

// leaveEditor returns to the left pane. Coming back takes enter again.
func (s ProblemScreen) leaveEditor() ProblemScreen {
	s.activePane = problemPane
	s.codeEditor = s.codeEditor.SetFocused(false)
	return s
}

func scroll(v viewport.Model, msg tea.KeyMsg) viewport.Model {
	switch msg.String() {
	case "j", "down":
		v.ScrollDown(1)
	case "k", "up":
		v.ScrollUp(1)
	case "ctrl+d":
		v.HalfPageDown()
	case "ctrl+u":
		v.HalfPageUp()
	}
	return v
}

// scrollNote is how far down a viewport is, or nothing when it all fits.
func scrollNote(v viewport.Model) string {
	if v.TotalLineCount() <= v.Height {
		return ""
	}
	return fmt.Sprintf("%d%%", int(v.ScrollPercent()*100))
}

func (s ProblemScreen) View() string {
	if s.width == 0 {
		return "Loading..."
	}
	if s.err != nil {
		return s.renderError()
	}
	if s.waiting != nil {
		return s.waitingView()
	}
	if !s.ready {
		return "Loading problem..."
	}

	if s.picker.open {
		return layout.Fit(s.picker.View(s.width, s.height, s.language), s.width, s.height)
	}
	return layout.Screen(s.header(), s.body(), s.footer(), s.width, s.height)
}

func (s ProblemScreen) header() string {
	left := " " + design.Help.Render("CLICODE ›") + " " + design.Title.Render(s.problem.Title) +
		"   " + diffStyle(s.problem.Difficulty)
	if s.have == models.CopyOutdated {
		left += "   " + design.ListCursor.Render("OUT OF DATE")
	}

	lang := languages.Get(s.language).DisplayName
	if _, ok := s.problem.GetCodeStub(s.language); !ok && s.hasText() {
		lang += design.Help.Render(" · no starter code")
	}
	if s.unsaved() {
		lang += design.ListCursor.Render(" ● UNSAVED")
	}
	return layout.Bar(left, lang+" ", s.width)
}

func (s ProblemScreen) body() string {
	problemWidth, codeWidth := s.paneWidths()
	h := layout.BodyHeight(s.height)

	problem := layout.Pane{
		Tabs:   tabNames,
		Tab:    int(s.tab),
		Active: s.activePane == problemPane,
	}
	switch s.tab {
	case testsTabID:
		problem.Body, problem.Note = s.tests.View(), s.tests.note()
	case submissionsTab:
		problem.Body, problem.Note = s.submissions.View(), scrollNote(s.submissions)
	default:
		problem.Body, problem.Note = s.problemDescription.View(), scrollNote(s.problemDescription)
	}
	if s.selected.on {
		_, top := s.leftText()
		problem.Body = s.selected.highlight(problem.Body, top)
	}

	line, col := s.codeEditor.Cursor()
	code := layout.Pane{
		Title:  "EDITOR",
		Note:   fmt.Sprintf("%d:%d", line, col),
		Body:   s.codeEditor.View(),
		Active: s.activePane == editorPane,
	}

	switch {
	case s.split():
		return lipgloss.JoinHorizontal(lipgloss.Top, problem.Render(problemWidth, h), code.Render(codeWidth, h))
	case s.activePane == editorPane:
		return code.Render(codeWidth, h)
	default:
		return problem.Render(problemWidth, h)
	}
}

// autosavedFor is how long the "autosaved" note stays up. The cursor blink
// redraws the screen often enough to take it down on time.
const autosavedFor = 3 * time.Second

func (s ProblemScreen) footer() string {
	note := s.autosaveNote()
	w := s.width
	if note != "" {
		w -= lipgloss.Width(note) + 1
	}
	return layout.Bar(s.footerLeft(w), note, s.width)
}

// autosaveNote is the right-hand end of the footer. A failure stays up until an
// autosave works, because the user is relying on it.
func (s ProblemScreen) autosaveNote() string {
	switch {
	case !s.writable && s.hasDrafts():
		return design.BarBad.Render(" AUTOSAVE OFF ")
	case s.autosaveErr != nil:
		return design.BarBad.Render(" AUTOSAVE FAILED ")
	case !s.autosavedAt.IsZero() && time.Since(s.autosavedAt) < autosavedFor:
		return design.BarGood.Render(" AUTOSAVED " + s.autosavedAt.Format("15:04:05") + " ")
	}
	return ""
}

// rootCause is the innermost error. The wrapping around it says which problem
// and language failed, which is for the log; the user is looking at them.
func rootCause(err error) string {
	for {
		inner := errors.Unwrap(err)
		if inner == nil {
			return err.Error()
		}
		err = inner
	}
}

// footerLeft shows the command being typed, else the last command's result, else
// the keys that do something right now.
func (s ProblemScreen) footerLeft(width int) string {
	if s.cmdMode {
		return " " + design.BarKey.Render(":") + s.cmdBuf + "█"
	}

	mode := " "
	if s.codeEditor.Focused() {
		mode += s.codeEditor.ModeString() + " " + design.BarKey.Render(fmt.Sprintf("%-2s", s.codeEditor.Pending()))
	}
	if s.status != "" {
		return mode + s.status
	}

	var hints []string
	switch {
	case s.tests.editing:
		hints = []string{"esc done", "tab other field"}
	case s.activePane == problemPane && s.tab == testsTabID:
		hints = []string{"j/k select", "i edit", "r reset", "l editor", "esc problem", "tab next tab", "q back", "m menu"}
	case s.activePane == problemPane:
		hints = []string{"j/k scroll", "l editor", "q back", "t tests", "tab next tab", "^L language", "m menu"}
		if s.canReload() {
			hints = append([]string{"R download"}, hints...)
		}
	case !s.codeEditor.Focused():
		hints = []string{"enter edit", "h problem", ":w save", "t tests", "^L language", "q back", "m menu"}
	case s.codeEditor.Inserting():
		hints = []string{"esc normal mode"}
		if s.codeEditor.Suggesting() {
			hints = []string{"tab accept", "^N next", "^P previous", "esc normal mode"}
		} else if s.codeEditor.CanSuggest() {
			hints = append(hints, "^N suggest")
		}
	default:
		hints = []string{"i insert", ":w save", "^W problem", "t tests", "^L language", "m menu"}
	}
	return mode + layout.Hints(hints, width-lipgloss.Width(mode))
}

func (s ProblemScreen) renderError() string {
	const width = 60
	body := "\n" + wrap(s.err.Error(), min(width, s.width)-2, 2)
	return layout.Screen(
		" "+design.Help.Render("CLICODE ›")+" "+design.Error.Render("COULD NOT LOAD PROBLEM"),
		layout.Dialog(layout.Pane{Title: "ERROR", Body: body, Active: true},
			width, strings.Count(body, "\n")+4, s.width, layout.BodyHeight(s.height)),
		" "+layout.Hints([]string{"q back", "m menu"}, s.width-1),
		s.width, s.height)
}
