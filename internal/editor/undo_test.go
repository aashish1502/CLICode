package editor

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// do sends keys by name. Anything that is not a named key is typed out.
func do(e VimEditor, keys ...string) VimEditor {
	named := map[string]tea.KeyType{
		"esc": tea.KeyEsc, "enter": tea.KeyEnter, "backspace": tea.KeyBackspace, "delete": tea.KeyDelete,
		"tab": tea.KeyTab, "shift+tab": tea.KeyShiftTab, "ctrl+r": tea.KeyCtrlR, "ctrl+w": tea.KeyCtrlW,
		"left": tea.KeyLeft, "right": tea.KeyRight, "end": tea.KeyEnd,
	}
	for _, k := range keys {
		if t, ok := named[k]; ok {
			e, _ = e.Update(tea.KeyMsg{Type: t})
		} else {
			e = press(e, k)
		}
	}
	return e
}

func TestUndoAndRedo(t *testing.T) {
	const text = "one\ntwo\nthree"
	tests := []struct {
		name       string
		keys       []string
		want, undo string
	}{
		{"delete a line", []string{"jdd"}, "one\nthree", text},
		{"delete a character", []string{"x"}, "ne\ntwo\nthree", text},
		{"put a line", []string{"yyp"}, "one\none\ntwo\nthree", text},
		{"a whole insert", []string{"iab", "enter", "c", "backspace", "d", "esc"}, "ab\ndone\ntwo\nthree", text},
		{"open a line and type", []string{"ohey", "esc"}, "one\nhey\ntwo\nthree", text},
		{"tabs", []string{"i", "tab", "tab", "shift+tab", "esc"}, "    one\ntwo\nthree", text},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := do(open(20, 5).SetValue(text), tt.keys...)
			wantValue(t, e, tt.want)
			undone := do(e, "u")
			wantValue(t, undone, tt.undo)
			wantValue(t, do(undone, "ctrl+r"), tt.want)
			wantValue(t, do(undone, "u", "u", "ctrl+r", "ctrl+r"), tt.want)
			wantValue(t, e, tt.want) // earlier copies are left alone
		})
	}
}

func TestUndoStepsDuringInsert(t *testing.T) {
	e := do(open(20, 5), "iab", "left", "X")
	e = do(pasteText(e, "PASTE"), "yz", "esc")
	for _, want := range []string{"aXPASTEyzb", "aXPASTEb", "aXb", "ab", "", ""} {
		wantValue(t, e, want)
		e = do(e, "u")
	}
}

func TestAChangeAfterUndoDropsRedo(t *testing.T) {
	e := do(open(20, 5).SetValue("abc"), "x", "u", "l", "x", "ctrl+r")
	wantValue(t, e, "ac")
}

func TestMovingAndYankingAreNotSteps(t *testing.T) {
	e := do(open(20, 5).SetValue("abc\ndef"), "x", "jlhkyy", "i", "esc", "u")
	wantValue(t, e, "abc\ndef")
}

func TestUndoPutsTheCursorWhereTheChangeWas(t *testing.T) {
	e := do(open(20, 5).SetValue("a\nb\nc\nd"), "jjdd", "gg", "u")
	if line, _ := e.Cursor(); line != 3 {
		t.Errorf("cursor is on line %d, want 3", line)
	}
}

func TestLoadingTextClearsHistoryButReplaceDoesNot(t *testing.T) {
	e := do(open(20, 5).SetValue("abc"), "x")
	wantValue(t, do(e.SetValue("new"), "u"), "new")
	wantValue(t, do(e.Replace("new"), "u"), "bc")
	wantValue(t, do(e.Replace("new"), "u", "u"), "abc")
	wantValue(t, do(e.Replace("bc"), "u"), "abc") // nothing changed, so no step
}

func TestUndoHistoryIsBounded(t *testing.T) {
	e := open(20, 5)
	for i := 0; i < maxUndo+50; i++ {
		e = do(e, "o", fmt.Sprint(i), "esc")
	}
	if len(e.undo) != maxUndo {
		t.Errorf("%d steps kept, want %d", len(e.undo), maxUndo)
	}
}

func TestShiftTab(t *testing.T) {
	tests := []struct {
		text, keys, want string
		col              int
	}{
		{"        x", "$", "    x", 5},
		{"  x", "$", "x", 1},
		{"x", "", "x", 1},
		{"\t\tx", "$", "\tx", 2},
		{"        x", "", "    x", 1},
		{"", "", "", 1},
	}
	for _, tt := range tests {
		e := do(open(20, 5).SetValue(tt.text), tt.keys, "i", "shift+tab")
		wantValue(t, e, tt.want)
		if _, col := e.Cursor(); col != tt.col {
			t.Errorf("%q: column %d, want %d", tt.text, col, tt.col)
		}
	}
}

func TestBackspaceTakesBackAWholeTab(t *testing.T) {
	tests := []struct {
		name, text string
		keys       []string
		want       string
	}{
		{"one tab", "", []string{"tab", "backspace"}, "|"},
		{"two tabs", "", []string{"tab", "tab", "backspace"}, "    |"},
		{"after text", "ab", []string{"tab", "backspace"}, "ab|"},
		{"two after text", "ab", []string{"tab", "tab", "backspace", "backspace", "backspace"}, "a|"},
		{"existing indentation", "        ", []string{"backspace"}, "    |"},
		{"uneven indentation", "      ", []string{"backspace"}, "    |"},
		{"automatic indentation", "if x:", []string{"enter", "backspace"}, "if x:\n|"},
		{"typed spaces after text", "ab    ", []string{"backspace"}, "ab   |"},
		{"typing after a tab", "ab", []string{"tab", "c", "backspace", "backspace"}, "ab   |"},
		{"start of a line", "ab\n", []string{"backspace"}, "ab|"},
		{"before code", "    ab", []string{"left", "left", "backspace"}, "|ab"},
	}
	for _, tt := range tests {
		if got := typed("python", tt.text, tt.keys...); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestTabDoesNothingInNormalMode(t *testing.T) {
	for _, k := range []string{"tab", "shift+tab"} {
		e := do(open(20, 5).SetValue("        abc"), "$", k)
		wantValue(t, e, "        abc")
		if _, col := e.Cursor(); col != 11 {
			t.Errorf("%s moved the cursor to column %d", k, col)
		}
	}
}

// The editor has to hold this by itself, whatever the screen around it does.
func TestAnEditorNotInUseIgnoresEveryKey(t *testing.T) {
	e := do(open(20, 5).SetValue("    abc\ndef"), "ld", "jx").SetFocused(false)
	line, col := e.Cursor()
	value := e.Value()
	for _, k := range []string{"tab", "shift+tab", "i", "x", "j", "l", "dd", "u", "ctrl+r", "enter", "delete", "backspace"} {
		e = do(e, k)
	}
	e = pasteText(e, "pasted")
	if l, c := e.Cursor(); l != line || c != col || e.Value() != value || e.Inserting() {
		t.Errorf("a key got through: %d:%d %q", l, c, e.Value())
	}
}

func TestLeavingDropsAHalfTypedCommand(t *testing.T) {
	e := do(open(20, 5).SetValue("abc\ndef"), "d").SetFocused(false).SetFocused(true)
	wantValue(t, do(e, "d"), "abc\ndef")
}

func TestDeleteRemovesWhatIsUnderTheCursor(t *testing.T) {
	wantValue(t, do(open(20, 5).SetValue("abc"), "li", "delete"), "ac")
	wantValue(t, do(open(20, 5).SetValue("abc"), "l", "delete"), "ac")
	wantValue(t, do(open(20, 5).SetValue("ab\ncd"), "A", "delete"), "abcd")
	wantValue(t, do(open(20, 5).SetValue("ab"), "A", "delete"), "ab")
}
