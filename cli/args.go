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

// namedArg is one --arg or --argjson definition.
type namedArg struct {
	name  string
	value string
	json  bool
}

// namedArgsValue is a flag value that appends to a list shared by --arg and
// --argjson, so definitions keep their command-line order.
type namedArgsValue struct {
	list *[]namedArg
	json bool
}

func (v namedArgsValue) String() string { return "" }

func (v namedArgsValue) Type() string { return "name value" }

func (v namedArgsValue) Set(s string) error {
	name, value, ok := strings.Cut(s, "=")
	if !ok {
		return fmt.Errorf("expected a variable name and a value")
	}
	*v.list = append(*v.list, namedArg{name: name, value: value, json: v.json})
	return nil
}

var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// queryEnv holds the variables and input file name available to queries.
type queryEnv struct {
	names  []string
	values []any
	// filename is the current input file for input_filename, or nil.
	filename any
}

// newQueryEnv binds each named argument to a variable and to $ARGS.named.
// Like jq, the first definition of a name wins and $ARGS stays the built-in
// object.
func newQueryEnv(args []namedArg) (*queryEnv, error) {
	named := map[string]any{}
	env := &queryEnv{
		names:  []string{"$ARGS"},
		values: []any{map[string]any{"positional": []any{}, "named": named}},
	}
	for _, a := range args {
		flag := "--arg"
		if a.json {
			flag = "--argjson"
		}
		if !variableName.MatchString(a.name) {
			return nil, fmt.Errorf("%s: invalid variable name %q", flag, a.name)
		}
		var v any = a.value
		if a.json {
			if err := qqjson.Unmarshal([]byte(a.value), &v); err != nil {
				return nil, fmt.Errorf("%s %s: invalid JSON value: %v", flag, a.name, err)
			}
		}
		if _, seen := named[a.name]; seen {
			continue
		}
		named[a.name] = v
		if a.name != "ARGS" {
			env.names = append(env.names, "$"+a.name)
			env.values = append(env.values, v)
		}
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
