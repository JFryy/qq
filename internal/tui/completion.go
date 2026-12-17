package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/JFryy/qq/codec"
	"github.com/itchyny/gojq"
)

type suggestion struct {
	text, detail    string
	signature, docs string
	call            bool
}

type menu struct {
	items      []suggestion
	index      int
	formats    bool
	help       string
	notice     string
	start, end int // byte offsets of the token, including any suffix after the cursor
}

func formatMenu(current codec.EncodingType) menu {
	list := menu{formats: true}
	for format := range codec.Codecs {
		if !codec.IsBinaryFormat(format) || format == current {
			list.items = append(list.items, suggestion{text: format.String(), detail: "output"})
		}
	}
	sortItems(list.items)
	for i, item := range list.items {
		if item.text == current.String() {
			list.index = i
		}
	}
	return list
}

func sortItems(items []suggestion) {
	slices.SortFunc(items, func(a, b suggestion) int { return strings.Compare(a.text, b.text) })
}

type completionMsg struct {
	id   int
	menu menu
	err  error
}

func (m *model) dismiss() {
	if m.cancelCompletion != nil {
		m.cancelCompletion()
		m.cancelCompletion = nil
	}
	m.completionID++
	m.menu = menu{}
	m.hint = ""
}

func (m *model) complete() tea.Cmd {
	return m.lookup(false)
}

func (m *model) lookup(help bool) tea.Cmd {
	m.dismiss()
	ctx, cancel := context.WithTimeout(m.ctx, 250*time.Millisecond)
	m.cancelCompletion = cancel
	id, config, pos := m.completionID, m.config, m.position()
	config.Query = m.editor.Value()
	return func() tea.Msg {
		defer cancel()
		if help {
			docs, err := hover(ctx, config, pos)
			return completionMsg{id, menu{help: docs}, err}
		}
		list, err := completions(ctx, config, pos)
		return completionMsg{id, list, err}
	}
}

// Narrow an open menu in place instead of reevaluating the pipeline per letter.
func (m *model) refreshMenu(before, after string) tea.Cmd {
	if m.menu.formats || len(m.menu.items) == 0 && m.cancelCompletion == nil {
		m.dismiss()
		return nil
	}
	pos := m.position()
	if len(after) < len(before) || m.cancelCompletion != nil {
		return m.complete()
	}
	if pos <= m.menu.start || !wordChar(after[pos-1]) || len(after) != len(before)+1 ||
		before != after[:pos-1]+after[pos:] {
		m.dismiss()
		return nil
	}
	prefix := after[m.menu.start:pos]
	// A blank pipeline stage has no LSP token until the first letter arrives.
	if m.config.server != nil && len(strings.TrimPrefix(prefix, "$")) == 1 &&
		(m.menu.start == 0 || after[m.menu.start-1] != '.') {
		return m.complete()
	}
	m.menu.end++
	m.menu.index = 0
	m.menu.items = slices.DeleteFunc(m.menu.items, func(item suggestion) bool {
		return !strings.HasPrefix(strings.TrimPrefix(item.text, `"`), prefix)
	})
	if len(m.menu.items) == 0 {
		m.hint = "No matches"
	}
	return nil
}

func (m *model) accept() error {
	item := m.menu.items[m.menu.index]
	if m.menu.formats {
		format, err := codec.GetEncodingType(item.text)
		if err != nil {
			return err
		}
		m.config.Format = format
		return nil
	}
	query := m.editor.Value()
	prefix := query[:m.menu.start]
	if item.text == "[]" {
		parent := strings.TrimSpace(strings.TrimSuffix(prefix, "."))
		// Keep the identity in .[] and map(.[]), but drop the separator in .items[].
		if parent != "" && !strings.HasSuffix(parent, "|") && !strings.HasSuffix(parent, "(") {
			prefix = strings.TrimSuffix(prefix, ".")
		}
	}
	prefix += item.text
	suffix := query[m.menu.end:]
	if item.call {
		prefix += "("
		if strings.HasPrefix(suffix, "(") {
			suffix = suffix[1:]
		} else {
			suffix = ")" + suffix
		}
	}
	row := m.editor.Line()
	m.editor.SetValue(prefix + suffix)
	for m.editor.Line() > row {
		m.editor.CursorUp()
	}
	m.editor.SetCursorColumn(utf8.RuneCountInString(prefix[strings.LastIndexByte(prefix, '\n')+1:]))
	return nil
}

var identifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func wordChar(c byte) bool {
	return c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
}

func completions(ctx context.Context, config Config, pos int) (menu, error) {
	q := config.Query
	list := menu{start: pos, end: pos}
	for list.start > 0 && wordChar(q[list.start-1]) {
		list.start--
	}
	for list.end < len(q) && wordChar(q[list.end]) {
		list.end++
	}
	prefix := q[list.start:pos]
	before := q[:list.start]
	if strings.HasSuffix(before, ".") {
		fields, err := fieldSuggestions(ctx, config, fieldParent(before), prefix)
		list.items = fields
		sortItems(list.items)
		return list, err
	}
	// Collect native matches first so a slow or unavailable server can't remove them.
	if strings.HasSuffix(before, "$") {
		list.start--
		for _, name := range config.Variables {
			if strings.HasPrefix(name, "$"+prefix) {
				list.items = append(list.items, suggestion{text: name, detail: "variable"})
			}
		}
	} else {
		iter, err := config.Run(ctx, "builtins")
		if err != nil {
			return menu{}, err
		}
		value, ok := iter.Next()
		if !ok {
			return menu{}, fmt.Errorf("gojq returned no built-ins")
		}
		if err, ok := value.(error); ok {
			return menu{}, err
		}
		for _, builtin := range value.([]any) {
			name, arity, _ := strings.Cut(builtin.(string), "/")
			if strings.HasPrefix(name, prefix) {
				list.items = append(list.items, suggestion{text: name, detail: "function /" + arity, call: arity != "0"})
			}
		}
	}
	if config.server != nil && prefix != "" {
		// Drop the suffix of a partially replaced identifier. On invalid syntax
		// jq-lsp retains its previous parse tree, so only send the token then.
		fragment := q[list.start:pos]
		query := q[:pos] + q[list.end:]
		if _, err := gojq.Parse(query); err != nil {
			query = fragment
			pos = len(query)
		}
		var matches []lspItem
		if err := config.server.lookup(ctx, "completion", query, pos, &matches); err != nil {
			list.notice = "Using native completion: " + err.Error()
		} else {
			list.merge(matches, fragment)
		}
	}
	sortItems(list.items)
	return list, nil
}

func (list *menu) merge(matches []lspItem, prefix string) {
	names := make(map[string]bool)
	var items []suggestion
	for _, match := range matches {
		name, _, _ := strings.Cut(match.Label, "(")
		if name == "" || !strings.HasPrefix(name, prefix) {
			continue
		}
		names[name] = true
		detail := "function"
		if strings.HasPrefix(name, "$") {
			detail = "variable"
		}
		items = append(items, suggestion{
			text: name, detail: detail, signature: match.Label, docs: match.Documentation.Value,
			call: strings.HasSuffix(match.InsertText, "($0)"),
		})
	}
	for _, item := range list.items {
		if !names[item.text] {
			items = append(items, item)
		}
	}
	list.items = items
}

func hover(ctx context.Context, config Config, pos int) (string, error) {
	if config.server == nil {
		return "", fmt.Errorf("jq-lsp unavailable")
	}
	query := config.Query
	if pos > 0 && query[pos-1] == '(' {
		pos--
	}
	if _, err := gojq.Parse(query); err != nil {
		start := pos
		for start > 0 && wordChar(query[start-1]) {
			start--
		}
		name := query[start:pos]
		if name == "" {
			return "", nil
		}
		var items []lspItem
		if err := config.server.lookup(ctx, "completion", name, len(name), &items); err != nil {
			return "", err
		}
		for _, item := range items {
			if fn, _, _ := strings.Cut(item.Label, "("); fn == name {
				return item.Documentation.Value, nil
			}
		}
		return "", nil
	}
	var result struct{ Contents string }
	err := config.server.lookup(ctx, "hover", query, pos, &result)
	return result.Contents, err
}

var argumentPath = regexp.MustCompile(`(^|\|)\s*(select|map|sort_by|group_by|unique_by|min_by|max_by)\s*\(\s*(\.[.\w\[\]]*)?$`)

// select receives the current input; collection filters receive each element.
func fieldParent(before string) string {
	parent := strings.TrimSpace(strings.TrimSuffix(before, "."))
	if loc := argumentPath.FindStringSubmatchIndex(parent); loc != nil {
		base := parent[:loc[3]]
		if parent[loc[4]:loc[5]] != "select" {
			base += ".[] | "
		}
		if loc[6] >= 0 {
			base += parent[loc[6]:loc[7]]
		}
		parent = strings.TrimSpace(base)
	}
	if parent == "" || strings.HasSuffix(parent, "|") {
		parent += "."
	}
	return parent
}

// Evaluate the parent filter, not the unfinished token or any following stages.
func fieldSuggestions(ctx context.Context, config Config, parent, prefix string) ([]suggestion, error) {
	iter, err := config.Run(ctx, parent)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	array := false
	var items []suggestion
	for range previewResults {
		value, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := value.(error); ok {
			return nil, err
		}
		if _, ok := value.([]any); ok && prefix == "" && !array {
			items = append(items, suggestion{text: "[]", detail: "iterate"})
			array = true
		}
		fields, _ := value.(map[string]any)
		for key, v := range fields {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if seen[key] || !strings.HasPrefix(key, prefix) {
				continue
			}
			seen[key] = true
			name := key
			if !identifier.MatchString(key) {
				quoted, err := json.Marshal(key)
				if err != nil {
					return nil, fmt.Errorf("quote field: %w", err)
				}
				name = string(quoted)
			}
			items = append(items, suggestion{text: name, detail: valueType(v)})
		}
	}
	return items, nil
}

func valueType(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	default:
		return "number"
	}
}
