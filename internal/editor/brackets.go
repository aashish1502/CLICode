package editor

import (
	"strings"
	"unicode"

	"github.com/aashish1502/clicode/internal/editor/internal/syntax"
)

var closerOf = map[rune]rune{'(': ')', '[': ']', '{': '}'}
var openerOf = map[rune]rune{')': '(', ']': '[', '}': '{'}

// kindAt is what the rune at a position is part of. Positions outside the text
// are Plain.
func (e VimEditor) kindAt(row, col int) syntax.Kind {
	if row < 0 || row >= len(e.kinds) || col < 0 || col >= len(e.kinds[row]) {
		return syntax.Plain
	}
	return e.kinds[row][col]
}

// ── Closing brackets and quotes ───────────────────────────────────────────────

// typeRune inserts a typed character, along with whatever belongs with it: an
// opening bracket or quote brings its closing one, and typing a closing one that
// was brought along moves past it instead of adding another.
//
// alone is false when the terminal delivered several characters at once. That
// may be a paste, which already has its closing brackets.
func (e VimEditor) typeRune(r rune, alone bool) VimEditor {
	line := []rune(e.currentLine())
	next := rune(0)
	if e.col < len(line) {
		next = line[e.col]
	}

	if n := len(e.closers); n > 0 && e.closers[n-1] == r && next == r {
		e.closers = e.closers[:n-1]
		e.col++
		return e
	}
	if _, ok := openerOf[r]; ok {
		e = e.alignCloser(r)
	}

	closer, isBracket := closerOf[r]
	if !isBracket && (r == '"' || r == '\'') && e.quoteOpens(r) {
		closer = r
	}
	if closer == 0 || !alone || e.inText() || !roomToClose(next) {
		return e.insertRune(r)
	}
	e = e.insertRune(r).insertRune(closer)
	e.col--
	e.closers = append(e.closers[:len(e.closers):len(e.closers)], closer)
	return e
}

// roomToClose reports whether a closing bracket may go in front of next. Before
// a word, the user is more likely to be wrapping what is already there.
func roomToClose(next rune) bool {
	return next == 0 || unicode.IsSpace(next) || strings.ContainsRune(")]},;:", next)
}

// quoteOpens reports whether a quote typed here starts a string, as opposed to
// ending one or being an apostrophe.
func (e VimEditor) quoteOpens(quote rune) bool {
	if quote == '\'' && (e.language == "rust" || e.language == "racket") {
		return false // lifetimes, and quoted symbols
	}
	before := []rune(e.currentLine())[:e.col]
	start := len(before)
	for start > 0 && (unicode.IsLetter(before[start-1]) || unicode.IsDigit(before[start-1]) || before[start-1] == '_') {
		start--
	}
	switch word := strings.ToLower(string(before[start:])); word {
	case "":
		return start == 0 || before[start-1] != quote && before[start-1] != '\\'
	case "f", "r", "b", "u", "fr", "rf", "br", "rb": // f"..."
		return true
	}
	return false
}

// inText reports whether the cursor is inside a string or a comment.
func (e VimEditor) inText() bool {
	line := []rune(e.currentLine())
	last := e.kindAt(e.row, e.col-1)
	if e.col < len(line) {
		return last != syntax.Plain && last == e.kindAt(e.row, e.col) &&
			(last == syntax.String || last == syntax.Comment)
	}
	switch last {
	case syntax.Comment:
		return true
	case syntax.String: // past the end of a finished string is outside it
		return line[e.col-1] != '"' && line[e.col-1] != '\'' && line[e.col-1] != '`'
	}
	return false
}

// deletePair removes an empty pair that was just typed, if the cursor is inside
// one.
func (e VimEditor) deletePair() (VimEditor, bool) {
	line := []rune(e.currentLine())
	n := len(e.closers)
	if n == 0 || e.col == 0 || e.col >= len(line) {
		return e, false
	}
	opener, closer := line[e.col-1], e.closers[n-1]
	if line[e.col] != closer || opener != closer && closerOf[opener] != closer {
		return e, false
	}
	e.closers = e.closers[:n-1]
	return e.deleteForward().backspace(), true
}

// ── Indentation ───────────────────────────────────────────────────────────────

// opensBlock reports whether a line, up to col, ends by opening a block, so that
// the next line belongs one level further in.
func (e VimEditor) opensBlock(row, col int) bool {
	line := []rune(e.lines[row])
	for col--; col >= 0; col-- {
		kind := e.kindAt(row, col)
		if unicode.IsSpace(line[col]) || kind == syntax.Comment {
			continue
		}
		if kind == syntax.String {
			return false
		}
		_, bracket := closerOf[line[col]]
		return bracket || line[col] == ':' && strings.HasPrefix(e.language, "python")
	}
	return false
}

// alignCloser moves a line holding nothing but the cursor to the indentation of
// the bracket about to be closed.
func (e VimEditor) alignCloser(closer rune) VimEditor {
	if strings.TrimSpace(e.currentLine()) != "" {
		return e
	}
	row, _, ok := e.scan(e.row, e.col, -1, 0, closer)
	if !ok {
		return e
	}
	e.lines[e.row] = leadingSpaces(e.lines[row])
	e.col = len([]rune(e.lines[e.row]))
	return e
}

// ── Matching brackets ─────────────────────────────────────────────────────────

type position struct{ row, col int }

// matchingBrackets returns the bracket at the cursor and its partner, or nil.
// While inserting, the bracket just before the cursor counts too.
func (e VimEditor) matchingBrackets() []position {
	if !e.focused {
		return nil
	}
	cols := []int{e.col}
	if e.mode == Insert {
		cols = append(cols, e.col-1)
	}
	line := []rune(e.currentLine())
	for _, col := range cols {
		if col < 0 || col >= len(line) || !e.isCode(e.row, col) {
			continue
		}
		// Only a partner on screen is of any use, so look no further.
		row, partner, ok := 0, 0, false
		if _, opener := closerOf[line[col]]; opener {
			row, partner, ok = e.scan(e.row, col+1, 1, e.scroll+e.height-1, line[col])
		} else if _, closer := openerOf[line[col]]; closer {
			row, partner, ok = e.scan(e.row, col, -1, e.scroll, line[col])
		}
		if ok {
			return []position{{e.row, col}, {row, partner}}
		}
	}
	return nil
}

// isCode is false inside strings and comments, where brackets are only text.
func (e VimEditor) isCode(row, col int) bool {
	kind := e.kindAt(row, col)
	return kind != syntax.String && kind != syntax.Comment
}

// scan looks for the partner of bracket, starting beside it at row, col. It goes
// forward to lastRow for direction 1, or back to it for -1. Nested pairs of the
// same bracket are skipped.
func (e VimEditor) scan(row, col, direction, lastRow int, bracket rune) (int, int, bool) {
	partner := closerOf[bracket]
	if direction < 0 {
		partner = openerOf[bracket]
		col--
	}
	depth := 0
	for first := true; row >= 0 && row < len(e.lines) && (lastRow-row)*direction >= 0; row += direction {
		line := []rune(e.lines[row])
		if !first {
			col = 0
			if direction < 0 {
				col = len(line) - 1
			}
		}
		first = false
		for ; col >= 0 && col < len(line); col += direction {
			if line[col] != bracket && line[col] != partner || !e.isCode(row, col) {
				continue
			}
			if line[col] == bracket {
				depth++
			} else if depth > 0 {
				depth--
			} else {
				return row, col, true
			}
		}
	}
	return 0, 0, false
}
