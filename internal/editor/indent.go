package editor

import "strings"

const indentWidth = 4

// indentUnit is one level of indentation, in the style of the line given.
func indentUnit(line string) string {
	if strings.HasPrefix(line, "\t") {
		return "\t"
	}
	return strings.Repeat(" ", indentWidth)
}

// backspaceIndent is Backspace: it takes back a whole Tab. Within a line's
// indentation it goes back to the previous level, however the spaces got there.
// Anywhere else it deletes one character.
func (e VimEditor) backspaceIndent() VimEditor {
	before := []rune(e.currentLine())[:e.col]
	count := 1
	if e.tabs > 0 {
		e.tabs--
		count = indentWidth
	} else if e.col > 0 && strings.Trim(string(before), " ") == "" {
		count = (e.col-1)%indentWidth + 1
	}
	for range count {
		e = e.backspace()
	}
	return e
}

// indented is a line moved one level right. An empty one stays empty.
func (e VimEditor) indented(line string) string {
	if line == "" {
		return line
	}
	return indentUnit(line) + line
}

// outdentLine moves the current line one level left, or as far as it will go.
// The cursor stays on the same character.
func (e VimEditor) outdentLine() VimEditor {
	line := e.currentLine()
	cut := 0
	if strings.HasPrefix(line, "\t") {
		cut = 1
	} else {
		cut = min(len(line)-len(strings.TrimLeft(line, " ")), indentWidth)
	}
	e.lines[e.row] = line[cut:]
	e.col = max(0, e.col-cut)
	return e.clampCol()
}
