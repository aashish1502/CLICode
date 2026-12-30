package editor

import (
	"strings"
	"testing"
)

func TestScroll(t *testing.T) {
	lines := strings.TrimSuffix(strings.Repeat("text\n", 50), "\n")
	e := New(40, 10).SetValue(lines)
	if got := e.Scroll(5).Position(); got != e.Position() {
		t.Errorf("scrolled without focus, to %+v", got)
	}

	e = e.SetFocused(true)
	for _, step := range []struct{ by, scroll, row int }{
		{3, 3, 3},     // the cursor is carried along at the top
		{-2, 1, 3},    // and stays put while it is still on screen
		{100, 40, 40}, // no further than the end
		{-100, 0, 9},  // carried back at the bottom
	} {
		e = e.Scroll(step.by)
		if p := e.Position(); p.Scroll != step.scroll || p.Line != step.row {
			t.Errorf("after %d: view at %d and cursor on %d, want %d and %d", step.by, p.Scroll, p.Line, step.scroll, step.row)
		}
	}
	if e.Value() != lines {
		t.Error("scrolling changed the text")
	}

	short := New(40, 10).SetValue("a\nb").SetFocused(true)
	if got := short.Scroll(1).Position(); got != short.Position() {
		t.Errorf("text that fits scrolled to %+v", got)
	}
}
