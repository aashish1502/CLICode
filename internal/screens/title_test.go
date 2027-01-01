package screens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// bootFully types the whole report and returns the last command.
func bootFully(t *testing.T, r Router) (Router, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for i := 0; i < 200; i++ {
		s, ok := visible(t, r).(TitleScreen)
		if !ok {
			t.Fatalf("visible screen is %T, want TitleScreen", visible(t, r))
		}
		if s.typed >= len(s.report)*(bootLabelWidth+bootValueWidth) {
			return r, cmd
		}
		r, cmd = send(t, r, bootTickMsg{})
		wantExactSize(t, "splash", r.View(), 80, 24)
	}
	t.Fatal("the report never finished")
	return r, nil
}

func TestBootReportShowsTheRealState(t *testing.T) {
	r := newTestRouter(t)
	if v := ansi.Strip(r.View()); strings.Contains(v, "DATABASE") {
		t.Errorf("the report appeared before it was typed:\n%s", v)
	}
	r, _ = bootFully(t, r)
	v := ansi.Strip(r.View())
	for _, want := range []string{
		"SETTINGS ...... OK", "DATABASE ...... OK", "11 LOADED, 0 SOLVED", "AMBER CRT", "LAST SESSION .. NONE",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}

	r, _ = send(t, r, NavigateToProblemMsg{ProblemID: 1})
	restarted, _ := bootFully(t, newRouterSharingHome(t))
	if v := ansi.Strip(restarted.View()); !strings.Contains(v, "Pair With a Total") {
		t.Errorf("the last session is missing:\n%s", v)
	}
}

func TestBootReportAdmitsProblems(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	dir := filepath.Join(home, ".clicode")
	// A directory where the database file should be cannot be opened.
	if err := os.MkdirAll(filepath.Join(dir, "clicode.db"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	r, _ := bootFully(t, newRouterSharingHome(t))
	v := ansi.Strip(r.View())
	for _, want := range []string{"UNREADABLE, DEFAULTS", "UNAVAILABLE, READ ONLY", "11 LOADED"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
}

func TestAnyKeySkipsTheBootSequence(t *testing.T) {
	r := newTestRouter(t)
	r, _ = send(t, r, bootTickMsg{})
	r, cmd := send(t, r, key("x"))
	r = settle(t, r, cmd)
	if _, ok := visible(t, r).(MenuScreen); !ok {
		t.Fatalf("visible screen is %T, want the menu", visible(t, r))
	}
	// A tick still in flight must not disturb the menu.
	r, cmd = send(t, r, bootTickMsg{})
	if _, ok := visible(t, r).(MenuScreen); !ok || cmd != nil {
		t.Error("a late boot tick had an effect on the menu")
	}
}

func TestSplashFitsSmallTerminals(t *testing.T) {
	r := newTestRouter(t)
	for _, size := range [][2]int{{20, 5}, {50, 12}, {80, 15}} {
		r, _ = send(t, r, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		wantExactSize(t, "splash", visible(t, r).View(), size[0], size[1])
	}
}

// The status line clears on a keypress. A blink is not one.
func TestABlinkDoesNotClearTheStatus(t *testing.T) {
	r := openEditor(t, newTestRouter(t))
	r, cmd := command(t, r, "w")
	r = settle(t, r, cmd)
	r, cmd = send(t, r, cursorBlinkMsg{})
	if s := visible(t, r).(ProblemScreen); s.status == "" {
		t.Error("the status was cleared")
	}
	if cmd == nil {
		t.Error("the next blink was not scheduled")
	}
}
