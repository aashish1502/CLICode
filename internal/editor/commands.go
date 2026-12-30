package editor

import (
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
)

// Pending is the first half of a command waiting for the rest, such as "d". The
// next key belongs to the editor whatever it is: "rt" replaces a character.
func (e VimEditor) Pending() string { return e.pending }

// finishCommand runs a two-key command. As in vim, a second key that makes no
// sense cancels the first.
func (e VimEditor) finishCommand(first string, key tea.KeyMsg) VimEditor {
	k := key.String()
	if first == "r" {
		if key.Type == tea.KeyRunes && len(key.Runes) == 1 || key.Type == tea.KeySpace {
			return e.replaceChar([]rune(k)[0])
		}
		return e
	}

	switch first + k {
	case "dd":
		return e.deleteLine()
	case "yy":
		return e.yankLine()
	case "cc":
		indent := leadingSpaces(e.currentLine())
		e.lines[e.row] = indent
		e.col = len([]rune(indent))
		e.mode = Insert
		return e
	case "gg":
		e.row, e.col, e.scroll = 0, 0, 0
		return e
	case ">>":
		e.lines[e.row] = e.indented(e.currentLine())
		e.col = e.firstNonBlank()
		return e.clampCol()
	case "<<":
		e = e.outdentLine()
		e.col = e.firstNonBlank()
		return e.clampCol()
	}

	if !strings.Contains("dcy", first) {
		return e
	}
	from, to, ok := e.span(k, first == "c")
	if !ok {
		return e
	}
	return e.operate(first, from, to)
}

// span is the part of the current line that a motion covers after d, c or y.
// These never reach into another line.
func (e VimEditor) span(motion string, change bool) (from, to int, ok bool) {
	line := []rune(e.currentLine())
	from, to = e.col, e.col
	switch motion {
	case "w", "e":
		if e.col >= len(line) {
			return from, to, true
		}
		start := classOf(line[e.col])
		if motion == "e" && (start == space || e.col+1 < len(line) && classOf(line[e.col+1]) != start) {
			// Already at the end of a word, so e means the next one.
			to++
			for to < len(line) && classOf(line[to]) == space {
				to++
			}
			if to == len(line) {
				return from, to, true
			}
			start = classOf(line[to])
		}
		for to < len(line) && classOf(line[to]) == start {
			to++
		}
		// cw leaves the space after the word, so the new word can take its place.
		for motion == "w" && !change && to < len(line) && classOf(line[to]) == space {
			to++
		}
	case "b":
		from = wordStart(line, e.col)
	case "0":
		from = 0
	case "^":
		from, to = min(e.col, e.firstNonBlank()), max(e.col, e.firstNonBlank())
	case "$":
		to = len(line)
	default:
		return 0, 0, false
	}
	return from, to, true
}

// operate applies d, c or y to part of the current line. d and y put it on the
// clipboard, as dd and yy do. c does not, so changing a word leaves what was
// copied ready to paste.
func (e VimEditor) operate(op string, from, to int) VimEditor {
	line := []rune(e.currentLine())
	if op != "c" && to > from {
		e = e.setYank(string(line[from:to]))
	}
	e.col = from
	if op == "y" {
		return e.clampCol()
	}
	e.lines[e.row] = string(line[:from]) + string(line[to:])
	if op == "c" {
		e.mode = Insert
	}
	return e.clampCol()
}

func (e VimEditor) replaceChar(r rune) VimEditor {
	line := []rune(e.currentLine())
	if e.col < len(line) {
		line[e.col] = r
		e.lines[e.row] = string(line)
	}
	return e
}

// joinLines brings the next line up to the end of this one, with one space in
// place of its indentation.
func (e VimEditor) joinLines() VimEditor {
	if e.row >= len(e.lines)-1 {
		return e
	}
	line := e.currentLine()
	next := strings.TrimLeft(e.lines[e.row+1], " \t")
	e.col = len([]rune(line))
	if line != "" && next != "" && !strings.HasSuffix(line, " ") && !strings.HasPrefix(next, ")") {
		next = " " + next
	}
	e.lines[e.row] = line + next
	e.lines = append(e.lines[:e.row+1], e.lines[e.row+2:]...)
	return e.clampCol()
}

// ── Words ─────────────────────────────────────────────────────────────────────

// A word is a run of letters, digits and underscores, or a run of anything else
// that is not a space. So "foo(bar" is three words.
type class int

const (
	space class = iota
	word
	punctuation
)

func classOf(r rune) class {
	switch {
	case unicode.IsSpace(r):
		return space
	case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
		return word
	}
	return punctuation
}

// wordStart is where the word before col starts.
func wordStart(line []rune, col int) int {
	for col > 0 && classOf(line[col-1]) == space {
		col--
	}
	if col == 0 {
		return 0
	}
	for start := classOf(line[col-1]); col > 0 && classOf(line[col-1]) == start; {
		col--
	}
	return col
}

func (e VimEditor) firstNonBlank() int {
	return len([]rune(leadingSpaces(e.currentLine())))
}

// wordForward moves to the start of the next word. An empty line counts as one.
func (e VimEditor) wordForward() VimEditor {
	line := []rune(e.currentLine())
	if e.col < len(line) {
		for start := classOf(line[e.col]); e.col < len(line) && classOf(line[e.col]) == start; {
			e.col++
		}
	}
	for {
		for e.col < len(line) && classOf(line[e.col]) == space {
			e.col++
		}
		if e.col < len(line) || e.row == len(e.lines)-1 {
			return e.clampCol().clampScroll()
		}
		e.row++
		e.col = 0
		if line = []rune(e.currentLine()); len(line) == 0 {
			return e.clampScroll()
		}
	}
}

// wordBack moves to the start of this word, or of the one before.
func (e VimEditor) wordBack() VimEditor {
	for {
		line := []rune(e.currentLine())
		start := wordStart(line, min(e.col, len(line)))
		if start < e.col && classOf(line[start]) != space || e.row == 0 {
			e.col = start
			return e.clampCol().clampScroll()
		}
		e.row--
		e.col = len([]rune(e.currentLine()))
		if e.col == 0 {
			return e.clampScroll()
		}
	}
}

// wordEnd moves to the end of this word, or of the next one.
func (e VimEditor) wordEnd() VimEditor {
	row, col := e.row, e.col+1
	for ; row < len(e.lines); row, col = row+1, 0 {
		line := []rune(e.lines[row])
		for col < len(line) && classOf(line[col]) == space {
			col++
		}
		if col >= len(line) {
			continue
		}
		for start := classOf(line[col]); col+1 < len(line) && classOf(line[col+1]) == start; {
			col++
		}
		e.row, e.col = row, col
		return e.clampScroll()
	}
	e.row = len(e.lines) - 1
	e.col = len([]rune(e.currentLine()))
	return e.clampCol().clampScroll()
}

// deleteWordBefore is ctrl+w while inserting.
func (e VimEditor) deleteWordBefore() VimEditor {
	if e.col == 0 {
		return e.backspace()
	}
	line := []rune(e.currentLine())
	from := wordStart(line, e.col)
	e.lines[e.row] = string(line[:from]) + string(line[e.col:])
	e.col = from
	return e
}
