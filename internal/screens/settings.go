package screens

import (
	"strings"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/layout"
	tea "github.com/charmbracelet/bubbletea"
)

// SettingsScreen picks the theme. Moving the cursor applies and saves it at
// once, so the screen itself is the preview.
type SettingsScreen struct {
	themes []design.Theme
	cursor int
	err    error // why the last choice could not be saved

	width  int
	height int
}

func NewSettingsScreen(width, height int) SettingsScreen {
	s := SettingsScreen{themes: design.Themes(), width: width, height: height}
	for i, t := range s.themes {
		if t.ID == design.Current().ID {
			s.cursor = i
		}
	}
	return s
}

func (s SettingsScreen) Init() tea.Cmd { return nil }

func (s SettingsScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width = msg.Width
		s.height = msg.Height

	case ThemeSavedMsg:
		s.err = msg.Err

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc", "enter":
			return s, func() tea.Msg { return NavigateBackMsg{} }
		case "j", "down":
			return s.choose(s.cursor + 1)
		case "k", "up":
			return s.choose(s.cursor - 1)
		}
	}
	return s, nil
}

func (s SettingsScreen) choose(i int) (tea.Model, tea.Cmd) {
	if i < 0 || i >= len(s.themes) {
		return s, nil
	}
	s.cursor = i
	id := s.themes[i].ID
	return s, func() tea.Msg { return SetThemeMsg{ID: id} }
}

func (s SettingsScreen) View() string {
	if s.width == 0 {
		return "Loading..."
	}

	const width = 44
	rows := []string{"", heading("THEME"), ""}
	for i, t := range s.themes {
		if i == s.cursor {
			rows = append(rows, design.ListCursor.Render("  ▶ "+t.Name))
		} else {
			rows = append(rows, "    "+t.Name)
		}
	}
	rows = append(rows, "",
		"  "+design.DifficultyEasy.Render("Easy")+"  "+design.DifficultyMedium.Render("Medium")+"  "+
			design.DifficultyHard.Render("Hard")+"  "+design.Help.Render("secondary text"), "")
	if s.err != nil {
		note := wrap(design.Error.Render("Not saved: "+s.err.Error()), min(width, s.width)-2, 2)
		rows = append(rows, strings.Split(note, "\n")...)
	}

	h := layout.BodyHeight(s.height)
	return layout.Screen(
		" "+design.Help.Render("CLICODE ›")+" "+design.Title.Render("SETTINGS"),
		layout.Dialog(layout.Pane{Title: "SETTINGS", Body: strings.Join(rows, "\n"), Active: true}, width, len(rows)+2, s.width, h),
		" "+layout.Hints([]string{"j/k change theme", "esc back"}, s.width-1),
		s.width, s.height)
}
