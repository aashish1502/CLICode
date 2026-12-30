package editor

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/design"
)

// typed starts from text with the cursor at the end, in insert mode, and marks
// where the cursor ends up with "|".
func typed(language, text string, keys ...string) string {
	e := do(open(60, 20).SetValue(text).SetLanguage(language), "GA")
	e = do(e, keys...)
	lines := append([]string(nil), e.lines...)
	line := []rune(lines[e.row])
	lines[e.row] = string(line[:e.col]) + "|" + string(line[e.col:])
	return strings.Join(lines, "\n")
}

func TestBracketsAndQuotesClose(t *testing.T) {
	tests := []struct {
		name, language, text string
		keys                 []string
		want                 string
	}{
		{"bracket", "python", "", []string{"f("}, "f(|)"},
		{"typed closed", "python", "", []string{"f(a[0])"}, "f(a[0])|"},
		{"nested", "python", "", []string{"([{"}, "([{|}])"},
		{"string", "python", "", []string{`x = "a"`}, `x = "a"|`},
		{"prefixed string", "python", "", []string{`f"`}, `f"|"`},
		{"string in a call", "python", "", []string{`f("a", "b")`}, `f("a", "b")|`},
		{"docstring", "python", "", []string{`"""doc"""`}, `"""doc"""|`},
		{"empty string", "python", "", []string{`x = ""`}, `x = ""|`},
		{"escaped quote", "python", "", []string{`"a\"b"`}, `"a\"b"|`},
		{"apostrophe in a comment", "python", "# ", []string{"don't (a"}, "# don't (a|"},
		{"apostrophe in a string", "python", "", []string{`"don't"`}, `"don't"|`},
		{"smiley in a string", "python", "", []string{`":("`}, `":("|`},
		{"char", "cpp", "", []string{"c = 'a';"}, "c = 'a';|"},
		{"lifetime", "rust", "fn f<", []string{"'a"}, "fn f<'a|"},
		{"before a word", "python", "", []string{"ab", "left", "left", "("}, "(|ab"},
		{"backspace", "python", "", []string{"f([", "backspace"}, "f(|)"},
		{"backspace twice", "python", "", []string{"f([", "backspace", "backspace"}, "f|"},
		{"backspace with text", "python", "", []string{"(a", "backspace"}, "(|)"},
		{"not one we added", "python", "f()", []string{"left", ")"}, "f()|)"},
		{"unknown language", "nobody-has-heard-of-this", "", []string{"f("}, "f(|)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := typed(tt.language, tt.text, tt.keys...); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestIndentation(t *testing.T) {
	tests := []struct {
		name, language, text string
		keys                 []string
		want                 string
	}{
		{"after a colon", "python", "    if x:", []string{"enter"}, "    if x:\n        |"},
		{"colon then comment", "python", "if x:  # why: ", []string{"enter"}, "if x:  # why: \n    |"},
		{"colon in a comment", "python", "x = 1  # note:", []string{"enter"}, "x = 1  # note:\n|"},
		{"colon in a string", "python", `x = "a:"`, []string{"enter"}, "x = \"a:\"\n|"},
		{"colon elsewhere", "cpp", "public:", []string{"enter"}, "public:\n|"},
		{"plain line", "python", "    x = 1", []string{"enter"}, "    x = 1\n    |"},
		{"between braces", "cpp", "  if (x) ", []string{"{", "enter", "y;"}, "  if (x) {\n      y;|\n  }"},
		{"between brackets", "python", "x = ", []string{"[", "enter"}, "x = [\n    |\n]"},
		{"tabs", "go", "\tfor ", []string{"{", "enter"}, "\tfor {\n\t\t|\n\t}"},
		{"o", "java", "class A {", []string{"esc", "o"}, "class A {\n    |"},
		{"closing by hand", "cpp", "  if (x) {\n    y;\n    ", []string{"}"}, "  if (x) {\n    y;\n  }|"},
		{"closing a nested block", "cpp", "{\n  {\n  }\n    ", []string{"}"}, "{\n  {\n  }\n}|"},
		{"closing with text before", "cpp", "{\n    y; ", []string{"}"}, "{\n    y; }|"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := typed(tt.language, tt.text, tt.keys...); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// Terminals without bracketed paste deliver one as a burst of typing.
func TestTextArrivingAtOnceIsLeftAlone(t *testing.T) {
	for _, paste := range []bool{true, false} {
		e := do(open(60, 20).SetLanguage("python"), "i")
		e, _ = e.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(`f(a["b"], '`), Paste: paste})
		wantValue(t, e, `f(a["b"], '`)
	}
	// Fast typing can arrive like that too, and must still step past.
	e := do(open(60, 20).SetLanguage("python"), "if(")
	e, _ = e.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x)")})
	wantValue(t, e, "f(x)")
}

func TestHelpUndoesWithTheRestOfTheInsert(t *testing.T) {
	e := do(open(60, 20).SetValue("a").SetLanguage("cpp"), "A {", "enter", "f(", "esc", "u")
	wantValue(t, e, "a")
}

func TestMatchingBracketIsHighlighted(t *testing.T) {
	inColour(t)
	e := open(40, 5).SetValue("f(a, \")\", [b]) # )\n{\n(").SetLanguage("python").SetFocused(true)
	count := func(e VimEditor) int { return strings.Count(e.View(), design.CodeBracket.Render(")")) }

	e = do(e, "l") // on the first (
	if got := e.matchingBrackets(); len(got) != 2 || got[1] != (position{0, 13}) {
		t.Fatalf("matched %v, want the ) at column 13", got)
	}
	if count(e) != 1 {
		t.Error("the partner is not highlighted")
	}
	if got := do(e, "$hhhh").matchingBrackets(); len(got) != 2 || got[1] != (position{0, 1}) {
		t.Errorf("from the closing bracket matched %v", got)
	}
	if got := do(e, "G").matchingBrackets(); got != nil {
		t.Errorf("a bracket with no partner matched %v", got)
	}
	if count(e.SetFocused(false)) != 0 {
		t.Error("highlighted although the editor is not in use")
	}
	if a, b := ansi.Strip(e.View()), ansi.Strip(e.SetFocused(false).View()); a != b {
		t.Errorf("highlighting moved text:\n%s\nwant\n%s", a, b)
	}
}
