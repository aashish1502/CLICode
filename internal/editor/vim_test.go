package editor

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// fakeClipboard stands in for the system clipboard. A non-nil error fails the
// matching call.
type fakeClipboard struct {
	text              string
	readErr, writeErr error
}

func (c *fakeClipboard) Read() (string, error) { return c.text, c.readErr }

func (c *fakeClipboard) Write(text string) error {
	if c.writeErr == nil {
		c.text = text
	}
	return c.writeErr
}

// press sends each rune as its own keypress.
// open returns an editor that has been entered, as pressing enter does.
func open(width, height int) VimEditor { return New(width, height).SetFocused(true) }

func press(e VimEditor, keys string) VimEditor {
	for _, r := range keys {
		e, _ = e.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return e
}

func pasteText(e VimEditor, text string) VimEditor {
	e, _ = e.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text), Paste: true})
	return e
}

func wantValue(t *testing.T, e VimEditor, want string) {
	t.Helper()
	if got := e.Value(); got != want {
		t.Errorf("buffer = %q, want %q", got, want)
	}
}

func TestPasteSplitsIntoRealLines(t *testing.T) {
	for name, br := range map[string]string{"LF": "\n", "CR": "\r", "CRLF": "\r\n"} {
		t.Run(name, func(t *testing.T) {
			e := press(open(20, 5).SetValue("start end"), "llllla")
			e = pasteText(e, "one"+br+"  two"+br+"three ")

			wantValue(t, e, "start one\n  two\nthree end")
			if len(e.lines) != 3 {
				t.Errorf("buffer holds %d lines, want 3", len(e.lines))
			}
			if e.row != 2 || e.col != 6 {
				t.Errorf("cursor at %d,%d, want 2,6 (after the pasted text)", e.row, e.col)
			}
		})
	}
}

// Letters in pasted text must not run as commands in normal mode.
func TestPasteInNormalModeInsertsText(t *testing.T) {
	e := pasteText(open(20, 5).SetValue("x"), "dd\nyy")
	wantValue(t, e, "dd\nyyx")
	if e.mode != Normal {
		t.Error("pasting changed the mode")
	}
}

func TestPasteStripsControlCharacters(t *testing.T) {
	e := pasteText(press(open(20, 5), "i"), "\ta\x1b[31mb\x00")
	wantValue(t, e, "    a[31mb")
}

// The original bug: a paste made the pane taller than its box.
func TestViewKeepsItsSizeAfterAPaste(t *testing.T) {
	e := press(open(20, 5), "i")
	for _, text := range []string{"a\rb\rc", strings.Repeat("line\n", 50), strings.Repeat("x", 90), "\t\t\t\t\t\tz"} {
		v := pasteText(e, text).View()
		if h, w := lipgloss.Height(v), lipgloss.Width(v); h != 5 || w > 20 {
			t.Errorf("after pasting %.12q the view is %dx%d, want 5 rows and at most 20 columns", text, w, h)
		}
		if strings.Contains(v, "\r") {
			t.Errorf("after pasting %.12q the view contains a carriage return", text)
		}
	}
}

func TestSetValueNormalizesLineEndings(t *testing.T) {
	wantValue(t, open(20, 5).SetValue("a\r\nb\rc"), "a\nb\nc")
}

func TestYankAndDeleteReachTheClipboard(t *testing.T) {
	c := &fakeClipboard{}
	e := press(open(20, 5).WithClipboard(c).SetValue("one\ntwo"), "yy")
	if c.text != "one\n" {
		t.Errorf("after yy the clipboard holds %q", c.text)
	}
	press(e, "jdd")
	if c.text != "two\n" {
		t.Errorf("after dd the clipboard holds %q", c.text)
	}
}

func TestPutReadsTheClipboard(t *testing.T) {
	tests := []struct{ name, clip, keys, want string }{
		{"lines below", "a\r\nb\n", "p", "one\na\nb\ntwo"},
		{"lines above", "a\nb\n", "P", "a\nb\none\ntwo"},
		{"text after the cursor", "XY", "p", "oXYne\ntwo"},
		{"text before the cursor", "XY", "P", "XYone\ntwo"},
		{"text spanning lines", "X\nY", "p", "oX\nYne\ntwo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(20, 5).WithClipboard(&fakeClipboard{text: tt.clip}).SetValue("one\ntwo")
			wantValue(t, press(e, tt.keys), tt.want)
		})
	}
}

func TestPutFallsBackToTheYankBuffer(t *testing.T) {
	broken := errors.New("no clipboard")
	for name, c := range map[string]Clipboard{
		"none":         nil,
		"unreadable":   &fakeClipboard{readErr: broken},
		"write failed": &fakeClipboard{text: "stale", writeErr: broken},
	} {
		t.Run(name, func(t *testing.T) {
			e := open(20, 5).WithClipboard(c).SetValue("one\ntwo")
			wantValue(t, press(e, "yyp"), "one\none\ntwo")
		})
	}
}

func TestLongLinesScrollSidewaysWithTheCursor(t *testing.T) {
	e := open(20, 3).SetValue("start" + strings.Repeat("-", 40) + "end\nsecond")
	if v := e.View(); !strings.Contains(v, "start") || !strings.Contains(v, "…") {
		t.Errorf("a long line should show its start and a marker:\n%s", v)
	}
	e = press(e, "$")
	if v := e.View(); !strings.Contains(v, "end") || strings.Contains(v, "start") {
		t.Errorf("at the end of a long line, that end should be visible:\n%s", v)
	}
	if v := press(e, "0").View(); !strings.Contains(v, "start") {
		t.Errorf("returning to column 1 should scroll back:\n%s", v)
	}
}

// Every cursor position must be drawn, whatever the line is made of.
func TestCursorIsAlwaysVisible(t *testing.T) {
	line := "ab\t世界 " + strings.Repeat("xy世\t", 12)
	for _, keys := range []string{"", "i"} {
		e := press(open(20, 3).SetValue(line), keys)
		for i := 0; i <= len([]rune(line)); i++ {
			if e.col < e.left {
				t.Fatalf("column %d is left of the view, which starts at %d", e.col, e.left)
			}
			used := 1
			for j, r := range []rune(line) {
				if j >= e.left && j < e.col {
					_, w := glyph(r)
					used += w
				}
			}
			if used > e.textWidth() {
				t.Fatalf("column %d is past the right edge", e.col)
			}
			if w := lipgloss.Width(e.View()); w > 20 {
				t.Fatalf("view is %d columns at column %d, want at most 20", w, e.col)
			}
			e, _ = e.Update(tea.KeyMsg{Type: tea.KeyRight})
		}
	}
}

func TestLineNumbersWidenForLongFiles(t *testing.T) {
	e := open(20, 3).SetValue(strings.Repeat("\n", 1200))
	if v := press(e, "G").View(); !strings.Contains(v, "1201") {
		t.Errorf("last line number missing:\n%s", v)
	}
}

func TestCursorBlinksButIsSolidWhileTyping(t *testing.T) {
	e := open(20, 3).SetValue("abc").SetFocused(true).Blink(true)
	size := lipgloss.Width(e.View())
	for i, want := range []bool{true, false, true} {
		if e = e.Blink(true); e.cursorHidden != want {
			t.Errorf("blink %d: hidden = %v, want %v", i+1, e.cursorHidden, want)
		}
		if got := lipgloss.Width(e.View()); got != size {
			t.Errorf("blink %d changed the width from %d to %d", i+1, size, got)
		}
	}

	if e = press(e, "l"); e.cursorHidden {
		t.Error("a keypress should show the cursor at once")
	}
	if e = e.Blink(true); e.cursorHidden {
		t.Error("the first blink after a keypress should leave the cursor solid")
	}
	if e = e.Blink(true).Blink(false); e.cursorHidden {
		t.Error("an editor that is not active should have a solid cursor")
	}
}
