package editor

import (
	"fmt"
	"testing"
)

func TestWordMotions(t *testing.T) {
	const text = "foo(bar, x_1)\n\n    end\n   "
	tests := []struct {
		key, from string
		want      []string // line:column after each press
	}{
		{"w", "", []string{"1:4", "1:5", "1:8", "1:10", "1:13", "2:1", "3:5", "4:3", "4:3"}},
		{"e", "", []string{"1:3", "1:4", "1:7", "1:8", "1:12", "1:13", "3:7", "4:3", "4:3"}},
		{"b", "jj$", []string{"3:5", "2:1", "1:13", "1:10", "1:8", "1:5", "1:4", "1:1", "1:1"}},
	}
	for _, tt := range tests {
		e := do(open(40, 10).SetValue(text), tt.from)
		for i, want := range tt.want {
			e = do(e, tt.key)
			line, col := e.Cursor()
			if got := fmt.Sprintf("%d:%d", line, col); got != want {
				t.Fatalf("%s press %d: at %s, want %s", tt.key, i+1, got, want)
			}
		}
	}
}

func TestCommands(t *testing.T) {
	tests := []struct {
		text, keys, want string
		insert           bool
		col              int
	}{
		{"foo(bar) x", "dw", "(bar) x", false, 1},
		{"foo  bar", "dw", "bar", false, 1},
		{"foo\nbar", "dw", "\nbar", false, 1},
		{"a foo", "wdw", "a ", false, 2},
		{"foo  bar", "cw", "  bar", true, 1},
		{"a b", "cw", " b", true, 1},
		{"foo bar", "de", " bar", false, 1},
		{"foo bar baz", "llde", "fo baz", false, 3},
		{"foo bar", "wdb", "bar", false, 1},
		{"foo bar", "$db", "foo r", false, 5},
		{"foo bar", "wd0", "bar", false, 1},
		{"  foo bar", "$d^", "  r", false, 3},
		{"foo bar", "wd$", "foo ", false, 4},
		{"foo bar", "wc$", "foo ", true, 5},
		{"foo bar", "wD", "foo ", false, 4},
		{"foo bar", "wC", "foo ", true, 5},
		{"    foo\nx", "cc", "    \nx", true, 5},
		{"abc", "s", "bc", true, 1},
		{"abc", "$s", "ab", true, 3},
		{"abc", "$X", "ac", false, 2},
		{"abc", "X", "abc", false, 1},
		{"abc", "lrt", "atc", false, 2},
		{"abc", "lr ", "a c", false, 2},
		{"", "rx", "", false, 1},
		{"a\n    b", "J", "a b", false, 2},
		{"f(a\n)", "J", "f(a)", false, 4},
		{"a", "J", "a", false, 1},
		{"  abc", "$^", "  abc", false, 3},
		{"  abc", "$I", "  abc", true, 3},
		{"  abc", "$>>", "      abc", false, 7},
		{"      abc", "$<<", "  abc", false, 3},
		{"", ">>", "", false, 1},
		{"日本 語", "dw", "語", false, 1},

		// A second key that means nothing cancels, and is not run by itself.
		{"abc", "dx", "abc", false, 1},
		{"abc\ndef", "dG", "abc\ndef", false, 1},
		{"", "dw", "", false, 1},
		{"", "D", "", false, 1},
		{"", "cw", "", true, 1},
	}
	for _, tt := range tests {
		t.Run(tt.keys+" on "+tt.text, func(t *testing.T) {
			before := open(40, 10).SetValue(tt.text)
			e := do(before, tt.keys)
			wantValue(t, e, tt.want)
			if e.Inserting() != tt.insert {
				t.Errorf("inserting = %v", e.Inserting())
			}
			if _, col := e.Cursor(); col != tt.col {
				t.Errorf("column %d, want %d", col, tt.col)
			}
			if e.Pending() != "" {
				t.Errorf("still waiting after %q", e.Pending())
			}
			if tt.want != tt.text {
				wantValue(t, do(e, "esc", "u"), tt.text)
			}
		})
	}
}

func TestEscCancelsAHalfTypedCommand(t *testing.T) {
	for _, first := range []string{"d", "c", "r", ">"} {
		e := do(open(40, 5).SetValue("abc"), first)
		if e.Pending() != first {
			t.Errorf("Pending = %q, want %q", e.Pending(), first)
		}
		if e = do(e, "esc"); e.Pending() != "" || e.Value() != "abc" {
			t.Errorf("%s then esc left %q waiting and %q", first, e.Pending(), e.Value())
		}
	}
}

func TestAChangedWordIsOneUndoStep(t *testing.T) {
	e := do(open(40, 5).SetValue("foo bar"), "cwnew", "esc")
	wantValue(t, e, "new bar")
	wantValue(t, do(e, "u"), "foo bar")
}

func TestOnlyCutAndCopyUseTheClipboard(t *testing.T) {
	for keys, want := range map[string]string{
		"dw": "foo ", "yw": "foo ", "ye": "foo", "D": "foo bar", "y$": "foo bar",
		"cw": "old", "s": "old", "x": "old", "C": "old", "cc": "old",
	} {
		clip := &fakeClipboard{text: "old"}
		do(open(40, 5).SetValue("foo bar").WithClipboard(clip), keys)
		if clip.text != want {
			t.Errorf("after %s the clipboard holds %q, want %q", keys, clip.text, want)
		}
	}
	wantValue(t, do(open(40, 5).SetValue("foo bar"), "dw$p"), "barfoo ")
}

func TestCtrlWDeletesTheWordBefore(t *testing.T) {
	tests := []struct{ text, want string }{
		{"foo bar", "foo |"}, {"foo bar  ", "foo |"}, {"foo(", "foo|"}, {"    ", "|"}, {"a\n", "a|"}, {"", "|"},
	}
	for _, tt := range tests {
		if got := typed("python", tt.text, "ctrl+w"); got != tt.want {
			t.Errorf("%q: got %q, want %q", tt.text, got, tt.want)
		}
	}
}
