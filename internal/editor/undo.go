package editor

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

// maxUndo is how many steps back u can go.
const maxUndo = 500

// undoStep is the text on the other side of a change, and where the change was.
type undoStep struct {
	lines    []string
	row, col int
}

// recordChange makes the difference between before and e one step for u. It
// looks at the result rather than the command, so a new command can be undone
// without doing anything for it.
//
// As in vim, everything typed between entering and leaving insert mode is one
// step. Moving with the arrow keys starts another, and a paste is always its own.
func (e VimEditor) recordChange(before VimEditor, key tea.KeyMsg) VimEditor {
	if before.mode == Insert && !key.Paste {
		switch key.Type {
		case tea.KeyLeft, tea.KeyRight, tea.KeyUp, tea.KeyDown, tea.KeyHome, tea.KeyEnd:
			e.midStep = false
		}
	}
	if !slices.Equal(before.lines, e.lines) {
		if !before.midStep || key.Paste {
			e = e.pushUndo(before)
		}
		e.midStep = !key.Paste
	}
	if e.mode == Normal {
		e.midStep = false
	}
	return e
}

func (e VimEditor) pushUndo(before VimEditor) VimEditor {
	keep := before.undo[max(0, len(before.undo)-maxUndo+1):]
	e.undo = append(slices.Clone(keep), undoStep{before.lines, before.row, before.col})
	e.redo = nil
	return e
}

func (e VimEditor) undoChange() VimEditor {
	next, undo, redo := e.step(e.undo, e.redo)
	next.undo, next.redo = undo, redo
	return next
}

func (e VimEditor) redoChange() VimEditor {
	next, redo, undo := e.step(e.redo, e.undo)
	next.undo, next.redo = undo, redo
	return next
}

// step applies the newest entry of from, and returns both histories with the way
// back added to the other one.
func (e VimEditor) step(from, to []undoStep) (next VimEditor, rest, back []undoStep) {
	if len(from) == 0 {
		return e, from, to
	}
	last := from[len(from)-1]
	back = append(slices.Clone(to), undoStep{e.lines, last.row, last.col})
	e.lines, e.row, e.col = last.lines, last.row, last.col
	return e.clampRow().clampCol().clampScroll(), from[:len(from)-1], back
}

// Replace swaps the whole text, as SetValue does, but as a change u can undo.
func (e VimEditor) Replace(content string) VimEditor {
	next := e.SetValue(content)
	if slices.Equal(next.lines, e.lines) {
		return e
	}
	next.row, next.col = e.row, e.col
	return next.clampRow().clampCol().clampScroll().clampLeft().pushUndo(e)
}
