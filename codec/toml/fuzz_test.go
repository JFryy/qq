package toml

import (
	"os"
	"path/filepath"
	"testing"
)

func FuzzUnmarshal(f *testing.F) {
	if fixture, err := os.ReadFile(filepath.Join("..", "..", "tests", "test.toml")); err == nil {
		f.Add(fixture)
	}
	for _, seed := range []string{
		"",
		"# comment only\n",
		"a = 1\n",
		"[server]\nhost = \"x\"\nport = 8080\n",
		"xs = [1, 2, 3]\n",
		"mixed = [\"a\", 1, true]\n",
		"t = 2026-01-02T03:04:05Z\n",
		"d = 2026-01-02\n",
		"n = 1234567890123456789\n",
		"f = 1.5\n",
		"b = true\n",
		"s = \"\"\"multi\nline\"\"\"\n",
		"[[items]]\nname = \"a\"\n[[items]]\nname = \"b\"\n",
		"a = {b = 1}\n",
		"a.b.c = 1\n",
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		var c Codec
		var decoded any
		if err := c.Unmarshal(data, &decoded); err != nil {
			return // rejecting untrusted input is fine; panicking is not
		}
		if _, err := c.Marshal(decoded); err != nil {
			t.Fatalf("Marshal failed for a value Unmarshal produced from %q: %v", data, err)
		}
	})
}
