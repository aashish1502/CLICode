package screens

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/models"
)

// describe renders a problem for the description pane, wrapped to width.
//
// It never fails: a problem that is missing pieces shows the pieces it has. The
// title and difficulty are left to the screen's header.
func describe(p *models.Problem, width int) string {
	var blocks []string

	if p.Description != "" {
		blocks = append(blocks, wrap(p.Description, width, 1))
	}

	for i, e := range p.Examples {
		lines := []string{heading(fmt.Sprintf("EXAMPLE %d", i+1))}
		for _, part := range []struct{ label, text string }{
			{"INPUT", e.Input},
			{"OUTPUT", e.Output},
			{"WHY", e.Explanation},
		} {
			if part.text != "" {
				lines = append(lines, wrap(design.Label.Render(fmt.Sprintf("%-6s", part.label))+"  "+part.text, width, 3))
			}
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}

	if len(p.Constraints) > 0 {
		lines := []string{heading("CONSTRAINTS")}
		for _, c := range p.Constraints {
			lines = append(lines, wrap(c, width, 3))
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}

	var about []string
	if p.Platform != "" {
		about = append(about, wrap(design.Help.Render(p.Platform), width, 1))
	}
	if len(p.Tags) > 0 {
		about = append(about, wrap(design.Help.Render(strings.Join(p.Tags, " · ")), width, 1))
	}
	if len(about) > 0 {
		blocks = append(blocks, strings.Join(about, "\n"))
	}

	return strings.Join(blocks, "\n\n")
}

func heading(s string) string { return " " + design.Title.Render(s) }

// wrap breaks text to fit width, indenting every resulting line. One column is
// kept free on the right so text never touches the border.
func wrap(text string, width, indent int) string {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ").Replace(text)
	pad := strings.Repeat(" ", indent)
	lines := strings.Split(ansi.Wrap(text, max(1, width-indent-1), ""), "\n")

	// Every line has to carry its own colours: a pane draws its border between
	// one line and the next, which ends any colour still open.
	open := ""
	for i, line := range lines {
		start := open
		for _, code := range colourCode.FindAllString(line, -1) {
			if code == colourReset || code == "\x1b[m" {
				open = ""
			} else {
				open += code
			}
		}
		if open != "" {
			line += colourReset
		}
		lines[i] = pad + start + line
	}
	return strings.Join(lines, "\n")
}

const colourReset = "\x1b[0m"

var colourCode = regexp.MustCompile("\x1b\\[[0-9;]*m")
