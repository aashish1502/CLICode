package screens

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aashish1502/clicode/internal/catalog"
	"github.com/aashish1502/clicode/internal/models"
)

// countingDrafts counts draft writes, and fails them when err is set.
type countingDrafts struct {
	catalog.Catalog
	writes *int
	err    error
}

func (c countingDrafts) SaveDrafts(ctx context.Context, id int, d models.Drafts) error {
	*c.writes++
	if c.err != nil {
		return c.err
	}
	return c.Catalog.SaveDrafts(ctx, id, d)
}

// typeCode types text at the start of the buffer, leaving normal mode.
func typeCode(t *testing.T, r Router, text string) Router {
	t.Helper()
	for _, k := range []string{"g", "g", "i", text, "esc"} {
		r, _ = send(t, r, key(k))
	}
	return r
}

func tick(t *testing.T, r Router) Router {
	t.Helper()
	r, cmd := send(t, r, autosaveTickMsg{})
	if cmd == nil {
		t.Fatal("the next autosave was not scheduled")
	}
	return r
}

func storedDrafts(t *testing.T, r Router, id int) models.Drafts {
	t.Helper()
	d, err := r.data.Drafts(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func problemOnScreen(t *testing.T, r Router) ProblemScreen {
	t.Helper()
	s, ok := visible(t, r).(ProblemScreen)
	if !ok {
		t.Fatalf("visible screen is %T, want ProblemScreen", visible(t, r))
	}
	return s
}

func TestAutosaveStoresOnlyChangesAndNeverTheSolution(t *testing.T) {
	writes := 0
	r := newTestRouter(t)
	r.data = countingDrafts{Catalog: r.data, writes: &writes}
	r = openEditor(t, r)

	if r = tick(t, r); writes != 0 || strings.Contains(r.View(), "AUTOSAVED") {
		t.Errorf("an untouched problem was autosaved (%d writes)", writes)
	}
	r = typeCode(t, r, "# wip ")
	if !strings.Contains(r.View(), "UNSAVED") {
		t.Errorf("no unsaved marker:\n%s", r.View())
	}
	r = tick(t, tick(t, r))
	if writes != 1 {
		t.Errorf("%d writes for one change, want 1", writes)
	}
	if got := storedDrafts(t, r, 1).Code["python"]; !strings.HasPrefix(got, "# wip ") {
		t.Errorf("stored draft = %q", got)
	}
	if saved, _ := r.data.Solutions(context.Background(), 1); len(saved) != 0 {
		t.Errorf("autosave wrote a solution: %v", saved)
	}
}

func TestAutosavedNoteOutlastsTypingThenGoes(t *testing.T) {
	r := tick(t, typeCode(t, openEditor(t, newTestRouter(t)), "x"))
	r = typeCode(t, r, "y")
	if !strings.Contains(r.View(), "AUTOSAVED") {
		t.Errorf("the note went as soon as the user typed:\n%s", r.View())
	}
	r.stack.deliverAll(autosavedMsg{At: time.Now().Add(-autosavedFor)})
	if strings.Contains(r.View(), "AUTOSAVED") {
		t.Error("the note is still up after its time")
	}
}

func TestAFailedAutosaveStaysOnScreenUntilOneWorks(t *testing.T) {
	writes := 0
	r := newTestRouter(t)
	working := r.data
	r.data = countingDrafts{Catalog: working, writes: &writes, err: errWriteFailed}
	r = typeCode(t, tick(t, typeCode(t, openEditor(t, r), "x")), "y")
	if !strings.Contains(r.View(), "AUTOSAVE FAILED") {
		t.Fatalf("the failure is not shown:\n%s", r.View())
	}
	r.data = working
	if r = tick(t, r); strings.Contains(r.View(), "FAILED") || !strings.Contains(r.View(), "AUTOSAVED") {
		t.Errorf("the retry should clear the failure:\n%s", r.View())
	}
}

// Quitting and starting again, the way main does it.
func restart(t *testing.T, r Router) Router {
	t.Helper()
	if err := r.Shutdown(); err != nil {
		t.Fatal(err)
	}
	return newRouterSharingHome(t)
}

func TestUnsavedWorkComesBackAfterQuitting(t *testing.T) {
	r := typeCode(t, openEditor(t, newTestRouter(t)), "# python wip ")

	// Switch language and type there too, then change a test without leaving it.
	s := problemOnScreen(t, r).setLanguage("go")
	r.stack.replaceCurrent(s)
	r = typeCode(t, r, "// go wip ")
	for _, k := range []string{"t", "i", "7"} {
		r, _ = send(t, r, key(k))
	}

	r = restart(t, r)
	if r.lastProblemID != 1 {
		t.Errorf("last problem = %d, want 1", r.lastProblemID)
	}
	r = openEditor(t, r)
	got := problemOnScreen(t, r)
	if got.language != "go" || !strings.HasPrefix(got.codeEditor.Value(), "// go wip ") {
		t.Errorf("came back in %s with %q", got.language, got.codeEditor.Value())
	}
	if !got.unsaved() {
		t.Error("restored work should be marked unsaved")
	}
	if py := got.setLanguage("python").codeEditor.Value(); !strings.HasPrefix(py, "# python wip ") {
		t.Errorf("the python draft came back as %q", py)
	}
	if in := got.tests.test(0).Input; !strings.HasSuffix(in, "7") {
		t.Errorf("the test edit came back as %q", in)
	}
}

func TestSavingLeavesNoDraftBehind(t *testing.T) {
	r := tick(t, typeCode(t, openEditor(t, newTestRouter(t)), "# done "))
	r, cmd := command(t, r, "w")
	r = settle(t, r, cmd)
	if problemOnScreen(t, r).unsaved() {
		t.Error("still marked unsaved after :w")
	}
	r = openEditor(t, restart(t, r))
	if d := storedDrafts(t, r, 1); len(d.Code) != 0 {
		t.Errorf("drafts after :w and quitting = %v", d.Code)
	}
	if s := problemOnScreen(t, r); s.unsaved() || !strings.HasPrefix(s.codeEditor.Value(), "# done ") {
		t.Errorf("reopened with %q, unsaved %v", s.codeEditor.Value(), s.unsaved())
	}
}

// The result of a save can arrive after more typing. That typing is not saved.
func TestTypingDuringASaveIsStillUnsaved(t *testing.T) {
	r := typeCode(t, openEditor(t, newTestRouter(t)), "a")
	r, cmd := command(t, r, "w") // enter only asks for the save
	r = typeCode(t, r, "b")
	r = settle(t, r, cmd)
	if !problemOnScreen(t, r).unsaved() {
		t.Error("text typed after :w is marked as saved")
	}
}

func TestUndoingAnEditRemovesItsDraft(t *testing.T) {
	r := tick(t, typeCode(t, openEditor(t, newTestRouter(t)), "z"))
	r, _ = send(t, r, key("0"))
	r, _ = send(t, r, key("x"))
	r = tick(t, r)
	if d := storedDrafts(t, r, 1); len(d.Code) != 0 {
		t.Errorf("draft left behind: %v", d.Code)
	}
}

// Opening another problem stores this one, but must stay the last one opened.
func TestLeavingAProblemDoesNotMakeItTheLastOpened(t *testing.T) {
	r := typeCode(t, openEditor(t, newTestRouter(t)), "x")
	r.stack.replaceCurrent(problemOnScreen(t, r).setLanguage("go"))
	r, _ = send(t, r, NavigateToProblemMsg{ProblemID: 2})
	if len(storedDrafts(t, r, 1).Code) == 0 {
		t.Error("leaving did not store the draft")
	}
	if r = restart(t, r); r.lastProblemID != 2 {
		t.Errorf("last problem = %d, want 2", r.lastProblemID)
	}
}

func TestUnsavedScreensSurviveAFullCache(t *testing.T) {
	r := newTestRouter(t)
	writes := 0
	r.data = countingDrafts{Catalog: r.data, writes: &writes, err: errWriteFailed}
	r = typeCode(t, openEditor(t, r), "# only copy ")
	r, _ = send(t, r, NavigateToMenuMsg{})
	for id := 2; id <= 10; id++ {
		for _, msg := range []tea.Msg{NavigateToProblemMsg{ProblemID: id}, NavigateToMenuMsg{}} {
			r, _ = send(t, r, msg)
		}
	}
	r = openEditor(t, r)
	if got := problemOnScreen(t, r).codeEditor.Value(); !strings.HasPrefix(got, "# only copy ") {
		t.Errorf("the buffer is now %q", got)
	}
}

func TestWithoutADatabaseTheUserIsToldAutosaveIsOff(t *testing.T) {
	r := newTestRouter(t)
	r.data = readOnly{r.data}
	r = tick(t, typeCode(t, openEditor(t, r), "x"))
	if !strings.Contains(r.View(), "AUTOSAVE OFF") {
		t.Errorf("not told:\n%s", r.View())
	}
}
