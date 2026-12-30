package screens

import (
	"fmt"
	"strings"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/editor"
	"github.com/aashish1502/clicode/internal/layout"
	tea "github.com/charmbracelet/bubbletea"
)

// settingsSection is one row of Settings. Each opens a screen of its own.
type settingsSection struct {
	name  string
	value func(SettingsScreen) string // the current choice, shown beside the name
	open  tea.Msg
}

var settingsSections = []settingsSection{
	{"THEME", func(SettingsScreen) string { return design.Current().Name }, NavigateToThemeMsg{}},
	{"COMPLETION", func(s SettingsScreen) string { return completionSummary(s.completion) }, NavigateToCompletionMsg{}},
}

// SettingsScreen lists the sections.
type SettingsScreen struct {
	completion editor.Completion

	cursor int
	width  int
	height int
}

func NewSettingsScreen(completion editor.Completion, width, height int) SettingsScreen {
	return SettingsScreen{completion: completion, width: width, height: height}
}

func (s SettingsScreen) Init() tea.Cmd { return nil }

func (s SettingsScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width = msg.Width
		s.height = msg.Height

	case SetCompletionMsg:
		s.completion = msg.Value

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			return s, func() tea.Msg { return NavigateBackMsg{} }
		case "j", "down":
			s.cursor = min(s.cursor+1, len(settingsSections)-1)
		case "k", "up":
			s.cursor = max(s.cursor-1, 0)
		case "enter", "l", "right":
			open := settingsSections[s.cursor].open
			return s, func() tea.Msg { return open }
		}
	}
	return s, nil
}

func (s SettingsScreen) View() string {
	if s.width == 0 {
		return "Loading..."
	}

	rows := []string{""}
	for i, section := range settingsSections {
		name := fmt.Sprintf("%-14s", section.name)
		if i == s.cursor {
			name = design.ListCursor.Render("  ▶ " + name)
		} else {
			name = "    " + name
		}
		rows = append(rows, name+design.Help.Render(section.value(s)+" ›"))
	}
	rows = append(rows, "")

	h := layout.BodyHeight(s.height)
	return layout.Screen(
		" "+design.Help.Render("CLICODE ›")+" "+design.Title.Render("SETTINGS"),
		layout.Dialog(layout.Pane{Title: "SETTINGS", Body: strings.Join(rows, "\n"), Active: true}, 50, len(rows)+2, s.width, h),
		" "+layout.Hints([]string{"j/k move", "enter open", "esc back"}, s.width-1),
		s.width, s.height)
}
