package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func captureRun(t *testing.T, args []string, opts options) (int, string) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	code := run(args, opts)
	_ = w.Close()
	os.Stdout = old
	out, _ := io.ReadAll(r)
	_ = r.Close()
	return code, string(out)
}

func TestFrontMatterExtractSamples(t *testing.T) {
	yamlPath := filepath.Join("testdata", "frontmatter", "sample-yaml.md")
	tomlPath := filepath.Join("testdata", "frontmatter", "sample-toml.md")
	tests := []struct {
		path string
		want string
	}{
		{yamlPath, "Hello\n"},
		{tomlPath, "Hello\n"},
	}
	for _, tt := range tests {
		code, out := captureRun(t, []string{".title", tt.path}, options{outputType: "json", frontMatter: "extract", rawOutput: true, monochrome: true, indent: 2})
		if code != 0 || out != tt.want {
			t.Errorf("extract %s = (%d, %q), want (0, %q)", tt.path, code, out, tt.want)
		}
	}
}

func TestFrontMatterProcessPreservesBody(t *testing.T) {
	for _, name := range []string{"sample-yaml.md", "sample-toml.md"} {
		src := filepath.Join("testdata", "frontmatter", name)
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		tmp := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(tmp, b, 0o644); err != nil {
			t.Fatal(err)
		}
		code, out := captureRun(t, []string{".draft = false", tmp}, options{outputType: "json", frontMatter: "process", monochrome: true, indent: 2})
		if code != 0 {
			t.Fatalf("process %s failed: %s", name, out)
		}
		body := "# Hello\n\nBody stays: spaced   exactly.\n"
		if !strings.HasSuffix(out, "\n"+body) || strings.Contains(out, "draft: true") || strings.Contains(out, "draft = true") {
			t.Errorf("process %s output wrong:\n%s", name, out)
		}
		if !strings.Contains(out, "draft: false") && !strings.Contains(out, "draft = false") {
			t.Errorf("process %s did not update draft:\n%s", name, out)
		}

		code, _ = captureRun(t, []string{".title = \"World\"", tmp}, options{outputType: "json", frontMatter: "process", inPlace: true, monochrome: true, indent: 2})
		if code != 0 {
			t.Fatal("in-place process failed")
		}
		got, err := os.ReadFile(tmp)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(string(got), "\n"+body) || !strings.Contains(string(got), "World") {
			t.Errorf("in-place result wrong:\n%s", got)
		}
	}
}

func TestFrontMatterErrors(t *testing.T) {
	noFM := filepath.Join(t.TempDir(), "plain.md")
	if err := os.WriteFile(noFM, []byte("# just markdown\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	unterminated := filepath.Join(t.TempDir(), "open.md")
	if err := os.WriteFile(unterminated, []byte("---\ntitle: x\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{".", noFM}, {".", unterminated}} {
		code, out := captureRun(t, args, options{outputType: "json", frontMatter: "extract", monochrome: true, indent: 2})
		if code == 0 || !strings.Contains(out, "front matter") {
			t.Errorf("expected front matter error for %v, got (%d, %q)", args, code, out)
		}
	}
	if code, _ := captureRun(t, []string{".", noFM}, options{outputType: "json", frontMatter: "bogus"}); code == 0 {
		t.Error("expected invalid --front-matter value to fail")
	}
	code, out := captureRun(t, []string{".", noFM}, options{outputType: "json", frontMatter: "extract", inPlace: true})
	if code == 0 || !strings.Contains(out, "process") {
		t.Errorf("expected extract+in-place error, got (%d, %q)", code, out)
	}
}
