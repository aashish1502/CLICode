package screens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/aashish1502/clicode/internal/config"
	"github.com/aashish1502/clicode/internal/design"
)

func TestChoosingAThemeAppliesAndSavesIt(t *testing.T) {
	t.Cleanup(func() { design.Use("") })
	r := newTestRouter(t)
	r, _ = send(t, r, NavigateToSettingsMsg{})
	r, open := send(t, r, key("enter"))
	r = settle(t, r, open)
	r, cmd := send(t, r, key("j"))
	r, _ = send(t, r, cmd())

	want := design.Themes()[1].ID
	if got := design.Current().ID; got != want {
		t.Errorf("theme in use = %q, want %q", got, want)
	}
	if cfg, err := config.Load(); err != nil || cfg.Theme != want {
		t.Errorf("saved theme = %q, %v; want %q", cfg.Theme, err, want)
	}

	design.Use("")
	newRouterSharingHome(t)
	if got := design.Current().ID; got != want {
		t.Errorf("theme after a restart = %q, want %q", got, want)
	}
}

// Saving over a config file with a typo in it would wipe the user's settings.
func TestAnUnreadableConfigIsNotOverwritten(t *testing.T) {
	t.Cleanup(func() { design.Use("") })
	t.Setenv("HOME", t.TempDir())
	path := filepath.Join(os.Getenv("HOME"), ".clicode", "config.json")
	const broken = `{"authToken": "keep me",`
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}

	r := newRouterSharingHome(t)
	r, _ = send(t, r, NavigateToThemeMsg{})
	r, _ = send(t, r, SetThemeMsg{ID: "dos"})
	r, _ = send(t, r, SettingSavedMsg{Err: r.cfgErr})

	if got, _ := os.ReadFile(path); string(got) != broken {
		t.Errorf("config.json was overwritten with %q", got)
	}
	if !strings.Contains(r.View(), "Not saved") {
		t.Errorf("the user was not told:\n%s", r.View())
	}
}

// The description is coloured once and kept, so it has to be redone.
func TestAThemeChangeReachesScreensAlreadyOpen(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii); design.Use("") })

	r := newTestRouter(t)
	r, _ = send(t, r, NavigateToProblemMsg{ProblemID: 1})
	before := visible(t, r).(ProblemScreen).problemDescription.View()
	r, _ = send(t, r, SetThemeMsg{ID: "dos"})
	if visible(t, r).(ProblemScreen).problemDescription.View() == before {
		t.Error("the description kept the old theme's colours")
	}
}

func TestEveryScreenFillsTheTerminal(t *testing.T) {
	r := newTestRouter(t)
	for _, size := range [][2]int{{20, 6}, {80, 24}, {150, 45}} {
		w, h := size[0], size[1]
		r, _ = send(t, r, tea.WindowSizeMsg{Width: w, Height: h})
		for name, msg := range map[string]tea.Msg{
			"menu": NavigateToMenuMsg{}, "settings": NavigateToSettingsMsg{}, "theme": NavigateToThemeMsg{},
			"list": NavigateToProblemListMsg{}, "problem": NavigateToProblemMsg{ProblemID: 1},
			"missing problem": NavigateToProblemMsg{ProblemID: 9999},
		} {
			r, _ = send(t, r, msg)
			wantExactSize(t, name, r.View(), w, h)
			wantExactSize(t, name+" unclipped", visible(t, r).View(), w, h)
		}
	}
	wantExactSize(t, "title", newTestRouter(t).View(), 80, 24)
}

func TestWrappedTextKeepsItsColourOnEveryLine(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	lines := strings.Split(wrap("plain "+design.Help.Render("dim words that wrap over lines")+" plain again", 16, 1), "\n")
	start, _, _ := strings.Cut(design.Help.Render("x"), "x")
	for i, l := range lines[1:3] {
		if !strings.HasPrefix(l, " "+start) || !strings.HasSuffix(l, "\x1b[0m") {
			t.Errorf("line %d does not carry its own colour: %q", i+2, l)
		}
	}
	if last := lines[len(lines)-1]; strings.Contains(last, start) {
		t.Errorf("the colour ran on into plain text: %q", last)
	}
}

func TestSettingsShowsTheThemeAndComesBack(t *testing.T) {
	t.Cleanup(func() { design.Use("") })
	r := newTestRouter(t)
	r, _ = send(t, r, NavigateToMenuMsg{})
	r, _ = send(t, r, NavigateToSettingsMsg{})
	for _, k := range []string{"enter", "j", "esc"} {
		var cmd tea.Cmd
		r, cmd = send(t, r, key(k))
		r = settle(t, r, cmd)
	}
	if _, ok := visible(t, r).(SettingsScreen); !ok {
		t.Fatalf("esc from the theme went to %T, want SettingsScreen", visible(t, r))
	}
	if want := design.Themes()[1].Name; !strings.Contains(r.View(), want) {
		t.Errorf("settings does not show the new theme %q:\n%s", want, r.View())
	}
}
