package editor

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/editor/internal/syntax"
)

func inColour(t *testing.T) {
	t.Helper()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii); design.Use("") })
}

func TestCodeIsColouredAndFollowsTheTheme(t *testing.T) {
	inColour(t)
	e := New(40, 3).SetValue("return 1").SetLanguage("python")
	for _, th := range design.Themes() {
		design.Use(th.ID)
		if v := e.View(); !strings.Contains(v, design.CodeKeyword.Render("return")) || !strings.Contains(v, design.CodeConstant.Render("1")) {
			t.Errorf("%s: not coloured: %q", th.ID, v)
		}
	}
}

// Colours must never change which characters are shown, or where.
func TestColoursDoNotMoveAnything(t *testing.T) {
	inColour(t)
	code := "def f(s):\n\treturn \"日本 é\" + s # a comment that runs on past the edge\n\nx = 1"
	plain := open(24, 5).SetValue(code).SetFocused(true)
	colour := plain.SetLanguage("python")
	for i, k := range []string{"j", "$", "0", "l", "l", "l", "l", "l", "l", "l", "l", "l", "l", "$", "G", "i", "x"} {
		plain, colour = press(plain, k), press(colour, k)
		if a, b := ansi.Strip(plain.View()), ansi.Strip(colour.View()); a != b {
			t.Fatalf("after key %d (%s):\n%s\nwant\n%s", i, k, b, a)
		}
	}
}

// Every way of changing the text has to bring the colours along.
func TestColoursKeepUpWithEdits(t *testing.T) {
	e := open(40, 5).SetValue("def f():\n    return 1").SetLanguage("python")
	check := func(what string) {
		t.Helper()
		if want := syntax.Highlight("python", e.Value()); !reflect.DeepEqual(e.kinds, want) {
			t.Errorf("after %s the colours are out of date", what)
		}
	}
	check("SetLanguage")
	for _, k := range []string{"x", "o", "#", "esc", "y", "y", "p", "d", "d", "O", "\"", "esc"} {
		if k == "esc" {
			e, _ = e.Update(tea.KeyMsg{Type: tea.KeyEsc})
		} else {
			e = press(e, k)
		}
		check(k)
	}
	e, _ = e.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("'''\nabc"), Paste: true})
	check("paste")
	e = e.SetValue("return")
	check("SetValue")
}
