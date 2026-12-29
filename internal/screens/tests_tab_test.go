package screens

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/models"
)

func openTests(t *testing.T, keys ...string) ProblemScreen {
	t.Helper()
	s := NewProblemScreen(ProblemArgs{Problem: realProblem(t), Width: 100, Height: 24, Supported: supported("python")})
	for _, k := range append([]string{"t"}, keys...) {
		s = press(t, s, k)
	}
	return s
}

func TestTShowsTheTestsBesideTheCode(t *testing.T) {
	v := ansi.Strip(openTests(t).View())
	for _, want := range []string{"TEST 1", "[2,7,11,15]", "class Solution"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
}

func TestTFromTheEditorFocusesTheTests(t *testing.T) {
	s := openTests(t, "t", "l", "enter", "t")
	if s.codeEditor.Focused() || s.activePane != problemPane || s.tab != testsTabID {
		t.Errorf("pane %v, tab %v; want the tests tab focused", s.activePane, s.tab)
	}
}

func TestTabCyclesThroughEveryTab(t *testing.T) {
	s := openTests(t, "tab")
	if v := s.View(); s.tab != submissionsTab || !strings.Contains(v, "No submissions yet") {
		t.Errorf("tab after tests should be submissions:\n%s", v)
	}
	if s = press(t, s, "tab"); s.tab != descriptionTab {
		t.Errorf("tab should wrap round to the description, got %v", s.tab)
	}
}

func TestEditingATest(t *testing.T) {
	s := openTests(t, "j", "i", "9", "q", "tab", "m", "esc")

	want := models.TestCase{Input: "[3,2,4]\n69q", ExpectedOutput: "[1,2]m"}
	if got := s.tests.test(1); got != want {
		t.Errorf("edited test = %+v, want %+v", got, want)
	}
	if got := s.tests.test(0); got != s.problem.TestCases[0] {
		t.Errorf("a different test changed: %+v", got)
	}
	if v := ansi.Strip(s.View()); !strings.Contains(v, "TEST 2 · edited") {
		t.Errorf("the edited test is not marked:\n%s", v)
	}
}

func TestAnUnchangedTestIsNotMarkedEdited(t *testing.T) {
	if s := openTests(t, "i", "esc"); len(s.tests.edits) != 0 {
		t.Errorf("edits = %v, want none", s.tests.edits)
	}
}

func TestPastingIntoATestKeepsItsLines(t *testing.T) {
	m, _ := openTests(t, "i", "tab").Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("\r1\r2"), Paste: true})
	s := press(t, m.(ProblemScreen), "esc")
	if got := s.tests.test(0).ExpectedOutput; got != "[0,1]\n1\n2" {
		t.Errorf("expected output = %q", got)
	}
}

// Test edits and the code buffer live on one screen, so neither disturbs the
// other.
func TestEditingATestLeavesTheCodeAlone(t *testing.T) {
	s := openTests(t)
	before := s.codeEditor.Value()
	for _, k := range []string{"i", "x", "esc", "l"} {
		s = press(t, s, k)
	}
	if s.codeEditor.Value() != before {
		t.Error("typing in a test changed the code")
	}
	if s.activePane != editorPane {
		t.Error("l should move to the editor")
	}
}

func TestSelectedTestIsAlwaysOnScreen(t *testing.T) {
	p := realProblem(t)
	p.TestCases = nil
	for i := 0; i < 30; i++ {
		p.TestCases = append(p.TestCases, models.TestCase{Input: strings.Repeat("long ", i*3), ExpectedOutput: "x"})
	}
	s := NewProblemScreen(ProblemArgs{Problem: p, Width: 80, Height: 16})
	s = press(t, s, "t")
	for _, k := range []string{"j", "k"} {
		for i := 0; i < 32; i++ {
			s = press(t, s, k)
			if v := ansi.Strip(s.View()); !strings.Contains(v, "▶ TEST ") {
				t.Fatalf("test %d is selected but off screen:\n%s", s.tests.selected+1, v)
			}
		}
	}
}

func TestAProblemWithNoTests(t *testing.T) {
	s := NewProblemScreen(ProblemArgs{Problem: &models.Problem{ID: 1, Title: "Bare"}, Width: 80, Height: 24})
	for _, k := range []string{"t", "j", "k", "i", "enter"} {
		s = press(t, s, k)
	}
	if !strings.Contains(s.View(), "No test cases") {
		t.Errorf("want a message:\n%s", s.View())
	}
}

func TestSubmissionsShowStatusAndDetails(t *testing.T) {
	out := ansi.Strip(describeSubmissions([]models.Submission{
		{Status: "Accepted", Language: "go", Runtime: "4 ms", Memory: "3 MB", Timestamp: "yesterday"},
		{Status: "Pending"},
	}, 40))
	for _, want := range []string{"✓ Accepted", "go · 4 ms · 3 MB", "yesterday", "• Pending"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}
