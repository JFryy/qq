package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/JFryy/qq/codec"
)

func TestNormalizeArgs(t *testing.T) {
	tests := []struct {
		in   []string
		want []string
	}{
		{[]string{"--arg", "env", "prod", "."}, []string{"--arg=env=prod", "."}},
		{[]string{"--argjson", "n", "-1", "-n"}, []string{"--argjson=n=-1", "-n"}},
		{[]string{"--arg=a=b", "."}, []string{"--arg=a=b", "."}},
		{[]string{"--arg", "x"}, []string{"--arg", "x"}},
		{[]string{".", "--", "--arg", "a", "b"}, []string{".", "--", "--arg", "a", "b"}},
	}
	for _, tt := range tests {
		if got := NormalizeArgs(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("NormalizeArgs(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestQueryEnvVariables(t *testing.T) {
	env, err := newQueryEnv([]namedArg{
		{name: "env", value: "prod"},
		{name: "env", value: "3", json: true},
		{name: "s", value: "1"},
		{name: "n", value: "3", json: true},
		{name: "o", value: `{"a":[1]}`, json: true},
		{name: "ARGS", value: "x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	code, err := env.compile(`[$env, $s, $n, $o, $ARGS.named.env, $ARGS.named.ARGS, $ARGS.positional]`)
	if err != nil {
		t.Fatal(err)
	}
	var got any
	if err := executeQuery(code, nil, env.values, func(v any) error { got = v; return nil }); err != nil {
		t.Fatal(err)
	}
	// The first definition of a name wins and $ARGS stays the built-in object,
	// as in jq.
	want := []any{"prod", "1", 3, map[string]any{"a": []any{1}}, "prod", "x", []any{}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestQueryEnvErrors(t *testing.T) {
	for _, tt := range []struct {
		arg  namedArg
		want string
	}{
		{namedArg{name: "1x", value: "a"}, `--arg: invalid variable name "1x"`},
		{namedArg{name: "x", value: "{", json: true}, "--argjson x: invalid JSON value"},
	} {
		_, err := newQueryEnv([]namedArg{tt.arg})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("newQueryEnv(%+v) error = %v, want %q", tt.arg, err, tt.want)
		}
	}

	var list []namedArg
	if err := (namedArgsValue{list: &list}).Set("novalue"); err == nil {
		t.Error("expected an error for a flag value without a name")
	}
}

func TestEnvInExpressions(t *testing.T) {
	t.Setenv("QQ_TEST_VAR", "hello")
	env, _ := newQueryEnv(nil)
	code, err := env.compile(`[env.QQ_TEST_VAR, $ENV.QQ_TEST_VAR]`)
	if err != nil {
		t.Fatal(err)
	}
	var got any
	if err := executeQuery(code, nil, env.values, func(v any) error { got = v; return nil }); err != nil {
		t.Fatal(err)
	}
	if want := []any{"hello", "hello"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestSplitArgs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.json")
	prog := filepath.Join(dir, "prog.jq")
	if err := os.WriteFile(file, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prog, []byte(`.a`), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		args      []string
		opts      options
		wantExpr  string
		wantFiles []string
	}{
		{"none", nil, options{}, ".", nil},
		{"file only", []string{file}, options{}, ".", []string{file}},
		{"expression only", []string{".a"}, options{}, ".a", []string{}},
		{"several files", []string{".a", file, file}, options{}, ".a", []string{file, file}},
		{"null input keeps expression", []string{file}, options{nullInput: true}, file, []string{}},
		{"from file", []string{file, file}, options{fromFile: prog}, ".a", []string{file, file}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expr, files, err := splitArgs(tt.args, tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			if expr != tt.wantExpr || len(files) != len(tt.wantFiles) {
				t.Errorf("got (%q, %q), want (%q, %q)", expr, files, tt.wantExpr, tt.wantFiles)
			}
		})
	}
}

func TestValidateOptions(t *testing.T) {
	for _, tt := range []struct {
		opts options
		want string
	}{
		{options{inPlace: true, stream: true}, "--in-place and --stream"},
		{options{inPlace: true, rawOutput: true}, "--in-place and --raw-output"},
		{options{nullInput: true, slurp: true}, "--null-input and --slurp"},
		{options{indent: 8}, "--indent must be between 0 and 7"},
	} {
		err := validateOptions(tt.opts)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("validateOptions(%+v) = %v, want %q", tt.opts, err, tt.want)
		}
	}
	if err := validateOptions(options{indent: 2}); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestDecodeInputsMultipleFiles(t *testing.T) {
	dir := t.TempDir()
	yamlFile := filepath.Join(dir, "base.yaml")
	tomlFile := filepath.Join(dir, "prod.toml")
	if err := os.WriteFile(yamlFile, []byte("a: 1\nb: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tomlFile, []byte("b = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sources, err := inputSources([]string{yamlFile, tomlFile}, options{inputType: "json"})
	if err != nil {
		t.Fatal(err)
	}
	if sources[0].format != codec.YAML || sources[1].format != codec.TOML || sources[1].name() != tomlFile {
		t.Fatalf("unexpected sources: %#v", sources)
	}
	if v, err := decodeSource(sources[1], false); err != nil || !reflect.DeepEqual(v, map[string]any{"b": 2}) {
		t.Fatalf("decodeSource = %#v, %v", v, err)
	}

	slurped, err := slurpSources(sources, false)
	if err != nil {
		t.Fatal(err)
	}
	env, _ := newQueryEnv(nil)
	code, _ := env.compile(`.[0] * .[1]`)
	var got any
	if err := executeQuery(code, slurped, env.values, func(v any) error { got = v; return nil }); err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"a": 1, "b": 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("merged = %#v, want %#v", got, want)
	}
}

func TestDecodeInputsNamesFailingFile(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(bad, []byte("x: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sources, _ := inputSources([]string{bad}, options{inputType: "json"})
	_, err := decodeSource(sources[0], false)
	if err == nil || !strings.HasPrefix(err.Error(), bad+":") {
		t.Errorf("error %v should start with the file name", err)
	}
}

func TestPrinterYAMLDocuments(t *testing.T) {
	var buf bytes.Buffer
	p := &printer{w: &buf, format: codec.YAML, monochrome: true, indent: -1}
	for _, v := range []any{map[string]any{"a": 1}, map[string]any{"b": 2}} {
		if err := p.print(v); err != nil {
			t.Fatal(err)
		}
	}
	if want := "a: 1\n---\nb: 2\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}

	buf.Reset()
	p = &printer{w: &buf, format: codec.YAML, raw: true, monochrome: true, indent: -1}
	for _, v := range []any{"x\n", "y", map[string]any{"a": 1}, "z"} {
		if err := p.print(v); err != nil {
			t.Fatal(err)
		}
	}
	// Raw strings keep their own trailing newline and are not separated from
	// each other; documents are separated from anything next to them.
	if want := "x\n\ny\n---\na: 1\n---\nz\n"; buf.String() != want {
		t.Errorf("raw mixed: got %q, want %q", buf.String(), want)
	}
}

func TestEncodeResultIndent(t *testing.T) {
	v := map[string]any{"a": []any{1}}
	for _, tt := range []struct {
		compact bool
		indent  int
		want    string
	}{
		{false, -1, "{\n  \"a\": [\n    1\n  ]\n}"},
		{false, 4, "{\n    \"a\": [\n        1\n    ]\n}"},
		{false, 0, `{"a":[1]}`},
		{true, -1, `{"a":[1]}`},
	} {
		b, err := encodeResult(v, codec.JSON, tt.compact, tt.indent)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != tt.want {
			t.Errorf("compact=%v indent=%d: got %q, want %q", tt.compact, tt.indent, b, tt.want)
		}
	}
}

func TestEditInPlace(t *testing.T) {
	dir := t.TempDir()
	yamlFile := filepath.Join(dir, "deploy.yaml")
	jsonFile := filepath.Join(dir, "package.json")
	if err := os.WriteFile(yamlFile, []byte("spec:\n  replicas: 1\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsonFile, []byte(`{"version":"1.0.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.yaml")
	if err := os.Symlink(yamlFile, link); err != nil {
		t.Fatal(err)
	}

	edit := func(expr string, opts options, files ...string) error {
		env, _ := newQueryEnv(nil)
		code, err := env.compile(expr)
		if err != nil {
			t.Fatal(err)
		}
		opts.inputType = "json"
		sources, err := inputSources(files, opts)
		if err != nil {
			t.Fatal(err)
		}
		return editInPlace(code, env, sources, opts, -1)
	}

	if err := edit(`.spec.replicas = 3`, options{}, link); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(yamlFile); string(got) != "spec:\n  replicas: 3\n" {
		t.Errorf("yaml = %q", got)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Error("symlink was replaced")
	}
	if info, _ := os.Stat(yamlFile); info.Mode().Perm() != 0o640 {
		t.Errorf("permissions = %v, want 0640", info.Mode().Perm())
	}

	if err := edit(`.version = "1.2.0"`, options{}, jsonFile); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(jsonFile); string(got) != "{\n  \"version\": \"1.2.0\"\n}\n" {
		t.Errorf("json = %q", got)
	}

	errorCases := []struct {
		expr string
		opts options
		want string
	}{
		{`., .`, options{}, "exactly one result per file, got 2"},
		{`empty`, options{}, "exactly one result per file, got 0"},
		{`.`, options{outputType: "yaml", outputSet: true}, "in their own format"},
		{`if input_filename == "` + jsonFile + `" then error("boom") else . end`, options{}, "boom"},
	}
	for _, tt := range errorCases {
		beforeYAML, _ := os.ReadFile(yamlFile)
		beforeJSON, _ := os.ReadFile(jsonFile)
		err := edit(tt.expr, tt.opts, yamlFile, jsonFile)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error = %v, want %q", tt.expr, err, tt.want)
		}
		afterYAML, _ := os.ReadFile(yamlFile)
		afterJSON, _ := os.ReadFile(jsonFile)
		if !bytes.Equal(beforeYAML, afterYAML) || !bytes.Equal(beforeJSON, afterJSON) {
			t.Errorf("%s: files changed after an error", tt.expr)
		}
	}

	hardLink := filepath.Join(dir, "hard.yaml")
	if err := os.Link(yamlFile, hardLink); err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	relative, _ := filepath.Rel(wd, yamlFile)
	for _, other := range []string{link, hardLink, relative} {
		if err := edit(`.`, options{}, yamlFile, other); err == nil || !strings.Contains(err.Error(), "are the same file") {
			t.Errorf("same file as %s: error = %v", other, err)
		}
	}
	if err := os.Remove(hardLink); err != nil {
		t.Fatal(err)
	}

	// TOML cannot hold an integer above int64; the file must not be rewritten.
	tomlFile := filepath.Join(dir, "big.toml")
	if err := os.WriteFile(tomlFile, []byte("x = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := edit(`.x = 9223372036854775808`, options{}, tomlFile); err == nil || !strings.Contains(err.Error(), "file left unchanged") {
		t.Errorf("lossy toml: error = %v", err)
	}
	if got, _ := os.ReadFile(tomlFile); string(got) != "x = 1\n" {
		t.Errorf("lossy toml changed the file: %q", got)
	}

	for name, content := range map[string]string{
		"notes.txt":    "a\nb\n",
		"settings.ini": "top=1\n[s]\nk=v\n",
		"data.csv":     "id\n007\n",
		"conf.jsonc":   "{\"a\": 1 // note\n}\n",
		"ns.xml":       "<r xmlns:x=\"u\"><x:a>1</x:a></r>\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := edit(`.`, options{}, path); err == nil || !strings.Contains(err.Error(), "--in-place does not support") {
			t.Errorf("%s: error = %v", name, err)
		}
		if got, _ := os.ReadFile(path); string(got) != content {
			t.Errorf("%s changed: %q", name, got)
		}
	}

	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".qq-") {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}

func TestCompletionScripts(t *testing.T) {
	cmd := CreateRootCmd()
	for _, shell := range completionShells {
		var buf bytes.Buffer
		if err := writeCompletion(cmd, shell, &buf); err != nil || buf.Len() == 0 {
			t.Errorf("%s: err=%v, %d bytes", shell, err, buf.Len())
		}
	}
	if err := writeCompletion(cmd, "tcsh", &bytes.Buffer{}); err == nil {
		t.Error("expected an error for an unsupported shell")
	}
}
