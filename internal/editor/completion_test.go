package editor

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/design"
)

// typing starts from text with the cursor at the end, in insert mode, with every
// kind of word suggested.
func typing(language, text string, keys ...string) VimEditor {
	e := open(60, 20).SetValue(text).SetLanguage(language).SetCompletion(Completion{Words: WordsAll})
	return do(do(e, "GA"), keys...)
}

func ctrl(e VimEditor, key tea.KeyType) VimEditor {
	e, _ = e.Update(tea.KeyMsg{Type: key})
	return e
}

func TestSuggestions(t *testing.T) {
	tests := []struct {
		name, language, text, keys string
		first                      string // "" for no suggestions at all
		missing                    string
	}{
		{"own name", "python", "counter = 1\n", "cou", "counter", ""},
		{"keyword", "python", "", "ret", "return", ""},
		{"nearest first", "python", "value_far = 1\n\n\nvalue_near = 1\n", "val", "value_near", ""},
		{"own before keyword", "python", "retries = 1\n", "ret", "retries", ""},
		{"any case", "java", "", "hashm", "HashMap", ""},
		{"exact case first", "python", "Total = 1\ntotal_sum = 1\n", "tot", "total_sum", ""},
		{"after a dot", "python", "", "x.app", "append", ""},
		{"one letter after a dot", "python", "", "x.a", "add", "and"},
		{"after an arrow", "cpp", "", "node->n", "next", "new"},
		{"used as a member", "python", "self.total = 1\n", "self.t", "total", "try"},
		{"variable is not a member", "python", "apple = 1\n", "x.app", "append", "apple"},
		{"one letter", "python", "rate = 1\n", "r", "", ""},
		{"complete already", "python", "", "lambda", "", ""},
		{"in a comment", "python", "", "# ret", "", ""},
		{"in a string", "python", "", "\"ret", "", ""},
		{"only in a comment", "python", "# zebra\n", "zeb", "", ""},
		{"number", "python", "x1e5 = 1\n", "1e", "", ""},
		{"own name, unknown language", "nobody-has-heard-of-this", "counter\n", "cou", "counter", ""},
		{"wide characters", "python", "日本語 = 1\n", "日本", "日本語", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := typing(tt.language, tt.text, tt.keys)
			got := ""
			if e.Suggesting() {
				got = e.suggestions[0]
			}
			if got != tt.first {
				t.Errorf("first suggestion %q, want %q (all: %v)", got, tt.first, e.suggestions)
			}
			if tt.missing != "" && slices.Contains(e.suggestions, tt.missing) {
				t.Errorf("%q does not belong in %v", tt.missing, e.suggestions)
			}
		})
	}
}

func TestAcceptingASuggestion(t *testing.T) {
	const text = "alpha_one = 1\nalpha_two = 2\n"
	e := typing("python", text, "x = al")
	wantValue(t, do(e, "tab"), text+"x = alpha_two")
	wantValue(t, do(ctrl(e, tea.KeyCtrlN), "tab"), text+"x = alpha_one")
	wantValue(t, do(ctrl(ctrl(e, tea.KeyCtrlN), tea.KeyCtrlP), "tab"), text+"x = alpha_two")

	// Enter is always a new line, and typing on narrows the list.
	wantValue(t, do(e, "enter"), text+"x = al\n")
	wantValue(t, do(e, "pha_o", "tab"), text+"x = alpha_one")

	// After accepting, Tab is a tab again, and it all undoes as one step.
	accepted := do(e, "tab")
	wantValue(t, do(accepted, "tab", "backspace"), text+"x = alpha_two")
	wantValue(t, do(accepted, "esc", "u"), text)

	// Inside brackets that closed themselves.
	wantValue(t, do(typing("python", "", "f(enumer"), "tab", ")"), "f(enumerate)")
}

func TestSuggestionsClose(t *testing.T) {
	e := typing("python", "counter = 1\n", "cou")
	for _, k := range []string{"esc", "left", "enter", " ", "("} {
		if do(e, k).Suggesting() {
			t.Errorf("still open after %q", k)
		}
	}
	if pasteText(e, "n").Suggesting() {
		t.Error("still open after a paste")
	}
	if e.SetFocused(false).Suggesting() || e.SetValue("cou").Suggesting() {
		t.Error("still open after leaving or loading other text")
	}
	if !do(e, "backspace").Suggesting() {
		t.Error("backspace should widen the list, not close it")
	}
}

// Only typing asks for suggestions, not starting to insert beside a word.
func TestStartingToInsertDoesNotSuggest(t *testing.T) {
	for _, keys := range []string{"A", "a", "s", "C"} {
		if e := do(open(40, 5).SetValue("abc").SetLanguage("python"), "$", keys); e.Suggesting() {
			t.Errorf("%s opened %v", keys, e.suggestions)
		}
	}
}

func TestCompletionSetting(t *testing.T) {
	start := typing("python", "counter = 1\n")

	onKey := do(start.SetCompletion(Completion{When: WhenAsked}), "cou")
	if onKey.Suggesting() {
		t.Error("on key: suggested without being asked")
	}
	if onKey = ctrl(onKey, tea.KeyCtrlN); !onKey.Suggesting() {
		t.Fatal("on key: ctrl+n did nothing")
	}
	wantValue(t, do(onKey, "n", "tab"), "counter = 1\ncounter")

	off := ctrl(do(start.SetCompletion(Completion{When: WhenOff}), "cou"), tea.KeyCtrlN)
	if off.Suggesting() || off.CanSuggest() {
		t.Error("off: still suggests")
	}
	wantValue(t, do(off, "tab"), "counter = 1\ncou    ")

	for _, tt := range []struct {
		when, words string
		want        Completion
	}{
		{"", "", Completion{}},
		{"key", "all", Completion{WhenAsked, WordsAll}},
		{"off", "", Completion{WhenOff, WordsInCode}},
		{"from-a-newer-version", "from-a-newer-version", Completion{}},
	} {
		if got := ParseCompletion(tt.when, tt.words); got != tt.want {
			t.Errorf("ParseCompletion(%q, %q) = %v, want %v", tt.when, tt.words, got, tt.want)
		}
	}
}

// The default suggests nothing the user has not written.
func TestSuggestingOnlyWhatIsInTheCode(t *testing.T) {
	const text = "def reach(self):\n    self.popular = pointer\n    "
	for keys, want := range map[string][]string{
		"poi":   {"pointer"},
		"x.po":  {"popular"}, // not pop, nor pointer, which is no member
		"re":    {"reach"},   // not return
		"self.": nil,
		"app":   nil,
	} {
		e := typing("python", text).SetCompletion(Completion{})
		if e = do(e, keys); !slices.Equal(e.suggestions, want) {
			t.Errorf("%q suggests %v, want %v", keys, e.suggestions, want)
		}
	}
}

// The list is drawn over the code. It must fit any editor, keep the choice in
// sight, and leave everything beside it where it was.
func TestTheListFitsAndMovesNothing(t *testing.T) {
	inColour(t)
	filler := strings.Repeat("s = \"日本語日本語日本語日本語日本語\" # 日本\n", 8)
	for _, size := range [][2]int{{60, 20}, {30, 8}, {14, 4}, {9, 2}, {5, 1}} {
		for _, keys := range []string{"gg", "jjj", "G"} {
			for _, indent := range []string{"", "                      "} {
				e := open(size[0], size[1]).SetValue(filler).SetLanguage("python").SetCompletion(Completion{Words: WordsAll})
				e = do(e, keys, "O"+indent+"se")
				if !e.Suggesting() {
					t.Fatal("no suggestions")
				}
				for range 9 {
					plain := strings.Split(ansi.Strip(e.closeSuggestions().View()), "\n")
					rows := strings.Split(e.View(), "\n")
					if len(rows) != size[1] {
						t.Fatalf("%v: %d rows", size, len(rows))
					}
					for i, row := range rows {
						if w := ansi.StringWidth(row); w > size[0] {
							t.Fatalf("%v: row %d is %d wide: %q", size, i, w, ansi.Strip(row))
						}
						if !strings.Contains(row, "\x1b[") && ansi.Strip(row) != plain[i] {
							t.Fatalf("%v: row %d changed", size, i)
						}
					}
					if size[0] >= 30 && size[1] >= 8 && !strings.Contains(e.View(), design.MenuSelected.Render(" " + e.suggestions[e.suggestion])[:20]) {
						t.Errorf("%v: %q is selected but not shown", size, e.suggestions[e.suggestion])
					}
					e = ctrl(e, tea.KeyCtrlN)
				}
			}
		}
	}
}

func TestOverlayKeepsWhatIsBesideIt(t *testing.T) {
	for _, tt := range []struct {
		row         string
		left, width int
		want        string
	}{
		{"abcdefgh", 2, 3, "ab###fgh"}, {"ab", 4, 3, "ab  ###"}, {"", 0, 3, "###"},
		{"日本語日", 2, 3, "日### 日"}, {"日本語", 1, 3, " ###語"},
	} {
		if got := overlay(tt.row, strings.Repeat("#", tt.width), tt.left, tt.width); got != tt.want {
			t.Errorf("%q: got %q, want %q", tt.row, got, tt.want)
		}
	}
}
