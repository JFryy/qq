package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/JFryy/qq/codec"
	"github.com/itchyny/gojq"
)

type model struct {
	ctx           context.Context
	config        Config
	editor        textarea.Model
	source        viewport.Model
	results       viewport.Model
	scrollSource  bool
	width, height int

	menu             menu
	hint             string
	completionID     int
	cancelCompletion context.CancelFunc

	preview, lastUseful       previewMsg
	loading, holding, execute bool
	revision                  int
	cancelPreview             context.CancelFunc
}

func newModel(ctx context.Context, config Config) *model {
	editor := textarea.New()
	editor.CharLimit, editor.MaxHeight = 0, 0
	editor.ShowLineNumbers = false
	editor.Prompt = ""
	editor.SetVirtualCursor(false)
	editor.SetValue(config.Query)
	editor.Focus()
	m := &model{
		ctx: ctx, config: config, editor: editor,
		width: 80, height: 24, source: viewport.New(), results: viewport.New(),
	}
	original := terminalText(strings.TrimSuffix(strings.ReplaceAll(config.SourceText, "\r\n", "\n"), "\n"))
	if !config.Monochrome && highlightInPane(config.SourceFormat) {
		m.source.StyleLineFunc = dataStyle(&m.source)
	}
	m.source.SetContent(original)
	m.resizePanes()
	return m
}

func (m *model) Init() tea.Cmd {
	return m.schedulePreview(0)
}

// position translates Bubbles' rune column into a byte offset in the query.
func (m *model) position() int {
	lines := strings.Split(m.editor.Value(), "\n")
	row := m.editor.Line()
	offset := len(string([]rune(lines[row])[:m.editor.Column()]))
	for _, line := range lines[:row] {
		offset += len(line) + 1
	}
	return offset
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer m.resizePanes()
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = max(1, msg.Width), max(1, msg.Height)
		m.editor.SetWidth(max(8, m.width-9))
		return m, nil
	case previewMsg:
		return m, m.updatePreview(msg)
	case tea.MouseClickMsg:
		return m, m.click(msg.Mouse())
	case tea.MouseWheelMsg:
		m.wheel(msg.Mouse())
		return m, nil
	case tea.MouseMsg:
		return m, nil
	case completionMsg:
		if msg.id == m.completionID {
			m.cancelCompletion = nil
			m.menu = msg.menu
			switch {
			case msg.err != nil:
				m.hint = "Completion: " + msg.err.Error()
			case msg.menu.notice != "":
				m.hint = msg.menu.notice
			case len(msg.menu.items) == 0 && msg.menu.help == "":
				m.hint = "No matches"
			}
		}
		return m, nil
	case tea.KeyPressMsg:
		if cmd, handled := m.key(msg.String()); handled {
			return m, cmd
		}
	}
	before, row, col := m.editor.Value(), m.editor.Line(), m.editor.Column()
	var cmd tea.Cmd
	m.editor, cmd = m.editor.Update(msg)
	if after := m.editor.Value(); after != before {
		return m, tea.Batch(cmd, m.refreshMenu(before, after), m.schedulePreview(100*time.Millisecond))
	}
	if m.editor.Line() != row || m.editor.Column() != col {
		m.dismiss()
	}
	return m, cmd
}

func (m *model) key(key string) (tea.Cmd, bool) {
	pane := &m.results
	if m.scrollSource {
		pane = &m.source
	}
	if m.menu.help != "" {
		m.menu.help = ""
		if key == "f1" || key == "esc" || key == "ctrl+c" {
			return nil, true
		}
	}
	switch key {
	case "f1":
		if len(m.menu.items) > 0 && m.menu.items[m.menu.index].docs != "" {
			m.menu.help = m.menu.items[m.menu.index].docs
			return nil, true
		}
		return m.lookup(true), true
	case "ctrl+w":
		m.scrollSource = !m.scrollSource
		return nil, true
	case "esc", "ctrl+c":
		if len(m.menu.items) > 0 || m.cancelCompletion != nil {
			m.dismiss()
			return nil, true
		}
		q := strings.TrimSpace(m.editor.Value())
		_, err := gojq.Parse(q)
		m.execute = q != "" && err == nil
		return tea.Quit, true
	case "ctrl+o":
		open := m.menu.formats
		m.dismiss()
		if !open {
			m.menu = formatMenu(m.config.Format)
		}
		return nil, true
	case "pgup":
		pane.PageUp()
		return nil, true
	case "pgdown":
		pane.PageDown()
		return nil, true
	case "alt+left":
		pane.ScrollLeft(8)
		return nil, true
	case "alt+right":
		pane.ScrollRight(8)
		return nil, true
	}
	n := len(m.menu.items)
	if n == 0 {
		if key == "tab" {
			return m.complete(), true
		}
		return nil, false
	}
	switch key {
	case "tab", "down":
		m.menu.index = (m.menu.index + 1) % n
	case "shift+tab", "up":
		m.menu.index = (m.menu.index + n - 1) % n
	case "enter":
		err := m.accept()
		m.dismiss()
		if err != nil {
			m.hint = err.Error()
			return nil, true
		}
		return m.schedulePreview(0), true
	default:
		return nil, m.menu.formats
	}
	return nil, true
}

// Interact keeps the terminal UI off stdout, which belongs to the final query.
func Interact(config Config) (string, codec.EncodingType, bool, error) {
	config.server = startLSP()
	defer func() {
		if err := config.server.close(); err != nil {
			fmt.Fprintln(os.Stderr, "Stopping jq-lsp:", err)
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := newModel(ctx, config)
	if _, err := tea.NewProgram(m, tea.WithOutput(os.Stderr)).Run(); err != nil {
		return "", config.Format, false, fmt.Errorf("interactive editor: %w", err)
	}
	return m.editor.Value(), m.config.Format, m.execute, nil
}
