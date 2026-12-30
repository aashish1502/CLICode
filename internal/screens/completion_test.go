package screens

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aashish1502/clicode/internal/config"
	"github.com/aashish1502/clicode/internal/editor"
)

func TestChoosingCompletionAppliesAndSavesIt(t *testing.T) {
	r := typeCode(t, openEditor(t, newTestRouter(t)), "x")
	if !problemOnScreen(t, r).codeEditor.CanSuggest() {
		t.Fatal("completion should be on by default")
	}
	r, _ = send(t, r, NavigateToMenuMsg{})
	r, _ = send(t, r, NavigateToSettingsMsg{})
	for _, k := range []string{"j", "enter", "h", "j", "l", "esc"} {
		var cmd tea.Cmd
		r, cmd = send(t, r, key(k))
		r = settle(t, r, cmd)
	}
	if _, ok := visible(t, r).(SettingsScreen); !ok || !strings.Contains(r.View(), "Off") {
		t.Errorf("settings does not show the choice:\n%s", r.View())
	}
	if cfg, err := config.Load(); err != nil || cfg.Completion != "off" || cfg.CompletionWords != "all" {
		t.Errorf("saved %q and %q, %v", cfg.Completion, cfg.CompletionWords, err)
	}

	// A problem that was already open follows, and so does the next start.
	if problemOnScreen(t, openEditor(t, r)).codeEditor.CanSuggest() {
		t.Error("the open problem still suggests")
	}
	if problemOnScreen(t, openEditor(t, newRouterSharingHome(t))).codeEditor.CanSuggest() {
		t.Error("the choice was forgotten after a restart")
	}
}

func TestCompletionScreenFits(t *testing.T) {
	for _, size := range [][2]int{{20, 6}, {40, 12}, {80, 24}} {
		for _, when := range whenOrder {
			for _, words := range wordsOrder {
				c := editor.Completion{When: when, Words: words}
				wantExactSize(t, "completion", NewCompletionScreen(c, size[0], size[1]).View(), size[0], size[1])
				if v := NewSettingsScreen(c, size[0], size[1]).View(); size[0] == 80 && !strings.Contains(v, completionSummary(c)+" ›") {
					t.Errorf("settings cuts off %q", completionSummary(c))
				}
			}
		}
	}
}
