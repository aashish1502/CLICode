package screens

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aashish1502/clicode/internal/catalog"
	"github.com/aashish1502/clicode/internal/models"
)

// longCode saves forty lines for problem 1 and opens it in the editor.
func longCode(t *testing.T, r Router) Router {
	t.Helper()
	code := strings.Repeat("some code\n", 40)
	for _, language := range []string{"python", "go"} {
		if err := r.data.SaveSolution(context.Background(), 1, language, code); err != nil {
			t.Fatal(err)
		}
	}
	return openEditor(t, r)
}

func keys(t *testing.T, r Router, names ...string) Router {
	t.Helper()
	for _, k := range names {
		r, _ = send(t, r, key(k))
	}
	return r
}

func TestAProblemReopensWhereItWasLeft(t *testing.T) {
	// To the end, then up a little, so the scroll is not just what the cursor
	// needs.
	r := keys(t, longCode(t, newTestRouter(t)), "G", "k", "k", "k", "l", "l")
	want := problemOnScreen(t, r).codeEditor.Position()
	if want.Line != 37 || want.Col != 2 || want.Scroll == 0 {
		t.Fatalf("the test did not get anywhere: %+v", want)
	}

	r = openEditor(t, restart(t, r))
	if got := problemOnScreen(t, r).codeEditor.Position(); got != want {
		t.Errorf("reopened at %+v, want %+v", got, want)
	}
	if problemOnScreen(t, r).unsaved() || strings.Contains(r.View(), "AUTOSAVED") {
		t.Error("moving the cursor counted as unsaved work")
	}

	// The top of the file is a position too.
	r = openEditor(t, restart(t, keys(t, r, "g", "g")))
	if got := problemOnScreen(t, r).codeEditor.Position(); got != (models.Position{}) {
		t.Errorf("reopened at %+v, want the top", got)
	}
}

func TestEachLanguageKeepsItsPlace(t *testing.T) {
	r := keys(t, longCode(t, newTestRouter(t)), "j", "j")
	s := problemOnScreen(t, r).setLanguage("go")
	if got := s.codeEditor.Position().Line; got != 0 {
		t.Errorf("a language not opened before starts on line %d", got)
	}
	s = press(t, s, "j")
	if got := s.setLanguage("python").codeEditor.Position().Line; got != 2 {
		t.Errorf("back in python on line %d, want 2", got)
	}
	if got := s.setLanguage("python").setLanguage("go").codeEditor.Position().Line; got != 1 {
		t.Errorf("back in go on line %d, want 1", got)
	}
}

func TestAPositionOutsideTheTextIsBroughtBack(t *testing.T) {
	for _, p := range []models.Position{{Line: 900, Col: 900, Scroll: 900}, {Line: -5, Col: -5, Scroll: -5}, {Line: 0, Col: 0, Scroll: 3}} {
		s := NewProblemScreen(ProblemArgs{
			Problem: realProblem(t), Width: 80, Height: 24, Language: "python",
			Saved: map[string]string{"python": "a\nb\nc\nd"}, Positions: map[string]models.Position{"python": p},
		})
		got := s.codeEditor.Position()
		if got.Line < 0 || got.Line > 3 || got.Col != 0 || got.Scroll > got.Line {
			t.Errorf("%+v became %+v", p, got)
		}
		wantExactSize(t, "restored", s.View(), 80, 24)
	}
}

type noPositions struct{ catalog.Catalog }

func (noPositions) SavePositions(context.Context, int, map[string]models.Position) error {
	return errors.New("disk full")
}

// Losing a position is no reason to stop someone from quitting.
func TestAPositionThatCannotBeStoredIsNotWorkLost(t *testing.T) {
	r := newTestRouter(t)
	r.data = noPositions{r.data}
	r = keys(t, openEditor(t, r), "j")
	if r = tick(t, r); strings.Contains(r.View(), "AUTOSAVE FAILED") {
		t.Error("reported as a failed autosave")
	}
	if _, cmd := r.requestQuit(); !quits(cmd) {
		t.Error("quitting asked first")
	}
}
