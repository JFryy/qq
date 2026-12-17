package cli

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/JFryy/qq/codec"
	"github.com/JFryy/qq/internal/tui"
	"github.com/itchyny/gojq"
)

// interactiveInput keeps the original text and the query value from one read, including stdin.
func interactiveInput(src source, nullInput bool) (any, string, error) {
	if nullInput {
		return nil, "null", nil
	}
	b, err := src.read()
	if err != nil {
		return nil, "", err
	}
	value, err := src.decode(b, false)
	if err != nil {
		return nil, "", err
	}
	if codec.IsBinaryFormat(src.format) {
		return value, fmt.Sprintf("Binary %s input (%d bytes)", src.format, len(b)), nil
	}
	return value, string(b), nil
}

// interactiveConfig shares the CLI query environment, but not the final printer's state.
func interactiveConfig(query string, src source, input any, env *queryEnv, output printer) tui.Config {
	name := src.path
	if name == "" {
		name = "stdin"
	}
	return tui.Config{
		Source:       name + " · " + src.format.String(),
		SourceFormat: src.format,
		Query:        query,
		Format:       output.format,
		Monochrome:   output.monochrome || os.Getenv("NO_COLOR") != "",
		Variables:    env.names,
		Run: func(ctx context.Context, expression string) (gojq.Iter, error) {
			code, err := env.compile(expression)
			if err != nil {
				return nil, err
			}
			return code.RunWithContext(ctx, input, env.values...), nil
		},
		Printer: func(w io.Writer, format codec.EncodingType) func(any) error {
			p := output
			p.w, p.format, p.monochrome = w, format, true
			return p.printInteractive
		},
	}
}

// These encoders check only the first row before asserting the type of all rows.
func (p *printer) printInteractive(value any) error {
	if p.format == codec.CSV || p.format == codec.TSV || p.format == codec.PARQUET {
		if rows, ok := value.([]any); ok {
			for i, row := range rows {
				if _, ok := row.(map[string]any); !ok {
					return fmt.Errorf("%s requires an array of objects: row %d is %T", p.format, i+1, row)
				}
			}
		}
	}
	return p.print(value)
}
