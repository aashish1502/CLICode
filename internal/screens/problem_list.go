package screens

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/layout"
	"github.com/aashish1502/clicode/internal/models"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type ProblemListScreen struct {
	problems []models.ProblemListItem // everything in the catalog
	shown    []models.ProblemListItem // what matches query, in the same order
	cursor   int                      // index into shown
	top      int                      // first visible row of shown

	query     string
	searching bool // "/" was pressed and keys go to query

	lastProblemID int
	width         int
	height        int
	err           error

	// online is whether there is a server to ask, and note how asking it went.
	online  bool
	syncing bool
	note    string
}

// NewProblemListScreen renders a list the router has already fetched. The
// screen does no I/O of its own -- it is handed the items and any error the
// catalog returned.
func NewProblemListScreen(problems []models.ProblemListItem, err error, lastProblemID, width, height int) ProblemListScreen {
	s := ProblemListScreen{
		lastProblemID: lastProblemID,
		width:         width,
		height:        height,
		err:           err,
	}
	if err != nil {
		return s
	}
	s.problems = problems
	s.shown = problems
	return s.selectProblem(lastProblemID)
}

func (s ProblemListScreen) Init() tea.Cmd { return nil }

// Refresh updates the last-worked-on marker without resetting the cursor or
// scroll, so the list can be reused from the stack rather than rebuilt.
func (s ProblemListScreen) Refresh(lastProblemID int) tea.Model {
	s.lastProblemID = lastProblemID
	return s
}

// selectProblem puts the cursor on a problem, or on the first row when that
// problem is not shown.
func (s ProblemListScreen) selectProblem(id int) ProblemListScreen {
	s.cursor = 0
	for i, p := range s.shown {
		if p.Id == id {
			s.cursor = i
			break
		}
	}
	return s.clamp()
}

// search narrows the list to problems matching every word of query, keeping the
// cursor on the same problem while it still matches.
func (s ProblemListScreen) search(query string) ProblemListScreen {
	selected := 0
	if s.cursor < len(s.shown) {
		selected = s.shown[s.cursor].Id
	}

	s.query = query
	words := strings.Fields(strings.ToLower(query))
	s.shown = nil
	for _, p := range s.problems {
		if matches(p, words) {
			s.shown = append(s.shown, p)
		}
	}
	return s.selectProblem(selected)
}

// matches reports whether every word appears somewhere in the problem's number,
// title, difficulty, platform or tags.
func matches(p models.ProblemListItem, words []string) bool {
	text := strings.ToLower(strings.Join(append([]string{
		strconv.Itoa(p.Id), p.Title, p.Difficulty, p.Platform,
	}, p.Tags...), "\n"))
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// rows is how many problems fit: the pane less its border and column headings.
func (s ProblemListScreen) rows() int {
	_, h := layout.Inner(s.width, layout.BodyHeight(s.height))
	return max(1, h-1)
}

// clamp keeps the cursor on a real row and scrolls just enough to show it.
func (s ProblemListScreen) clamp() ProblemListScreen {
	rows := s.rows()
	s.cursor = max(0, min(s.cursor, len(s.shown)-1))
	s.top = max(s.cursor-rows+1, min(s.top, s.cursor))
	// Never leave blank rows at the bottom while there is more above.
	s.top = max(0, min(s.top, len(s.shown)-rows))
	return s
}

func (s ProblemListScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width = msg.Width
		s.height = msg.Height
		return s.clamp(), nil

	case tea.MouseMsg:
		s.cursor += wheel(msg)
		return s.clamp(), nil

	case syncStateMsg:
		s.syncing, s.note = msg.Syncing, msg.Note
		return s, nil

	case listChangedMsg:
		s.problems, s.err = msg.Problems, nil
		return s.search(s.query), nil // the same search, on the same problem

	case tea.KeyMsg:
		s.note = ""
		if s.searching {
			return s.updateSearch(msg), nil
		}

		switch msg.String() {
		case "esc":
			// The first esc undoes the search; the next one leaves.
			if s.query != "" {
				return s.search(""), nil
			}
			return s, func() tea.Msg { return NavigateBackMsg{} }

		case "ctrl+c", "q":
			return s, func() tea.Msg { return NavigateBackMsg{} }

		case "/":
			if s.err == nil {
				s.searching = true
				return s.search(""), nil
			}

		case "R":
			if s.online {
				return s, func() tea.Msg { return SyncMsg{Manual: true} }
			}

		case "j", "down":
			s.cursor++
		case "k", "up":
			s.cursor--
		case "ctrl+d", "pgdown":
			s.cursor += s.rows() / 2
		case "ctrl+u", "pgup":
			s.cursor -= s.rows() / 2
		case "g", "home":
			s.cursor = 0
		case "G", "end":
			s.cursor = len(s.shown) - 1

		case "enter":
			if len(s.shown) > 0 {
				id := s.shown[s.cursor].Id
				return s, func() tea.Msg {
					return NavigateToProblemMsg{ProblemID: id}
				}
			}
		}
		return s.clamp(), nil
	}
	return s, nil
}

// updateSearch handles a key while the query is being typed. Enter keeps the
// results and returns to normal keys; esc drops the search.
func (s ProblemListScreen) updateSearch(msg tea.KeyMsg) ProblemListScreen {
	switch msg.Type {
	case tea.KeyEnter:
		s.searching = false
	case tea.KeyEsc, tea.KeyCtrlC:
		s.searching = false
		return s.search("")
	case tea.KeyBackspace:
		if s.query == "" {
			s.searching = false
			return s
		}
		r := []rune(s.query)
		return s.search(string(r[:len(r)-1]))
	case tea.KeyDown:
		s.cursor++
	case tea.KeyUp:
		s.cursor--
	case tea.KeySpace:
		return s.search(s.query + " ")
	case tea.KeyRunes:
		// A paste can hold line breaks, and the query is one line.
		return s.search(s.query + strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, string(msg.Runes)))
	}
	return s.clamp()
}

func (s ProblemListScreen) View() string {
	if s.width == 0 {
		return "Loading..."
	}
	return layout.Screen(s.header(), s.body(), s.footer(), s.width, s.height)
}

func (s ProblemListScreen) header() string {
	count := fmt.Sprintf("%d problems ", len(s.problems))
	if s.query != "" {
		count = fmt.Sprintf("%d of %d problems ", len(s.shown), len(s.problems))
	}
	if s.err != nil {
		count = ""
	}
	if s.syncing {
		count = "CHECKING FOR CHANGES  " + count
	} else if s.note != "" {
		count = s.note + "  " + count
	}
	return layout.Bar(
		" "+design.Help.Render("CLICODE ›")+" "+design.Title.Render("PROBLEMS"),
		design.Help.Render(count), s.width)
}

func (s ProblemListScreen) body() string {
	h := layout.BodyHeight(s.height)
	w, _ := layout.Inner(s.width, h)
	pane := layout.Pane{Title: "PROBLEMS", Active: true}

	switch {
	case s.err != nil:
		pane.Body = wrap(design.Error.Render("Could not load the problem list")+"\n\n"+s.err.Error(), w, 1)
	case len(s.shown) == 0 && s.query != "":
		pane.Body = "\n " + design.Help.Render("No problems match "+strconv.Quote(s.query))
	case len(s.shown) == 0:
		pane.Body = "\n " + design.Help.Render("No problems yet")
	default:
		cols := s.columns(w)
		end := min(s.top+s.rows(), len(s.shown))
		lines := []string{cols.heading()}
		for i := s.top; i < end; i++ {
			lines = append(lines, cols.row(s.shown[i], i == s.cursor, s.shown[i].Id == s.lastProblemID))
		}
		pane.Body = strings.Join(lines, "\n")
		pane.Note = fmt.Sprintf("%d/%d", s.cursor+1, len(s.shown))
	}
	return pane.Render(s.width, h)
}

func (s ProblemListScreen) footer() string {
	if s.searching {
		return " " + design.BarKey.Render("/") + s.query + "█   " + layout.Hints([]string{"enter keep", "esc clear"}, s.width)
	}
	if s.err != nil {
		return " " + layout.Hints([]string{"q back"}, s.width-1)
	}

	hints := []string{"j/k move", "enter open", "/ search", "q back", "● last opened", "✓ solved"}
	if s.online {
		hints = append(hints[:3:3], append([]string{"R refresh"}, hints[3:]...)...)
	}
	left := " "
	if s.query != "" {
		left += design.BarKey.Render("/") + s.query + "   "
		hints = []string{"esc clear", "j/k move", "enter open", "/ new search", "q back"}
	}
	return left + layout.Hints(hints, s.width-lipgloss.Width(left))
}

// listColumns is the width of each column. Tags are the first to go when the
// terminal is narrow.
type listColumns struct{ id, title, difficulty, tags int }

const (
	listCursorWidth = 3 // " ▶ "
	listMarksWidth  = 3 // "✓● "
	listGap         = 2
	listTagsFrom    = 80 // narrowest pane that also shows tags
)

func (s ProblemListScreen) columns(w int) listColumns {
	c := listColumns{id: 1, difficulty: len("Medium")}
	for _, p := range s.problems {
		c.id = max(c.id, len(strconv.Itoa(p.Id)))
	}
	rest := w - listCursorWidth - c.id - listGap - listGap - c.difficulty - listGap - listMarksWidth
	c.title = max(1, rest)
	if w >= listTagsFrom {
		c.tags = (rest - listGap) * 2 / 5
		c.title = rest - listGap - c.tags
	}
	return c
}

func (c listColumns) heading() string {
	return design.Help.Render(c.join("", "#", "TITLE", "LEVEL", "TAGS", ""))
}

func (c listColumns) row(p models.ProblemListItem, selected, last bool) string {
	cursor, title := "", p.Title
	if selected {
		cursor, title = design.ListCursor.Render(" ▶"), design.ListCursor.Render(title)
	}
	marks := " "
	if p.Solved {
		marks = design.Solved.Render("✓")
	}
	if last {
		marks += design.LastWorkedOn.Render("●")
	}
	return c.join(cursor, strconv.Itoa(p.Id), title, diffStyle(p.Difficulty),
		design.Help.Render(strings.Join(p.Tags, ", ")), marks)
}

// join lays one row out. Cells are measured as drawn, so coloured text and wide
// characters still line up.
func (c listColumns) join(cursor, id, title, difficulty, tags, marks string) string {
	cell := func(text string, w int) string {
		return layout.Fit(ansi.Truncate(text, w, "…"), w, 1)
	}
	gap := strings.Repeat(" ", listGap)

	line := cell(cursor, listCursorWidth) + cell(id, c.id) + gap + cell(title, c.title) + gap +
		cell(difficulty, c.difficulty) + gap
	if c.tags > 0 {
		line += cell(tags, c.tags) + gap
	}
	return line + cell(marks, listMarksWidth)
}

func diffStyle(difficulty string) string {
	switch difficulty {
	case "Easy":
		return design.DifficultyEasy.Render(difficulty)
	case "Medium":
		return design.DifficultyMedium.Render(difficulty)
	case "Hard":
		return design.DifficultyHard.Render(difficulty)
	default:
		return difficulty
	}
}
