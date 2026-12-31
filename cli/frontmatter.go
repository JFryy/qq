package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/JFryy/qq/codec"
	"github.com/JFryy/qq/codec/keyorder"
	"github.com/itchyny/gojq"
)

// frontMatter is a document split around its YAML (---) or TOML (+++)
// front matter. open and tail are kept verbatim so the body and delimiters
// survive process mode byte for byte.
type frontMatter struct {
	format codec.EncodingType
	raw    []byte
	open   []byte
	tail   []byte
}

// splitFrontMatter finds front matter at the very start of b. It returns an
// error when b does not open with a delimiter or the block is unterminated.
func splitFrontMatter(b []byte) (frontMatter, error) {
	delim := []byte("---")
	format := codec.YAML
	if bytes.HasPrefix(b, []byte("+++")) {
		delim = []byte("+++")
		format = codec.TOML
	} else if !bytes.HasPrefix(b, []byte("---")) {
		return frontMatter{}, fmt.Errorf("no front matter found at start of document")
	}
	openEnd := bytes.IndexByte(b, '\n')
	if openEnd < 0 {
		return frontMatter{}, fmt.Errorf("no front matter closing delimiter found")
	}
	if !bytes.Equal(bytes.TrimRight(b[:openEnd], "\r"), delim) {
		return frontMatter{}, fmt.Errorf("no front matter found at start of document")
	}
	contentStart := openEnd + 1
	for pos := contentStart; pos <= len(b); {
		nl := bytes.IndexByte(b[pos:], '\n')
		lineEnd := len(b)
		next := len(b)
		if nl >= 0 {
			lineEnd = pos + nl
			next = lineEnd + 1
		}
		if bytes.Equal(bytes.TrimRight(b[pos:lineEnd], "\r"), delim) {
			return frontMatter{
				format: format,
				raw:    b[contentStart:pos],
				open:   b[:contentStart],
				tail:   b[pos:],
			}, nil
		}
		pos = next
	}
	return frontMatter{}, fmt.Errorf("no front matter closing delimiter found")
}

// compose reassembles the document with a re-encoded front matter block.
func (f frontMatter) compose(encoded []byte) []byte {
	if len(encoded) > 0 && encoded[len(encoded)-1] != '\n' {
		encoded = append(encoded, '\n')
	}
	out := make([]byte, 0, len(f.open)+len(encoded)+len(f.tail))
	out = append(out, f.open...)
	out = append(out, encoded...)
	out = append(out, f.tail...)
	return out
}

// decodeFrontMatter parses the YAML or TOML block into a value.
func decodeFrontMatter(f frontMatter) (any, error) {
	var data any
	if err := codec.Unmarshal(f.raw, f.format, &data); err != nil {
		return nil, err
	}
	return data, nil
}

// runFrontMatter implements --front-matter=extract and =process over the
// named files, or stdin when no files are given.
func runFrontMatter(code *gojq.Code, env *queryEnv, files []string, opts options, outputCodec codec.EncodingType, indent int) int {
	if opts.inPlace && len(files) == 0 {
		fmt.Println("Error: --in-place needs at least one input file")
		return 1
	}
	if opts.inPlace && opts.frontMatter != "process" {
		fmt.Println("Error: --in-place can only be used with --front-matter=process")
		return 1
	}
	sources := make([]source, len(files))
	for i, f := range files {
		sources[i] = source{path: f}
	}
	if len(sources) == 0 {
		sources = []source{{}}
	}
	p := &printer{
		w:          os.Stdout,
		format:     outputCodec,
		raw:        opts.rawOutput,
		monochrome: opts.monochrome,
		compact:    opts.compact,
		indent:     indent,
	}
	for _, s := range sources {
		b, err := s.read()
		if err != nil {
			fmt.Println(err)
			return 1
		}
		fm, err := splitFrontMatter(b)
		if err != nil {
			fmt.Println(s.wrap(err))
			return 1
		}
		if opts.preserveKeyOrder {
			keyorder.Enable()
		}
		data, err := decodeFrontMatter(fm)
		keyorder.StopRecording()
		if err != nil {
			fmt.Println(s.wrap(err))
			return 1
		}
		env.filename = s.name()
		if opts.frontMatter == "extract" {
			if err := executeQuery(code, data, env.values, p.print); err != nil {
				fmt.Println(s.wrap(err))
				return 1
			}
			continue
		}
		var results []any
		if err := executeQuery(code, data, env.values, func(v any) error {
			results = append(results, v)
			return nil
		}); err != nil {
			fmt.Println(s.wrap(err))
			return 1
		}
		if len(results) != 1 {
			fmt.Printf("%s: --front-matter=process needs exactly one result, got %d\n", s.path, len(results))
			return 1
		}
		encoded, err := encodeResult(results[0], fm.format, opts.compact, indent)
		if err != nil {
			fmt.Println(s.wrap(err))
			return 1
		}
		out := fm.compose(encoded)
		if !opts.inPlace {
			if _, err := io.Copy(os.Stdout, bytes.NewReader(out)); err != nil {
				fmt.Println(err)
				return 1
			}
			continue
		}
		target, err := filepath.EvalSymlinks(s.path)
		if err != nil {
			fmt.Println(err)
			return 1
		}
		info, err := os.Stat(target)
		if err != nil {
			fmt.Println(err)
			return 1
		}
		if !info.Mode().IsRegular() {
			fmt.Printf("%s: --in-place needs a regular file\n", s.path)
			return 1
		}
		if err := writeFileAtomic(target, info.Mode().Perm(), out); err != nil {
			fmt.Println(err)
			return 1
		}
	}
	if opts.exitStatus && opts.frontMatter == "extract" {
		return p.exitCode()
	}
	return 0
}
