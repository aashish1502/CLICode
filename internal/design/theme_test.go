package design

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func luminance(t *testing.T, c lipgloss.Color) float64 {
	t.Helper()
	n, err := strconv.ParseUint(strings.TrimPrefix(string(c), "#"), 16, 32)
	if err != nil {
		t.Fatalf("colour %q: %v", c, err)
	}
	channel := func(shift uint) float64 {
		v := float64(n>>shift&0xff) / 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(16) + 0.7152*channel(8) + 0.0722*channel(0)
}

// Contrast limits are WCAG AA: 4.5 for text, 3 for lines.
func TestEveryThemeIsReadable(t *testing.T) {
	for _, th := range Themes() {
		check := func(name string, fg, bg lipgloss.Color, limit float64) {
			a, b := luminance(t, fg), luminance(t, bg)
			if ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05); ratio < limit {
				t.Errorf("%s: %s has contrast %.1f, want at least %.1f", th.ID, name, ratio, limit)
			}
		}
		for name, c := range map[string]lipgloss.Color{
			"text": th.Text, "bright": th.Bright, "dim": th.Dim, "accent": th.Accent,
			"good": th.Good, "warn": th.Warn, "bad": th.Bad,
			"keyword": th.Keyword, "type": th.Type, "function": th.Function,
			"string": th.String, "constant": th.Constant,
		} {
			check(name, c, th.Background, 4.5)
			check(name+" when selected", c, th.Selection, 3)
		}
		check("the selection", th.Selection, th.Background, 1.5) // or it cannot be seen
		check("border", th.Border, th.Background, 3)
		check("bar text", th.BarText, th.BarBackground, 4.5)
		check("bar key", th.BarKey, th.BarBackground, 4.5)
	}
}

func TestAnUnknownThemeFallsBack(t *testing.T) {
	t.Cleanup(func() { Use("") })
	Use("dos")
	if Current().ID != "dos" {
		t.Fatalf("current = %q, want dos", Current().ID)
	}
	Use("from-a-newer-version")
	if Current().ID != themes[0].ID {
		t.Errorf("current = %q, want the default", Current().ID)
	}
}

// Without this, the terminal's own background shows through after every
// coloured word.
func TestPaintRestoresTheBackgroundAfterStyledText(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	out := PaintScreen("a" + Title.Render("b") + "c\nd")
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "\x1b[") || !strings.HasSuffix(line, "\x1b[0m") {
			t.Errorf("line does not set and reset its own colours: %q", line)
		}
	}
	if strings.Contains(out, "\x1b[0mc") {
		t.Errorf("text after a styled word lost the background: %q", out)
	}
}
