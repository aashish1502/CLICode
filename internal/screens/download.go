package screens

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/layout"
	"github.com/aashish1502/clicode/internal/models"
)

// updateWaiting handles messages while the problem is being downloaded. There is
// nothing to work on yet, so all the user can do is leave.
func (s ProblemScreen) updateWaiting(msg tea.Msg) (ProblemScreen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width, s.height = msg.Width, msg.Height
		s.waiting.Width, s.waiting.Height = msg.Width, msg.Height

	case SetCompletionMsg:
		s.waiting.Completion = msg.Value

	case problemDownloadedMsg:
		args := *s.waiting
		args.Waiting = false
		if msg.Err != nil {
			args.Why = rootCause(msg.Err)
		} else {
			args.Problem, args.Have = msg.Problem, models.CopyCurrent
		}
		return NewProblemScreen(args), nil

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return s, func() tea.Msg { return NavigateBackMsg{} }
		case "m":
			return s, func() tea.Msg { return NavigateToMenuMsg{} }
		}
	}
	return s, nil
}

func (s ProblemScreen) waitingView() string {
	title := ""
	if s.waiting.Problem != nil {
		title = s.waiting.Problem.Title
	}
	body := "\n" + wrap("Downloading the problem...", s.width-2, 1)
	return layout.Screen(
		" "+design.Help.Render("CLICODE ›")+" "+design.Title.Render(title),
		layout.Pane{Title: "PROBLEM", Body: body, Active: true}.Render(s.width, layout.BodyHeight(s.height)),
		" "+layout.Hints([]string{"q back", "m menu"}, s.width-1),
		s.width, s.height)
}

// describeMissing stands in for a problem whose text is not on this computer.
func (s ProblemScreen) describeMissing(width int) string {
	parts := []string{design.Error.Render("The text of this problem is not on this computer.")}
	switch {
	case s.have == models.CopyWithdrawn:
		parts = append(parts, "It is no longer offered, so it cannot be downloaded again.")
	case s.why != "":
		parts = append(parts, "It was not downloaded: "+s.why+".", "Press R to try again.")
	default:
		parts = append(parts, "Downloading it needs a server, and none is set.")
	}
	parts = append(parts, "Your code for it is safe, and you can keep working on it.")
	return "\n" + wrap(strings.Join(parts, "\n\n"), width, 1)
}

// canReload reports whether R would do anything.
func (s ProblemScreen) canReload() bool {
	return s.have == models.CopyOutdated || (s.have == models.CopyMissing && s.why != "")
}

func (s ProblemScreen) hasText() bool {
	return s.have != models.CopyMissing && s.have != models.CopyWithdrawn
}
