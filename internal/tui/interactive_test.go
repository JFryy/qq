package tui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/JFryy/qq/codec"
	"github.com/charmbracelet/x/ansi"
	"github.com/itchyny/gojq"
)

func testConfig(query string, input any) Config {
	return Config{
		Query: query, Source: "test.json", Monochrome: true,
		Variables: []string{"$name"},
		Run: func(ctx context.Context, s string) (gojq.Iter, error) {
			q, err := gojq.Parse(s)
			if err != nil {
				return nil, err
			}
			return q.RunWithContext(ctx, input), nil
		},
		Printer: func(w io.Writer, format codec.EncodingType) func(any) error {
			if codec.IsBinaryFormat(format) {
				return func(v any) error {
					data, err := codec.Marshal(v, format)
					if err != nil {
						return err
					}
					_, err = w.Write(data)
					return err
				}
			}
			return json.NewEncoder(w).Encode
		},
	}
}

func TestTabWithNoSuggestions(t *testing.T) {
	m := newModel(t.Context(), testConfig(".", nil))
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m.Update(cmd())
	if len(m.menu.items) != 0 || m.editor.Value() != "." || m.hint != "No matches" {
		t.Fatalf("unexpected completion: %v, %q, %q", m.menu, m.editor.Value(), m.hint)
	}
}

func TestCompletionNarrowsWithoutRerunningParent(t *testing.T) {
	m := newModel(t.Context(), testConfig(".", map[string]any{"image": "qq", "name": "app"}))
	m.Update(m.complete()())
	m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if m.cancelCompletion != nil || len(m.menu.items) != 1 || m.menu.items[0].text != "name" {
		t.Fatalf("expected just name without another lookup: %+v", m.menu)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.editor.Value() != ".name" {
		t.Fatalf("completion left extra characters: %s", m.editor.Value())
	}
}

func TestEditorEmbeddedCompletion(t *testing.T) {
	config := testConfig(".items[] | sel", map[string]any{
		"items": []any{map[string]any{"metadata": map[string]any{"name": "catalog"}}},
	})
	config.SourceText = "# original YAML\nitems:\n  - metadata:\n      name: catalog"
	config.server = startLSP()
	defer func() {
		if err := config.server.close(); err != nil {
			t.Error(err)
		}
	}()
	m := newModel(t.Context(), config)
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 24})
	cursor := m.View().Cursor
	m.Update(m.complete()())
	view := m.View().Content
	for _, part := range []string{"# original YAML", "Results", "select(f)", "The function", "Query"} {
		if !strings.Contains(view, part) {
			t.Fatalf("missing %q:\n%s", part, view)
		}
	}
	if strings.Contains(view, "\x1b") || strings.Index(view, "select(f)") > strings.Index(view, "Query") {
		t.Fatalf("expected monochrome help above query:\n%s", view)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.menu.help != "" || len(m.menu.items) == 0 {
		t.Fatal("closing help should return to the original selection")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := m.editor.Value(); got != ".items[] | select()" || m.position() != len(got)-1 || cursor.Y != m.View().Cursor.Y {
		t.Fatalf("snippet %q, cursor at %d", got, m.position())
	}
	_, help := m.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	m.Update(help())
	if !strings.Contains(m.menu.help, "select(f)") {
		t.Fatalf("missing help in snippet: %s", m.hint)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m.Update(tea.PasteMsg{Content: ".me"})
	m.Update(m.complete()())
	if len(m.menu.items) != 1 || m.menu.items[0].text != "metadata" {
		t.Fatalf("fields in select: %+v", m.menu)
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(cmd())
	if m.editor.Value() != ".items[] | select(.metadata)" || !strings.Contains(m.preview.text, "catalog") {
		t.Fatalf("query: %q preview: %+v", m.editor.Value(), m.preview)
	}
}

func TestEditorPaneFocus(t *testing.T) {
	config := testConfig(".", nil)
	config.SourceText = "# original\n" + strings.Repeat("source line\n", 30)
	m := newModel(t.Context(), config)
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 18})
	m.Update(previewMsg{text: "rendered result\n" + strings.Repeat("result line\n", 30)})
	view := m.View().Content
	if !strings.Contains(view, "# original") || !strings.Contains(view, "rendered result") ||
		strings.Index(view, "Source") > strings.Index(view, "Results") || strings.Index(view, "Results") > strings.Index(view, "Query") {
		t.Fatal(view)
	}
	m.Update(tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl})
	m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if m.source.YOffset() == 0 || m.results.YOffset() != 0 {
		t.Fatal("source should scroll independently")
	}
	m.Update(tea.WindowSizeMsg{Width: 56, Height: 18})
	if v := m.View().Content; !strings.Contains(v, "source line") || strings.Contains(v, "rendered result") {
		t.Fatal(v)
	}
	m.Update(tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl})
	if v := m.View().Content; strings.Contains(v, "source line") || !strings.Contains(v, "rendered result") {
		t.Fatal(v)
	}
}

func TestCompletionWithoutServer(t *testing.T) {
	config := testConfig("sel", nil)
	config.server = startLSP()
	if err := config.server.close(); err != nil {
		t.Fatal(err)
	}
	m := newModel(t.Context(), config)
	m.Update(m.complete()())
	if !strings.Contains(m.hint, "native completion") {
		t.Fatal(m.hint)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.editor.Value() != "select()" {
		t.Fatal(m.editor.Value())
	}
}

func TestCompletionLocalNames(t *testing.T) {
	server := startLSP()
	t.Cleanup(func() {
		if err := server.close(); err != nil {
			t.Error(err)
		}
	})
	for _, tc := range []struct{ query, want string }{
		{".items[] as $item | $it", ".items[] as $item | $item"},
		{"def deploy(x): x; dep", "def deploy(x): x; deploy()"},
		{"select(.ok) | ma", "select(.ok) | map()"},
	} {
		cfg := testConfig(tc.query, nil)
		cfg.server = server
		m := newModel(t.Context(), cfg)
		m.Update(m.complete()())
		m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if got := m.editor.Value(); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestCompletionAtCursor(t *testing.T) {
	input := map[string]any{"items": []any{
		map[string]any{"name": "猫", "spec": map[string]any{"app-name": "test"}},
		map[string]any{"title": "other"},
	}}
	for _, tc := range []struct{ before, after, want string }{
		{".it", "emz | length", ".items | length"},
		{".items[] | .ti", "", ".items[] | .title"},
		{".items | map(.na", ")", ".items | map(.name)"},
		{".items[] | select(.spec.ap", ")", ".items[] | select(.spec.\"app-name\")"},
		{".items[] | select(.name == \"猫\") | .spec.ap", "\n| length", ".items[] | select(.name == \"猫\") | .spec.\"app-name\"\n| length"},
		{".items[]\n| .na", " | length", ".items[]\n| .name | length"},
		{".items.", "", ".items[]"},
		{".items | .", "", ".items | .[]"},
		{"[[1,2]] | map(.", ")", "[[1,2]] | map(.[])"},
		{"[[1,2]] | map( .", " )", "[[1,2]] | map( .[] )"},
		{".items | select(.", ")", ".items | select(.[])"},
		{"$na", "", "$name"},
		{".items | leng", "", ".items | length"},
	} {
		m := newModel(t.Context(), testConfig(tc.before+tc.after, input))
		for range tc.after {
			m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
		}
		_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		m.Update(cmd())
		if len(m.menu.items) == 0 {
			t.Fatalf("missing completion for %q: %s", tc.before, m.hint)
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		suffix := strings.TrimLeftFunc(tc.after, func(r rune) bool { return r >= 'a' && r <= 'z' })
		if got := m.editor.Value(); got != tc.want || m.position() != len(tc.want)-len(suffix) {
			t.Errorf("%q: got %q at %d, want %q before %q", tc.before, got, m.position(), tc.want, tc.after)
		}
	}
}

func TestPreviewLimits(t *testing.T) {
	for _, tc := range []struct{ query, output, status string }{
		{"null, 1, null", "null\n1\nnull", "3 results"},
		{"empty", "", "0 results"},
		{"repeat(1)", strings.TrimSuffix(strings.Repeat("1\n", previewResults), "\n"), "truncated"},
		{".", "\"" + strings.Repeat("a", previewBytes-1), "64 KiB"},
	} {
		result := preview(t.Context(), testConfig(tc.query, strings.Repeat("a", previewBytes)))
		if result.err != nil || result.text != tc.output || !strings.Contains(result.status, tc.status) {
			t.Errorf("%s: got %d bytes, %s, %v", tc.query, len(result.text), result.status, result.err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Millisecond)
	defer cancel()
	if result := preview(ctx, testConfig("repeat(1) | empty", nil)); !errors.Is(result.err, context.DeadlineExceeded) {
		t.Fatalf("expected timeout, got %v", result.err)
	}
}

func TestPreviewEmptyStreams(t *testing.T) {
	for _, query := range []string{"null", "null,null", "empty", "false", "0", `""`, `"null"`, "null,0", "[]", "{}"} {
		got := preview(t.Context(), testConfig(query, nil))
		want := query == "null" || query == "null,null" || query == "empty"
		if got.err != nil || got.empty != want {
			t.Errorf("%q: empty=%t, error=%v", query, got.empty, got.err)
		}
	}
}

func TestPreviewHoldDuringEditing(t *testing.T) {
	m := newModel(t.Context(), testConfig(".", nil))
	good := previewMsg{text: strings.Repeat("useful\n", 35), status: "1 result"}
	m.Update(good)
	m.results.ScrollDown(5)
	_, delayed := m.Update(previewMsg{empty: true, text: "null", status: "1 result", holdUntil: time.Now().Add(30 * time.Millisecond)})
	if delayed == nil || m.results.YOffset() != 5 || m.preview.text != good.text || !strings.Contains(m.View().Content, "previous preview") {
		t.Fatal("editing should retain the last useful result and scroll offset")
	}
	expired := delayed()
	m.Update(expired)
	if m.holding || m.preview.text != "null" {
		t.Fatal("the real result must appear when typing stops")
	}
	m.Update(previewMsg{err: errors.New("incomplete")})
	if m.preview.text != good.text || m.preview.err == nil {
		t.Fatal("an incomplete query should restore the useful preview with a diagnostic")
	}
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	m.Update(expired)
	if m.preview.text != good.text || !m.loading {
		t.Fatal("a timer from an older edit replaced the current preview")
	}
}

func TestEditorDataHighlighting(t *testing.T) {
	for _, tc := range []struct {
		format           codec.EncodingType
		line, key, value string
	}{
		{codec.JSON, `{"name":"a:#","values":[true, -2.5, null]}`, `"name"`, `"a:#"`},
		{codec.YAML, `  - {name: app, values: [true, -2.5, null]} # keep`, "name", "app"},
	} {
		cfg := testConfig(".", nil)
		cfg.SourceFormat, cfg.SourceText = tc.format, tc.line
		cfg.Monochrome = false
		m := newModel(t.Context(), cfg)
		m.Update(tea.WindowSizeMsg{Width: 150, Height: 18})
		m.Update(previewMsg{text: tc.line, format: tc.format})
		for _, rendered := range []string{m.source.View(), m.results.View()} {
			if strings.TrimRight(ansi.Strip(rendered), " \n") != tc.line {
				t.Fatalf("highlighting changed content: %q", rendered)
			}
			for _, token := range []string{sourceStyle.Render(tc.key), resultStyle.Render(tc.value), accent.Render("true"), warning.Render("-2.5"), nullStyle.Render("null")} {
				if !strings.Contains(rendered, token) {
					t.Errorf("%s: missing %q in %q", tc.format, token, rendered)
				}
			}
		}
	}
}

func TestEditorHighlightLongSource(t *testing.T) {
	const url = "https://example.org:443/path#section"
	if s := highlightData("path: " + url + " # link"); !strings.Contains(s, resultStyle.Render(url)) || !strings.Contains(s, muted.Italic(true).Render("# link")) {
		t.Fatalf("YAML URL confused with a comment: %q", s)
	}
	cfg := testConfig(".", nil)
	cfg.Monochrome = false
	cfg.SourceText = `{"items":[` + strings.Repeat("true,", previewBytes) + "false]}"
	m := newModel(t.Context(), cfg)
	m.source.ScrollRight(8)
	if s := m.source.View(); !strings.Contains(s, accent.Render("true")) || !strings.HasPrefix(ansi.Strip(s), cfg.SourceText[8:8+m.source.Width()]) {
		t.Fatalf("lost horizontal position in minified JSON: %q", s)
	}
}

func TestEditorStaleUpdates(t *testing.T) {
	m := newModel(t.Context(), testConfig(".", map[string]any{"a": 1}))
	m.Update(m.Init()())
	good := m.preview.text
	_, tab := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	completion := tab()
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	m.Update(completion)
	m.Update(previewMsg{id: m.revision - 1, text: "old"})
	if len(m.menu.items) > 0 || m.preview.text != good || m.editor.Value() != ".a" {
		t.Fatal("stale completion or preview applied")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m.Update(previewMsg{id: m.revision, err: errors.New("invalid query")})
	if !strings.Contains(m.View().Content, "invalid query") || m.preview.text != good {
		t.Fatal("must keep previous output and show diagnostic")
	}
}

func TestEditorKeysAndLayout(t *testing.T) {
	m := newModel(t.Context(), testConfig(".\n| .", nil))
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.editor.Line() != 0 || m.revision != 0 {
		t.Fatal("movement must edit without evaluation")
	}
	m.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	for _, size := range []tea.WindowSizeMsg{{Width: 100, Height: 24}, {Width: 40, Height: 12}, {Width: 8, Height: 4}} {
		m.Update(size)
		view := m.View().Content
		if strings.Contains(view, "\x1b") || strings.Count(view, "\n")+1 > size.Height {
			t.Fatalf("bad monochrome layout: %q", view)
		}
		for line := range strings.SplitSeq(view, "\n") {
			if ansi.StringWidth(line) > size.Width {
				t.Fatalf("line too wide: %q", line)
			}
		}
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.execute || len(m.menu.items) != 0 {
		t.Fatal("Esc should dismiss the menu")
	}
	m.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	for i, item := range m.menu.items {
		if item.text == "yaml" {
			m.menu.index = i
		}
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.config.Format != codec.YAML || m.editor.Value() != ".\n| ." {
		t.Fatal("format selection changed the query or did not stick")
	}
	m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if !m.execute {
		t.Fatal("Ctrl+C should run a valid query")
	}
}

func TestBinaryPreviewValidatesOutput(t *testing.T) {
	config := testConfig("1", nil)
	config.Format = codec.PARQUET
	if got := preview(t.Context(), config); got.err == nil || !strings.Contains(got.err.Error(), "parquet") || got.status != "" {
		t.Fatalf("expected a Parquet encoding error, got %+v", got)
	}
	config.Query = `[{"id":1}]`
	if got := preview(t.Context(), config); got.err != nil || got.format != codec.JSON || got.text != config.Query {
		t.Fatalf("expected a JSON preview of valid Parquet output, got %+v", got)
	}
}

func TestEditorBinaryOutputAndHighlighting(t *testing.T) {
	config := testConfig(".name | length", map[string]any{"name": "猫"})
	config.Format = codec.CBOR
	config.Monochrome = false
	m := newModel(t.Context(), config)
	m.Update(m.Init()())
	view := m.View()
	if !view.AltScreen || view.Cursor == nil || !strings.Contains(view.Content, "CBOR (JSON preview)") || m.preview.text != "1" {
		t.Fatalf("unexpected binary preview: %q", view.Content)
	}
	if styled := m.highlight(config.Query); styled == config.Query || ansi.Strip(styled) != config.Query {
		t.Fatalf("unexpected highlighting: %q", styled)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if !m.execute || m.config.Format != codec.CBOR {
		t.Fatal("JSON preview changed the final binary format")
	}
}
