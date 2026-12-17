package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/JFryy/qq/codec"
)

func TestInteractiveInput(t *testing.T) {
	const original = "# preserve this comment\nname: 'qq'\n"
	file, err := os.CreateTemp(t.TempDir(), "stdin")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if _, err := file.WriteString(original); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	stdin := os.Stdin
	os.Stdin = file
	defer func() { os.Stdin = stdin }()
	value, text, err := interactiveInput(source{format: codec.YAML}, false)
	if err != nil || text != original || value.(map[string]any)["name"] != "qq" {
		t.Fatalf("stdin: %q, %#v, %v", text, value, err)
	}
	value, text, err = interactiveInput(source{path: "../tests/test.parquet", format: codec.PARQUET}, false)
	if err != nil || value == nil || !strings.HasPrefix(text, "Binary parquet input") {
		t.Fatalf("binary input: %q, %v", text, err)
	}
}

func TestInteractiveConfig(t *testing.T) {
	env, err := newQueryEnv([]namedArg{{name: "tag", value: "prod"}})
	if err != nil {
		t.Fatal(err)
	}
	src := source{path: "service.yaml", format: codec.YAML}
	env.filename = src.name()
	var stdout bytes.Buffer
	p := printer{w: &stdout, format: codec.JSON, indent: -1, monochrome: true}
	config := interactiveConfig("input_filename, $tag, .", src, 42, env, p)
	iter, err := config.Run(t.Context(), config.Query)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []any{src.path, "prod", 42} {
		if got, ok := iter.Next(); !ok || got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	for range 2 {
		var out bytes.Buffer
		emit := config.Printer(&out, codec.YAML)
		for _, value := range []any{1, nil} {
			if err := emit(value); err != nil {
				t.Fatal(err)
			}
		}
		if out.String() != "1\n---\nnull\n" || stdout.Len() != 0 || p.count != 0 {
			t.Fatalf("preview %q leaked printer state or stdout", out.String())
		}
	}
}

func TestInteractiveMixedRows(t *testing.T) {
	for _, format := range []codec.EncodingType{codec.CSV, codec.TSV, codec.PARQUET} {
		var out bytes.Buffer
		p := printer{w: &out, format: format, monochrome: true}
		err := p.printInteractive([]any{map[string]any{"a": 1}, nil})
		if err == nil || !strings.Contains(err.Error(), "row 2") || out.Len() != 0 {
			t.Fatalf("%s should reject mixed rows before printing: %q, %v", format, out.String(), err)
		}
	}
}
