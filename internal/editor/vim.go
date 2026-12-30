// Package editor is the code editor: Vim's modes and commands, and the help with
// writing code, which is highlighting, indentation and brackets.
//
// Both live here and are only reachable through VimEditor. It ignores every key
// until SetFocused(true), so nothing outside can move the cursor or change the
// text by passing it a key at the wrong time.
package editor

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/editor/internal/syntax"
	"github.com/aashish1502/clicode/internal/models"
)

// Mode represents the current Vim editing mode.
type Mode int

const (
	Normal Mode = iota
	Insert
)

// VimEditor is a self-contained Vim-modal editor that implements the Bubble Tea
// component pattern (value receiver, returns modified copy).
type VimEditor struct {
	lines   []string
	row     int
	col     int
	scroll  int // first visible line
	left    int // first visible column, in runes
	height  int
	width   int
	mode    Mode
	yank    string // line yank buffer
	pending string // first key of a two-key command (dd, cw, r)

	selected selection // with the mouse

	focused      bool // keys are going to the editor, so it shows a cursor
	cursorHidden bool // in the dark half of a blink
	justTyped    bool // skip the next blink, so the cursor is solid while typing

	// kinds says how to colour each rune of lines. It is worked out from
	// kindsOf, and only again once the text no longer matches that.
	language string
	kinds    [][]syntax.Kind
	kindsOf  string

	// closers are the closing brackets and quotes that were added for the user
	// and are still to the right of the cursor, innermost last.
	closers []rune

	// suggestions complete the word being typed, best first. suggestion is the
	// one Tab accepts.
	completion  Completion
	suggestions []string
	suggestion  int

	// tabs counts the Tab presses just before the cursor, so Backspace can take
	// each back whole.
	tabs int

	// undo and redo hold the text before and after each change, newest last.
	// midStep is on while further typing belongs to the newest one.
	undo, redo []undoStep
	midStep    bool

	clipboard Clipboard // nil means yanks stay inside the editor
	yankOnly  bool      // the last yank never reached the clipboard
}

// New returns an empty VimEditor sized to width × height.
func New(width, height int) VimEditor {
	return VimEditor{
		lines:  []string{""},
		width:  width,
		height: height,
		mode:   Normal,
	}
}

// WithClipboard connects yy, dd, p and P to a clipboard.
func (e VimEditor) WithClipboard(c Clipboard) VimEditor {
	e.clipboard = c
	return e
}

// SetLanguage says which language to colour the buffer as. One that is not known
// is shown without colours.
func (e VimEditor) SetLanguage(id string) VimEditor {
	if id == e.language {
		return e
	}
	e.language = id
	e.kindsOf = e.Value()
	e.kinds = syntax.Highlight(id, e.kindsOf)
	return e
}

// highlight brings the colours up to date with the text.
func (e VimEditor) highlight() VimEditor {
	if code := e.Value(); code != e.kindsOf {
		e.kindsOf = code
		e.kinds = syntax.Highlight(e.language, code)
	}
	return e
}

// SetSize resizes the editor viewport.
func (e VimEditor) SetSize(width, height int) VimEditor {
	e.width = width
	e.height = height
	return e.clampScroll().clampLeft()
}

// SetValue replaces the buffer contents and resets the cursor. There is nothing
// to undo afterwards; see Replace.
func (e VimEditor) SetValue(content string) VimEditor {
	e.lines = strings.Split(NormalizeNewlines(content), "\n")
	if len(e.lines) == 0 {
		e.lines = []string{""}
	}
	e.row = 0
	e.col = 0
	e.scroll = 0
	e.left = 0
	e.pending = ""
	e.undo, e.redo, e.midStep = nil, nil, false
	e.closers = nil
	return e.closeSuggestions().highlight()
}

// Value returns the current buffer as a single string.
func (e VimEditor) Value() string {
	return strings.Join(e.lines, "\n")
}

// ── Internal helpers ──────────────────────────────────────────────────────────

func (e VimEditor) currentLine() string {
	if e.row >= 0 && e.row < len(e.lines) {
		return e.lines[e.row]
	}
	return ""
}

// maxCol returns the largest valid column for the current mode.
func (e VimEditor) maxCol() int {
	runes := []rune(e.currentLine())
	if e.mode == Normal {
		if len(runes) == 0 {
			return 0
		}
		return len(runes) - 1
	}
	return len(runes)
}

func (e VimEditor) clampCol() VimEditor {
	max := e.maxCol()
	if e.col > max {
		e.col = max
	}
	if e.col < 0 {
		e.col = 0
	}
	return e
}

func (e VimEditor) clampRow() VimEditor {
	if e.row >= len(e.lines) {
		e.row = len(e.lines) - 1
	}
	if e.row < 0 {
		e.row = 0
	}
	return e
}

func (e VimEditor) clampScroll() VimEditor {
	if e.height <= 0 {
		return e
	}
	if e.row < e.scroll {
		e.scroll = e.row
	}
	if e.row >= e.scroll+e.height {
		e.scroll = e.row - e.height + 1
	}
	if e.scroll < 0 {
		e.scroll = 0
	}
	return e
}

func leadingSpaces(line string) string {
	var b strings.Builder
	for _, ch := range line {
		if ch == ' ' || ch == '\t' {
			b.WriteRune(ch)
		} else {
			break
		}
	}
	return b.String()
}

// NormalizeNewlines turns CRLF and bare CR into LF. Many terminals send CR for
// the line breaks in pasted text.
func NormalizeNewlines(text string) string {
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
}

// sanitize makes text from outside safe to hold in the buffer. Tabs become four
// spaces, matching the Tab key. Other control characters are dropped: drawn to
// the terminal, they would move the cursor or change colours.
func sanitize(text string) string {
	text = strings.ReplaceAll(NormalizeNewlines(text), "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
}

// ── Insert-mode operations ────────────────────────────────────────────────────

func (e VimEditor) insertRune(r rune) VimEditor {
	line := []rune(e.currentLine())
	col := e.col
	if col > len(line) {
		col = len(line)
	}
	newLine := append(append(append([]rune{}, line[:col]...), r), line[col:]...)
	e.lines[e.row] = string(newLine)
	e.col++
	return e
}

// insertText inserts already sanitized text at the cursor, splitting it into
// real lines. Unlike typing Enter it adds no indentation: pasted code brings its
// own. The cursor ends after the text, or on its last character in normal mode.
func (e VimEditor) insertText(text string) VimEditor {
	if text == "" {
		return e
	}
	line := []rune(e.currentLine())
	col := min(e.col, len(line))

	inserted := strings.Split(text, "\n")
	last := len(inserted) - 1
	endCol := len([]rune(inserted[last]))
	if last == 0 {
		endCol += col
	}
	inserted[0] = string(line[:col]) + inserted[0]
	inserted[last] += string(line[col:])

	newLines := make([]string, 0, len(e.lines)+last)
	newLines = append(newLines, e.lines[:e.row]...)
	newLines = append(newLines, inserted...)
	newLines = append(newLines, e.lines[e.row+1:]...)
	e.lines = newLines
	e.row += last
	e.col = endCol
	if e.mode == Normal {
		e.col--
	}
	return e.clampCol().clampScroll()
}

func (e VimEditor) insertNewline() VimEditor {
	line := e.currentLine()
	runes := []rune(line)
	col := e.col
	if col > len(runes) {
		col = len(runes)
	}
	before := string(runes[:col])
	after := string(runes[col:])
	outer := leadingSpaces(before)
	indent := outer
	if e.opensBlock(e.row, col) {
		indent += indentUnit(line)
	}

	newLines := make([]string, 0, len(e.lines)+2)
	newLines = append(newLines, e.lines[:e.row+1]...)
	newLines[e.row] = before
	if col > 0 && col < len(runes) && closerOf[runes[col-1]] == runes[col] {
		// Between { and }: the closing one gets a line of its own.
		newLines = append(newLines, indent, outer+after)
	} else {
		newLines = append(newLines, indent+after)
	}
	newLines = append(newLines, e.lines[e.row+1:]...)
	e.lines = newLines
	e.row++
	e.col = len([]rune(indent))
	return e.clampScroll()
}

func (e VimEditor) backspace() VimEditor {
	if e.col > 0 {
		line := []rune(e.currentLine())
		e.lines[e.row] = string(append(line[:e.col-1], line[e.col:]...))
		e.col--
	} else if e.row > 0 {
		prev := e.lines[e.row-1]
		cur := e.currentLine()
		e.col = len([]rune(prev))
		e.lines[e.row-1] = prev + cur
		e.lines = append(e.lines[:e.row], e.lines[e.row+1:]...)
		e.row--
	}
	return e.clampScroll()
}

// deleteForward deletes under the cursor. At the end of a line it joins the next
// one on.
func (e VimEditor) deleteForward() VimEditor {
	line := []rune(e.currentLine())
	if e.col < len(line) {
		e.lines[e.row] = string(append(line[:e.col], line[e.col+1:]...))
	} else if e.row < len(e.lines)-1 {
		e.lines[e.row] += e.lines[e.row+1]
		e.lines = append(e.lines[:e.row+1], e.lines[e.row+2:]...)
	}
	return e
}

// ── Normal-mode operations ────────────────────────────────────────────────────

func (e VimEditor) deleteLine() VimEditor {
	e = e.yankLine()
	if len(e.lines) == 1 {
		e.lines[0] = ""
		e.col = 0
		return e
	}
	e.lines = append(e.lines[:e.row], e.lines[e.row+1:]...)
	e = e.clampRow().clampCol().clampScroll()
	return e
}

func (e VimEditor) yankLine() VimEditor {
	return e.setYank(e.currentLine() + "\n")
}

// setYank records text for p, and offers it to the system clipboard.
func (e VimEditor) setYank(text string) VimEditor {
	e.yank = text
	e.yankOnly = e.clipboard == nil || e.clipboard.Write(text) != nil
	return e
}

// yanked returns what p should insert: the system clipboard when it is usable,
// otherwise the last line yanked here. A yank the clipboard refused wins over
// whatever older text the clipboard still holds.
func (e VimEditor) yanked() string {
	if e.clipboard != nil && !e.yankOnly {
		if text, err := e.clipboard.Read(); err == nil && text != "" {
			return text
		}
	}
	return e.yank
}

// paste implements p and P. As in vim, text ending in a newline is whole lines
// and goes below or above the current one; anything else goes in at the cursor.
func (e VimEditor) paste(above bool) VimEditor {
	text := sanitize(e.yanked())
	if text == "" {
		return e
	}

	if !strings.HasSuffix(text, "\n") {
		if !above && e.currentLine() != "" {
			e.col++
		}
		return e.insertText(text)
	}

	content := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	at := e.row + 1
	if above {
		at = e.row
	}
	newLines := make([]string, 0, len(e.lines)+len(content))
	newLines = append(newLines, e.lines[:at]...)
	newLines = append(newLines, content...)
	newLines = append(newLines, e.lines[at:]...)
	e.lines = newLines
	e.row = at
	e.col = 0
	return e.clampScroll()
}

func (e VimEditor) deleteChar() VimEditor {
	line := []rune(e.currentLine())
	if e.col < len(line) {
		e.lines[e.row] = string(append(line[:e.col], line[e.col+1:]...))
		e = e.clampCol()
	}
	return e
}

// ── Update ────────────────────────────────────────────────────────────────────

func (e VimEditor) Update(msg tea.Msg) (VimEditor, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok || !e.focused {
		return e, nil
	}
	e.cursorHidden, e.justTyped = false, true
	// Commands edit the lines in place. Giving them a copy keeps earlier copies
	// of the editor, and the undo steps, as they were.
	before := e
	e.lines = slices.Clone(e.lines)

	if e.mode == Normal && e.pending == "" && !key.Paste {
		switch key.String() {
		case "u":
			return e.undoChange().clampLeft().highlight(), nil
		case "ctrl+r":
			return e.redoChange().clampLeft().highlight(), nil
		}
	}
	e, cmd := e.updateKey(key)
	switch key.Type {
	case tea.KeyRunes, tea.KeySpace, tea.KeyTab, tea.KeyBackspace:
	default:
		e.closers = nil // the cursor may have left them behind
	}
	if key.Paste || e.mode == Normal || e.row != before.row {
		e.closers = nil
	}
	if key.Type != tea.KeyTab && key.Type != tea.KeyBackspace || before.Suggesting() {
		e.tabs = 0
	}
	e = e.recordChange(before, key)
	return e.clampLeft().highlight().updateSuggestions(before, key), cmd
}

func (e VimEditor) updateKey(key tea.KeyMsg) (VimEditor, tea.Cmd) {
	// A terminal paste arrives as one key message holding all the text, line
	// breaks included. It is text in either mode, never commands.
	if key.Paste {
		e.pending = ""
		return e.insertText(sanitize(string(key.Runes))), nil
	}
	if e.mode == Insert {
		return e.updateInsert(key)
	}
	return e.updateNormal(key)
}

func (e VimEditor) updateInsert(key tea.KeyMsg) (VimEditor, tea.Cmd) {
	switch key.Type {
	// ctrl+c leaves insert mode, as it does in vim. It must be handled here so
	// that typing is never interrupted by the app-level back binding.
	case tea.KeyEsc, tea.KeyCtrlC:
		e.mode = Normal
		e = e.clampCol() // normal mode max col is one less
	case tea.KeyEnter:
		e = e.insertNewline()
	case tea.KeyBackspace:
		if next, ok := e.deletePair(); ok {
			return next, nil
		}
		e = e.backspaceIndent()
	case tea.KeyDelete:
		e = e.deleteForward()
	case tea.KeyCtrlW:
		e = e.deleteWordBefore()
	case tea.KeyShiftTab:
		e = e.outdentLine()
	case tea.KeyCtrlN:
		e = e.nextSuggestion(1)
	case tea.KeyCtrlP:
		e = e.nextSuggestion(-1)
	case tea.KeyTab:
		if e.Suggesting() {
			return e.acceptSuggestion(), nil
		}
		for i := 0; i < indentWidth; i++ {
			e = e.insertRune(' ')
		}
		e.tabs++
	case tea.KeySpace:
		e = e.insertRune(' ')
	case tea.KeyLeft:
		if e.col > 0 {
			e.col--
		}
	case tea.KeyRight:
		line := []rune(e.currentLine())
		if e.col < len(line) {
			e.col++
		}
	case tea.KeyUp:
		if e.row > 0 {
			e.row--
			e = e.clampCol().clampScroll()
		}
	case tea.KeyDown:
		if e.row < len(e.lines)-1 {
			e.row++
			e = e.clampCol().clampScroll()
		}
	case tea.KeyHome:
		e.col = 0
	case tea.KeyEnd:
		e.col = len([]rune(e.currentLine()))
	case tea.KeyRunes:
		for _, r := range key.Runes {
			e = e.typeRune(r, len(key.Runes) == 1)
		}
	}
	return e, nil
}

func (e VimEditor) updateNormal(key tea.KeyMsg) (VimEditor, tea.Cmd) {
	k := key.String()

	if first := e.pending; first != "" {
		e.pending = ""
		return e.finishCommand(first, key), nil
	}

	switch k {
	// ── Enter insert mode ─────────────────────────────────────────────────────
	case "i":
		e.mode = Insert
	case "I":
		e.mode = Insert
		e.col = e.firstNonBlank()
	case "a":
		e.mode = Insert
		line := []rune(e.currentLine())
		if e.col < len(line) {
			e.col++
		}
	case "A":
		e.mode = Insert
		e.col = len([]rune(e.currentLine()))
	case "s":
		e.mode = Insert // first, so the cursor may stay past the end
		e = e.deleteChar()
	case "C":
		e = e.operate("c", e.col, len([]rune(e.currentLine())))
	case "o":
		e.mode = Insert
		indent := leadingSpaces(e.currentLine())
		if e.opensBlock(e.row, len([]rune(e.currentLine()))) {
			indent += indentUnit(e.currentLine())
		}
		at := e.row + 1
		newLines := make([]string, 0, len(e.lines)+1)
		newLines = append(newLines, e.lines[:at]...)
		newLines = append(newLines, indent)
		newLines = append(newLines, e.lines[at:]...)
		e.lines = newLines
		e.row = at
		e.col = len([]rune(indent))
		e = e.clampScroll()
	case "O":
		e.mode = Insert
		indent := leadingSpaces(e.currentLine())
		newLines := make([]string, 0, len(e.lines)+1)
		newLines = append(newLines, e.lines[:e.row]...)
		newLines = append(newLines, indent)
		newLines = append(newLines, e.lines[e.row:]...)
		e.lines = newLines
		e.col = len([]rune(indent))
		e = e.clampScroll()

	// ── Motion ────────────────────────────────────────────────────────────────
	case "h", "left":
		if e.col > 0 {
			e.col--
		}
	case "l", "right":
		line := []rune(e.currentLine())
		if e.col < len(line)-1 {
			e.col++
		}
	case "j", "down":
		if e.row < len(e.lines)-1 {
			e.row++
			e = e.clampCol().clampScroll()
		}
	case "k", "up":
		if e.row > 0 {
			e.row--
			e = e.clampCol().clampScroll()
		}
	case "0":
		e.col = 0
	case "^":
		e.col = e.firstNonBlank()
		e = e.clampCol()
	case "$":
		line := []rune(e.currentLine())
		if len(line) > 0 {
			e.col = len(line) - 1
		}
	case "G":
		e.row = len(e.lines) - 1
		e = e.clampCol().clampScroll()
	case "w":
		e = e.wordForward()
	case "b":
		e = e.wordBack()
	case "e":
		e = e.wordEnd()
	case "ctrl+d":
		half := e.height / 2
		e.row += half
		if e.row >= len(e.lines) {
			e.row = len(e.lines) - 1
		}
		e = e.clampCol().clampScroll()
	case "ctrl+u":
		half := e.height / 2
		e.row -= half
		if e.row < 0 {
			e.row = 0
		}
		e = e.clampCol().clampScroll()

	// ── Edit ──────────────────────────────────────────────────────────────────
	case "x", "delete":
		e = e.deleteChar()
	case "X":
		if e.col > 0 {
			e = e.backspace()
		}
	case "D":
		e = e.operate("d", e.col, len([]rune(e.currentLine())))
	case "J":
		e = e.joinLines()
	case "p":
		e = e.paste(false)
	case "P":
		e = e.paste(true)

	// ── Two-key sequence starters ─────────────────────────────────────────────
	case "d", "c", "y", "g", "r", ">", "<":
		e.pending = k
	}

	return e, nil
}

// ── View ──────────────────────────────────────────────────────────────────────

// SetFocused says whether keys are going to the editor. Without them it shows no
// cursor and ignores every key. Losing focus ends insert mode and drops a
// half-typed command.
func (e VimEditor) SetFocused(focused bool) VimEditor {
	e.focused = focused
	if !focused {
		e.mode, e.pending = Normal, ""
		e.closers, e.midStep, e.tabs = nil, false, 0
		e = e.clampCol().closeSuggestions()
	}
	e.cursorHidden, e.justTyped = false, focused
	return e
}

func (e VimEditor) Focused() bool { return e.focused }

// Inserting reports whether keys are being typed into the text.
func (e VimEditor) Inserting() bool { return e.focused && e.mode == Insert }

// Blink moves the cursor to the other half of its blink, or keeps it solid
// while active is false.
func (e VimEditor) Blink(active bool) VimEditor {
	e.cursorHidden = active && !e.justTyped && !e.cursorHidden
	e.justTyped = false
	return e
}

// Cursor returns the cursor's line and column, counted from 1.
func (e VimEditor) Cursor() (line, col int) { return e.row + 1, e.col + 1 }

// Scroll moves the view by a number of lines, down if positive. The cursor stays
// on its line until that leaves the screen, and then on the nearest line shown.
// Like a key, it does nothing until the editor has focus.
func (e VimEditor) Scroll(lines int) VimEditor {
	top := max(0, min(e.scroll+lines, len(e.lines)-e.height))
	if !e.focused || top == e.scroll {
		return e
	}
	e.scroll = top
	row := max(top, min(e.row, top+e.height-1))
	if row == e.row {
		return e
	}
	e.row = row
	// Moving the cursor ends whatever was being typed, as an arrow key does.
	e.pending, e.closers, e.midStep, e.tabs = "", nil, false, 0
	return e.clampRow().clampCol().closeSuggestions().clampLeft()
}

// Position is where the cursor and the view are, for SetPosition to return to.
func (e VimEditor) Position() models.Position {
	return models.Position{Line: e.row, Col: e.col, Scroll: e.scroll}
}

// SetPosition goes back to an earlier position, or as near to it as the text
// allows. The editor needs its size first, to know what fits on screen.
func (e VimEditor) SetPosition(p models.Position) VimEditor {
	e.row, e.col = p.Line, p.Col
	e = e.clampRow().clampCol()
	e.scroll = max(0, min(p.Scroll, len(e.lines)-1))
	e.left = 0
	return e.clampScroll().clampLeft()
}

// gutterWidth is the room line numbers take: at least two digits, plus a space
// on either side.
func (e VimEditor) gutterWidth() int {
	return max(2, len(strconv.Itoa(len(e.lines)))) + 2
}

// textWidth is what is left for code beside the line numbers.
func (e VimEditor) textWidth() int { return max(1, e.width-e.gutterWidth()) }

// glyph is how a rune is drawn, and how many columns it takes. Buffers can come
// from a saved solution or starter code, so they may hold tabs and control
// characters that the terminal must not see raw.
func glyph(r rune) (string, int) {
	switch {
	case r == '\t':
		return "    ", 4
	case unicode.IsControl(r):
		return "?", 1
	}
	return string(r), ansi.StringWidth(string(r))
}

// clampLeft scrolls sideways just far enough to keep the cursor on screen.
func (e VimEditor) clampLeft() VimEditor {
	if e.col < e.left {
		e.left = e.col
	}
	runes := []rune(e.currentLine())
	used := 1 // the cursor itself, when it sits past the end of the line
	if e.col < len(runes) {
		_, used = glyph(runes[e.col])
	}
	first := e.col
	for first > 0 {
		_, w := glyph(runes[first-1])
		if used+w > e.textWidth() {
			break
		}
		used += w
		first--
	}
	e.left = max(e.left, first)
	return e
}

// View renders the buffer with line numbers, never larger than the configured
// width × height. Lines too long to fit scroll sideways with the cursor; "…"
// marks one that continues past the right edge.
func (e VimEditor) View() string {
	if e.height <= 0 || e.width <= 0 {
		return ""
	}

	digits := e.gutterWidth() - 2
	brackets := e.matchingBrackets()
	rows := make([]string, 0, e.height)
	for row := e.scroll; row < len(e.lines) && len(rows) < e.height; row++ {
		style := design.LineNumber
		if row == e.row {
			style = design.LineNumberCurrent
		}
		rows = append(rows, style.Render(fmt.Sprintf(" %*d ", digits, row+1))+e.renderLine(row, brackets))
	}
	for len(rows) < e.height {
		rows = append(rows, design.LineNumber.Render(" ~"))
	}
	e.drawSuggestions(rows)
	return strings.Join(rows, "\n")
}

func (e VimEditor) renderLine(row int, brackets []position) string {
	cursor := design.CursorNormal
	if e.mode == Insert {
		cursor = design.CursorInsert
	}
	showCursor := row == e.row && e.focused && !e.cursorHidden
	runes := []rune(e.lines[row])
	width := e.textWidth()
	selectedFrom, selectedTo, _ := e.selectedIn(row)
	var kinds []syntax.Kind
	if row < len(e.kinds) {
		kinds = e.kinds[row]
	}

	// Runes of one kind are coloured together, to send the terminal less.
	var sb, run strings.Builder
	runKind := syntax.Plain
	flush := func() {
		if run.Len() > 0 {
			sb.WriteString(paint(runKind, run.String()))
			run.Reset()
		}
	}
	used := 0
	for i := e.left; i < len(runes); i++ {
		g, w := glyph(runes[i])
		isCursor := row == e.row && i == e.col

		// Keep a column for the marker, unless the cursor is what needs it.
		if i < len(runes)-1 && used+w > width-1 && !isCursor || used+w > width {
			flush()
			if used < width {
				sb.WriteString(design.LineNumber.Render("…"))
			}
			return sb.String()
		}
		used += w
		if isCursor && showCursor {
			flush()
			sb.WriteString(cursor.Render(g))
			continue
		}
		if i >= selectedFrom && i < selectedTo {
			flush()
			kind := syntax.Plain
			if i < len(kinds) {
				kind = kinds[i]
			}
			sb.WriteString(design.PaintSelected(paint(kind, g)))
			continue
		}
		if slices.Contains(brackets, position{row, i}) {
			flush()
			sb.WriteString(design.CodeBracket.Render(g))
			continue
		}
		kind := syntax.Plain
		if i < len(kinds) {
			kind = kinds[i]
		}
		if kind != runKind {
			flush()
			runKind = kind
		}
		run.WriteString(g)
	}
	flush()
	if row == e.row && e.col >= len(runes) && used < width {
		if showCursor {
			sb.WriteString(cursor.Render(" "))
		} else {
			sb.WriteString(" ")
		}
	}
	return sb.String()
}

func paint(kind syntax.Kind, text string) string {
	switch kind {
	case syntax.Keyword:
		return design.CodeKeyword.Render(text)
	case syntax.Type:
		return design.CodeType.Render(text)
	case syntax.Function:
		return design.CodeFunction.Render(text)
	case syntax.String:
		return design.CodeString.Render(text)
	case syntax.Constant:
		return design.CodeConstant.Render(text)
	case syntax.Comment:
		return design.CodeComment.Render(text)
	}
	return text
}

// ModeString returns a status-bar string for the current mode.
func (e VimEditor) ModeString() string {
	if e.mode == Insert {
		return design.BarInsert.Render(" INSERT ")
	}
	return design.BarNormal.Render(" NORMAL ")
}
