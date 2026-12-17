package tui

import (
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Use the rendered layer bounds, including when the popup is shifted to fit.
func (m *model) popupHit(mouse tea.Mouse) lipgloss.LayerHit {
	if len(m.menu.items) == 0 && m.menu.help == "" {
		return lipgloss.LayerHit{}
	}
	_, cursor := m.editorLines()
	return m.overlay("", cursor).Hit(mouse.X, mouse.Y)
}

func (m *model) paneAt(mouse tea.Mouse) *viewport.Model {
	if mouse.X < 0 || mouse.X >= m.width || mouse.Y < 1 || mouse.Y > m.results.Height()+2 {
		return nil
	}
	source := m.scrollSource
	if m.split() {
		source = mouse.X < m.width/2
	}
	if source {
		return &m.source
	}
	return &m.results
}

// Wheel scrolling follows the pointer without stealing keyboard focus.
func (m *model) wheel(mouse tea.Mouse) {
	if hit := m.popupHit(mouse); !hit.Empty() {
		if hit.ID() == "menu" {
			switch mouse.Button {
			case tea.MouseWheelUp:
				m.menu.index = max(0, m.menu.index-1)
			case tea.MouseWheelDown:
				m.menu.index = min(len(m.menu.items)-1, m.menu.index+1)
			}
		}
		return
	}
	pane := m.paneAt(mouse)
	if pane == nil {
		return
	}
	switch mouse.Button {
	case tea.MouseWheelUp:
		pane.ScrollUp(3)
	case tea.MouseWheelDown:
		pane.ScrollDown(3)
	case tea.MouseWheelLeft:
		pane.ScrollLeft(8)
	case tea.MouseWheelRight:
		pane.ScrollRight(8)
	}
}

// Clicks on controls use the same actions as their keyboard shortcuts.
func (m *model) click(mouse tea.Mouse) tea.Cmd {
	if mouse.Button != tea.MouseLeft {
		return nil
	}
	var action string
	hit := m.popupHit(mouse)
	switch hit.ID() {
	case "help":
		action = "esc"
	case "docs":
		action = "f1"
	case "menu":
		row, n := mouse.Y-hit.Bounds().Min.Y-1, hit.Bounds().Dy()-2
		if row >= 0 && row < n {
			m.menu.index = m.firstMenuItem(n) + row
			action = "enter"
		}
	default:
		switch mouse.Y {
		case 0:
			header, start := m.header()
			if mouse.X >= start && mouse.X < ansi.StringWidth(header) {
				action = "ctrl+o"
			}
		case m.height - 1:
			_, action = m.footer(mouse.X)
		default:
			m.dismiss()
			if pane := m.paneAt(mouse); pane != nil {
				m.scrollSource = pane == &m.source
			} else if row := mouse.Y - m.editorTop(); row >= 0 && row < m.editorRows() {
				m.placeCursor(row, mouse.X)
			}
		}
	}
	if action == "" {
		return nil
	}
	cmd, _ := m.key(action)
	return cmd
}

// Translate displayed cells to a logical line and rune column, skipping soft wraps.
func (m *model) placeCursor(row, x int) {
	lines := strings.Split(m.editor.Value(), "\n")
	target := min(len(lines)-1, m.firstEditorLine()+row)
	gutter, _, left := m.lineLayout(target, lines[target])
	column := max(0, x-2-len(gutter)+left)
	m.editor.ClearSelection()
	for m.editor.Line() > target {
		m.editor.CursorStart()
		m.editor.CursorUp()
	}
	for m.editor.Line() < target {
		m.editor.CursorEnd()
		m.editor.CursorDown()
	}
	m.editor.SetCursorColumn(utf8.RuneCountInString(ansi.Truncate(lines[target], column, "")))
}
