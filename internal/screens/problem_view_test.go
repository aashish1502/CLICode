package screens

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/loader"
	"github.com/aashish1502/clicode/internal/models"
)

func realProblem(t *testing.T) *models.Problem {
	t.Helper()
	p, err := loader.LoadProblem(1)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func wantExactSize(t *testing.T, name, view string, w, h int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) != h {
		t.Errorf("%s at %dx%d: %d rows", name, w, h, len(lines))
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got != w {
			t.Errorf("%s at %dx%d: row %d is %d columns", name, w, h, i, got)
			return
		}
	}
}

// Whatever state it is in, the screen fills the terminal exactly.
func TestProblemScreenAlwaysFitsTheTerminal(t *testing.T) {
	long := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(strings.Repeat("世x\t", 80) + strings.Repeat("\r", 90)), Paste: true}

	states := map[string][]tea.KeyMsg{
		"description": nil,
		"scrolled":    {key("j"), key("j")},
		"selected":    {key("l")},
		"editor":      {key("l"), key("enter")},
		"insert":      {key("l"), key("enter"), key("i")},
		"big paste":   {key("l"), key("enter"), key("i"), long},
		"command":     {key("l"), key(":"), key("w")},
		"long status": {key("l"), key(":"), key(strings.Repeat("z", 300)), key("enter")},
		"picker":      {key("ctrl+l")},
		"tests":       {key("t"), key("j")},
		"test edit":   {key("t"), key("i"), long},
		"edited test": {key("t"), key("i"), long, key("esc")},
		"submissions": {key("t"), key("tab")},
	}
	for _, size := range [][2]int{{20, 6}, {60, 20}, {79, 24}, {80, 24}, {81, 25}, {120, 40}, {200, 50}} {
		w, h := size[0], size[1]
		for name, keys := range states {
			var s tea.Model = NewProblemScreen(ProblemArgs{
				Problem: realProblem(t), Width: 100, Height: 30, Supported: supported("python", "kotlin"),
			})
			for _, k := range keys {
				s, _ = s.Update(k)
			}
			s, _ = s.Update(tea.WindowSizeMsg{Width: w, Height: h})
			wantExactSize(t, name, s.View(), w, h)
		}
		failed := NewProblemScreen(ProblemArgs{Err: errors.New("nope"), Width: w, Height: h})
		wantExactSize(t, "error", failed.View(), w, h)
	}
}

// Text used to be cut off at the pane's edge with no way to read the rest.
func TestDescriptionWrapsInsteadOfBeingCutOff(t *testing.T) {
	p := realProblem(t)
	for _, width := range []int{20, 38, 100} {
		out := ansi.Strip(describe(p, width))
		for _, l := range strings.Split(out, "\n") {
			if ansi.StringWidth(l) > width {
				t.Errorf("width %d: line is %d columns: %q", width, ansi.StringWidth(l), l)
			}
		}
		shown := strings.Join(strings.Fields(out), " ")
		if want := strings.Join(strings.Fields(p.Description), " "); !strings.Contains(shown, want) {
			t.Errorf("width %d: some of the description is missing:\n%s", width, out)
		}
	}
}

func TestDescribeIncludesEverySection(t *testing.T) {
	out := ansi.Strip(describe(&models.Problem{
		Description: "Add them.",
		Examples:    []models.Example{{Input: "[2,7], 9", Output: "[0,1]", Explanation: "2 + 7 = 9"}},
		Constraints: []string{"n < 10"},
		Platform:    "LeetCode",
		Tags:        []string{"Array", "Hash Table"},
	}, 60))
	for _, want := range []string{"Add them.", "[2,7], 9", "[0,1]", "2 + 7 = 9", "n < 10", "LeetCode", "Array · Hash Table"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}

// An incomplete problem still renders whatever it has.
func TestDescribeRendersAnIncompleteProblem(t *testing.T) {
	if out := describe(&models.Problem{Description: "Only this."}, 40); !strings.Contains(out, "Only this.") {
		t.Errorf("got %q", out)
	}
}

func TestNarrowTerminalShowsOnePaneAtATime(t *testing.T) {
	var s tea.Model = NewProblemScreen(ProblemArgs{Problem: realProblem(t), Width: 60, Height: 20})
	if v := s.View(); !strings.Contains(v, "[ PROBLEM ]") || strings.Contains(v, "═ EDITOR ") {
		t.Errorf("want only the problem pane:\n%s", v)
	}
	s, _ = s.Update(tea.KeyMsg{Type: tea.KeyCtrlW})
	if v := s.View(); strings.Contains(v, "[ PROBLEM ]") || !strings.Contains(v, "═ EDITOR ") {
		t.Errorf("want only the editor pane after ctrl+w:\n%s", v)
	}
}

// h used to jump to the description, so the cursor could not move left.
func TestHMovesTheCursorLeft(t *testing.T) {
	s := NewProblemScreen(ProblemArgs{Problem: realProblem(t), Width: 80, Height: 24})
	for _, k := range []string{"l", "enter", "l", "l", "h"} {
		s = press(t, s, k)
	}
	if s.activePane != editorPane {
		t.Fatal("h left the editor")
	}
	if _, col := s.codeEditor.Cursor(); col != 2 {
		t.Errorf("cursor at column %d, want 2", col)
	}
}

// Switching panes only selects the editor. Until enter, no key reaches the code
// and one key goes back.
func TestTheEditorIsEnteredWithEnter(t *testing.T) {
	selected := press(t, NewProblemScreen(ProblemArgs{Problem: realProblem(t), Width: 80, Height: 24}), "l")
	code := selected.codeEditor.Value()

	for _, k := range []string{"i", "x", "j", "l", "dd", "p", "tab", "shift+tab"} {
		s := press(t, selected, k)
		line, col := s.codeEditor.Cursor()
		if s.codeEditor.Focused() || s.codeEditor.Value() != code || line != 1 || col != 1 {
			t.Errorf("%q reached the editor before enter", k)
		}
	}
	for _, k := range []string{"h", "ctrl+w", "esc"} {
		if s := press(t, selected, k); s.activePane != problemPane {
			t.Errorf("%q did not go back to the problem", k)
		}
	}

	s := press(t, selected, "enter")
	if s = press(t, press(t, s, "l"), "h"); !s.codeEditor.Focused() {
		t.Error("h left the editor after it had been entered")
	}
	if s = press(t, press(t, s, "ctrl+w"), "l"); s.codeEditor.Focused() {
		t.Error("coming back should only select the editor")
	}
}

// The screen has keys of its own in normal mode. They must not cut a command
// short.
func TestTheEditorFinishesItsCommandsFirst(t *testing.T) {
	entered := press(t, press(t, NewProblemScreen(ProblemArgs{Problem: realProblem(t), Width: 80, Height: 24}), "l"), "enter")
	for _, k := range []string{"t", "m", ":"} {
		s := press(t, press(t, entered, "r"), k)
		if !strings.HasPrefix(s.codeEditor.Value(), k) || !s.codeEditor.Focused() || s.cmdMode {
			t.Errorf("r%s gave %.10q", k, s.codeEditor.Value())
		}
	}
	if s := press(t, press(t, entered, "d"), "ctrl+w"); !s.codeEditor.Focused() {
		t.Error("d then ctrl+w left the editor instead of cancelling d")
	}
	if s := press(t, entered, "d"); !strings.Contains(s.View(), "NORMAL  d") {
		t.Error("nothing shows that d is waiting")
	}
}
