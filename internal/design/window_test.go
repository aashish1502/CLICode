package design

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestTheMarginMatchesTheTheme(t *testing.T) {
	profile := lipgloss.ColorProfile()
	t.Cleanup(func() { lipgloss.SetColorProfile(profile); Use("") })

	lipgloss.SetColorProfile(termenv.TrueColor)
	for _, theme := range Themes() {
		Use(theme.ID)
		got := PaintWindow("frame")
		if want := "\x1b]11;" + string(theme.Background) + "\x07frame"; got != want {
			t.Errorf("%s: got %q, want %q", theme.ID, got, want)
		}
		if w := ansi.StringWidth(got); w != len("frame") {
			t.Errorf("%s: the sequence takes up room: %d columns", theme.ID, w)
		}
	}

	// With 256 colours the screen is not quite the theme's colour, and the
	// margin has to match the screen.
	lipgloss.SetColorProfile(termenv.ANSI256)
	Use("amber")
	drawn := termenv.ConvertToRGB(termenv.ANSI256.Color(string(Current().Background))).Hex()
	if got := PaintWindow(""); !strings.Contains(got, drawn) {
		t.Errorf("got %q, want the colour drawn, %s", got, drawn)
	}

	lipgloss.SetColorProfile(termenv.Ascii)
	if got := PaintWindow("frame"); got != "frame" {
		t.Errorf("without colour: got %q", got)
	}
}
