package editor

import "strings"

// selection is text picked out with the mouse, from anchor to head and including
// both. It never moves the cursor, so it works without the editor being entered.
type selection struct {
	on           bool
	anchor, head position
}

// SelectFrom starts a selection at a cell of the view. Nothing is selected until
// SelectTo.
func (e VimEditor) SelectFrom(x, y int) VimEditor {
	at := e.at(x, y)
	e.selected = selection{anchor: at, head: at}
	return e
}

// SelectTo extends the selection to a cell. One outside the view counts as the
// nearest inside it.
func (e VimEditor) SelectTo(x, y int) VimEditor {
	e.selected.on, e.selected.head = true, e.at(x, y)
	return e
}

func (e VimEditor) ClearSelection() VimEditor {
	e.selected = selection{}
	return e
}

// Selected is the selected code: whole lines as they are in the buffer, without
// line numbers, and including what is past the edge of the screen.
func (e VimEditor) Selected() string {
	var lines []string
	for row := range e.lines {
		if from, to, ok := e.selectedIn(row); ok {
			lines = append(lines, string([]rune(e.lines[row])[from:to]))
		}
	}
	return strings.Join(lines, "\n")
}

// selectedIn is the part of a line that is selected, up to but not including to.
func (e VimEditor) selectedIn(row int) (from, to int, ok bool) {
	first, last := e.selected.anchor, e.selected.head
	if last.row < first.row || last.row == first.row && last.col < first.col {
		first, last = last, first
	}
	if !e.selected.on || row < first.row || row > last.row {
		return 0, 0, false
	}
	to = len([]rune(e.lines[row]))
	if row == last.row {
		to = min(to, last.col+1)
	}
	if row == first.row {
		from = min(first.col, to)
	}
	return from, to, true
}

// at is the place in the buffer drawn at a cell of the view. The line numbers
// count as the start of a line, and the right-hand edge as its end.
func (e VimEditor) at(x, y int) position {
	row := min(e.scroll+max(0, min(y, e.height-1)), len(e.lines)-1)
	x -= e.gutterWidth()
	if x < 0 {
		return position{row, 0}
	}
	runes := []rune(e.lines[row])
	if x >= e.textWidth()-1 {
		return position{row, len(runes)}
	}
	col, used := e.left, 0
	for ; col < len(runes); col++ {
		_, w := glyph(runes[col])
		if used += w; used > x {
			break
		}
	}
	return position{row, min(col, len(runes))}
}
