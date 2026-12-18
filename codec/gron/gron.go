package gron

import (
	"bytes"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/goccy/go-json"
)

type Codec struct{}

func (c *Codec) Unmarshal(data []byte, v any) error {
	var root any
	seen := false

	for line := range strings.SplitSeq(string(data), "\n") {
		if len(strings.TrimSpace(line)) == 0 {
			continue
		}
		seen = true
		path, rest, err := parsePath(line)
		if err != nil {
			return fmt.Errorf("invalid gron line %q: %w", line, err)
		}
		value, err := parseValue(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), ";")))
		if err != nil {
			return fmt.Errorf("invalid gron line %q: %w", line, err)
		}
		if root, err = assign(root, path, value, "the root"); err != nil {
			return fmt.Errorf("invalid gron line %q: %w", line, err)
		}
	}

	vv := reflect.ValueOf(v)
	if vv.Kind() != reflect.Pointer || vv.IsNil() {
		return fmt.Errorf("provided value must be a non-nil pointer")
	}
	if !seen {
		root = map[string]any{}
	}
	if root == nil {
		vv.Elem().Set(reflect.Zero(vv.Elem().Type()))
		return nil
	}
	vv.Elem().Set(reflect.ValueOf(root))

	return nil
}

func (c *Codec) Marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	c.traverseJSON("", v, &buf)
	return buf.Bytes(), nil
}

func (c *Codec) traverseJSON(prefix string, v any, buf *bytes.Buffer) {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Map:
		if rv.Len() == 0 {
			fmt.Fprintf(buf, "%s = {};\n", prefix)
			return
		}
		keys := rv.MapKeys()
		sort.Slice(keys, func(i, j int) bool {
			return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j])
		})
		for _, key := range keys {
			strKey := fmt.Sprintf("%v", key)
			c.traverseJSON(addPrefix(prefix, strKey), rv.MapIndex(key).Interface(), buf)
		}
	case reflect.Slice:
		if rv.Len() == 0 {
			fmt.Fprintf(buf, "%s = [];\n", prefix)
			return
		}
		for i := 0; i < rv.Len(); i++ {
			c.traverseJSON(fmt.Sprintf("%s[%d]", prefix, i), rv.Index(i).Interface(), buf)
		}
	default:
		fmt.Fprintf(buf, "%s = %s;\n", prefix, formatJSONValue(v))
	}
}

func addPrefix(prefix, name string) string {
	if !isBareKey(name) {
		return prefix + "[" + strconv.Quote(name) + "]"
	}
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

// isBareKey reports whether a key can be written without quotes: it must not
// be empty, contain a character a path uses (a dot, a bracket, a quote or =),
// or contain spaces or other characters that would not read back as written.
func isBareKey(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if strings.ContainsRune(`.[]"=`, r) || unicode.IsSpace(r) || !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

func formatJSONValue(v any) string {
	switch val := v.(type) {
	case string:
		return fmt.Sprintf("%q", val)
	case bool:
		return strconv.FormatBool(val)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	default:
		if v == nil {
			return "null"
		}
		data, _ := json.Marshal(v)
		return string(data)
	}
}

// segment is one step of a path: an object key or an array index.
type segment struct {
	key     string
	index   int
	isIndex bool
}

// parsePath reads the path at the start of a line, up to the = that separates
// it from the value, and returns the path and the text after the =. A path is
// a run of bare keys joined by dots, [N] indexes and ["..."] quoted keys; the
// root has an empty path. Spaces around the path are ignored.
func parsePath(line string) ([]segment, string, error) {
	var path []segment
	i := skipSpaces(line, 0)
	if i < len(line) && line[i] == '.' && (i+1 >= len(line) || line[i+1] != ' ') {
		i++ // a jq-style leading dot, as in .a.b
		if j := skipSpaces(line, i); j < len(line) && line[j] == '=' {
			return nil, "", fmt.Errorf("empty key in path")
		}
		path = append(path, readBareKey(line, &i))
	}
	for {
		if j := skipSpaces(line, i); j < len(line) && line[j] == '=' {
			return path, line[j+1:], nil
		}
		if i >= len(line) {
			return nil, "", fmt.Errorf("missing \" = \"")
		}
		switch {
		case strings.HasPrefix(line[i:], `["`):
			end := closingQuote(line, i+1)
			if end < 0 || end+1 >= len(line) || line[end+1] != ']' {
				return nil, "", fmt.Errorf("unterminated quoted key")
			}
			key, err := unquote(line[i+1 : end+1])
			if err != nil {
				return nil, "", fmt.Errorf("invalid quoted key %s", line[i+1:end+1])
			}
			path = append(path, segment{key: key})
			i = end + 2
		case line[i] == '[':
			end := strings.IndexByte(line[i:], ']')
			if end < 0 {
				return nil, "", fmt.Errorf("unterminated array index")
			}
			index, err := strconv.Atoi(strings.TrimSpace(line[i+1 : i+end]))
			if err != nil || index < 0 {
				return nil, "", fmt.Errorf("invalid array index %q", line[i:i+end+1])
			}
			path = append(path, segment{index: index, isIndex: true})
			i += end + 1
		case line[i] == '.':
			// Older versions wrote an empty key as nothing between dots, as in a..b.
			i++
			path = append(path, readBareKey(line, &i))
		case len(path) == 0:
			path = append(path, readBareKey(line, &i))
		default:
			return nil, "", fmt.Errorf("unexpected %q in path", line[i])
		}
	}
}

// readBareKey reads a key written without quotes, which ends at a dot, a
// bracket, or the spaces before the =.
func readBareKey(line string, i *int) segment {
	start := *i
	for *i < len(line) && line[*i] != '.' && line[*i] != '[' {
		if line[*i] == ' ' || line[*i] == '\t' {
			if j := skipSpaces(line, *i); j < len(line) && line[j] == '=' {
				break
			}
		}
		*i++
	}
	return segment{key: line[start:*i]}
}

func skipSpaces(line string, i int) int {
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i
}

// closingQuote returns the index of the quote that ends the string opening at
// line[open], or -1.
func closingQuote(line string, open int) int {
	for i := open + 1; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return -1
}

// unquote reads a quoted key or value. qq writes them with Go's %q; gron
// writes JSON escapes, some of which (such as \/) Go doesn't accept.
func unquote(quoted string) (string, error) {
	if s, err := strconv.Unquote(quoted); err == nil {
		return s, nil
	}
	var s string
	if err := json.Unmarshal([]byte(quoted), &s); err != nil {
		return "", err
	}
	return s, nil
}

// parseValue reads the value of a line. A quoted value is always a string, so
// "007" stays "007"; a number, true, false, null, [] or {} is that literal.
// Anything else is kept as the text it is.
func parseValue(raw string) (any, error) {
	switch raw {
	case "[]":
		return []any{}, nil
	case "{}":
		return map[string]any{}, nil
	case "null":
		return nil, nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	if strings.HasPrefix(raw, `"`) {
		s, err := unquote(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid string %s", raw)
		}
		return s, nil
	}
	if i, err := strconv.Atoi(raw); err == nil {
		return i, nil
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil {
		return f, nil
	}
	return raw, nil
}

// assign sets value at path inside cur, creating objects and arrays on the
// way, and returns the updated cur. at names cur in errors.
func assign(cur any, path []segment, value any, at string) (any, error) {
	if len(path) == 0 {
		return value, nil
	}
	seg := path[0]
	if seg.isIndex {
		var arr []any
		switch c := cur.(type) {
		case nil:
		case []any:
			arr = c
		default:
			return nil, fmt.Errorf("%s is assigned both a value and array elements", at)
		}
		for len(arr) <= seg.index {
			arr = append(arr, nil)
		}
		v, err := assign(arr[seg.index], path[1:], value, fmt.Sprintf("[%d]", seg.index))
		if err != nil {
			return nil, err
		}
		arr[seg.index] = v
		return arr, nil
	}
	var m map[string]any
	switch c := cur.(type) {
	case nil:
		m = map[string]any{}
	case map[string]any:
		m = c
	default:
		return nil, fmt.Errorf("%s is assigned both a value and nested fields", at)
	}
	v, err := assign(m[seg.key], path[1:], value, strconv.Quote(seg.key))
	if err != nil {
		return nil, err
	}
	m[seg.key] = v
	return m, nil
}
