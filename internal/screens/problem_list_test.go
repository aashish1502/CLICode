package screens

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/models"
)

func manyProblems(n int) []models.ProblemListItem {
	items := make([]models.ProblemListItem, n)
	for i := range items {
		items[i] = models.ProblemListItem{
			Id: i + 1, Title: fmt.Sprintf("Problem-%d-", i+1), Difficulty: "Easy", Platform: "LeetCode",
		}
	}
	return items
}

func searchable() []models.ProblemListItem {
	return []models.ProblemListItem{
		{Id: 1, Title: "Two Sum", Difficulty: "Easy", Tags: []string{"Array", "Hash Table"}},
		{Id: 2, Title: "Add Two Numbers", Difficulty: "Medium", Tags: []string{"Linked List"}},
		{Id: 3, Title: "Median of Arrays", Difficulty: "Hard", Tags: []string{"Array"}},
	}
}

// sendKeys presses each key in turn.
func sendKeys(s tea.Model, keys ...string) ProblemListScreen {
	for _, k := range keys {
		s, _ = s.Update(key(k))
	}
	return s.(ProblemListScreen)
}

func shownIDs(s ProblemListScreen) string {
	var ids []string
	for _, p := range s.shown {
		ids = append(ids, fmt.Sprint(p.Id))
	}
	return strings.Join(ids, " ")
}

func TestProblemListAlwaysFitsTheTerminal(t *testing.T) {
	odd := append(manyProblems(200), models.ProblemListItem{
		Id: 12345, Title: strings.Repeat("世界", 60), Difficulty: "Unheard Of", Solved: true, Tags: []string{strings.Repeat("tag", 50)},
	})
	for _, size := range [][2]int{{20, 6}, {60, 20}, {80, 24}, {82, 24}, {120, 40}, {200, 50}} {
		w, h := size[0], size[1]
		wantExactSize(t, "long list", NewProblemListScreen(odd, nil, 12345, w, h).View(), w, h)
		wantExactSize(t, "empty list", NewProblemListScreen(nil, nil, 0, w, h).View(), w, h)
		wantExactSize(t, "error", NewProblemListScreen(nil, errors.New(strings.Repeat("bad ", 90)), 0, w, h).View(), w, h)
		s := sendKeys(NewProblemListScreen(odd, nil, 1, w, h), "/", strings.Repeat("q", 300))
		wantExactSize(t, "no matches", s.View(), w, h)
	}
}

// The list used to draw every row, so anything past the terminal's height was
// unreachable by eye.
func TestTheSelectedProblemIsAlwaysOnScreen(t *testing.T) {
	var s tea.Model = NewProblemListScreen(manyProblems(60), nil, 40, 80, 24)
	check := func(when string) {
		t.Helper()
		l := s.(ProblemListScreen)
		if want := l.shown[l.cursor].Title; !strings.Contains(ansi.Strip(l.View()), want) {
			t.Fatalf("%s: selected %q is not on screen:\n%s", when, want, l.View())
		}
	}
	check("opening on the last problem")
	for _, k := range []string{"G", "g"} {
		s, _ = s.Update(key(k))
		check("after " + k)
	}
	for i := 0; i < 65; i++ {
		s, _ = s.Update(key("j"))
		check("moving down")
	}
	s, _ = s.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	check("after shrinking the terminal")
	s, _ = s.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	if l := s.(ProblemListScreen); len(l.shown)-l.top < l.rows() {
		t.Errorf("growing the terminal left blank rows: top %d, %d rows", l.top, l.rows())
	}
	for i := 0; i < 65; i++ {
		s, _ = s.Update(key("k"))
		check("moving up")
	}
}

func TestSearch(t *testing.T) {
	for query, want := range map[string]string{
		"two":        "1 2",
		"ARRAY":      "1 3", // tags and titles, any case
		"array hard": "3",   // every word must match
		"2":          "2",
		"medium":     "2",
		"zzz":        "",
	} {
		s := sendKeys(NewProblemListScreen(searchable(), nil, 0, 80, 24), "/")
		for _, r := range query {
			s = sendKeys(s, string(r))
		}
		if got := shownIDs(s); got != want {
			t.Errorf("search %q shows %q, want %q", query, got, want)
		}
	}
}

func TestSearchThenOpen(t *testing.T) {
	s := sendKeys(NewProblemListScreen(searchable(), nil, 1, 80, 24), "/", "a", "r", "r", "enter", "j")
	_, cmd := s.Update(key("enter"))
	if cmd == nil {
		t.Fatal("enter opened nothing")
	}
	if got := cmd().(NavigateToProblemMsg).ProblemID; got != 3 {
		t.Errorf("opened problem %d, want 3", got)
	}
}

// Letters that are commands elsewhere on this screen are text in a search.
func TestCommandKeysAreTextWhileSearching(t *testing.T) {
	s := NewProblemListScreen(searchable(), nil, 1, 80, 24)
	s = sendKeys(s, "/")
	for _, k := range []string{"q", "j", "k", "g"} {
		next, cmd := s.Update(key(k))
		if cmd != nil {
			t.Fatalf("%q ran a command while searching", k)
		}
		s = next.(ProblemListScreen)
	}
	if s.query != "qjkg" {
		t.Errorf("query = %q, want qjkg", s.query)
	}
	if _, cmd := s.Update(key("enter")); cmd != nil {
		t.Error("enter with no matches ran a command")
	}
}

func TestEscClearsTheSearchBeforeLeaving(t *testing.T) {
	s := sendKeys(NewProblemListScreen(searchable(), nil, 1, 80, 24), "/", "h", "a", "r", "d", "enter")
	next, cmd := s.Update(key("esc"))
	s = next.(ProblemListScreen)
	if cmd != nil || shownIDs(s) != "1 2 3" {
		t.Errorf("first esc should only clear the search; showing %q", shownIDs(s))
	}
	if s.shown[s.cursor].Id != 3 {
		t.Errorf("cursor moved to problem %d, want it kept on 3", s.shown[s.cursor].Id)
	}
	if _, cmd = s.Update(key("esc")); cmd == nil {
		t.Error("second esc should go back")
	}
}

func TestPastingIntoTheSearchStaysOnOneLine(t *testing.T) {
	var s tea.Model = sendKeys(NewProblemListScreen(searchable(), nil, 1, 80, 24), "/")
	s, _ = s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("two\r\nsum\t"), Paste: true})
	if got := shownIDs(s.(ProblemListScreen)); got != "1" {
		t.Errorf("pasted search shows %q, want 1", got)
	}
	wantExactSize(t, "pasted search", s.View(), 80, 24)
}
