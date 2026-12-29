package design

import "github.com/charmbracelet/lipgloss"

var (
	Border = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("63"))

	ActiveBorder = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#eb650c"))

	// PaneBorder and PaneBorderActive colour the borders drawn by the layout
	// package, which draws its own so labels can sit in them.
	PaneBorder       = lipgloss.NewStyle().Foreground(lipgloss.Color("63"))
	PaneBorderActive = lipgloss.NewStyle().Foreground(lipgloss.Color("#eb650c"))

	Label = lipgloss.NewStyle().
		Foreground(lipgloss.Color("39")).
		Bold(true)

	Title = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("230"))

	Help = lipgloss.NewStyle().
		Foreground(lipgloss.Color("241"))

	Error = lipgloss.NewStyle().
		Foreground(lipgloss.Color("196")).
		Bold(true)

	ListCursor = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#eb650c")).
			Bold(true)

	DifficultyEasy = lipgloss.NewStyle().
			Foreground(lipgloss.Color("82"))

	DifficultyMedium = lipgloss.NewStyle().
				Foreground(lipgloss.Color("214"))

	DifficultyHard = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196"))

	Solved = lipgloss.NewStyle().
		Foreground(lipgloss.Color("82"))

	LastWorkedOn = lipgloss.NewStyle().
			Foreground(lipgloss.Color("39")).
			Bold(true)

	// LanguageStubbed marks a language this problem ships starter code for.
	// LanguageBare is every other selectable language — still selectable, just
	// without a head start.
	LanguageStubbed = lipgloss.NewStyle().
			Foreground(lipgloss.Color("82"))

	LanguageBare = lipgloss.NewStyle().
			Foreground(lipgloss.Color("250"))
)
