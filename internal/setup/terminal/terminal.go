package terminal

import "github.com/charmbracelet/lipgloss"

// Go initializes this package before github.com/charmbracelet/bubbletea in import-path order.
// Set a fixed background so Bubble Tea v1 does not probe the terminal in init.
// See https://github.com/charmbracelet/bubbletea/issues/1771.
func init() {
	lipgloss.SetHasDarkBackground(true)
}
