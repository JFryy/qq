package cli

import (
	"os"
	"testing"

	"github.com/JFryy/qq/codec"
	"github.com/itchyny/gojq"
)

// mustCompile compiles expression with no variables.
func mustCompile(t *testing.T, expression string) *gojq.Code {
	t.Helper()
	env, err := newQueryEnv(nil, nil)
	if err != nil {
		t.Fatalf("newQueryEnv: %v", err)
	}
	code, err := env.compile(expression)
	if err != nil {
		t.Fatalf("compile %q: %v", expression, err)
	}
	return code
}

// runToStdout runs expression on data, printing results to os.Stdout as the
// CLI does, and returns the exit code the CLI would use.
func runToStdout(t *testing.T, expression string, data any, format codec.EncodingType, raw, exitStatus bool) int {
	t.Helper()
	env, err := newQueryEnv(nil, nil)
	if err != nil {
		t.Fatalf("newQueryEnv: %v", err)
	}
	code := mustCompile(t, expression)
	p := &printer{w: os.Stdout, format: format, raw: raw, monochrome: true, indent: -1}
	if err := executeQuery(code, data, env.values, p.print); err != nil {
		return 1
	}
	if exitStatus {
		return p.exitCode()
	}
	return 0
}
