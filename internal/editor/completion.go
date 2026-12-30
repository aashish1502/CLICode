package editor

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/editor/internal/syntax"
)

// Completion is how the editor suggests words. The zero value is the default.
// Its parts are stored in config.json.
type Completion struct {
	When  When
	Words Words
}

// When says what makes suggestions appear.
type When string

const (
	WhenTyping When = ""    // by themselves
	WhenAsked  When = "key" // only after ctrl+n
	WhenOff    When = "off"
)

// Words says which words are suggested.
type Words string

const (
	WordsInCode Words = ""    // names already used in the code
	WordsAll    Words = "all" // also the language's keywords and library
)

// ParseCompletion reads stored values. One this build does not know gets the
// default.
func ParseCompletion(when, words string) Completion {
	var c Completion
	if w := When(when); w == WhenAsked || w == WhenOff {
		c.When = w
	}
	if w := Words(words); w == WordsAll {
		c.Words = w
	}
	return c
}

const (
	maxSuggestions = 30 // that can be stepped through
	maxVisible     = 6  // at a time
)

// SetCompletion changes when and which words are suggested.
func (e VimEditor) SetCompletion(c Completion) VimEditor {
	e.completion = c
	return e.closeSuggestions()
}

// CanSuggest reports whether ctrl+n does anything, and Suggesting whether there
// are suggestions on screen, which Tab accepts.
func (e VimEditor) CanSuggest() bool { return e.completion.When != WhenOff }
func (e VimEditor) Suggesting() bool { return len(e.suggestions) > 0 }

func (e VimEditor) closeSuggestions() VimEditor {
	e.suggestions, e.suggestion = nil, 0
	return e
}

// updateSuggestions runs after every key, once the text and its colours are up
// to date. before is the editor as the key found it: the i or A that starts
// inserting is not itself typing.
func (e VimEditor) updateSuggestions(before VimEditor, key tea.KeyMsg) VimEditor {
	open := before.Suggesting()
	if before.mode != Insert || e.mode != Insert || e.completion.When == WhenOff || key.Paste {
		return e.closeSuggestions()
	}
	switch key.Type {
	case tea.KeyCtrlN, tea.KeyCtrlP:
		if open {
			return e // already moved
		}
		if key.Type == tea.KeyCtrlN {
			return e.suggest(1)
		}
	case tea.KeyRunes:
		// Several characters at once are a paste, or typing too fast to read.
		if len(key.Runes) != 1 {
			break
		}
		if open {
			return e.suggest(1)
		}
		if e.completion.When != WhenAsked {
			return e.suggest(2)
		}
	case tea.KeyBackspace:
		if open {
			return e.suggest(1)
		}
	}
	return e.closeSuggestions()
}

// suggest fills in the suggestions for the word before the cursor, if it has at
// least shortest characters. One is enough after a dot.
func (e VimEditor) suggest(shortest int) VimEditor {
	e = e.closeSuggestions()
	line := []rune(e.currentLine())
	start := e.wordBeforeCursor()
	prefix := string(line[start:e.col])
	member := isMember(line, start)
	if member {
		shortest = 1
	}
	if e.col-start < shortest || unicode.IsDigit(line[start]) || e.inText() ||
		e.col < len(line) && classOf(line[e.col]) == word {
		return e
	}

	type candidate struct {
		text string
		rank int // how far away it is used, or beyond any line for the language's own
	}
	best := map[string]int{}
	offer := func(text string, rank int) {
		if len([]rune(text)) <= len([]rune(prefix)) || !strings.HasPrefix(strings.ToLower(text), strings.ToLower(prefix)) {
			return
		}
		if !strings.HasPrefix(text, prefix) {
			rank += 1 << 20 // only matches when case is ignored
		}
		if old, ok := best[text]; !ok || rank < old {
			best[text] = rank
		}
	}

	for row := range e.lines {
		e.eachName(row, func(name string, col int, afterDot bool) {
			atCursor := row == e.row && col == start
			callable := e.kindAt(row, col) == syntax.Function
			if !atCursor && (!member || afterDot || callable) {
				offer(name, max(row-e.row, e.row-row))
			}
		})
	}
	if e.completion.Words == WordsAll {
		names, members := syntax.Words(e.language)
		if member {
			names = members
		}
		for _, name := range names {
			offer(name, 1<<16)
		}
	}

	found := make([]candidate, 0, len(best))
	for text, rank := range best {
		found = append(found, candidate{text, rank})
	}
	slices.SortFunc(found, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(len(a.text), len(b.text)), cmp.Compare(a.text, b.text))
	})
	for _, c := range found[:min(len(found), maxSuggestions)] {
		e.suggestions = append(e.suggestions, c.text)
	}
	return e
}

// eachName calls f for every name in a line of code, leaving out numbers, and
// anything in a string or comment.
func (e VimEditor) eachName(row int, f func(name string, col int, afterDot bool)) {
	line := []rune(e.lines[row])
	for col := 0; col < len(line); {
		if classOf(line[col]) != word {
			col++
			continue
		}
		end := col
		for end < len(line) && classOf(line[end]) == word {
			end++
		}
		if !unicode.IsDigit(line[col]) && e.isCode(row, col) {
			f(string(line[col:end]), col, isMember(line, col))
		}
		col = end
	}
}

// isMember reports whether the name at col belongs to what is before it, as in
// "node.next" or "node->next".
func isMember(line []rune, col int) bool {
	return col >= 1 && line[col-1] == '.' || col >= 2 && line[col-2] == '-' && line[col-1] == '>'
}

// wordBeforeCursor is where the word that ends at the cursor starts.
func (e VimEditor) wordBeforeCursor() int {
	line := []rune(e.currentLine())
	start := min(e.col, len(line))
	for start > 0 && classOf(line[start-1]) == word {
		start--
	}
	return start
}

// nextSuggestion moves the selection, going round at the ends.
func (e VimEditor) nextSuggestion(by int) VimEditor {
	if n := len(e.suggestions); n > 0 {
		e.suggestion = (e.suggestion + by + n) % n
	}
	return e
}

func (e VimEditor) acceptSuggestion() VimEditor {
	line := []rune(e.currentLine())
	start := e.wordBeforeCursor()
	text := e.suggestions[e.suggestion]
	e.lines[e.row] = string(line[:start]) + text + string(line[e.col:])
	e.col = start + len([]rune(text))
	return e.closeSuggestions()
}

// drawSuggestions lays the list over finished rows, lined up with the word being
// typed: below it if there is room, otherwise above. Rows keep their width.
func (e VimEditor) drawSuggestions(rows []string) {
	cursor := e.row - e.scroll
	below, above := len(rows)-cursor-1, cursor
	count := min(len(e.suggestions), maxVisible)
	top := cursor + 1
	if below < count && above > below {
		count = min(count, above)
		top = cursor - count
	} else {
		count = min(count, below)
	}
	if count <= 0 {
		return
	}
	first := max(0, e.suggestion-count+1)
	shown := e.suggestions[first : first+count]

	width := 0
	for _, s := range shown {
		width = max(width, ansi.StringWidth(s)+2)
	}
	width = min(width, e.width)

	left := e.gutterWidth() - 1 // the list has a space before each word
	line := []rune(e.currentLine())
	for col := e.left; col < e.wordBeforeCursor(); col++ {
		_, w := glyph(line[col])
		left += w
	}
	left = max(0, min(left, e.width-width))

	for i, s := range shown {
		style := design.Bar
		if first+i == e.suggestion {
			style = design.MenuSelected
		}
		text := ansi.Truncate(" "+s, width, "…")
		text += strings.Repeat(" ", width-ansi.StringWidth(text))
		rows[top+i] = overlay(rows[top+i], style.Render(text), left, width)
	}
}

// overlay puts text over part of a row that may have colours in it.
func overlay(row, text string, left, width int) string {
	before := ansi.Truncate(row, left, "")
	before += strings.Repeat(" ", left-ansi.StringWidth(before))

	// Cutting through a wide character can leave the rest one column off.
	want := max(0, ansi.StringWidth(row)-left-width)
	after := ""
	if want > 0 {
		after = ansi.TruncateLeft(row, left+width, "")
		if ansi.StringWidth(after) > want {
			after = ansi.TruncateLeft(row, left+width+1, "")
		}
		after = strings.Repeat(" ", max(0, want-ansi.StringWidth(after))) + after
	}
	return before + text + after
}
