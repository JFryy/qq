package cli

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/JFryy/qq/codec"
	"github.com/goccy/go-json"
	"github.com/itchyny/gojq"
)

// printer writes query results to w in the output format. YAML results are
// separated into documents with "---".
type printer struct {
	w          io.Writer
	format     codec.EncodingType
	raw        bool
	monochrome bool
	compact    bool
	indent     int // JSON indentation; negative keeps the codec default
	count      int
	last       any
	// lastDoc reports whether the previous result was written as a document
	// rather than as a raw scalar.
	lastDoc bool
}

func (p *printer) print(v any) error {
	b, err := encodeResult(v, p.format, p.compact, p.indent)
	if err != nil {
		return fmt.Errorf("Error formatting result: %v", err)
	}
	doc := !(p.raw && isScalar(v))
	first := p.count == 0
	lastDoc := p.lastDoc
	p.count++
	p.last = v
	p.lastDoc = doc

	if codec.IsBinaryFormat(p.format) {
		_, err = p.w.Write(b)
		return err
	}
	if p.format == codec.YAML && !first && (doc || lastDoc) {
		if _, err := io.WriteString(p.w, "---\n"); err != nil {
			return err
		}
	}
	s, err := codec.PrettyFormat(string(b), p.format, p.raw, p.monochrome)
	if err != nil {
		return fmt.Errorf("Error formatting result: %v", err)
	}
	// Encoders may end documents with a newline; raw strings are kept as is.
	if _, isString := v.(string); !(p.raw && isString) {
		s = strings.TrimSuffix(s, "\n")
	}
	_, err = fmt.Fprintln(p.w, s)
	return err
}

// exitCode returns the --exit-status code for the results printed so far.
func (p *printer) exitCode() int {
	if p.count == 0 {
		return 4
	}
	if p.last == false || p.last == nil {
		return 1
	}
	return 0
}

func isScalar(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return false
	}
	return true
}

// encodeResult marshals v to format, applying --compact-output and --indent
// to JSON.
func encodeResult(v any, format codec.EncodingType, compact bool, indent int) ([]byte, error) {
	b, err := codec.Marshal(v, format)
	if err != nil || format != codec.JSON || (!compact && indent < 0) {
		return b, err
	}
	var buf bytes.Buffer
	if compact || indent == 0 {
		err = json.Compact(&buf, b)
	} else {
		err = json.Indent(&buf, b, "", strings.Repeat(" ", indent))
	}
	return buf.Bytes(), err
}

// executeQuery runs code on data and passes each result to emit.
func executeQuery(code *gojq.Code, data any, values []any, emit func(any) error) error {
	iter := code.Run(data, values...)
	for {
		v, ok := iter.Next()
		if !ok {
			return nil
		}
		if err, ok := v.(error); ok {
			return fmt.Errorf("Error executing jq expression: %v", err)
		}
		if err := emit(v); err != nil {
			return err
		}
	}
}
