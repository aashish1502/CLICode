package screens

import (
	"time"

	"github.com/aashish1502/clicode/internal/editor"
)

// NavigateToProblemMsg tells the router to load and display a specific problem.
type NavigateToProblemMsg struct{ ProblemID int }

// NavigateToProblemListMsg tells the router to show the problem list.
type NavigateToProblemListMsg struct{}

// NavigateBackMsg returns to the previous screen.
type NavigateBackMsg struct{}

// NavigateToMenuMsg shows the main menu.
type NavigateToMenuMsg struct{}

// NavigateToSettingsMsg shows the settings screen.
type NavigateToSettingsMsg struct{}

// NavigateToThemeMsg shows the theme section of settings.
type NavigateToThemeMsg struct{}

// NavigateToCompletionMsg shows the completion section of settings.
type NavigateToCompletionMsg struct{}

// SaveSolutionMsg asks the router to persist an editor buffer. Screens do no
// I/O of their own -- ":w" emits this and the router does the writing, the same
// way navigation works.
type SaveSolutionMsg struct {
	ProblemID int
	Language  string
	Code      string
}

// SolutionSavedMsg reports the outcome of a SaveSolutionMsg back to the screen
// that asked, so it can show "written" or the reason it could not be. The router
// delivers it to the screen for ProblemID, whichever screen is visible by then.
type SolutionSavedMsg struct {
	ProblemID int
	Language  string
	Code      string // what was written, which the buffer may have moved on from
	Err       error
}

// SetThemeMsg asks the router to switch theme and remember the choice.
type SetThemeMsg struct{ ID string }

// SetCompletionMsg does the same for how the editor suggests words. The router
// passes it on, so problems already open follow.
type SetCompletionMsg struct{ Value editor.Completion }

// SettingSavedMsg reports whether a choice was written to config.json.
type SettingSavedMsg struct{ Err error }

// cursorBlinkMsg arrives about twice a second for the visible screen to blink
// its cursor on.
type cursorBlinkMsg struct{}

// autosaveTickMsg arrives every autosaveInterval.
type autosaveTickMsg struct{}

// autosavedMsg tells every problem screen how the last autosave went.
type autosavedMsg struct {
	At  time.Time
	Err error
}

// RequestQuitMsg asks to quit. Only the router may answer with tea.Quit, because
// only it knows whether any work would be lost.
type RequestQuitMsg struct{}

// ResolveRecoveryMsg is the answer to the recovery screen.
type ResolveRecoveryMsg struct{ Keep bool }

// recoveryFailedMsg says the work could not be discarded.
type recoveryFailedMsg struct{ Err error }
