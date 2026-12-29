package screens

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/layout"
)

// requestQuit is the only way the app quits by itself. It stores unsaved work
// and leaves, unless some of it could not be stored: then it asks first.
func (r Router) requestQuit() (Router, tea.Cmd) {
	r.autosave()
	r.losing = r.unstored()
	if len(r.losing) == 0 {
		return r, tea.Quit
	}
	return r, nil
}

// unstored names the work that exists only in memory.
func (r Router) unstored() []string {
	var out []string
	for _, p := range r.stack.problems() {
		d := p.drafts()
		if r.data.Writable() && d.Equal(r.stored[p.problem.ID].drafts) {
			continue
		}
		for lang := range d.Code {
			out = append(out, draftLabel(p.problem.ID, p.problem.Title, lang))
		}
		if len(d.Tests) > 0 {
			out = append(out, draftLabel(p.problem.ID, p.problem.Title, ""))
		}
	}
	sort.Strings(out)
	return out
}

// updateQuitPrompt handles a key while the prompt is up. Anything but an answer
// is ignored, so holding ctrl+q down cannot throw work away.
func (r Router) updateQuitPrompt(msg tea.KeyMsg) (Router, tea.Cmd) {
	switch msg.String() {
	case "y":
		return r, tea.Quit
	case "n", "esc":
		r.losing = nil
	}
	return r, nil
}

func (r Router) quitPromptView() string {
	const width = 60
	bodyHeight := layout.BodyHeight(r.height)
	question := wrap("This work could not be stored. Quitting now loses it:", min(width, r.width)-2, 2)

	rows := make([]string, len(r.losing))
	for i, l := range r.losing {
		rows[i] = "    " + design.Title.Render(l)
	}
	body := "\n" + question + "\n\n" + strings.Join(rows, "\n") + "\n"
	return layout.Screen(
		" "+design.Help.Render("CLICODE ›")+" "+design.Error.Render("QUIT?"),
		layout.Dialog(layout.Pane{Title: "UNSAVED WORK", Body: body, Active: true},
			width, strings.Count(body, "\n")+3, r.width, bodyHeight),
		" "+layout.Hints([]string{"n go back", "y quit and lose it"}, r.width-1),
		r.width, r.height)
}
