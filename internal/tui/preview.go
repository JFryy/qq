package tui

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/JFryy/qq/codec"
	"github.com/itchyny/gojq"
)

// Config supplies the interactive session with the same input and options as the CLI.
type Config struct {
	Source, Query string
	SourceText    string
	SourceFormat  codec.EncodingType
	Format        codec.EncodingType
	Monochrome    bool
	Variables     []string
	Run           func(context.Context, string) (gojq.Iter, error)
	Printer       func(io.Writer, codec.EncodingType) func(any) error
	server        *languageServer
}

const (
	previewResults = 200
	previewBytes   = 64 << 10
)

type previewMsg struct {
	id           int
	format       codec.EncodingType
	text, status string
	err          error
	empty        bool
	holdUntil    time.Time
}

func (m *model) schedulePreview(delay time.Duration) tea.Cmd {
	if m.cancelPreview != nil {
		m.cancelPreview()
	}
	m.revision++
	m.loading = true
	m.holding = false
	edited := time.Now()
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelPreview = cancel
	id, config := m.revision, m.config
	config.Query = m.editor.Value()
	return func() tea.Msg {
		defer cancel()
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
		ctx, stop := context.WithTimeout(ctx, time.Second)
		defer stop()
		result := preview(ctx, config)
		result.id = id
		if delay > 0 && result.empty {
			result.holdUntil = edited.Add(800 * time.Millisecond)
		}
		return result
	}
}

// Delay empty previews while editing, but never delay or filter final output.
func (m *model) updatePreview(msg previewMsg) tea.Cmd {
	if msg.id != m.revision {
		return nil
	}
	m.loading, m.holding = false, false
	if msg.err != nil {
		if m.lastUseful.status != "" {
			m.showPreview(m.lastUseful)
		}
		m.preview.err = msg.err
		return nil
	}
	if wait := time.Until(msg.holdUntil); wait > 0 && m.lastUseful.status != "" {
		m.showPreview(m.lastUseful)
		m.holding = true
		msg.holdUntil = time.Time{}
		return tea.Tick(wait, func(time.Time) tea.Msg { return msg })
	}
	if !msg.empty {
		m.lastUseful = msg
	}
	m.showPreview(msg)
	return nil
}

func (m *model) showPreview(msg previewMsg) {
	m.results.StyleLineFunc = nil
	if !m.config.Monochrome && highlightInPane(msg.format) {
		m.results.StyleLineFunc = dataStyle(&m.results)
	}
	if msg.text != m.preview.text {
		m.results.SetContent(msg.text)
	}
	m.preview = msg
}

func preview(ctx context.Context, config Config) previewMsg {
	start := time.Now()
	iter, err := config.Run(ctx, config.Query)
	if err != nil {
		return previewMsg{err: err}
	}
	format := config.Format
	var validate func(any) error
	if codec.IsBinaryFormat(format) {
		validate = config.Printer(io.Discard, format)
		format = codec.JSON
	}
	var buf bytes.Buffer
	printValue := config.Printer(&buf, format)
	count := 0
	empty := true
	limit := ""
	for {
		v, ok := iter.Next()
		if ctx.Err() != nil {
			return previewMsg{err: fmt.Errorf("preview stopped: %w", ctx.Err())}
		}
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			return previewMsg{err: err}
		}
		if count == previewResults {
			limit = " · truncated at 200 results"
			break
		}
		if v != nil {
			empty = false
		}
		if validate != nil {
			if err := validate(v); err != nil {
				return previewMsg{err: err}
			}
		}
		if err := printValue(v); err != nil {
			return previewMsg{err: err}
		}
		count++
		if buf.Len() > previewBytes {
			buf.Truncate(previewBytes)
			limit = " · truncated at 64 KiB"
			break
		}
	}
	text := terminalText(strings.TrimSuffix(buf.String(), "\n"))
	if !config.Monochrome && !highlightInPane(format) {
		text, err = codec.PrettyFormat(text, format, false, false)
		if err != nil {
			return previewMsg{err: err}
		}
	}
	if ctx.Err() != nil {
		return previewMsg{err: fmt.Errorf("preview stopped: %w", ctx.Err())}
	}
	label := "results"
	if count == 1 {
		label = "result"
	}
	status := fmt.Sprintf("%d %s%s · %dms", count, label, limit, time.Since(start).Milliseconds())
	return previewMsg{text: text, format: format, status: status, empty: empty}
}

// Raw output and filenames may contain terminal control sequences.
func terminalText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return '�'
		}
		return r
	}, s)
}
