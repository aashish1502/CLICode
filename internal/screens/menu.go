package screens

import (
	"strings"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/layout"
	tea "github.com/charmbracelet/bubbletea"
)

type menuOption int

const (
	menuContinue menuOption = iota
	menuProblemList
	menuSettings
	menuQuit
)

var menuLabels = []string{"CONTINUE WHERE YOU LEFT OFF", "PROBLEM LIST", "SETTINGS", "QUIT"}

type MenuScreen struct {
	cursor        int
	lastProblemID int
	width         int
	height        int
}

func NewMenuScreen(lastProblemID, width, height int) MenuScreen {
	return MenuScreen{
		cursor:        0,
		lastProblemID: lastProblemID,
		width:         width,
		height:        height,
	}
}

func (s MenuScreen) Init() tea.Cmd { return nil }

// Refresh updates the last-worked-on marker without disturbing the cursor, so
// the menu can be reused from the stack instead of rebuilt on every visit.
func (s MenuScreen) Refresh(lastProblemID int) tea.Model {
	s.lastProblemID = lastProblemID
	return s
}

func (s MenuScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width = msg.Width
		s.height = msg.Height
		return s, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			return s, func() tea.Msg { return NavigateBackMsg{} }

		case "j", "down":
			if s.cursor < int(menuQuit) {
				s.cursor++
			}

		case "k", "up":
			if s.cursor > 0 {
				s.cursor--
			}

		case "enter", " ":
			return s, s.activate()
		}
	}
	return s, nil
}

func (s MenuScreen) activate() tea.Cmd {
	switch menuOption(s.cursor) {
	case menuContinue:
		if s.lastProblemID > 0 {
			id := s.lastProblemID
			return func() tea.Msg { return NavigateToProblemMsg{ProblemID: id} }
		}
		return func() tea.Msg { return NavigateToProblemListMsg{} }

	case menuProblemList:
		return func() tea.Msg { return NavigateToProblemListMsg{} }

	case menuSettings:
		return func() tea.Msg { return NavigateToSettingsMsg{} }

	case menuQuit:
		return func() tea.Msg { return RequestQuitMsg{} }
	}
	return nil
}

func (s MenuScreen) View() string {
	if s.width == 0 {
		return "Loading..."
	}

	rows := []string{""}
	for i, label := range menuLabels {
		if i == s.cursor {
			rows = append(rows, design.ListCursor.Render("  ▶ "+label))
		} else {
			rows = append(rows, "    "+label)
		}
		if menuOption(i) == menuContinue && s.lastProblemID == 0 {
			rows = append(rows, design.Help.Render("      no recent problem"))
		}
		rows = append(rows, "")
	}

	h := layout.BodyHeight(s.height)
	return layout.Screen(
		layout.Bar(" "+design.Title.Render("CLICODE"), design.Help.Render(version+" "), s.width),
		layout.Dialog(layout.Pane{Title: "MENU", Body: strings.Join(rows, "\n"), Active: true}, 40, len(rows)+2, s.width, h),
		" "+layout.Hints([]string{"j/k move", "enter select", "^Q quit"}, s.width-1),
		s.width, s.height)
}
