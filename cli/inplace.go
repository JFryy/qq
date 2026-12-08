package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/JFryy/qq/codec"
	"github.com/JFryy/qq/codec/keyorder"
	"github.com/goccy/go-json"
	"github.com/itchyny/gojq"
)

// inPlaceFormats are the formats whose encoder writes the same format back.
// Others are read-only, lose data when decoded (INI keys outside sections,
// CSV and TSV type coercion, XML namespaces, JSONC comments) or can change
// meaning when re-encoded (HCL lists of objects become blocks).
var inPlaceFormats = map[codec.EncodingType]bool{
	codec.JSON:       true,
	codec.JSONL:      true,
	codec.YAML:       true,
	codec.TOML:       true,
	codec.ENV:        true,
	codec.PROPERTIES: true,
	codec.GRON:       true,
}

// editInPlace runs code on each source and replaces the file with the single
// result, encoded in the file's own format. Every file is processed before any
// is written, so a failing query leaves all files unchanged.
func editInPlace(code *gojq.Code, env *queryEnv, sources []source, opts options, indent int) error {
	type edit struct {
		target string
		mode   os.FileMode
		data   []byte
	}
	var edits []edit
	type seenFile struct {
		path string
		info os.FileInfo
	}
	var seen []seenFile
	for _, s := range sources {
		if !inPlaceFormats[s.format] {
			return fmt.Errorf("%s: --in-place does not support %s files", s.path, s.format)
		}
		target, err := filepath.EvalSymlinks(s.path)
		if err != nil {
			return err
		}
		info, err := os.Stat(target)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s: --in-place needs a regular file", s.path)
		}
		for _, prev := range seen {
			if os.SameFile(prev.info, info) {
				return fmt.Errorf("%s and %s are the same file", prev.path, s.path)
			}
		}
		seen = append(seen, seenFile{s.path, info})

		if opts.outputSet {
			out, err := codec.GetEncodingType(opts.outputType)
			if err != nil {
				return err
			}
			if out != s.format {
				return fmt.Errorf("%s: --in-place writes files in their own format (%s), not %s", s.path, s.format, out)
			}
		}
		input, err := os.ReadFile(target)
		if err != nil {
			return err
		}
		if opts.preserveKeyOrder {
			keyorder.Enable()
		}
		var data any
		err = codec.Unmarshal(input, s.format, &data)
		keyorder.StopRecording()
		if err != nil {
			return fmt.Errorf("%s: %w", s.path, err)
		}

		env.filename = s.path
		var results []any
		if err := executeQuery(code, data, env.values, func(v any) error {
			results = append(results, v)
			return nil
		}); err != nil {
			return fmt.Errorf("%s: %w", s.path, err)
		}
		if len(results) != 1 {
			return fmt.Errorf("%s: --in-place needs exactly one result per file, got %d", s.path, len(results))
		}

		b, err := encodeResult(results[0], s.format, opts.compact, indent)
		if err != nil {
			return fmt.Errorf("%s: %w", s.path, err)
		}
		if !codec.IsBinaryFormat(s.format) && !bytes.HasSuffix(b, []byte("\n")) {
			b = append(b, '\n')
		}
		if err := checkRoundTrip(b, s.format, results[0]); err != nil {
			return fmt.Errorf("%s: %w; file left unchanged", s.path, err)
		}
		edits = append(edits, edit{target, info.Mode().Perm(), b})
	}

	for _, e := range edits {
		if err := writeFileAtomic(e.target, e.mode, e.data); err != nil {
			return err
		}
	}
	return nil
}

// checkRoundTrip returns an error unless b, the encoding of v, decodes back to
// the same value. It guards against encoders that cannot represent v exactly.
func checkRoundTrip(b []byte, format codec.EncodingType, v any) error {
	var back any
	if err := codec.Unmarshal(b, format, &back); err != nil {
		return fmt.Errorf("the %s output would not read back: %w", format, err)
	}
	want, err := json.Marshal(v)
	if err != nil {
		return err
	}
	got, err := json.Marshal(back)
	if err != nil {
		return err
	}
	if !bytes.Equal(want, got) {
		return fmt.Errorf("%s cannot represent the result exactly", format)
	}
	return nil
}

// writeFileAtomic replaces the regular file target with data and sets mode on
// it. It writes a temporary file in the same directory and renames it over
// the original.
func writeFileAtomic(target string, mode os.FileMode, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".qq-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}
