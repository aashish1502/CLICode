// Package layout is the frame every screen is drawn in.
//
// Its one promise is size: whatever a pane is given to show, what comes back is
// exactly the width and height asked for. A pane with a bug in it can look
// wrong, but it cannot push its neighbours around or scroll the terminal.
package layout

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/design"
)

// Fit clips and pads content to exactly w columns by h rows.
func Fit(content string, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	// A tab or carriage return has no fixed width, so neither can be allowed
	// through to the terminal.
	content = strings.NewReplacer("\r\n", "\n", "\r", "", "\t", "    ").Replace(content)

	lines := strings.Split(content, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	out := make([]string, h)
	for i := range out {
		line := ""
		if i < len(lines) {
			line = ansi.Truncate(lines[i], w, "")
		}
		out[i] = line + strings.Repeat(" ", max(0, w-ansi.StringWidth(line)))
	}
	return strings.Join(out, "\n")
}

// Bar is a single row with text at each end. When both do not fit, the left
// side is cut short and the right side is kept.
func Bar(left, right string, w int) string {
	rw := ansi.StringWidth(right)
	if rw == 0 || rw >= w {
		return Fit(left+right, w, 1)
	}
	return Fit(left, w-rw-1, 1) + " " + right
}

// Hints joins as many key hints as fit in w columns, dropping whole hints from
// the end rather than cutting one in half.
//
// A hint is a key, a space, and what it does. Only the second part is put in
// capitals: g and G are different keys.
func Hints(hints []string, w int) string {
	const gap = "   "
	line, used := "", 0
	for _, h := range hints {
		key, action, _ := strings.Cut(h, " ")
		next := design.BarKey.Render(key) + " " + strings.ToUpper(action)
		if used > 0 {
			next = gap + next
		}
		if used+ansi.StringWidth(next) > w {
			break
		}
		line += next
		used += ansi.StringWidth(next)
	}
	return line
}

// Dialog centres a pane in a body of bodyW by bodyH, shrinking it if need be.
func Dialog(p Pane, w, h, bodyW, bodyH int) string {
	w, h = min(w, bodyW), min(h, bodyH)
	return Fit(lipgloss.Place(max(0, bodyW), max(0, bodyH), lipgloss.Center, lipgloss.Center, p.Render(w, h)), bodyW, bodyH)
}

// Screen stacks a header, a body and a one-row footer into exactly w by h.
// BodyHeight is the height body has to fill.
func Screen(header, body, footer string, w, h int) string {
	return Fit(strings.Join([]string{
		Fit(header, w, HeaderHeight(h)),
		Fit(body, w, max(1, BodyHeight(h))),
		design.PaintBar(Fit(footer, w, 1)),
	}, "\n"), w, h)
}

// BodyHeight is what is left of h once the header and footer are drawn.
func BodyHeight(h int) int { return h - HeaderHeight(h) - 1 }

// HeaderHeight is the header's one row of text and a blank one below it. A short
// terminal needs that row more for the body.
func HeaderHeight(h int) int {
	if h < 16 {
		return 1
	}
	return 2
}

// Pane is a bordered box with labels set into its border.
type Pane struct {
	Title  string   // top left
	Tabs   []string // shown instead of Title, with Tab picked out
	Tab    int
	Note   string // bottom right
	Body   string
	Active bool
}

// Inner is the space inside a pane's border.
func Inner(w, h int) (int, int) { return max(0, w-2), max(0, h-2) }

// lines are the characters a border is drawn with. The active pane has a double
// border, so it stands out by shape as well as colour.
type lines struct{ topLeft, topRight, bottomLeft, bottomRight, across, down string }

var (
	singleLines = lines{"┌", "┐", "└", "┘", "─", "│"}
	doubleLines = lines{"╔", "╗", "╚", "╝", "═", "║"}
)

// Render draws the pane at exactly w by h, border included.
func (p Pane) Render(w, h int) string {
	iw, ih := Inner(w, h)
	if iw == 0 || ih == 0 {
		return Fit("", w, h)
	}

	border, l := design.PaneBorder, singleLines
	if p.Active {
		border, l = design.PaneBorderActive, doubleLines
	}
	rule := func(n int) string { return border.Render(strings.Repeat(l.across, max(0, n))) }

	label := p.label(iw-1, rule(1), border)
	top := rule(iw)
	if lw := ansi.StringWidth(label); lw > 0 && lw < iw {
		top = rule(1) + label + rule(iw-1-lw)
	}
	bottom := rule(iw)
	if note := " " + p.Note + " "; p.Note != "" && ansi.StringWidth(note) < iw {
		bottom = rule(iw-1-ansi.StringWidth(note)) + border.Render(note) + rule(1)
	}

	side := border.Render(l.down)
	rows := make([]string, 0, h)
	rows = append(rows, border.Render(l.topLeft)+top+border.Render(l.topRight))
	for _, line := range strings.Split(Fit(p.Body, iw, ih), "\n") {
		rows = append(rows, side+line+side)
	}
	rows = append(rows, border.Render(l.bottomLeft)+bottom+border.Render(l.bottomRight))
	return strings.Join(rows, "\n")
}

// label is the text set into the top border: the title, or the tabs with the
// open one in brackets. When the tabs do not all fit in w, only that one is
// named.
func (p Pane) label(w int, rule string, border lipgloss.Style) string {
	if len(p.Tabs) == 0 {
		if p.Title == "" {
			return ""
		}
		return border.Render(" " + p.Title + " ")
	}
	open := border.Render("[") + design.Title.Render(" "+p.Tabs[p.Tab]+" ") + border.Render("]")
	names := make([]string, len(p.Tabs))
	for i, name := range p.Tabs {
		names[i] = border.Render(" " + name + " ")
	}
	names[p.Tab] = open
	if all := strings.Join(names, rule); ansi.StringWidth(all) <= w {
		return all
	}
	return open
}
