package screens

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aashish1502/clicode/data"
	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/layout"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// userArtPath is where a user drops their own title art to override the one
// built into the binary.
const userArtPath = "art/current.txt"

// titleTickMsg fires when the auto-advance timer expires.
type titleTickMsg struct{}

// bootTickMsg types the next few characters of the startup report.
type bootTickMsg struct{}

const (
	bootInterval = 30 * time.Millisecond
	bootStep     = 4 // characters typed per tick
	titleHold    = 2 * time.Second

	bootLabelWidth = 16 // label and its dots
	bootValueWidth = 24
)

// bootLine is one row of the startup report. The values are real, so a problem
// shows up here before it shows up anywhere else.
type bootLine struct {
	label, value string
	bad          bool
}

// version is shown on the splash screen and the menu.
const version = "v0.1.0-alpha"

// TitleScreen displays ASCII art and types out a startup report, then moves to
// the menu by itself. Any keypress skips straight there.
//
// The art stays swappable without recompiling: drop a file at
// ~/.clicode/art/current.txt and it wins over the copy built into the binary.
type TitleScreen struct {
	art    string
	report []bootLine
	typed  int // characters of the report shown so far
	width  int
	height int
}

func NewTitleScreen(report []bootLine, width, height int) TitleScreen {
	return TitleScreen{
		art:    loadArt(),
		report: report,
		width:  width,
		height: height,
	}
}

// loadArt resolves the title art, most specific source first: the user's own
// file, then the copy embedded in the binary, then a compiled-in banner. Each
// step falls through on any error, so the app always starts.
func loadArt() string {
	if art, ok := clean(userArt()); ok {
		return art
	}
	if raw, ok := data.Art(); ok {
		if art, ok := clean(raw); ok {
			return art
		}
	}
	return fallbackArt()
}

// userArt reads ~/.clicode/art/current.txt, if it exists.
func userArt() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(home, ".clicode", userArtPath))
	if err != nil {
		return ""
	}
	return string(raw)
}

// clean trims a candidate banner and reports whether anything is left of it.
func clean(raw string) (string, bool) {
	art := strings.TrimRight(raw, "\n")
	if strings.TrimSpace(art) == "" {
		return "", false
	}
	return art, true
}

func fallbackArt() string {
	return `
  ________    ____   ______          __
 / ____/ /   /  _/  / ____/___  ____/ /__
/ /   / /    / /   / /   / __ \/ __  / _ \
\___/_____/___/   \____/\____/\__,_/\___/`
}

func (s TitleScreen) Init() tea.Cmd { return bootTick() }

func bootTick() tea.Cmd {
	return tea.Tick(bootInterval, func(time.Time) tea.Msg { return bootTickMsg{} })
}

func (s TitleScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width = msg.Width
		s.height = msg.Height

	case bootTickMsg:
		if s.width == 0 {
			return s, bootTick() // nothing is on screen yet
		}
		s.typed += bootStep
		if s.typed < len(s.report)*(bootLabelWidth+bootValueWidth) {
			return s, bootTick()
		}
		return s, tea.Tick(titleHold, func(time.Time) tea.Msg { return titleTickMsg{} })

	case titleTickMsg, tea.KeyMsg:
		return s, func() tea.Msg { return NavigateToMenuMsg{} }
	}
	return s, nil
}

// bootReport renders what has been typed so far. Every row is always present at
// full width, so the page does not shift as it fills in.
func (s TitleScreen) bootReport() string {
	const width = bootLabelWidth + bootValueWidth
	rows := make([]string, len(s.report))
	for i, l := range s.report {
		shown := s.typed - i*width
		label := l.label + " " + strings.Repeat(".", max(0, bootLabelWidth-len(l.label)-2)) + " "
		style := design.Title
		if l.bad {
			style = design.Error
		}
		rows[i] = layout.Fit(
			design.Help.Render(ansi.Truncate(label, max(0, shown), ""))+
				style.Render(ansi.Truncate(l.value, max(0, min(shown-bootLabelWidth, bootValueWidth)), "")),
			width, 1)
	}
	return strings.Join(rows, "\n")
}

func (s TitleScreen) View() string {
	if s.width == 0 {
		return ""
	}

	art := design.ListCursor.Render(s.art)
	hint := design.Help.Render("PRESS ANY KEY TO CONTINUE")
	block := lipgloss.JoinVertical(lipgloss.Center,
		art, "", design.Help.Render(version), "", s.bootReport(), "", hint)

	// In a small terminal the art wins: it may be the user's own.
	if lipgloss.Height(block) > s.height || lipgloss.Width(block) > s.width {
		block = lipgloss.JoinVertical(lipgloss.Center, art, "", hint)
	}
	return layout.Fit(
		lipgloss.Place(s.width, s.height, lipgloss.Center, lipgloss.Center, block),
		s.width, s.height)
}
