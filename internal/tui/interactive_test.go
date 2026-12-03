package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestTabWithNoSuggestions(t *testing.T) {
	m := newModel("null")
	m.jqOptions = nil
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyTab}); cmd != nil {
		t.Errorf("expected no command, got %v", cmd)
	}
}
