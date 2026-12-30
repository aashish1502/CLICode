package screens

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func wheelDown(x int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: 5, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress}
}

func TestTheWheelScrollsThePaneUnderThePointer(t *testing.T) {
	var m tea.Model = NewProblemScreen(ProblemArgs{
		Problem: realProblem(t), Width: 100, Height: 8, Language: "python",
	})
	press := func(keys ...string) {
		for _, k := range keys {
			m, _ = m.Update(key(k))
		}
	}
	scroll := func(x int) ProblemScreen {
		m, _ = m.Update(wheelDown(x))
		return m.(ProblemScreen)
	}

	if s := scroll(10); s.problemDescription.YOffset != 1 {
		t.Errorf("description at line %d, want 1", s.problemDescription.YOffset)
	}

	press("l")
	before := m.(ProblemScreen).codeEditor.Position()
	if s := scroll(90); s.codeEditor.Position() != before || s.problemDescription.YOffset != 1 {
		t.Error("the wheel moved something before the editor was entered")
	}

	press("enter", "i")
	for range 20 {
		press("enter")
	}
	press("esc", "g", "g")
	s := scroll(90)
	if s.codeEditor.Position().Scroll != 1 {
		t.Errorf("editor at line %d, want 1", s.codeEditor.Position().Scroll)
	}
	// The other pane still scrolls, without leaving the editor.
	if s = scroll(10); s.problemDescription.YOffset != 2 || !s.codeEditor.Focused() {
		t.Error("the description did not scroll from inside the editor")
	}

	press("ctrl+l")
	if s = scroll(10); s.problemDescription.YOffset != 2 {
		t.Error("scrolled behind the language picker")
	}
}

func TestTheWheelMovesThroughTheProblemList(t *testing.T) {
	var m tea.Model = NewProblemListScreen(manyProblems(40), nil, 0, 100, 12)
	for range 60 {
		m, _ = m.Update(wheelDown(5))
	}
	if s := m.(ProblemListScreen); s.cursor != 39 {
		t.Errorf("on row %d, want the last, 39", s.cursor)
	}
	m, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if s := m.(ProblemListScreen); s.cursor != 39 {
		t.Error("a click moved the cursor")
	}
}
