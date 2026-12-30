package screens

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/editor"
	"github.com/aashish1502/clicode/internal/layout"
)

type choice struct{ name, about string }

var (
	whenOrder   = []editor.When{editor.WhenTyping, editor.WhenAsked, editor.WhenOff}
	whenChoices = map[editor.When]choice{
		editor.WhenTyping: {"As you type", "Suggestions appear by themselves. Tab accepts."},
		editor.WhenAsked:  {"On ctrl+n", "Press ctrl+n while typing to see them."},
		editor.WhenOff:    {"Off", "No suggestions."},
	}

	wordsOrder   = []editor.Words{editor.WordsInCode, editor.WordsAll}
	wordsChoices = map[editor.Words]choice{
		editor.WordsInCode: {"My code", "Only names already used in your code."},
		editor.WordsAll:    {"Everything", "Your code, then keywords and the standard library."},
	}
)

// completionSummary describes the settings in a few words.
func completionSummary(c editor.Completion) string {
	when := whenChoices[c.When].name
	if c.When == editor.WhenOff {
		return when
	}
	return when + " · " + strings.ToLower(wordsChoices[c.Words].name)
}

// CompletionScreen, under Settings, picks when the editor suggests words and
// which ones. As with themes, a change is applied and saved at once.
type CompletionScreen struct {
	value  editor.Completion
	cursor int   // 0 for when, 1 for words
	err    error // why the last choice could not be saved

	width  int
	height int
}

func NewCompletionScreen(current editor.Completion, width, height int) CompletionScreen {
	return CompletionScreen{value: current, width: width, height: height}
}

func (s CompletionScreen) Init() tea.Cmd { return nil }

func (s CompletionScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width = msg.Width
		s.height = msg.Height

	case SettingSavedMsg:
		s.err = msg.Err

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			return s, func() tea.Msg { return NavigateBackMsg{} }
		case "j", "down":
			s.cursor = 1
		case "k", "up":
			s.cursor = 0
		case "l", "right", "enter", " ":
			return s.change(1)
		case "h", "left":
			return s.change(-1)
		}
	}
	return s, nil
}

func (s CompletionScreen) change(by int) (tea.Model, tea.Cmd) {
	if s.cursor == 0 {
		s.value.When = next(whenOrder, s.value.When, by)
	} else {
		s.value.Words = next(wordsOrder, s.value.Words, by)
	}
	value := s.value
	return s, func() tea.Msg { return SetCompletionMsg{Value: value} }
}

// next steps through the options, going round at the ends.
func next[T comparable](options []T, current T, by int) T {
	for i, o := range options {
		if o == current {
			return options[(i+by+len(options))%len(options)]
		}
	}
	return options[0]
}

func (s CompletionScreen) View() string {
	if s.width == 0 {
		return "Loading..."
	}

	const width = 58
	inner := min(width, s.width) - 2
	when, words := whenChoices[s.value.When], wordsChoices[s.value.Words]
	about := when.about
	if s.cursor == 1 {
		about = words.about
	}

	rows := []string{""}
	for i, row := range [][2]string{{"SHOW", when.name}, {"SUGGEST", words.name}} {
		name := fmt.Sprintf("%-12s", row[0])
		value := "‹ " + row[1] + " ›"
		switch {
		case i == s.cursor:
			rows = append(rows, design.ListCursor.Render("  ▶ "+name)+design.Title.Render(value))
		case i == 1 && s.value.When == editor.WhenOff:
			rows = append(rows, design.Help.Render("    "+name+value)) // has no effect
		default:
			rows = append(rows, "    "+name+value)
		}
	}
	rows = append(rows, "")
	rows = append(rows, strings.Split(wrap(design.Help.Render(about), inner, 2), "\n")...)
	if s.err != nil {
		note := wrap(design.Error.Render("Not saved: "+s.err.Error()), inner, 2)
		rows = append(rows, strings.Split(note, "\n")...)
	}
	rows = append(rows, "")

	return layout.Screen(
		" "+design.Help.Render("CLICODE › SETTINGS ›")+" "+design.Title.Render("COMPLETION"),
		layout.Dialog(layout.Pane{Title: "COMPLETION", Body: strings.Join(rows, "\n"), Active: true},
			width, len(rows)+2, s.width, layout.BodyHeight(s.height)),
		" "+layout.Hints([]string{"j/k move", "h/l change", "esc back"}, s.width-1),
		s.width, s.height)
}
