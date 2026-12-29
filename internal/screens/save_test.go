package screens

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aashish1502/clicode/internal/catalog"
)

// failingSaves is a working catalog whose saves are all refused.
type failingSaves struct{ catalog.Catalog }

func (failingSaves) SaveSolution(context.Context, int, string, string) error { return errWriteFailed }

// readOnly is a catalog with no database behind it.
type readOnly struct{ catalog.Catalog }

func (readOnly) Writable() bool { return false }

// settle runs a command and everything it leads to, as Bubble Tea would.
func settle(t *testing.T, r Router, cmd tea.Cmd) Router {
	t.Helper()
	for i := 0; cmd != nil; i++ {
		if i > 10 {
			t.Fatal("commands never settled")
		}
		msg := cmd()
		if msg == nil {
			break
		}
		r, cmd = send(t, r, msg)
	}
	return r
}

// openEditor opens problem 1 from the list with the editor focused.
func openEditor(t *testing.T, r Router) Router {
	t.Helper()
	r, _ = send(t, r, NavigateToMenuMsg{})
	r, _ = send(t, r, NavigateToProblemListMsg{})
	r, _ = send(t, r, NavigateToProblemMsg{ProblemID: 1})
	r, _ = send(t, r, key("l"))
	r, _ = send(t, r, key("enter"))
	return r
}

// command types an ex command and returns what pressing enter produced.
func command(t *testing.T, r Router, text string) (Router, tea.Cmd) {
	t.Helper()
	r, _ = send(t, r, key(":"))
	r, _ = send(t, r, key(text))
	return send(t, r, key("enter"))
}

func TestWqSavesThenLeaves(t *testing.T) {
	for _, text := range []string{"wq", "x"} {
		t.Run(text, func(t *testing.T) {
			r := openEditor(t, newTestRouter(t))
			r, _ = send(t, r, key("i"))
			r, _ = send(t, r, key("# mine "))
			r, _ = send(t, r, key("esc"))

			r, cmd := command(t, r, text)
			if _, ok := visible(t, r).(ProblemScreen); !ok {
				t.Fatal("left before the save was even issued")
			}
			r = settle(t, r, cmd)

			if _, ok := visible(t, r).(ProblemListScreen); !ok {
				t.Errorf("visible screen is %T, want the list", visible(t, r))
			}
			saved, err := r.data.Solutions(context.Background(), 1)
			if err != nil || !strings.HasPrefix(saved["python"], "# mine ") {
				t.Errorf("saved %q, %v", saved["python"], err)
			}
		})
	}
}

func TestWqStaysWhenTheSaveFails(t *testing.T) {
	r := newTestRouter(t)
	r.data = failingSaves{r.data}
	r = openEditor(t, r)

	r, cmd := command(t, r, "wq")
	r = settle(t, r, cmd)

	s, ok := visible(t, r).(ProblemScreen)
	if !ok {
		t.Fatalf("left to %T although nothing was saved", visible(t, r))
	}
	if !strings.Contains(s.View(), errWriteFailed.Error()) {
		t.Errorf("the reason is not on screen:\n%s", s.View())
	}

	// The failed :wq must not make a later :w leave.
	r.data = r.data.(failingSaves).Catalog
	r, cmd = command(t, r, "w")
	r = settle(t, r, cmd)
	if _, ok := visible(t, r).(ProblemScreen); !ok {
		t.Error(":w left the screen after an earlier :wq failed")
	}
}

func TestWqStaysWithoutADatabase(t *testing.T) {
	r := newTestRouter(t)
	r.data = readOnly{r.data}
	r = openEditor(t, r)

	r, cmd := command(t, r, "wq")
	r = settle(t, r, cmd)
	s, ok := visible(t, r).(ProblemScreen)
	if !ok {
		t.Fatalf("left to %T although nothing was saved", visible(t, r))
	}
	if s.status == "" {
		t.Error("the user was not told why")
	}
}

func TestAKeypressCancelsLeaving(t *testing.T) {
	r := openEditor(t, newTestRouter(t))
	r, cmd := command(t, r, "wq")
	r, _ = send(t, r, key("j"))
	r = settle(t, r, cmd)
	if _, ok := visible(t, r).(ProblemScreen); !ok {
		t.Errorf("left to %T after the user carried on editing", visible(t, r))
	}
}

// The write is finished by the time the router returns, so quitting straight
// after :w cannot lose it.
func TestTheSaveIsDoneBeforeItsResultIsDelivered(t *testing.T) {
	r := newTestRouter(t)
	r, _ = send(t, r, SaveSolutionMsg{ProblemID: 1, Language: "go", Code: "x"})
	saved, err := r.data.Solutions(context.Background(), 1)
	if err != nil || saved["go"] != "x" {
		t.Errorf("saved = %v, %v", saved, err)
	}
}

func TestASaveResultReachesItsOwnProblem(t *testing.T) {
	r := openEditor(t, newTestRouter(t))
	r, _ = send(t, r, NavigateBackMsg{})
	r, _ = send(t, r, NavigateToProblemMsg{ProblemID: 2}) // problem 1 is now cached

	r, _ = send(t, r, SolutionSavedMsg{ProblemID: 1, Language: "python"})
	if s := visible(t, r).(ProblemScreen); s.status != "" {
		t.Errorf("problem 2 shows %q, which is about problem 1", s.status)
	}

	r, _ = send(t, r, NavigateBackMsg{})
	r, _ = send(t, r, NavigateToProblemMsg{ProblemID: 1})
	if s := visible(t, r).(ProblemScreen); s.status != "written (python)" {
		t.Errorf("problem 1 shows %q, want its save result", s.status)
	}
}
