package design

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// A terminal leaves a margin around the text that no program can draw in. It
// fills it with its own background colour, so covering the whole window means
// changing that colour while the app runs.
const (
	setWindowBackground   = "\x1b]11;"
	resetWindowBackground = "\x1b]111\x07"
)

// PaintWindow makes the terminal's margin match the theme. The sequence takes up
// no room, so it goes in front of a frame.
func PaintWindow(frame string) string {
	// The colour as this terminal can show it, which may only be a near match.
	// The margin has to match that and not the theme.
	c := lipgloss.ColorProfile().Color(string(current.Background))
	if _, none := c.(termenv.NoColor); none || c == nil {
		return frame
	}
	return setWindowBackground + termenv.ConvertToRGB(c).Hex() + "\x07" + frame
}

// WindowBackground asks the terminal for its background colour, and returns what
// to print to bring it back. Call it before Bubble Tea starts reading input, or
// the answer looks like typing.
func WindowBackground() (restore string) {
	out := termenv.DefaultOutput()
	if out.ColorProfile() == termenv.Ascii {
		return ""
	}
	// Not every terminal knows how to reset, so put the old colour back first.
	if c, ok := out.BackgroundColor().(termenv.RGBColor); ok {
		restore = setWindowBackground + string(c) + "\x07"
	}
	return restore + resetWindowBackground
}
