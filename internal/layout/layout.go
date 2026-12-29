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
func Hints(hints []string, w int) string {
	const gap = "   "
	line := ""
	for _, h := range hints {
		next := h
		if line != "" {
			next = line + gap + h
		}
		if ansi.StringWidth(next) > w {
			break
		}
		line = next
	}
	return line
}

// Screen stacks a one-row header, a body and a one-row footer into exactly w by
// h. BodyHeight is the height body has to fill.
func Screen(header, body, footer string, w, h int) string {
	return Fit(strings.Join([]string{
		Fit(header, w, 1),
		Fit(body, w, max(1, BodyHeight(h))),
		Fit(footer, w, 1),
	}, "\n"), w, h)
}

// BodyHeight is what is left of h once the header and footer are drawn.
func BodyHeight(h int) int { return h - 2 }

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

// Render draws the pane at exactly w by h, border included.
func (p Pane) Render(w, h int) string {
	iw, ih := Inner(w, h)
	if iw == 0 || ih == 0 {
		return Fit("", w, h)
	}

	border := design.PaneBorder
	if p.Active {
		border = design.PaneBorderActive
	}
	side := border.Render("│")

	rows := make([]string, 0, h)
	rows = append(rows, border.Render("╭")+edge(p.label(iw, border), "", iw, border)+border.Render("╮"))
	for _, line := range strings.Split(Fit(p.Body, iw, ih), "\n") {
		rows = append(rows, side+line+side)
	}
	rows = append(rows, border.Render("╰")+edge("", border.Render(p.Note), iw, border)+border.Render("╯"))
	return strings.Join(rows, "\n")
}

// label is the text set into the top border: the title, or the tabs. When the
// tabs do not all fit, only the open one is named.
func (p Pane) label(w int, border lipgloss.Style) string {
	if len(p.Tabs) == 0 {
		return border.Render(p.Title)
	}
	names := make([]string, len(p.Tabs))
	for i, name := range p.Tabs {
		if i == p.Tab {
			names[i] = design.Title.Render(name)
		} else {
			names[i] = border.Render(name)
		}
	}
	all := strings.Join(names, border.Render(" │ "))
	if ansi.StringWidth(all)+2 > w {
		return names[p.Tab]
	}
	return all
}

// edge is a horizontal border w columns wide with an already coloured label at
// one end. A label that does not fit is left out.
func edge(left, right string, w int, border lipgloss.Style) string {
	pad := func(s string) string {
		if ansi.StringWidth(s) == 0 {
			return ""
		}
		return " " + s + " "
	}
	left, right = pad(left), pad(right)
	fill := w - ansi.StringWidth(left) - ansi.StringWidth(right)
	if fill < 0 {
		return border.Render(strings.Repeat("─", w))
	}
	return left + border.Render(strings.Repeat("─", fill)) + right
}
