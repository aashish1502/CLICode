package screens

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/languages"
	"github.com/aashish1502/clicode/internal/layout"
	"github.com/aashish1502/clicode/internal/models"
)

// RecoveryScreen appears at startup when the last run ended unexpectedly and
// left unsaved work. The choice takes a selection and enter, so a stray key
// cannot discard anything.
type RecoveryScreen struct {
	drafts  []models.DraftInfo
	discard bool // which option is selected
	err     error

	width, height int
}

func NewRecoveryScreen(drafts []models.DraftInfo, width, height int) RecoveryScreen {
	return RecoveryScreen{drafts: drafts, width: width, height: height}
}

func (s RecoveryScreen) Init() tea.Cmd { return nil }

func (s RecoveryScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width, s.height = msg.Width, msg.Height

	case recoveryFailedMsg:
		s.err = msg.Err

	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			s.discard = true
		case "k", "up":
			s.discard = false
		case "enter":
			keep := !s.discard
			return s, func() tea.Msg { return ResolveRecoveryMsg{Keep: keep} }
		}
	}
	return s, nil
}

func (s RecoveryScreen) View() string {
	if s.width == 0 {
		return "Loading..."
	}
	const width = 64
	bodyHeight := layout.BodyHeight(s.height)
	inner := min(width, s.width) - 2

	intro := wrap("CLICode closed unexpectedly. This work was not saved:", inner, 2)
	options := []string{"  RECOVER IT", "  DISCARD IT"}
	selected := 0
	if s.discard {
		selected = 1
	}
	for i := range options {
		if i == selected {
			options[i] = design.ListCursor.Render("  ▶ " + strings.TrimSpace(options[i]))
		} else {
			options[i] = "    " + strings.TrimSpace(options[i])
		}
	}
	notes := design.Help.Render("Recovered work opens as unsaved. Your last :w is kept either way.")
	if s.err != nil {
		notes = design.Error.Render("Could not discard: " + rootCause(s.err))
	}
	tail := append([]string{""}, options...)
	tail = append(tail, "", wrap(notes, inner, 2))

	// The options must stay visible, so a long list is what gives way.
	fixed := strings.Count(strings.Join(append([]string{"", intro, ""}, tail...), "\n"), "\n") + 1
	room := max(1, bodyHeight-2-fixed)
	rows := make([]string, 0, len(s.drafts))
	for _, d := range s.drafts {
		rows = append(rows, "    "+draftLabel(d.ProblemID, d.Title, d.Language)+
			design.Help.Render("  "+d.UpdatedAt.Format("2 Jan 15:04")))
	}
	if len(rows) > room {
		hidden := len(rows) - room + 1
		rows = append(rows[:room-1], design.Help.Render(fmt.Sprintf("    and %d more", hidden)))
	}

	body := strings.Join([]string{"", intro, "", strings.Join(rows, "\n"), strings.Join(tail, "\n")}, "\n")
	return layout.Screen(
		" "+design.Help.Render("CLICODE ›")+" "+design.Title.Render("RECOVERY"),
		layout.Dialog(layout.Pane{Title: "UNSAVED WORK", Body: body, Active: true},
			width, strings.Count(body, "\n")+3, s.width, bodyHeight),
		" "+layout.Hints([]string{"j/k move", "enter select", "^Q decide later"}, s.width-1),
		s.width, s.height)
}

// draftLabel names a draft. An empty language means test case edits.
func draftLabel(id int, title, language string) string {
	if title == "" {
		title = fmt.Sprintf("Problem %d", id)
	}
	what := "test cases"
	if language != "" {
		what = languages.Get(language).DisplayName
	}
	return title + " · " + what
}
