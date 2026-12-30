// Package design holds every colour and style in the app.
//
// Styles are variables that Use reassigns, so always refer to them through the
// package (design.Title). A copy kept elsewhere would not follow a theme change.
package design

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Theme is one look for the whole app.
type Theme struct {
	ID   string // stored in config.json
	Name string

	Background lipgloss.Color
	Text       lipgloss.Color // problem text and code
	Bright     lipgloss.Color // titles
	Dim        lipgloss.Color // secondary text
	Accent     lipgloss.Color // the cursor, the selection, the active pane
	Border     lipgloss.Color // panes that are not active

	Good lipgloss.Color
	Warn lipgloss.Color
	Bad  lipgloss.Color

	Selection lipgloss.Color // behind text selected with the mouse: Background, a quarter of the way to Text

	// Code. Anything not listed here is Text, and comments are Dim.
	Keyword  lipgloss.Color
	Type     lipgloss.Color
	Function lipgloss.Color
	String   lipgloss.Color
	Constant lipgloss.Color

	// The bar along the bottom.
	BarBackground lipgloss.Color
	BarText       lipgloss.Color
	BarKey        lipgloss.Color
}

var themes = []Theme{
	{
		ID: "amber", Name: "Amber CRT",
		Background: "#120c02", Text: "#ffb000", Bright: "#ffe0a0", Dim: "#b07a10",
		Accent: "#ff9020", Border: "#8a6010",
		Good: "#5fe06a", Warn: "#ffe04a", Bad: "#ff6a50", Selection: "#4d3502",
		Keyword: "#ff8040", Type: "#70d8c8", Function: "#fff0b8", String: "#a0e060", Constant: "#ff9cb0",
		BarBackground: "#2a1c04", BarText: "#d09020", BarKey: "#ffe0a0",
	},
	{
		ID: "green", Name: "Green phosphor",
		Background: "#021006", Text: "#33e866", Bright: "#c8ffd4", Dim: "#22a048",
		Accent: "#a8ff30", Border: "#1c8038",
		Good: "#d8ff70", Warn: "#ffb04a", Bad: "#ff7060", Selection: "#0e461e",
		Keyword: "#b8ff30", Type: "#58e8f0", Function: "#e8fff0", String: "#ffe070", Constant: "#ffb058",
		BarBackground: "#06280f", BarText: "#2cc858", BarKey: "#c8ffd4",
	},
	{
		ID: "dos", Name: "DOS blue",
		Background: "#0000a8", Text: "#e0e0e0", Bright: "#ffffff", Dim: "#a0b0ff",
		Accent: "#ffff55", Border: "#8898f0",
		Good: "#55ff55", Warn: "#ffd055", Bad: "#ff9090", Selection: "#3838b6",
		Keyword: "#ffffff", Type: "#55ffff", Function: "#ffff55", String: "#55ff55", Constant: "#ffb0ff",
		BarBackground: "#c0c0c0", BarText: "#000000", BarKey: "#900000",
	},
}

// Themes lists every theme, in the order Settings shows them.
func Themes() []Theme { return append([]Theme(nil), themes...) }

var (
	current Theme

	Title      lipgloss.Style
	Help       lipgloss.Style
	Label      lipgloss.Style
	Error      lipgloss.Style
	ListCursor lipgloss.Style

	// PaneBorder and PaneBorderActive colour the borders the layout package
	// draws.
	PaneBorder       lipgloss.Style
	PaneBorderActive lipgloss.Style

	DifficultyEasy   lipgloss.Style
	DifficultyMedium lipgloss.Style
	DifficultyHard   lipgloss.Style

	Solved       lipgloss.Style
	LastWorkedOn lipgloss.Style

	// LanguageStubbed marks a language this problem ships starter code for.
	// LanguageBare is every other selectable language — still selectable, just
	// without a head start.
	LanguageStubbed lipgloss.Style
	LanguageBare    lipgloss.Style

	// Bar is the base of the bottom bar. The styles below it are only legible
	// there.
	Bar       lipgloss.Style
	BarKey    lipgloss.Style
	BarNormal lipgloss.Style // NORMAL mode label
	BarInsert lipgloss.Style // INSERT mode label
	BarGood   lipgloss.Style
	BarBad    lipgloss.Style

	CodeKeyword  lipgloss.Style
	CodeType     lipgloss.Style
	CodeFunction lipgloss.Style
	CodeString   lipgloss.Style
	CodeConstant lipgloss.Style
	CodeComment  lipgloss.Style
	MenuSelected lipgloss.Style // in a list drawn over the code
	CodeBracket  lipgloss.Style // the bracket at the cursor, and its partner

	CursorNormal      lipgloss.Style
	CursorInsert      lipgloss.Style
	LineNumber        lipgloss.Style
	LineNumberCurrent lipgloss.Style

	screen   lipgloss.Style
	selected lipgloss.Style
)

func init() { Use("") }

// Current is the theme in use.
func Current() Theme { return current }

// Use switches the whole app to a theme. An id this build does not know gets the
// first theme, so a config file can never leave the app unreadable.
//
// Call it only from Bubble Tea's Update, which never runs at the same time as
// View.
func Use(id string) {
	t := themes[0]
	for _, candidate := range themes {
		if candidate.ID == id {
			t = candidate
		}
	}
	current = t

	fg := func(c lipgloss.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	block := func(c lipgloss.Color) lipgloss.Style { return fg(t.Background).Background(c) }

	screen = fg(t.Text).Background(t.Background)

	Title = fg(t.Bright).Bold(true)
	Help = fg(t.Dim)
	Label = fg(t.Accent)
	Error = fg(t.Bad).Bold(true)
	ListCursor = fg(t.Accent).Bold(true)

	PaneBorder = fg(t.Border)
	PaneBorderActive = fg(t.Accent)

	DifficultyEasy = fg(t.Good)
	DifficultyMedium = fg(t.Warn)
	DifficultyHard = fg(t.Bad)

	Solved = fg(t.Good)
	LastWorkedOn = fg(t.Accent).Bold(true)

	LanguageStubbed = fg(t.Good)
	LanguageBare = fg(t.Text)

	Bar = fg(t.BarText).Background(t.BarBackground)
	BarKey = fg(t.BarKey).Background(t.BarBackground).Bold(true)
	BarNormal = block(t.Text).Bold(true)
	BarInsert = block(t.Good).Bold(true)
	BarGood = block(t.Good)
	BarBad = block(t.Bad).Bold(true)

	CodeKeyword = fg(t.Keyword).Bold(true)
	CodeType = fg(t.Type)
	CodeFunction = fg(t.Function)
	CodeString = fg(t.String)
	CodeConstant = fg(t.Constant)
	CodeComment = fg(t.Dim)
	CodeBracket = block(t.Dim).Bold(true)
	MenuSelected = block(t.Accent).Bold(true)
	selected = lipgloss.NewStyle().Background(t.Selection)

	CursorNormal = block(t.Text)
	CursorInsert = block(t.Good)
	LineNumber = fg(t.Border)
	LineNumberCurrent = fg(t.Bright)
}

// PaintScreen gives a finished frame the theme's text and background colours.
func PaintScreen(view string) string { return paint(view, screen) }

// PaintBar does the same for the bottom bar.
func PaintBar(line string) string { return paint(line, Bar) }

// PaintSelected puts the selection's colour behind text, which keeps its own.
func PaintSelected(text string) string { return paint(text, selected) }

// paint makes base the colour of everything not already coloured. A styled piece
// of text ends by resetting all colours, background included, so base has to be
// put back after every reset and not only at the start of a line.
func paint(view string, base lipgloss.Style) string {
	const marker, reset = "x", "\x1b[0m"
	start, _, _ := strings.Cut(base.Render(marker), marker)
	if start == "" {
		return view // no colour support
	}
	view = strings.NewReplacer(reset, reset+start, "\x1b[m", reset+start).Replace(view)
	return start + strings.ReplaceAll(view, "\n", reset+"\n"+start) + reset
}
