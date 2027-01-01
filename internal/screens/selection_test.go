package screens

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/editor"
	"github.com/aashish1502/clicode/internal/models"
)

type testClipboard struct {
	text string
	err  error
}

func (c *testClipboard) Read() (string, error) { return c.text, c.err }
func (c *testClipboard) Write(text string) error {
	if c.err == nil {
		c.text = text
	}
	return c.err
}

const selectionCode = "def f(x):\n    return x\n\nprint(f(1))"

func selectionScreen(t *testing.T, width int, clip editor.Clipboard) ProblemScreen {
	t.Helper()
	return NewProblemScreen(ProblemArgs{
		Problem: &models.Problem{
			ID: 1, Title: "T", Description: "first line\nsecond line",
			TestCases: []models.TestCase{{Input: "[1,2]\n  9", ExpectedOutput: "3"}},
		},
		Width: width, Height: 20, Language: "python",
		Saved: map[string]string{"python": selectionCode}, Clipboard: clip,
	})
}

func mouse(s ProblemScreen, action tea.MouseAction, x, y int) ProblemScreen {
	m, _ := s.Update(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: action})
	return m.(ProblemScreen)
}

func drag(s ProblemScreen, x1, y1, x2, y2 int) ProblemScreen {
	s = mouse(s, tea.MouseActionPress, x1, y1)
	s = mouse(s, tea.MouseActionMotion, x2, y2)
	return mouse(s, tea.MouseActionRelease, x2, y2)
}

// find is where text is on screen.
func find(t *testing.T, s ProblemScreen, text string) (x, y int) {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(s.View()), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			return ansi.StringWidth(before), y
		}
	}
	t.Fatalf("%q is not on screen", text)
	return 0, 0
}

func TestDraggingCopiesFromOnePane(t *testing.T) {
	clip := &testClipboard{}
	s := selectionScreen(t, 100, clip)
	firstX, firstY := find(t, s, "first line")
	defX, defY := find(t, s, "def f")
	returnX, returnY := find(t, s, "return x")

	for name, c := range map[string]struct {
		x1, y1, x2, y2 int
		want           string
	}{
		"part of a line":           {defX + 4, defY, defX + 7, defY, "f(x)"},
		"backwards":                {defX + 7, defY, defX + 4, defY, "f(x)"},
		"several lines":            {defX, defY, returnX + 5, returnY, "def f(x):\n    return"},
		"from the line numbers":    {defX - 3, returnY, 99, returnY, "    return x"},
		"over a blank line":        {returnX, returnY, 99, returnY + 2, "return x\n\nprint(f(1))"},
		"code, into the left pane": {returnX + 7, returnY, 5, defY, "def f(x):\n    return x"},
		"text, into the editor":    {firstX, firstY, defX + 5, firstY + 1, "first line\nsecond line"},
	} {
		clip.text = ""
		if s := drag(s, c.x1, c.y1, c.x2, c.y2); clip.text != c.want {
			t.Errorf("%s: copied %q, want %q", name, clip.text, c.want)
		} else if !strings.HasPrefix(s.status, "copied") {
			t.Errorf("%s: status %q", name, s.status)
		}
	}
}

func TestCopyingATestCaseLeavesOutTheIndentation(t *testing.T) {
	clip := &testClipboard{}
	m, _ := selectionScreen(t, 100, clip).Update(key("t"))
	s := m.(ProblemScreen)
	x, y := find(t, s, "[1,2]")
	drag(s, x, y, x+10, y+1)
	if want := "[1,2]\n  9"; clip.text != want {
		t.Errorf("copied %q, want %q", clip.text, want)
	}
}

func TestSelectingChangesNothingElse(t *testing.T) {
	clip := &testClipboard{text: "before"}
	s := selectionScreen(t, 100, clip)
	x, y := find(t, s, "def f")

	if s := mouse(mouse(s, tea.MouseActionPress, x, y), tea.MouseActionRelease, x, y); clip.text != "before" || s.status != "" {
		t.Error("a click copied something")
	}

	s = drag(s, x, y, x+3, y+1)
	if s.codeEditor.Focused() || s.codeEditor.Position() != (models.Position{}) || s.unsaved() {
		t.Error("selecting entered or changed the editor")
	}

	// ctrl+c copies again and stays. After any other key it goes back as before.
	clip.text = ""
	m, cmd := s.Update(key("ctrl+c"))
	if cmd != nil || clip.text == "" {
		t.Error("ctrl+c did not copy the selection")
	}
	m, _ = m.Update(key("j"))
	if _, cmd = m.Update(key("ctrl+c")); cmd == nil {
		t.Error("ctrl+c without a selection did not go back")
	}

	clip.err = errors.New("no clipboard here")
	if s = drag(s, x, y, x+3, y); !strings.Contains(s.status, "no clipboard here") {
		t.Errorf("a failed copy says %q", s.status)
	}
}

func TestDraggingPastTheBottomScrolls(t *testing.T) {
	clip := &testClipboard{}
	s := NewProblemScreen(ProblemArgs{
		Problem: realProblem(t), Width: 100, Height: 10, Language: "python", Clipboard: clip,
	})
	s = mouse(s, tea.MouseActionPress, 1, 2)
	for range 200 {
		s = mouse(s, tea.MouseActionMotion, 49, 9)
	}
	mouse(s, tea.MouseActionRelease, 49, 9)
	if !strings.Contains(clip.text, "CONSTRAINTS") || !strings.HasPrefix(clip.text, "You have") {
		t.Errorf("did not copy the whole description: %q", clip.text)
	}
}

func TestAHighlightedScreenKeepsItsSize(t *testing.T) {
	for _, width := range []int{60, 100} {
		s := drag(selectionScreen(t, width, &testClipboard{}), 0, 2, width-1, 12)
		wantExactSize(t, "text selected", s.View(), width, 20)
		m, _ := s.Update(key("l"))
		s = drag(m.(ProblemScreen), width-1, 3, width-20, 12)
		wantExactSize(t, "code selected", s.View(), width, 20)
	}
}

func TestCtrlCLeavesAProblemThatDidNotLoad(t *testing.T) {
	s := NewProblemScreen(ProblemArgs{Err: errors.New("broken"), Width: 100, Height: 20})
	if _, cmd := s.Update(key("ctrl+c")); cmd == nil {
		t.Error("ctrl+c did not go back")
	}
}
