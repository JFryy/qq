package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/JFryy/qq/codec"
	"github.com/charmbracelet/x/ansi"
)

func TestMousePanes(t *testing.T) {
	cfg := testConfig(".", nil)
	cfg.SourceText = strings.Repeat(strings.Repeat("a", 120)+"\n", 30)
	m := newModel(t.Context(), cfg)
	m.Update(previewMsg{text: cfg.SourceText})
	if m.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatal("missing mouse support")
	}
	m.Update(tea.MouseWheelMsg{X: 5, Y: 4, Button: tea.MouseWheelDown})
	m.Update(tea.MouseWheelMsg{X: 60, Y: 4, Button: tea.MouseWheelRight})
	if m.scrollSource || m.source.YOffset() != 3 || m.results.YOffset() != 0 || m.results.XOffset() != 8 || m.source.XOffset() != 0 {
		t.Fatal("wheel must scroll only the pane under the pointer without changing focus")
	}
	m.Update(tea.MouseClickMsg{X: 2, Y: 5, Button: tea.MouseLeft})
	m.Update(tea.MouseWheelMsg{X: 60, Y: 5, Button: tea.MouseWheelDown})
	m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if !m.scrollSource || m.source.YOffset() <= 3 || m.results.YOffset() != 3 {
		t.Fatal("click should move keyboard scrolling to Source")
	}
	m.Update(tea.WindowSizeMsg{Width: 52, Height: 20})
	offset := m.source.YOffset()
	m.Update(tea.MouseWheelMsg{X: 48, Y: 5, Button: tea.MouseWheelUp})
	if m.source.YOffset() != offset-3 || m.results.YOffset() != 3 {
		t.Fatal("narrow view should scroll only the visible pane")
	}
}

func TestMouseQueryCursor(t *testing.T) {
	query := "猫abc\n" + strings.Repeat("a", 110)
	m := newModel(t.Context(), testConfig(query, nil))
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	cursor := m.View().Cursor
	m.Update(tea.MouseClickMsg{X: cursor.X - 2, Y: cursor.Y, Button: tea.MouseLeft})
	if m.position() != len(query)-2 {
		t.Fatal("click ignored horizontal panning")
	}
	m.Update(tea.MouseClickMsg{X: 8, Y: cursor.Y - 1, Button: tea.MouseLeft})
	if m.position() != len("猫") {
		t.Fatalf("cursor at byte %d after wide character", m.position())
	}
	m.Update(tea.MouseClickMsg{X: 7, Y: cursor.Y, Button: tea.MouseLeft})
	if m.editor.Line() != 1 || m.editor.Column() != 1 || m.revision != 0 {
		t.Fatal("click should move between lines without editing")
	}
}

func TestMouseMenusAndFooter(t *testing.T) {
	m := newModel(t.Context(), testConfig(".", nil))
	m.source.SetContent(strings.Repeat("row\n", 40))
	m.menu = menu{start: 1, end: 1, items: []suggestion{{text: "a", docs: "Documentation"}, {text: "b"}}}
	_, cursor := m.editorLines()
	popup := m.overlay("", cursor)
	docs := popup.GetLayer("docs")
	m.Update(tea.MouseClickMsg{X: docs.GetX() + 1, Y: docs.GetY() + 1, Button: tea.MouseLeft})
	if m.menu.help == "" {
		t.Fatal("documentation click did not open help")
	}
	help := m.overlay("", cursor).GetLayer("help")
	m.Update(tea.MouseClickMsg{X: help.GetX() + 1, Y: help.GetY() + 1, Button: tea.MouseLeft})
	list := popup.GetLayer("menu")
	x, y := list.GetX()+2, list.GetY()+2
	m.Update(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
	if m.source.YOffset() != 0 || m.menu.index != 1 || m.menu.help != "" {
		t.Fatal("popup did not intercept the wheel")
	}
	m.Update(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelUp})
	m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if m.editor.Value() != ".b" || len(m.menu.items) != 0 {
		t.Fatalf("click did not accept the second suggestion: %q", m.editor.Value())
	}
	_, start := m.header()
	m.Update(tea.MouseClickMsg{X: start, Y: 0, Button: tea.MouseLeft})
	if !m.menu.formats {
		t.Fatal("format label did not open the format menu")
	}
	_, cursor = m.editorLines()
	list = m.overlay("", cursor).GetLayer("menu")
	want := m.menu.items[m.firstMenuItem(list.Height()-2)].text
	m.Update(tea.MouseClickMsg{X: list.GetX() + 1, Y: list.GetY() + 1, Button: tea.MouseLeft})
	if m.config.Format == codec.JSON || m.config.Format.String() != want {
		t.Fatal("wrong output format selected")
	}
	footer, _ := m.footer(-1)
	prefix, _, found := strings.Cut(ansi.Strip(footer), "^W")
	m.Update(tea.MouseClickMsg{X: ansi.StringWidth(prefix), Y: m.height - 1, Button: tea.MouseLeft})
	if !found || !m.scrollSource {
		t.Fatal("footer click did not change panes")
	}
}
