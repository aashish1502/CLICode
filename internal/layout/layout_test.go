package layout

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func wantSize(t *testing.T, name, view string, w, h int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) != h {
		t.Errorf("%s: %d rows, want %d", name, len(lines), h)
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got != w {
			t.Errorf("%s: row %d is %d columns, want %d: %q", name, i, got, w, l)
		}
	}
}

// The promise the package makes, against content chosen to break it.
func TestEverythingIsExactlyTheSizeAskedFor(t *testing.T) {
	bodies := map[string]string{
		"empty":      "",
		"too tall":   strings.Repeat("x\n", 200),
		"too wide":   strings.Repeat("x", 500),
		"wide runes": strings.Repeat("世界", 100),
		"tabs":       strings.Repeat("\t", 40),
		"CR":         "a\rb\r\nc",
		"styled":     lipgloss.NewStyle().Bold(true).Render(strings.Repeat("x", 500)),
	}
	for name, body := range bodies {
		for _, size := range [][2]int{{3, 3}, {10, 4}, {41, 13}, {200, 60}} {
			w, h := size[0], size[1]
			wantSize(t, name+" fit", Fit(body, w, h), w, h)
			wantSize(t, name+" pane", Pane{Title: "Title", Note: "40%", Body: body}.Render(w, h), w, h)
			wantSize(t, name+" screen", Screen(body, body, body, w, h), w, h)
			wantSize(t, name+" bar", Bar(ansi.Truncate(strings.ReplaceAll(body, "\n", ""), 90, ""), "right", w), w, 1)
		}
	}
}

func TestSizesTooSmallToDrawDoNotPanic(t *testing.T) {
	for w := 0; w < 4; w++ {
		for h := 0; h < 4; h++ {
			Pane{Title: "T", Body: "x"}.Render(w, h)
			Screen("a", "b", "c", w, h)
			Bar("a", "b", w)
		}
	}
}

func TestTabsShrinkToTheOpenOne(t *testing.T) {
	p := Pane{Tabs: []string{"Problem", "Tests", "Submissions"}, Tab: 1, Active: true}
	if top := strings.Split(ansi.Strip(p.Render(40, 3)), "\n")[0]; !strings.Contains(top, " Problem ═[ Tests ]═ Submissions ") {
		t.Errorf("wide pane should name every tab: %q", top)
	}
	narrow := p.Render(20, 3)
	wantSize(t, "narrow tabs", narrow, 20, 3)
	if top := strings.Split(ansi.Strip(narrow), "\n")[0]; !strings.Contains(top, " Tests ") || strings.Contains(top, "Problem") {
		t.Errorf("narrow pane should name only the open tab: %q", top)
	}
}

func TestHintsAreDroppedWhole(t *testing.T) {
	hints := []string{"j/k scroll", "q back", "m menu"}
	if got, want := Hints(hints, 20), "j/k SCROLL   q BACK"; got != want {
		t.Errorf("Hints = %q, want %q", got, want)
	}
}

func TestBarKeepsTheRightSide(t *testing.T) {
	if got, want := Bar("a long left side", "right", 12), "a long right"; got != want {
		t.Errorf("Bar = %q, want %q", got, want)
	}
}
