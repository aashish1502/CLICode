package screens

import (
	"context"
	"fmt"
	"sort"
	"strings"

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

var (
	cmdStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	cmdPrompt = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
)

type ProblemScreen struct {
	activePane pane
	problem    *models.Problem

	// language is the current buffer's language id; supported is the set the
	// judge accepts, which is deliberately NOT limited to the languages this
	// problem ships starter code for.
	language  string
	supported []languages.Language

	langEdits          map[string]string
	width              int
	height             int
	problemDescription viewport.Model
	codeEditor         editor.VimEditor
	ready              bool
	err                error

	// vim-style command input (activated by ":" in normal mode)
	cmdMode bool
	cmdBuf  string

	// status is the transient line shown after a command -- "written", or why
	// it could not be. Cleared on the next keypress.
	status string

	// writable is false when the catalog has no database behind it, so ":w"
	// can say so instead of appearing to work.
	writable bool

	// picker is the modal language list, opened with ctrl+l.
	picker languagePicker

	clipboard editor.Clipboard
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

	// Writable is false when the catalog has no database behind it, so ":w"
	// can say so rather than appearing to work.
	Writable bool

	// Clipboard is what yy, dd and p use. Nil keeps yanks inside the editor.
	Clipboard editor.Clipboard
}

func NewProblemScreen(a ProblemArgs) ProblemScreen {
	s := ProblemScreen{
		activePane: problemPane,
		langEdits:  make(map[string]string),
		width:      a.Width,
		height:     a.Height,
		err:        a.Err,
		problem:    a.Problem,
		supported:  a.Supported,
		writable:   a.Writable,
		clipboard:  a.Clipboard,
	}
	for lang, code := range a.Saved {
		s.langEdits[lang] = code
	}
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
	s.codeEditor = editor.New(0, 0).WithClipboard(s.clipboard)
	s.codeEditor = s.codeEditor.SetValue(s.stubForLang(s.language))

	s.ready = true
	return s.resize()
}

// resize fits both panes to the terminal, rewrapping the description.
func (s ProblemScreen) resize() ProblemScreen {
	problemWidth, codeWidth := s.paneWidths()
	bodyHeight := layout.BodyHeight(s.height)

	w, h := layout.Inner(problemWidth, bodyHeight)
	s.problemDescription.Width, s.problemDescription.Height = w, h
	s.problemDescription.SetContent(describe(s.problem, w))

	s.codeEditor = s.codeEditor.SetSize(layout.Inner(codeWidth, bodyHeight))
	return s
}

func (s ProblemScreen) stubForLang(lang string) string {
	if saved, ok := s.langEdits[lang]; ok {
		return saved
	}
	if s.problem == nil {
		return ""
	}
	if stub, ok := s.problem.GetCodeStub(lang); ok {
		return stub
	}
	// No starter code for this language — open a comment in that language
	// rather than a "//" that would be a syntax error in half of them.
	return languages.Get(lang).FallbackStub()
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

// setLanguage swaps the buffer to another language, stashing the current one's
// edits first so switching away and back does not lose work.
func (s ProblemScreen) setLanguage(id string) ProblemScreen {
	if id == "" || id == s.language {
		return s
	}
	s.langEdits[s.language] = s.codeEditor.Value()
	s.language = id
	s.codeEditor = s.codeEditor.SetValue(s.stubForLang(id))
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
	case "w", "wq", "x":
		saved, save := s.save()
		if cmd == "w" {
			return saved, save
		}
		// :wq and :x -- write, then leave. Both commands are sequenced so the
		// save is issued before the navigation.
		return saved, tea.Batch(save, func() tea.Msg { return NavigateBackMsg{} })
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

func (s ProblemScreen) Init() tea.Cmd { return nil }

func (s ProblemScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width = msg.Width
		s.height = msg.Height

		if !s.ready && s.err == nil && s.problem != nil {
			s = s.initViewports()
			return s, nil
		}
		if s.ready {
			s = s.resize()
		}
		return s, nil

	case SolutionSavedMsg:
		if msg.Err != nil {
			s.status = "write failed: " + msg.Err.Error()
		} else {
			s.status = fmt.Sprintf("written (%s)", msg.Language)
		}
		return s, nil

	case tea.KeyMsg:
		// A keypress means the user has moved on; the previous result has been
		// read or is no longer relevant.
		s.status = ""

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

		// ── Editor pane — INSERT mode: all keys go to the vim editor ──────────
		if s.activePane == editorPane && s.codeEditor.Mode == editor.Insert {
			var cmd tea.Cmd
			s.codeEditor, cmd = s.codeEditor.Update(msg)
			return s, cmd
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
				if s.problem != nil {
					p := s.problem
					return s, func() tea.Msg { return NavigateToTestCaseMsg{Problem: p} }
				}
			case "ctrl+w":
				s.activePane = problemPane
				return s, nil
			case "ctrl+l":
				return s.openLanguagePicker(), nil
			default:
				// All other vim normal-mode keys (i, j, k, l, dd, yy, w, b…)
				var cmd tea.Cmd
				s.codeEditor, cmd = s.codeEditor.Update(msg)
				return s, cmd
			}
		}

		// ── Problem description pane ──────────────────────────────────────────
		switch msg.String() {
		case "ctrl+c", "q":
			return s, func() tea.Msg { return NavigateBackMsg{} }
		case "m":
			return s, func() tea.Msg { return NavigateToMenuMsg{} }
		case "t":
			if s.problem != nil {
				p := s.problem
				return s, func() tea.Msg { return NavigateToTestCaseMsg{Problem: p} }
			}
		case "l", "right", "ctrl+w":
			if s.err == nil {
				s.activePane = editorPane
			}
		case "j", "down":
			s.problemDescription.ScrollDown(1)
		case "k", "up":
			s.problemDescription.ScrollUp(1)
		case "ctrl+l":
			return s.openLanguagePicker(), nil
		}
	}
	return s, nil
}

func (s ProblemScreen) View() string {
	if s.width == 0 {
		return "Loading..."
	}
	if s.err != nil {
		return s.renderError()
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
	left := " " + design.Help.Render("CLICode ›") + " " + design.Title.Render(s.problem.Title) +
		"   " + diffStyle(s.problem.Difficulty)

	lang := languages.Get(s.language).DisplayName
	if _, ok := s.problem.GetCodeStub(s.language); !ok {
		lang += design.Help.Render(" · no starter code")
	}
	return layout.Bar(left, lang+" ", s.width)
}

func (s ProblemScreen) body() string {
	problemWidth, codeWidth := s.paneWidths()
	h := layout.BodyHeight(s.height)

	note := ""
	if s.problemDescription.TotalLineCount() > s.problemDescription.Height {
		note = fmt.Sprintf("%d%%", int(s.problemDescription.ScrollPercent()*100))
	}
	problem := layout.Pane{
		Title:  "Problem",
		Note:   note,
		Body:   s.problemDescription.View(),
		Active: s.activePane == problemPane,
	}

	line, col := s.codeEditor.Cursor()
	code := layout.Pane{
		Title:  "Editor",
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

// footer shows the command being typed, else the last command's result, else
// the keys that do something right now.
func (s ProblemScreen) footer() string {
	if s.cmdMode {
		return " " + cmdPrompt.Render(":") + cmdStyle.Render(s.cmdBuf)
	}

	mode := " "
	if s.activePane == editorPane {
		mode += s.codeEditor.ModeString() + "   "
	}
	if s.status != "" {
		return mode + s.status
	}

	var hints []string
	switch {
	case s.activePane == problemPane:
		hints = []string{"j/k scroll", "l editor", "q back", "t tests", "^L language", "m menu"}
	case s.codeEditor.Mode == editor.Insert:
		hints = []string{"esc normal mode"}
	default:
		hints = []string{"i insert", ":w save", "^W problem", "t tests", "^L language", "m menu"}
	}
	return mode + design.Help.Render(layout.Hints(hints, s.width-lipgloss.Width(mode)))
}

func (s ProblemScreen) renderError() string {
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("196")).
		Padding(2, 4).
		Width(max(1, s.width-10)).
		Align(lipgloss.Center)

	content := lipgloss.JoinVertical(
		lipgloss.Center,
		design.Error.Render("Error loading problem"),
		"",
		s.err.Error(),
		"",
		design.Help.Render("Press 'm' for menu  |  'q' to quit"),
	)

	return layout.Fit(
		lipgloss.Place(s.width, s.height, lipgloss.Center, lipgloss.Center, box.Render(content)),
		s.width, s.height)
}
