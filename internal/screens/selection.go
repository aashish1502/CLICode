package screens

import (
	"fmt"
	"log"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/layout"
)

// Dragging with the mouse selects text in the pane it started in, and letting go
// copies it. The app has to do this itself: a terminal knows nothing of panes,
// and would select straight across both.

// cell is a place in a pane's text, counted from the top of the text rather than
// of the screen, so that scrolling does not move a selection.
type cell struct{ row, col int }

// textSelection is what is selected in the left pane, from anchor to head and
// including both. The editor keeps its own.
type textSelection struct {
	on           bool
	anchor, head cell
}

// columns is the part of a row that is selected, up to but not including to.
func (t textSelection) columns(row, width int) (from, to int, ok bool) {
	first, last := t.anchor, t.head
	if last.row < first.row || last.row == first.row && last.col < first.col {
		first, last = last, first
	}
	if !t.on || row < first.row || row > last.row {
		return 0, 0, false
	}
	to = width
	if row == last.row {
		to = min(to, last.col+1)
	}
	if row == first.row {
		from = min(first.col, to)
	}
	return from, to, true
}

// highlight draws the selection over the visible lines, the first of which is
// line top of the text.
func (t textSelection) highlight(body string, top int) string {
	if !t.on {
		return body
	}
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		width := ansi.StringWidth(line)
		if from, to, ok := t.columns(top+i, width); ok && from < to {
			lines[i] = ansi.Cut(line, 0, from) +
				design.PaintSelected(ansi.Cut(line, from, to)) +
				ansi.Cut(line, to, width)
		}
	}
	return strings.Join(lines, "\n")
}

// text is what is selected of lines, without the pane's own indentation.
func (t textSelection) text(lines []string) string {
	var out []string
	indent := -1
	for row, line := range lines {
		line = strings.TrimRight(ansi.Strip(line), " ")
		from, to, ok := t.columns(row, ansi.StringWidth(line))
		if !ok {
			continue
		}
		// Blanks stand in for what is left of the selection, so that the first
		// line is indented like the rest.
		line = strings.Repeat(" ", from) + ansi.Cut(line, from, to)
		if text := strings.TrimLeft(line, " "); text != "" {
			if n := len(line) - len(text); indent < 0 || n < indent {
				indent = n
			}
		}
		out = append(out, line)
	}
	for i, line := range out {
		out[i] = line[min(max(0, indent), len(line)):]
	}
	return strings.Trim(strings.Join(out, "\n"), "\n")
}

// leftText is everything in the open tab, and the first line of it on screen.
func (s ProblemScreen) leftText() (lines []string, top int) {
	w := s.problemDescription.Width
	switch {
	case s.tab == testsTabID && s.tests.editing:
		return strings.Split(s.tests.View(), "\n"), 0
	case s.tab == testsTabID:
		lines, _, _ = s.tests.lines()
		return lines, s.tests.top
	case s.tab == submissionsTab:
		return strings.Split(describeSubmissions(s.problem.Submissions, w), "\n"), s.submissions.YOffset
	default:
		return strings.Split(describe(s.problem, w), "\n"), s.problemDescription.YOffset
	}
}

// overEditor reports whether column x of the screen is in the editor pane.
func (s ProblemScreen) overEditor(x int) bool {
	if !s.split() {
		return s.activePane == editorPane
	}
	problemWidth, _ := s.paneWidths()
	return x >= problemWidth
}

func (s ProblemScreen) clearSelection() ProblemScreen {
	s.selecting, s.selected = false, textSelection{}
	s.codeEditor = s.codeEditor.ClearSelection()
	return s
}

// selectWith handles the mouse button and movement.
func (s ProblemScreen) selectWith(msg tea.MouseMsg) ProblemScreen {
	_, height := layout.Inner(s.width, layout.BodyHeight(s.height))
	y := msg.Y - layout.HeaderHeight(s.height) - 1 // the border

	switch msg.Action {
	case tea.MouseActionPress:
		s = s.clearSelection()
		if msg.Button != tea.MouseButtonLeft || y < 0 || y >= height {
			return s
		}
		s.selecting, s.selectingCode = true, s.overEditor(msg.X)
		return s.selectAt(msg.X, y, true)

	case tea.MouseActionMotion:
		if !s.selecting {
			return s
		}
		// Dragging past the top or bottom brings more into view.
		if y < 0 {
			s = s.scrollPane(s.selectingCode, -1)
		} else if y >= height {
			s = s.scrollPane(s.selectingCode, 1)
		}
		return s.selectAt(msg.X, max(0, min(y, height-1)), false)

	case tea.MouseActionRelease:
		if s.selecting {
			s.selecting = false
			return s.copySelection()
		}
	}
	return s
}

// selectAt starts or extends the selection at column x of the screen and row y
// of the pane.
func (s ProblemScreen) selectAt(x, y int, start bool) ProblemScreen {
	x-- // the border
	if s.selectingCode {
		if s.split() {
			problemWidth, _ := s.paneWidths()
			x -= problemWidth
		}
		if start {
			s.codeEditor = s.codeEditor.SelectFrom(x, y)
		} else {
			s.codeEditor = s.codeEditor.SelectTo(x, y)
		}
		return s
	}

	_, top := s.leftText()
	at := cell{top + y, max(0, x)}
	if start {
		s.selected = textSelection{anchor: at, head: at}
	} else {
		s.selected.on, s.selected.head = true, at
	}
	return s
}

func (s ProblemScreen) selection() string {
	if s.selectingCode {
		return s.codeEditor.Selected()
	}
	if !s.selected.on {
		return "" // there may not even be a problem to take text from
	}
	lines, _ := s.leftText()
	return s.selected.text(lines)
}

// copySelection puts the selection on the clipboard and says so.
func (s ProblemScreen) copySelection() ProblemScreen {
	text := s.selection()
	if strings.TrimSpace(text) == "" {
		return s.clearSelection()
	}
	if s.clipboard == nil {
		s.status = "cannot copy: no clipboard"
		return s
	}
	if err := s.clipboard.Write(text); err != nil {
		log.Printf("copying a selection: %v", err)
		s.status = "cannot copy: " + rootCause(err)
		return s
	}
	s.status = "copied"
	if n := strings.Count(text, "\n") + 1; n > 1 {
		s.status = fmt.Sprintf("copied %d lines", n)
	}
	return s
}
