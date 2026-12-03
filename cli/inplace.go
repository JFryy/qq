package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/JFryy/qq/codec"
	"github.com/itchyny/gojq"
)

// editInPlace runs code on each source and replaces the file with the single
// result, encoded in the file's own format. Every file is processed before any
// is written, so a failing query leaves all files unchanged.
func editInPlace(code *gojq.Code, env *queryEnv, sources []source, opts options, indent int) error {
	type edit struct {
		path string
		data []byte
	}
	var edits []edit
	for _, s := range sources {
		if opts.outputSet {
			out, err := codec.GetEncodingType(opts.outputType)
			if err != nil {
				return err
			}
			if out != s.format {
				return fmt.Errorf("%s: --in-place writes files in their own format (%s), not %s", s.path, s.format, out)
			}
		}
		input, err := os.ReadFile(s.path)
		if err != nil {
			return err
		}
		var data any
		if err := codec.Unmarshal(input, s.format, &data); err != nil {
			return fmt.Errorf("%s: %v", s.path, err)
		}

		env.filename = s.path
		var results []any
		if err := executeQuery(code, data, env.values, func(v any) error {
			results = append(results, v)
			return nil
		}); err != nil {
			return fmt.Errorf("%s: %v", s.path, err)
		}
		if len(results) != 1 {
			return fmt.Errorf("%s: --in-place needs exactly one result per file, got %d", s.path, len(results))
		}

		b, err := encodeResult(results[0], s.format, opts.compact, indent)
		if err != nil {
			return fmt.Errorf("%s: %v", s.path, err)
		}
		if !codec.IsBinaryFormat(s.format) && !bytes.HasSuffix(b, []byte("\n")) {
			b = append(b, '\n')
		}
		edits = append(edits, edit{s.path, b})
	}

	for _, e := range edits {
		if err := writeFileAtomic(e.path, e.data); err != nil {
			return err
		}
	}
	return nil
}

// writeFileAtomic replaces the file at path (following symlinks) with data,
// keeping its permissions. It writes a temporary file in the same directory
// and renames it over the original.
func writeFileAtomic(path string, data []byte) (err error) {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".qq-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Chmod(info.Mode().Perm()); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}
