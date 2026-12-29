package screens

import (
	"strings"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/languages"
	"github.com/aashish1502/clicode/internal/layout"
	tea "github.com/charmbracelet/bubbletea"
)

// languagePicker is a modal list of every language the buffer can be opened in.
//
// It is a sub-component of ProblemScreen rather than a routed screen: opening it
// must not disturb the editor buffer or the description scroll position, and
// keeping it inside the same model gets that for free.
type languagePicker struct {
	open    bool
	langs   []languages.Language
	stubbed map[string]bool // which of langs ship starter code
	cursor  int
}

// openPicker builds the modal over the given languages, starting the cursor on
// whichever one is currently loaded.
func openPicker(langs []languages.Language, stubbed []string, current string) languagePicker {
	set := make(map[string]bool, len(stubbed))
	for _, id := range stubbed {
		set[id] = true
	}

	p := languagePicker{open: true, langs: langs, stubbed: set}
	for i, l := range langs {
		if l.ID == current {
			p.cursor = i
			break
		}
	}
	return p
}

// Update handles one key while the modal is open. The returned id is non-empty
// only when the user actually chose a language; a cancel closes with "".
func (p languagePicker) Update(msg tea.KeyMsg) (languagePicker, string) {
	switch msg.String() {
	case "j", "down", "ctrl+n":
		if p.cursor < len(p.langs)-1 {
			p.cursor++
		}

	case "k", "up", "ctrl+p":
		if p.cursor > 0 {
			p.cursor--
		}

	case "g", "home":
		p.cursor = 0

	case "G", "end":
		p.cursor = len(p.langs) - 1

	case "enter", " ":
		p.open = false
		if p.cursor < len(p.langs) {
			return p, p.langs[p.cursor].ID
		}

	case "esc", "q", "ctrl+l", "ctrl+c":
		p.open = false
	}

	return p, ""
}

// View renders the modal centred in the terminal. It replaces the split-pane
// view while open rather than floating over it. A list too long for the terminal
// scrolls with the cursor.
func (p languagePicker) View(width, height int, current string) string {
	bodyHeight := layout.BodyHeight(height)
	paneHeight := min(len(p.langs)+6, bodyHeight)
	visible := max(1, paneHeight-6)
	top := max(0, min(p.cursor-visible/2, len(p.langs)-visible))

	rows := []string{""}
	for i := top; i < min(top+visible, len(p.langs)); i++ {
		l := p.langs[i]
		cursor := "    "
		if i == p.cursor {
			cursor = design.ListCursor.Render("  ▶ ")
		}

		name := l.DisplayName
		if l.ID == current {
			name += " (current)"
		}

		// Everything is selectable. A language without starter code just opens
		// on a comment.
		if p.stubbed[l.ID] {
			name = design.LanguageStubbed.Render(name + " *")
		} else {
			name = design.LanguageBare.Render(name)
		}
		rows = append(rows, cursor+name)
	}
	rows = append(rows, "", "  "+design.LanguageStubbed.Render("*")+design.Help.Render(" starter code available"), "")

	return layout.Screen(
		" "+design.Help.Render("CLICODE ›")+" "+design.Title.Render("LANGUAGE"),
		layout.Dialog(layout.Pane{Title: "SELECT LANGUAGE", Body: strings.Join(rows, "\n"), Active: true},
			40, paneHeight, width, bodyHeight),
		" "+layout.Hints([]string{"j/k move", "enter select", "esc cancel"}, width-1),
		width, height)
}
