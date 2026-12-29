package screens

import (
	"fmt"
	"maps"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/models"
)

// testField is one of the two halves of a test case being edited.
type testField int

const (
	inputField testField = iota
	expectedField
)

// testsTab lists a problem's test cases and edits them in place.
//
// Like languagePicker it is part of ProblemScreen rather than a routed screen,
// so the code stays visible while a test is being changed.
type testsTab struct {
	original []models.TestCase
	edits    map[int]models.TestCase // changed cases only, by index
	selected int
	top      int // first visible line

	editing bool
	field   testField
	fields  [2]textarea.Model

	width, height int
}

// newTestsTab starts from the edits restored from a draft. One for a case the
// problem no longer has is dropped.
func newTestsTab(tests []models.TestCase, edits map[int]models.TestCase) testsTab {
	t := testsTab{original: tests, edits: map[int]models.TestCase{}}
	for i, tc := range edits {
		if i >= 0 && i < len(tests) {
			t.edits[i] = tc
		}
	}
	return t
}

// test returns a case as the user last left it.
func (t testsTab) test(i int) models.TestCase {
	if edited, ok := t.edits[i]; ok {
		return edited
	}
	return t.original[i]
}

func (t testsTab) resize(width, height int) testsTab {
	t.width, t.height = width, height
	if t.editing {
		t = t.sizeFields()
	}
	return t.reveal()
}

// sizeFields shares the height left under the headings between both fields.
func (t testsTab) sizeFields() testsTab {
	const headings = 4 // title, two labels, and a gap between the fields
	room := max(2, t.height-headings)
	for i, h := range []int{room / 2, room - room/2} {
		t.fields[i].SetWidth(max(1, t.width-testIndent-1))
		t.fields[i].SetHeight(h)
	}
	return t
}

func newTestField(value string) textarea.Model {
	f := textarea.New()
	f.Prompt = ""
	f.ShowLineNumbers = false
	f.MaxHeight = 0 // otherwise input is cut off at 99 lines
	f.FocusedStyle.CursorLine = lipgloss.NewStyle()
	f.SetValue(value)
	return f
}

func (t testsTab) startEditing() (testsTab, tea.Cmd) {
	if len(t.original) == 0 {
		return t, nil
	}
	tc := t.test(t.selected)
	t.fields = [2]textarea.Model{newTestField(tc.Input), newTestField(tc.ExpectedOutput)}
	t.editing = true
	t.field = inputField
	t = t.sizeFields()
	// Focus changes the field, so it has to run before t is copied out.
	cmd := t.fields[t.field].Focus()
	return t, cmd
}

// withFields returns the edits including the case being typed right now. A case
// put back to how it came is not an edit.
func (t testsTab) withFields() map[int]models.TestCase {
	edits := maps.Clone(t.edits)
	if !t.editing {
		return edits
	}
	typed := models.TestCase{
		Input:          t.fields[inputField].Value(),
		ExpectedOutput: t.fields[expectedField].Value(),
	}
	if typed == t.original[t.selected] {
		delete(edits, t.selected)
	} else {
		edits[t.selected] = typed
	}
	return edits
}

// stopEditing keeps what was typed.
func (t testsTab) stopEditing() testsTab {
	t.edits = t.withFields()
	t.editing = false
	return t.reveal()
}

// Update handles a message for the tab. While editing that is every key.
func (t testsTab) Update(msg tea.Msg) (testsTab, tea.Cmd) {
	key, isKey := msg.(tea.KeyMsg)

	if t.editing {
		if isKey {
			switch key.String() {
			case "esc", "ctrl+c":
				return t.stopEditing(), nil
			case "tab", "shift+tab":
				t.fields[t.field].Blur()
				t.field = expectedField - t.field
				cmd := t.fields[t.field].Focus()
				return t, cmd
			}
		}
		var cmd tea.Cmd
		t.fields[t.field], cmd = t.fields[t.field].Update(msg)
		return t, cmd
	}

	if !isKey {
		return t, nil
	}
	switch key.String() {
	case "j", "down":
		t.selected = min(t.selected+1, max(0, len(t.original)-1))
		return t.reveal(), nil
	case "k", "up":
		t.selected = max(t.selected-1, 0)
		return t.reveal(), nil
	case "ctrl+d":
		return t.scrollTo(t.top + t.height/2), nil
	case "ctrl+u":
		return t.scrollTo(t.top - t.height/2), nil
	case "r":
		edits := maps.Clone(t.edits)
		delete(edits, t.selected)
		t.edits = edits
		return t.reveal(), nil
	case "i", "enter":
		return t.startEditing()
	}
	return t, nil
}

const (
	testIndent = 3
	testLabel  = len("EXPECTED") + 2
)

// lines renders the whole list, and reports which lines the selected case is on.
func (t testsTab) lines() (lines []string, first, last int) {
	for i := range t.original {
		if i > 0 {
			lines = append(lines, "")
		}
		if i == t.selected {
			first = len(lines)
		}

		title := fmt.Sprintf("   TEST %d", i+1)
		if i == t.selected {
			title = design.ListCursor.Render(fmt.Sprintf(" ▶ TEST %d", i+1))
		}
		if _, ok := t.edits[i]; ok {
			title += design.Help.Render(" · edited")
		}
		tc := t.test(i)
		lines = append(lines, title)
		lines = append(lines, labelled("INPUT", tc.Input, t.width)...)
		lines = append(lines, labelled("EXPECTED", tc.ExpectedOutput, t.width)...)

		if i == t.selected {
			last = len(lines) - 1
		}
	}
	return lines, first, last
}

// labelled wraps text beside a label, keeping every line clear of the label.
func labelled(label, text string, width int) []string {
	body := strings.Split(wrap(text, width-testIndent-testLabel, 0), "\n")
	for i := range body {
		prefix := strings.Repeat(" ", testLabel)
		if i == 0 {
			prefix = design.Label.Render(label) + strings.Repeat(" ", testLabel-ansi.StringWidth(label))
		}
		body[i] = strings.Repeat(" ", testIndent) + prefix + body[i]
	}
	return body
}

func (t testsTab) scrollTo(top int) testsTab {
	lines, _, _ := t.lines()
	t.top = max(0, min(top, len(lines)-t.height))
	return t
}

// reveal scrolls just enough to show the selected case, favouring its start
// when all of it does not fit.
func (t testsTab) reveal() testsTab {
	_, first, last := t.lines()
	return t.scrollTo(min(first, max(t.top, last-t.height+1)))
}

func (t testsTab) View() string {
	if len(t.original) == 0 {
		return "\n " + design.Help.Render("No test cases")
	}
	if t.editing {
		return t.editView()
	}
	lines, _, _ := t.lines()
	return strings.Join(lines[min(t.top, len(lines)):], "\n")
}

func (t testsTab) editView() string {
	pad := strings.Repeat(" ", testIndent)
	section := func(field testField, name string) string {
		label := pad + design.Help.Render(name)
		if field == t.field {
			label = design.ListCursor.Render(" ▶ " + name)
		}
		return label + "\n" + pad + strings.ReplaceAll(t.fields[field].View(), "\n", "\n"+pad)
	}
	return strings.Join([]string{
		" " + design.Title.Render(fmt.Sprintf("EDITING TEST %d", t.selected+1)),
		section(inputField, "INPUT"),
		"",
		section(expectedField, "EXPECTED"),
	}, "\n")
}

// note is the position shown in the pane's border.
func (t testsTab) note() string {
	if len(t.original) == 0 {
		return ""
	}
	return fmt.Sprintf("%d/%d", t.selected+1, len(t.original))
}
