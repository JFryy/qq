package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/JFryy/qq/codec"
	qqjson "github.com/JFryy/qq/codec/json"
	"github.com/JFryy/qq/codec/keyorder"
	qqyaml "github.com/JFryy/qq/codec/yaml"
	"github.com/JFryy/qq/internal/tui"
	"github.com/goccy/go-json"
	"github.com/itchyny/gojq"
	"github.com/spf13/cobra"
)

type options struct {
	inputType        string
	outputType       string
	inputSet         bool
	outputSet        bool
	rawOutput        bool
	interactive      bool
	monochrome       bool
	stream           bool
	slurp            bool
	exitStatus       bool
	preserveKeyOrder bool
	nullInput        bool
	fromFile         string
	indent           int
	indentSet        bool
	compact          bool
	args             []namedArg
	inPlace          bool
	completion       string
	noAutoConvert    bool
	frontMatter      string
}

func CreateRootCmd() *cobra.Command {
	var opts options
	var version bool
	var help bool
	encodings := strings.Join(codec.GetSupportedExtensions(), ", ")
	desc := fmt.Sprintf("qq is a interoperable configuration format transcoder with jq querying ability powered by gojq. qq is multi modal, and can be used as a replacement for jq or be interacted with via a repl with autocomplete and realtime rendering preview for building queries. Supported formats include %s", encodings)
	cmd := &cobra.Command{
		Use:   "qq [expression] [file...] [flags] \n  cat [file] | qq [expression] [flags] \n  qq -I file",
		Short: "qq - JQ processing with conversions for popular configuration formats.",

		Long: desc,
		Run: func(cmd *cobra.Command, args []string) {
			if version {
				fmt.Println("qq version", resolveVersion())
				os.Exit(0)
			}
			if help {
				if err := cmd.Help(); err != nil {
					fmt.Println(err)
					os.Exit(1)
				}
				os.Exit(0)
			}
			if opts.completion != "" {
				if err := writeCompletion(cmd, opts.completion, os.Stdout); err != nil {
					fmt.Println("Error:", err)
					os.Exit(1)
				}
				os.Exit(0)
			}
			if len(args) == 0 && !opts.nullInput && opts.fromFile == "" && !cmd.Flags().Changed("input") && !cmd.Flags().Changed("output") && !cmd.Flags().Changed("raw-input") && isTerminal(os.Stdin) {
				err := cmd.Help()
				if err != nil {
					fmt.Println(err)
					os.Exit(1)
				}
				os.Exit(0)
			}
			if cmd.Flags().Changed("from-file") && opts.fromFile == "" {
				fmt.Println("Error: --from-file needs a file name")
				os.Exit(1)
			}
			opts.inputSet = cmd.Flags().Changed("input")
			opts.outputSet = cmd.Flags().Changed("output")
			opts.indentSet = cmd.Flags().Changed("indent")
			os.Exit(run(args, opts))
		},
	}
	cmd.Flags().StringVarP(&opts.inputType, "input", "i", "json", "specify input file type, only required on parsing stdin.")
	cmd.Flags().StringVarP(&opts.outputType, "output", "o", "json", "output format, by name or extension (e.g. yaml, toml, csv). Results are written to stdout.")
	cmd.Flags().BoolVarP(&opts.rawOutput, "raw-output", "r", false, "output strings without escapes and quotes.")
	cmd.Flags().BoolVarP(&help, "help", "h", false, "help for qq")
	cmd.Flags().BoolVarP(&version, "version", "v", false, "version for qq")
	cmd.Flags().BoolVarP(&opts.interactive, "interactive", "I", false, "interactive mode for qq")
	cmd.Flags().BoolVarP(&opts.monochrome, "monochrome-output", "M", false, "disable colored output")
	cmd.Flags().BoolVar(&opts.stream, "stream", false, "parse input in streaming fashion, emitting path-value pairs (supports: json, jsonl, yaml, csv, tsv, line)")
	cmd.Flags().BoolVarP(&opts.slurp, "slurp", "s", false, "read all inputs into an array and use it as the single input value; with several files, their values are combined into one array")
	cmd.Flags().BoolVarP(&opts.exitStatus, "exit-status", "e", false, "set exit status code based on the output")
	cmd.Flags().BoolVarP(&opts.preserveKeyOrder, "preserve-key-order", "k", false, "keep input key order for objects the query passes through unchanged; objects it creates or modifies have sorted keys (input: json, jsonc, jsonl, yaml, xml, csv, tsv; output: json, jsonl, yaml, xml, csv, tsv)")
	cmd.Flags().BoolVarP(&opts.nullInput, "null-input", "n", false, "use null as the input instead of reading stdin or a file")
	cmd.Flags().StringVarP(&opts.fromFile, "from-file", "f", "", "read the expression from a file; all positional arguments are then input files")
	cmd.Flags().IntVar(&opts.indent, "indent", 2, "spaces to indent JSON and YAML output with (0-7; 0 gives compact JSON; YAML uses at least 2)")
	cmd.Flags().BoolVarP(&opts.compact, "compact-output", "c", false, "write each JSON result on a single line")
	cmd.Flags().Var(namedArgsValue{list: &opts.args}, "arg", "set $name to a string (repeatable)")
	cmd.Flags().Var(namedArgsValue{list: &opts.args, json: true}, "argjson", "set $name to a JSON value (repeatable)")
	cmd.Flags().BoolVarP(&opts.inPlace, "in-place", "w", false, "update the input files in place, each in its own format; the query must produce one result per file (comments and formatting are not preserved; add -k to keep key order)")
	cmd.Flags().StringVar(&opts.completion, "completion", "", "print a shell completion script (bash, zsh, fish, powershell)")
	cmd.Flags().BoolVar(&opts.noAutoConvert, "no-auto-convert", false, "disable automatic type coercion of strings during parsing (supports: csv, tsv, xml, ini, gron, line)")
	registerCompletions(cmd)

	return cmd
}

func validateOptions(o options) error {
	conflicts := []struct {
		a, b string
		set  bool
	}{
		{"stream", "interactive", o.stream && o.interactive},
		{"slurp", "stream", o.slurp && o.stream},
		{"slurp", "interactive", o.slurp && o.interactive},
		// Streaming already emits paths in document order, and interactive
		// mode re-encodes query results without recorded key order.
		{"preserve-key-order", "stream", o.preserveKeyOrder && o.stream},
		{"preserve-key-order", "interactive", o.preserveKeyOrder && o.interactive},
		{"null-input", "stream", o.nullInput && o.stream},
		{"null-input", "slurp", o.nullInput && o.slurp},
		{"null-input", "in-place", o.nullInput && o.inPlace},
		{"in-place", "stream", o.inPlace && o.stream},
		{"in-place", "interactive", o.inPlace && o.interactive},
		{"in-place", "slurp", o.inPlace && o.slurp},
		{"in-place", "raw-output", o.inPlace && o.rawOutput},
		{"in-place", "exit-status", o.inPlace && o.exitStatus},
		{"interactive", "from-file", o.interactive && o.fromFile != ""},
		{"front-matter", "stream", o.frontMatter != "" && o.stream},
		{"front-matter", "slurp", o.frontMatter != "" && o.slurp},
		{"front-matter", "interactive", o.frontMatter != "" && o.interactive},
		{"front-matter", "null-input", o.frontMatter != "" && o.nullInput},
	}
	for _, c := range conflicts {
		if c.set {
			return fmt.Errorf("--%s and --%s flags cannot be used together", c.a, c.b)
		}
	}
	if o.frontMatter != "" && o.frontMatter != "extract" && o.frontMatter != "process" {
		return fmt.Errorf("--front-matter must be extract or process")
	}
	if o.indent < 0 || o.indent > 7 {
		return fmt.Errorf("--indent must be between 0 and 7")
	}
	return nil
}

// source is an input: a file, or stdin when path is empty.
type source struct {
	path   string
	format codec.EncodingType
}

// name is the value of input_filename for the source.
func (s source) name() any {
	if s.path == "" {
		return nil
	}
	return s.path
}

func (s source) read() ([]byte, error) {
	if s.path == "" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(s.path)
}

func (s source) open() (io.ReadCloser, error) {
	if s.path == "" {
		return io.NopCloser(os.Stdin), nil
	}
	return os.Open(s.path)
}

// wrap prefixes err with the file name, if there is one.
func (s source) wrap(err error) error {
	if s.path == "" {
		return err
	}
	return fmt.Errorf("%s: %w", s.path, err)
}

// inputSources resolves the format of each file: -i if given, otherwise the
// file extension. Without files, the input is stdin.
func inputSources(files []string, opts options) ([]source, error) {
	if len(files) == 0 || opts.inputSet {
		format, err := codec.GetEncodingType(opts.inputType)
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			return []source{{format: format}}, nil
		}
		sources := make([]source, len(files))
		for i, f := range files {
			sources[i] = source{path: f, format: format}
		}
		return sources, nil
	}
	sources := make([]source, len(files))
	for i, f := range files {
		sources[i] = source{path: f, format: inferFileType(f)}
	}
	return sources, nil
}

// decodeSource reads and decodes s. With preserveKeyOrder, key order is
// recorded only while s is decoded; output encoders then read it.
func decodeSource(s source, preserveKeyOrder bool) (any, error) {
	b, err := s.read()
	if err != nil {
		return nil, err
	}
	return s.decode(b, preserveKeyOrder)
}

func (s source) decode(b []byte, preserveKeyOrder bool) (any, error) {
	if preserveKeyOrder {
		keyorder.Enable()
	}
	defer keyorder.StopRecording()
	var data any
	if err := codec.Unmarshal(b, s.format, &data); err != nil {
		return nil, s.wrap(err)
	}
	return data, nil
}

// slurpSources combines the values of all sources into one array.
func slurpSources(sources []source, preserveKeyOrder bool) ([]any, error) {
	if preserveKeyOrder {
		keyorder.Enable()
	}
	defer keyorder.StopRecording()
	slurped := []any{}
	for _, s := range sources {
		b, err := s.read()
		if err != nil {
			return nil, err
		}
		values, err := slurpInputs(b, s.format)
		if err != nil {
			return nil, s.wrap(err)
		}
		if arr, ok := values.([]any); ok {
			slurped = append(slurped, arr...)
		}
	}
	return slurped, nil
}

func run(args []string, opts options) int {
	if err := validateOptions(opts); err != nil {
		fmt.Println("Error:", err)
		return 1
	}

	codec.SetDisableAutoConvert(opts.noAutoConvert)
	defer codec.SetDisableAutoConvert(false)

	expression, files, err := splitArgs(args, opts)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	switch {
	case opts.nullInput && len(files) > 0:
		fmt.Println("Error: --null-input does not read input files")
		return 1
	case opts.inPlace && len(files) == 0:
		fmt.Println("Error: --in-place needs at least one input file")
		return 1
	case opts.interactive && len(files) > 1:
		fmt.Println("Error: --interactive takes a single input file")
		return 1
	}

	sources, err := inputSources(files, opts)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	outputCodec, err := codec.GetEncodingType(opts.outputType)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	env, err := newQueryEnv(opts.args)
	if err != nil {
		fmt.Println("Error:", err)
		return 1
	}
	indent := -1
	if opts.indentSet {
		indent = opts.indent
		qqyaml.SetIndent(opts.indent)
	}

	var code *gojq.Code
	if !opts.interactive {
		code, err = env.compile(expression)
		if err != nil {
			fmt.Printf("Error parsing jq expression: %v\n", err)
			return 1
		}
	}

	if opts.frontMatter != "" {
		return runFrontMatter(code, env, files, opts, outputCodec, indent)
	}

	if opts.stream {
		for _, s := range sources {
			reader, err := s.open()
			if err != nil {
				fmt.Println(err)
				return 1
			}
			env.filename = s.name()
			executeStreamingQuery(code, env.values, reader, s.format, outputCodec, opts.rawOutput, opts.monochrome)
			_ = reader.Close()
		}
		return 0
	}

	if opts.inPlace {
		if err := editInPlace(code, env, sources, opts, indent); err != nil {
			fmt.Println("Error:", err)
			return 1
		}
		return 0
	}

	p := &printer{
		w:          os.Stdout,
		format:     outputCodec,
		raw:        opts.rawOutput,
		monochrome: opts.monochrome,
		compact:    opts.compact,
		indent:     indent,
	}

	status := func() int {
		if opts.exitStatus {
			return p.exitCode()
		}
		return 0
	}

	if opts.interactive {
		value, original, err := interactiveInput(sources[0], opts.nullInput)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		env.filename = sources[0].name()
		config := interactiveConfig(expression, sources[0], value, env, *p)
		config.SourceText = original
		if opts.nullInput {
			config.Source = "null input"
		}
		queryExpr, format, ok, err := tui.Interact(config)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		// Status messages go to stderr so stdout holds only the query result.
		if !ok {
			fmt.Fprintln(os.Stderr, "Exited without executing query")
			return 0
		}
		code, err = env.compile(queryExpr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error parsing selected jq expression: %v\n", err)
			return 1
		}
		fmt.Fprintf(os.Stderr, "# Query: %s\n", queryExpr)
		p.format = format
		if err := executeQuery(code, value, env.values, p.printInteractive); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return status()
	}

	switch {
	case opts.nullInput:
		if err := executeQuery(code, nil, env.values, p.print); err != nil {
			fmt.Println(err)
			return 1
		}
	case opts.slurp:
		value, err := slurpSources(sources, opts.preserveKeyOrder)
		if err != nil {
			fmt.Println(err)
			return 1
		}
		if len(sources) == 1 {
			env.filename = sources[0].name()
		}
		if err := executeQuery(code, value, env.values, p.print); err != nil {
			fmt.Println(err)
			return 1
		}
	default:
		// Each file is decoded, queried and printed before the next is read.
		for _, s := range sources {
			value, err := decodeSource(s, opts.preserveKeyOrder)
			if err != nil {
				fmt.Println(err)
				return 1
			}
			env.filename = s.name()
			if err := executeQuery(code, value, env.values, p.print); err != nil {
				fmt.Println(s.wrap(err))
				return 1
			}
		}
	}
	return status()
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

var extensionMap = codec.GetExtensionMap()

func inferFileType(fName string) codec.EncodingType {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(fName)), ".")

	if encType, ok := extensionMap[ext]; ok {
		return encType
	}
	return codec.JSON
}

func slurpInputs(input []byte, inputCodec codec.EncodingType) (any, error) {
	var values []any

	switch inputCodec {
	case codec.JSON:
		// JSON can have multiple whitespace-separated values
		parsed, err := qqjson.UnmarshalAll(input)
		if err != nil {
			return nil, fmt.Errorf("error parsing JSON: %w", err)
		}
		values = append(values, parsed...)

	case codec.JSONL:
		// JSONL already parses to array of values
		var data any
		if err := codec.Unmarshal(input, inputCodec, &data); err != nil {
			return nil, err
		}
		// JSONL codec returns []any, use it directly
		if arr, ok := data.([]any); ok {
			return arr, nil
		}
		values = append(values, data)

	case codec.YAML:
		// YAML can have multiple documents separated by ---
		// The yaml codec already handles this and returns an array for multi-doc
		var data any
		if err := codec.Unmarshal(input, inputCodec, &data); err != nil {
			return nil, err
		}
		// If it's already an array (multi-doc YAML), use it
		if arr, ok := data.([]any); ok {
			return arr, nil
		}
		// Single document, wrap it
		values = append(values, data)

	case codec.LINE, codec.TXT:
		// Line-based formats already return array of lines
		var data any
		if err := codec.Unmarshal(input, inputCodec, &data); err != nil {
			return nil, err
		}
		if arr, ok := data.([]any); ok {
			return arr, nil
		}
		values = append(values, data)

	default:
		// For other formats, parse as single value and wrap
		var data any
		if err := codec.Unmarshal(input, inputCodec, &data); err != nil {
			return nil, err
		}
		values = append(values, data)
	}

	return values, nil
}

func executeStreamingQuery(code *gojq.Code, values []any, reader io.Reader, inputType codec.EncodingType, outputType codec.EncodingType, rawOut bool, monochrome bool) {
	// Parse input in streaming mode (emits path-value pairs via channels)
	dataChan, errChan := codec.StreamParser(reader, inputType)

	// Process stream elements as they arrive
	for {
		select {
		case streamElement, ok := <-dataChan:
			if !ok {
				// Channel closed, check for errors
				select {
				case err := <-errChan:
					if err != nil {
						fmt.Printf("Error parsing stream: %v\n", err)
						os.Exit(1)
					}
				default:
				}
				return
			}

			// Execute query on this stream element and output immediately
			iter := code.Run(streamElement, values...)
			for {
				v, ok := iter.Next()
				if !ok {
					break
				}
				if err, ok := v.(error); ok {
					fmt.Printf("Error executing jq expression: %v\n", err)
					os.Exit(1)
				}

				// Stream elements are always emitted as compact JSON (one line
				// per element), matching jq --stream behaviour regardless of -o.
				b, err := json.Marshal(v)
				if err != nil {
					fmt.Printf("Error formatting result: %v\n", err)
					os.Exit(1)
				}
				fmt.Println(string(b))
			}

		case err := <-errChan:
			if err != nil {
				fmt.Printf("Error parsing stream: %v\n", err)
				os.Exit(1)
			}
		}
	}
}
