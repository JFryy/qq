package cli

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	qqjson "github.com/JFryy/qq/codec/json"
	"github.com/itchyny/gojq"
)

// NormalizeArgs rewrites jq-style "--arg name value" and "--argjson name value"
// into "--arg=name=value", because the flag parser takes one value per flag.
func NormalizeArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return append(out, args[i:]...)
		}
		if (a == "--arg" || a == "--argjson") && i+2 < len(args) {
			out = append(out, a+"="+args[i+1]+"="+args[i+2])
			i += 2
			continue
		}
		out = append(out, a)
	}
	return out
}

// splitArgs returns the expression and the input files named by the
// positional arguments.
func splitArgs(args []string, opts options) (string, []string, error) {
	if opts.fromFile != "" {
		b, err := os.ReadFile(opts.fromFile)
		if err != nil {
			return "", nil, err
		}
		return string(b), args, nil
	}
	switch {
	case len(args) == 0:
		return ".", nil, nil
	case len(args) == 1 && !opts.nullInput && isFile(args[0]):
		return ".", args, nil
	default:
		return args[0], args[1:], nil
	}
}

var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// queryEnv holds the variables and input file name available to queries.
type queryEnv struct {
	names  []string
	values []any
	// filename is the current input file for input_filename, or nil.
	filename any
}

func newQueryEnv(args, jsonArgs []string) (*queryEnv, error) {
	named := map[string]any{}
	var order []string
	add := func(flag, spec string, parse func(string) (any, error)) error {
		name, value, ok := strings.Cut(spec, "=")
		if !ok || !variableName.MatchString(name) {
			return fmt.Errorf("%s expects a variable name and a value: %s name value", flag, flag)
		}
		v, err := parse(value)
		if err != nil {
			return fmt.Errorf("%s %s: invalid JSON value: %v", flag, name, err)
		}
		if _, seen := named[name]; !seen {
			order = append(order, name)
		}
		named[name] = v
		return nil
	}
	for _, spec := range args {
		if err := add("--arg", spec, func(s string) (any, error) { return s, nil }); err != nil {
			return nil, err
		}
	}
	for _, spec := range jsonArgs {
		if err := add("--argjson", spec, func(s string) (any, error) {
			var v any
			err := qqjson.Unmarshal([]byte(s), &v)
			return v, err
		}); err != nil {
			return nil, err
		}
	}

	env := &queryEnv{
		names:  []string{"$ARGS"},
		values: []any{map[string]any{"positional": []any{}, "named": named}},
	}
	for _, name := range order {
		env.names = append(env.names, "$"+name)
		env.values = append(env.values, named[name])
	}
	return env, nil
}

func (e *queryEnv) compile(expression string) (*gojq.Code, error) {
	query, err := gojq.Parse(expression)
	if err != nil {
		return nil, err
	}
	return gojq.Compile(query,
		gojq.WithEnvironLoader(os.Environ),
		gojq.WithVariables(e.names),
		gojq.WithFunction("input_filename", 0, 0, func(any, []any) any {
			return e.filename
		}),
	)
}
