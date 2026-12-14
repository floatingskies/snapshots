package ui

import "github.com/charmbracelet/bubbles/table"

// moveTable applies the shared list navigation keys. It reports whether the
// key was used.
func moveTable(t *table.Model, key string) bool {
	switch key {
	case "j", "down":
		t.MoveDown(1)
	case "k", "up":
		t.MoveUp(1)
	case "g", "home":
		t.GotoTop()
	case "G", "end":
		t.GotoBottom()
	case "ctrl+d", "pgdown":
		t.MoveDown(10)
	case "ctrl+u", "pgup":
		t.MoveUp(10)
	default:
		return false
	}
	return true
}
