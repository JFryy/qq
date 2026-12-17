package tui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/JFryy/qq/codec"
	"github.com/charmbracelet/x/ansi"
)

var (
	accent      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Magenta)
	sourceStyle = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
	resultStyle = lipgloss.NewStyle().Foreground(lipgloss.Green)
	helpStyle   = lipgloss.NewStyle().Foreground(lipgloss.BrightBlue)
	nullStyle   = lipgloss.NewStyle().Foreground(lipgloss.BrightMagenta).Italic(true)
	warning     = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	failure     = lipgloss.NewStyle().Foreground(lipgloss.Red).Bold(true)
	muted       = lipgloss.NewStyle().Faint(true)
	selected    = lipgloss.NewStyle().Reverse(true)
)

func (m *model) paint(style lipgloss.Style, text string) string {
	if m.config.Monochrome {
		return text
	}
	return style.Render(text)
}

func (m *model) editorRows() int {
	return min(max(2, m.editor.LineCount()), max(1, min(8, m.height/3)))
}

func (m *model) split() bool {
	return m.width >= 76
}

func (m *model) resizePanes() {
	left, right := m.width, m.width
	if m.split() {
		left = m.width / 2
		right = m.width - left
	}
	m.source.SetWidth(max(1, left-4))
	m.results.SetWidth(max(1, right-4))
	for _, pane := range []*viewport.Model{&m.source, &m.results} {
		pane.SetHeight(max(1, m.height-7-m.editorRows()))
		pane.SetYOffset(pane.YOffset())
		pane.SetXOffset(pane.XOffset())
	}
}

func (m *model) panel(width int, title string, style lipgloss.Style, lines []string) string {
	w := max(1, width-4)
	title = ansi.Truncate(title, max(1, w-1), "…")
	rule := strings.Repeat("─", max(0, w-1-ansi.StringWidth(title)))
	top := m.paint(muted, "╭─ ") + m.paint(style, title) + m.paint(muted, " "+rule+"╮")
	side := m.paint(muted, "│")
	rows := []string{top}
	for _, line := range lines {
		line = ansi.Truncate(line, w, "")
		rows = append(rows, side+" "+line+strings.Repeat(" ", max(0, w-ansi.StringWidth(line)))+" "+side)
	}
	rows = append(rows, m.paint(muted, "╰"+strings.Repeat("─", w+2)+"╯"))
	return strings.Join(rows, "\n")
}

func (m *model) panes(status string) string {
	draw := func(pane *viewport.Model, title string, focused bool) string {
		style := sourceStyle
		if pane == &m.results {
			style = resultStyle
			if m.preview.err != nil || m.holding {
				style = warning
			}
		}
		if focused {
			style = style.Bold(true)
			title = "▸ " + title
		} else {
			style = style.Faint(true)
		}
		return m.panel(pane.Width()+4, title, style, strings.Split(pane.View(), "\n"))
	}
	title := "Results · " + status
	if m.split() {
		return lipgloss.JoinHorizontal(lipgloss.Top, draw(&m.source, "Source", m.scrollSource), draw(&m.results, title, !m.scrollSource))
	}
	if m.scrollSource {
		return draw(&m.source, "Source", true)
	}
	return draw(&m.results, title, true)
}

// Style only the rendered copy. ANSI escapes must never enter the jq expression.
var jqTokens = regexp.MustCompile(`"(?:[^"\\]|\\.)*"?|#.*|\$[\w]*|\.[\w]+|[a-zA-Z_]\w*|[0-9]+(?:\.[0-9]+)?|[|=<>+*/-]+`)

func (m *model) highlight(line string) string {
	if m.config.Monochrome {
		return line
	}
	return jqTokens.ReplaceAllStringFunc(line, func(token string) string {
		style := lipgloss.NewStyle()
		switch token[0] {
		case '#':
			return muted.Render(token)
		case '"':
			return style.Foreground(lipgloss.Green).Render(token)
		case '.', '$':
			return style.Foreground(lipgloss.Cyan).Render(token)
		default:
			if token[0] >= '0' && token[0] <= '9' {
				return style.Foreground(lipgloss.Yellow).Render(token)
			}
			return style.Foreground(lipgloss.Magenta).Render(token)
		}
	})
}

func (m *model) editorTop() int {
	return max(0, m.height-m.editorRows()-2)
}

func (m *model) firstEditorLine() int {
	return max(0, m.editor.Line()-m.editorRows()+1)
}

// The current query line pans horizontally to keep its cursor in view.
func (m *model) lineLayout(n int, line string) (gutter string, width, left int) {
	gutter = fmt.Sprintf("%2d  ", n+1)
	width = max(1, m.width-4-len(gutter))
	if n == m.editor.Line() {
		column := ansi.StringWidth(string([]rune(line)[:m.editor.Column()]))
		left = max(0, column-width+1)
	}
	return gutter, width, left
}

func (m *model) editorLines() ([]string, *tea.Cursor) {
	lines := strings.Split(m.editor.Value(), "\n")
	row := m.editor.Line()
	height := m.editorRows()
	start := m.firstEditorLine()
	out := make([]string, height)
	var cursor *tea.Cursor
	for i := range height {
		n := start + i
		if n >= len(lines) {
			break
		}
		gutter, width, left := m.lineLayout(n, lines[n])
		line := m.highlight(lines[n])
		if n == row {
			runes := []rune(lines[n])
			x := ansi.StringWidth(string(runes[:m.editor.Column()]))
			line = ansi.Cut(line, left, left+width)
			cursor = tea.NewCursor(min(m.width-1, 2+len(gutter)+x-left), m.editorTop()+i)
			cursor.Shape = tea.CursorBar
		}
		out[i] = m.paint(muted, gutter) + ansi.Truncate(line, width, "")
	}
	return out, cursor
}

func (m *model) firstMenuItem(n int) int {
	return max(0, min(m.menu.index-1, len(m.menu.items)-n))
}

func (m *model) menuLines(n, width int) []string {
	start := m.firstMenuItem(n)
	rows := make([]string, n)
	for i, item := range m.menu.items[start : start+n] {
		name := item.text
		if item.signature != "" {
			name = item.signature
		}
		detail := item.detail
		if m.menu.formats && item.text == m.config.Format.String() {
			detail = "current"
		}
		if width < 26 {
			detail = ""
		}
		available := max(1, width-6-ansi.StringWidth(detail))
		name = ansi.Truncate(name, available-1, "…")
		label := name + strings.Repeat(" ", max(1, available-ansi.StringWidth(name)))
		if start+i == m.menu.index {
			rows[i] = m.paint(selected, "▸ "+label+detail)
		} else {
			rows[i] = "  " + label + m.paint(detailStyle(detail), detail)
		}
	}
	return rows
}

func detailStyle(kind string) lipgloss.Style {
	switch {
	case strings.HasPrefix(kind, "function"):
		return accent
	case kind == "string" || kind == "current":
		return resultStyle
	case kind == "number" || kind == "variable":
		return warning
	case kind == "object" || kind == "array":
		return sourceStyle
	case kind == "null":
		return nullStyle
	case kind == "boolean":
		return accent
	default:
		return helpStyle
	}
}

// Overlay the popup above the cursor without resizing the source or results.
func (m *model) overlay(base string, cursor *tea.Cursor) *lipgloss.Compositor {
	layers := lipgloss.NewCompositor(lipgloss.NewLayer(base))
	if m.width < 10 || cursor.Y < 3 {
		return layers
	}
	maxRows := cursor.Y - 2
	var popup, docs string
	docsWidth := 0
	if m.menu.help != "" {
		popup = m.documentation(m.menu.help, min(m.width, 68), min(maxRows, 14))
	} else {
		title := "Complete"
		if m.menu.formats {
			title = "Output format"
		}
		width := min(36, m.width)
		rows := min(6, len(m.menu.items), maxRows)
		popup = m.panel(width, title, accent, m.menuLines(rows, width))
		item := m.menu.items[m.menu.index]
		// Keep the menu under the pointer as documentation appears and disappears.
		if m.width-width >= 30 && slices.ContainsFunc(m.menu.items, func(s suggestion) bool { return s.docs != "" }) {
			docsWidth = min(52, m.width-width)
			if item.docs != "" {
				docs = m.documentation(item.docs, docsWidth, min(maxRows, 7))
			}
		}
	}
	x := max(0, min(cursor.X-2, m.width-lipgloss.Width(popup)-docsWidth))
	id := "menu"
	if m.menu.help != "" {
		id = "help"
	}
	layers.AddLayers(lipgloss.NewLayer(popup).ID(id).X(x).Y(cursor.Y - lipgloss.Height(popup)).Z(1))
	if docs != "" {
		layers.AddLayers(lipgloss.NewLayer(docs).ID("docs").X(x + lipgloss.Width(popup)).Y(cursor.Y - lipgloss.Height(docs)).Z(1))
	}
	return layers
}

func (m *model) documentation(markdown string, width, limit int) string {
	title := "Help"
	text := terminalText(markdown)
	if signature, body, ok := strings.Cut(text, "\n```\n"); ok && strings.HasPrefix(signature, "```jq\n") {
		title = strings.TrimSuffix(strings.TrimPrefix(signature, "```jq\ndef "), ":")
		text = body
	}
	text = strings.NewReplacer("`", "", "**", "").Replace(text)
	lines := strings.Split(ansi.Wrap(strings.Join(strings.Fields(text), " "), width-4, ""), "\n")
	if len(lines) > limit {
		lines = lines[:limit]
		lines[limit-1] = ansi.Truncate(lines[limit-1], width-5, "") + "…"
	}
	return m.panel(width, title, helpStyle, lines)
}

type shortcut struct {
	key, label, action string
}

func (m *model) shortcuts() []shortcut {
	if m.menu.help != "" {
		return []shortcut{{"Esc", "close help", "esc"}}
	}
	if len(m.menu.items) > 0 {
		keys := []shortcut{
			{"↑", "", "up"}, {"↓/Tab", "", "down"},
			{"Enter", "accept", "enter"}, {"Esc", "close", "esc"},
		}
		if m.menu.items[m.menu.index].docs != "" {
			keys = append(keys, shortcut{"F1", "help", "f1"})
		}
		return keys
	}
	complete, run := "complete", "run & exit"
	if m.width < 64 {
		complete, run = "", "run"
	}
	return []shortcut{
		{"Tab", complete, "tab"}, {"F1", "help", "f1"},
		{"^W", "pane", "ctrl+w"}, {"^O", "format", "ctrl+o"},
		{"Esc/^C", run, "esc"}, {"PgUp", "", "pgup"},
		{"PgDn", "", "pgdown"}, {"Alt+←", "", "alt+left"}, {"Alt+→", "", "alt+right"},
	}
}

// Use the same visible shortcut ranges for drawing and pointer input.
func (m *model) footer(pointerX int) (string, string) {
	var b strings.Builder
	x := 1
	b.WriteString(" ")
	for _, s := range m.shortcuts() {
		label := s.label
		if label != "" {
			label = " " + label
		}
		end := x + ansi.StringWidth(s.key+label)
		if end > m.width {
			break
		}
		if x <= pointerX && pointerX < end {
			return "", s.action
		}
		b.WriteString(s.key + m.paint(muted, label) + "  ")
		x = end + 2
	}
	return b.String(), ""
}

func (m *model) header() (string, int) {
	format := strings.ToUpper(m.config.Format.String())
	if codec.IsBinaryFormat(m.config.Format) {
		format += " (JSON preview)"
	}
	source := strings.ReplaceAll(terminalText(m.config.Source), "\n", " ")
	prefix := m.paint(accent, " qq") + "   " + m.paint(sourceStyle, ansi.Truncate(source, max(1, m.width-len(format)-10), "…")) + " → "
	return prefix + m.paint(resultStyle.Bold(true), format), ansi.StringWidth(prefix)
}

func (m *model) View() tea.View {
	header, _ := m.header()
	footer, _ := m.footer(-1)
	message := m.hint
	messageStyle := warning
	if m.cancelCompletion != nil {
		message = "Completing…"
		messageStyle = sourceStyle
	} else if message == "" && m.preview.err != nil && !m.loading && len(m.menu.items) == 0 && m.menu.help == "" {
		message = m.preview.err.Error()
		messageStyle = failure
	}
	status := m.preview.status
	switch {
	case m.loading:
		status = "evaluating…"
	case m.holding:
		status = "previous preview"
	case m.preview.err != nil:
		status = "no preview"
		if m.preview.status != "" {
			status = "last successful preview"
		}
	}
	if message != "" {
		message = strings.ReplaceAll(terminalText(message), "\n", " ")
		message = m.paint(messageStyle, message)
	}
	lines, cursor := m.editorLines()
	rows := []string{
		header,
		m.panes(status),
		" " + message,
		m.panel(m.width, "Query", accent, lines),
		footer,
	}
	view := tea.NewView(lipgloss.NewStyle().MaxHeight(m.height).MaxWidth(m.width).Render(strings.Join(rows, "\n")))
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	view.Cursor = cursor
	if len(m.menu.items) > 0 || m.menu.help != "" {
		view.Content = m.overlay(view.Content, cursor).Render()
		view.Cursor = nil
	}
	return view
}
