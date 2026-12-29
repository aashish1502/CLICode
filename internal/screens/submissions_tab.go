package screens

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/aashish1502/clicode/internal/design"
	"github.com/aashish1502/clicode/internal/models"
)

// describeSubmissions renders the submission history, wrapped to width.
func describeSubmissions(subs []models.Submission, width int) string {
	if len(subs) == 0 {
		return "\n " + design.Help.Render("No submissions yet")
	}
	blocks := make([]string, 0, len(subs))
	for _, sub := range subs {
		icon, style := submissionStatus(sub.Status)
		lines := []string{wrap(style.Render(icon+" "+sub.Status), width, 1)}

		var facts []string
		for _, f := range []string{sub.Language, sub.Runtime, sub.Memory} {
			if f != "" {
				facts = append(facts, f)
			}
		}
		for _, l := range []string{strings.Join(facts, " · "), sub.Timestamp} {
			if l != "" {
				lines = append(lines, wrap(design.Help.Render(l), width, 3))
			}
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	return strings.Join(blocks, "\n\n")
}

func submissionStatus(status string) (icon string, style lipgloss.Style) {
	switch status {
	case "Accepted":
		return "✓", design.Solved
	case "Wrong Answer":
		return "✗", design.Error
	default:
		return "•", design.DifficultyMedium
	}
}
