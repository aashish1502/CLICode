package screens

import tea "github.com/charmbracelet/bubbletea"

// wheel is how many lines a mouse message scrolls: 1 is down, -1 is up, and 0 is
// anything but the wheel. Terminals send one message for every line.
func wheel(msg tea.MouseMsg) int {
	switch msg.Button {
	case tea.MouseButtonWheelDown:
		return 1
	case tea.MouseButtonWheelUp:
		return -1
	}
	return 0
}
