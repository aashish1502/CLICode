package screens

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aashish1502/clicode/internal/models"
	"github.com/aashish1502/clicode/internal/store"
)

// deadPID returns the id of a process that has already finished.
func deadPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Skipf("cannot start a process: %v", err)
	}
	return cmd.Process.Pid
}

// afterCrash saves "saved" in python, leaves "# lost " unsaved on top of it, and
// starts the app again as if the process pid had been the one doing that.
func afterCrash(t *testing.T, pid int) Router {
	t.Helper()
	r := newTestRouter(t)
	r, cmd := send(t, openEditor(t, r), SaveSolutionMsg{ProblemID: 1, Language: "python", Code: "saved"})
	r = settle(t, r, cmd)
	r = tick(t, typeCode(t, r, "# lost "))
	if err := r.Close(); err != nil { // no Shutdown: that is what a crash skips
		t.Fatal(err)
	}

	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// This test's own process is still alive, so hand the drafts to a run by pid.
	runs, err := db.Runs(ctx)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v, %v; want the one left open", runs, err)
	}
	id, err := db.StartRun(ctx, pid)
	if err != nil {
		t.Fatal(err)
	}
	d, err := db.Drafts(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveDrafts(ctx, id, 1, d); err != nil {
		t.Fatal(err)
	}
	if err := db.EndRun(ctx, runs[0].ID); err != nil {
		t.Fatal(err)
	}
	db.Close()
	return newRouterSharingHome(t)
}

// passTitle presses a key on the splash screen.
func passTitle(t *testing.T, r Router) Router {
	t.Helper()
	r, cmd := send(t, r, key("x"))
	return settle(t, r, cmd)
}

func answer(t *testing.T, r Router, keys ...string) Router {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		r, cmd = send(t, r, key(k))
	}
	return settle(t, r, cmd)
}

func TestAfterACrashTheUserIsAsked(t *testing.T) {
	r := passTitle(t, afterCrash(t, deadPID(t)))
	if _, ok := visible(t, r).(RecoveryScreen); !ok {
		t.Fatalf("visible screen is %T, want RecoveryScreen", visible(t, r))
	}
	if v := r.View(); !strings.Contains(v, "Pair With a Total · Python") {
		t.Errorf("the work is not named:\n%s", v)
	}
	for _, k := range []string{"esc", "q", "d", "x"} {
		if r = answer(t, r, k); len(r.interrupted) == 0 {
			t.Fatalf("%q answered the question", k)
		}
	}
}

func TestRecoveringKeepsTheWorkAndTheSave(t *testing.T) {
	r := answer(t, passTitle(t, afterCrash(t, deadPID(t))), "enter")
	if _, ok := visible(t, r).(MenuScreen); !ok {
		t.Fatalf("visible screen is %T, want the menu", visible(t, r))
	}
	r = openEditor(t, r)
	if s := problemOnScreen(t, r); !strings.HasPrefix(s.codeEditor.Value(), "# lost ") || !s.unsaved() {
		t.Errorf("recovered %q, unsaved %v", s.codeEditor.Value(), s.unsaved())
	}
	if saved, _ := r.data.Solutions(context.Background(), 1); saved["python"] != "saved" {
		t.Errorf("recovering changed the saved solution to %q", saved["python"])
	}
	if r = passTitle(t, restart(t, r)); len(r.interrupted) != 0 {
		t.Error("asked again after an answer and a normal exit")
	}
}

func TestDiscardingGoesBackToTheSave(t *testing.T) {
	r := openEditor(t, answer(t, passTitle(t, afterCrash(t, deadPID(t))), "j", "enter"))
	if s := problemOnScreen(t, r); s.codeEditor.Value() != "saved" || s.unsaved() {
		t.Errorf("opened %q, unsaved %v", s.codeEditor.Value(), s.unsaved())
	}
}

func TestQuittingAtTheRecoveryScreenAsksAgainNextTime(t *testing.T) {
	r := passTitle(t, afterCrash(t, deadPID(t)))
	r, cmd := send(t, r, tea.KeyMsg{Type: tea.KeyCtrlQ})
	if !quits(cmd) {
		t.Fatal("ctrl+q did not quit")
	}
	if r = passTitle(t, restart(t, r)); len(r.interrupted) != 1 {
		t.Errorf("the question did not come back: %v", r.interrupted)
	}
}

// The run belongs to a live process: another CLICode window.
func TestAnotherOpenWindowIsNotACrash(t *testing.T) {
	r := passTitle(t, afterCrash(t, os.Getppid())) // what started the tests is still running
	if _, ok := visible(t, r).(MenuScreen); !ok {
		t.Errorf("visible screen is %T, want the menu", visible(t, r))
	}
}

func TestRecoveryScreenFitsAndKeepsItsOptions(t *testing.T) {
	var many []models.DraftInfo
	for i := 0; i < 40; i++ {
		many = append(many, models.DraftInfo{ProblemID: i, Title: fmt.Sprintf("Problem %d", i), Language: "go", UpdatedAt: time.Now()})
	}
	for _, size := range [][2]int{{20, 6}, {60, 16}, {80, 24}, {120, 60}} {
		v := NewRecoveryScreen(many, size[0], size[1]).View()
		wantExactSize(t, "recovery", v, size[0], size[1])
		if size[1] >= 16 && !strings.Contains(v, "DISCARD IT") {
			t.Errorf("%v: the options are off screen:\n%s", size, v)
		}
	}
}

// ── quitting ─────────────────────────────────────────────────────────────────

// quitPaths are the three ways to ask to quit from the menu.
func quitPaths() map[string][]tea.Msg {
	return map[string][]tea.Msg{
		"ctrl+q":    {tea.KeyMsg{Type: tea.KeyCtrlQ}},
		"menu quit": {key("j"), key("j"), key("j"), key("enter")},
		"back":      {key("esc")},
	}
}

func follow(t *testing.T, r Router, msgs []tea.Msg) (Router, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, m := range msgs {
		r, cmd = send(t, r, m)
	}
	if cmd != nil {
		if msg := cmd(); msg != nil {
			if _, done := msg.(tea.QuitMsg); done {
				return r, cmd
			}
			return send(t, r, msg)
		}
	}
	return r, cmd
}

func TestQuittingWithStoredWorkDoesNotAsk(t *testing.T) {
	for name, msgs := range quitPaths() {
		r := typeCode(t, openEditor(t, newTestRouter(t)), "x")
		r, _ = send(t, r, NavigateToMenuMsg{})
		if _, cmd := follow(t, r, msgs); !quits(cmd) {
			t.Errorf("%s did not quit", name)
		}
	}
}

func TestQuittingWithWorkThatCannotBeStoredAsks(t *testing.T) {
	for name, msgs := range quitPaths() {
		t.Run(name, func(t *testing.T) {
			r := newTestRouter(t)
			working, writes := r.data, 0
			r.data = countingDrafts{Catalog: working, writes: &writes, err: errWriteFailed}
			r = typeCode(t, openEditor(t, r), "# only copy ")
			r, _ = send(t, r, NavigateToMenuMsg{})

			r, cmd := follow(t, r, msgs)
			if quits(cmd) {
				t.Fatal("quit without asking")
			}
			if v := r.View(); !strings.Contains(v, "Pair With a Total · Python") {
				t.Errorf("the work is not named:\n%s", v)
			}
			wantExactSize(t, "prompt", r.View(), 80, 24)

			// Holding the key down is not an answer.
			if r, cmd = send(t, r, tea.KeyMsg{Type: tea.KeyCtrlQ}); quits(cmd) || len(r.losing) == 0 {
				t.Fatal("ctrl+q answered the prompt")
			}
			if _, cmd := send(t, r, key("y")); !quits(cmd) {
				t.Error("y did not quit")
			}

			back, _ := send(t, r, key("esc"))
			if _, ok := visible(t, back).(MenuScreen); !ok || len(back.losing) != 0 {
				t.Error("esc did not go back to the menu")
			}
			if s := problemOnScreen(t, openEditor(t, back)); !strings.HasPrefix(s.codeEditor.Value(), "# only copy ") {
				t.Errorf("the buffer is now %q", s.codeEditor.Value())
			}

			r.data = working
			if _, cmd := send(t, r, autosaveTickMsg{}); !quits(cmd) {
				t.Error("storing worked again, but the prompt stayed up")
			}
		})
	}
}

func TestQuittingWithoutADatabaseAsksOnlyWithUnsavedWork(t *testing.T) {
	r := newTestRouter(t)
	r.data = readOnly{r.data}
	r = openEditor(t, r)
	if _, cmd := send(t, r, tea.KeyMsg{Type: tea.KeyCtrlQ}); !quits(cmd) {
		t.Error("asked although nothing was changed")
	}
	if _, cmd := send(t, typeCode(t, r, "x"), tea.KeyMsg{Type: tea.KeyCtrlQ}); quits(cmd) {
		t.Error("quit without asking")
	}
}

// ── throwing changes away ────────────────────────────────────────────────────

func TestEBangGoesBackToTheLastSave(t *testing.T) {
	r := openEditor(t, newTestRouter(t))
	stub := problemOnScreen(t, r).codeEditor.Value()
	r, _ = command(t, tick(t, typeCode(t, r, "junk ")), "e!")
	if got := problemOnScreen(t, r).codeEditor.Value(); got != stub {
		t.Errorf("with nothing saved, got %q, want the starter code", got)
	}

	r = typeCode(t, r, "# keep ")
	r, cmd := command(t, r, "w")
	r = settle(t, r, cmd)
	r, _ = command(t, tick(t, typeCode(t, r, "junk ")), "e!")
	if got := problemOnScreen(t, r); got.codeEditor.Value() != "# keep "+stub || got.unsaved() {
		t.Errorf("got %q, unsaved %v", got.codeEditor.Value(), got.unsaved())
	}
	r, _ = send(t, r, key("u"))
	if got := problemOnScreen(t, r).codeEditor.Value(); !strings.HasPrefix(got, "junk ") {
		t.Errorf("u after :e! gave %q, want the discarded text back", got)
	}
	r, _ = send(t, r, tea.KeyMsg{Type: tea.KeyCtrlR})
	if d := storedDrafts(t, tick(t, r), 1); len(d.Code) != 0 {
		t.Errorf("the discarded draft is still stored: %v", d.Code)
	}
}

func TestRResetsTheSelectedTest(t *testing.T) {
	s := openTests(t, "i", "9", "esc", "j", "i", "8", "esc", "r")
	if s.tests.test(1) != s.problem.TestCases[1] {
		t.Errorf("test 2 = %+v, want the original", s.tests.test(1))
	}
	if s.tests.test(0) == s.problem.TestCases[0] {
		t.Error("resetting test 2 also reset test 1")
	}
}
