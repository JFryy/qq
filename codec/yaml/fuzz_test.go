package yaml

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/JFryy/qq/codec/keyorder"
)

func FuzzUnmarshal(f *testing.F) {
	if fixture, err := os.ReadFile(filepath.Join("..", "..", "tests", "test.yaml")); err == nil {
		f.Add(fixture)
	}
	for _, seed := range []string{
		"",
		"a: 1\n",
		"- 1\n- two\n- [3, 4]\n",
		"a: &x {b: 1}\nc: *x\n",
		"---\na: 1\n---\nb: 2\n",
		"a: |\n  line one\n  line two\n",
		"? [1, 2]\n: value\n",
		"n: 12345678901234567890\n",
		"t: 2026-01-02T03:04:05Z\n",
		"s: \"\\t0\\n\"\n",
		"- a: 1\n",
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		plain, ok := roundTrip(t, data)
		if !ok {
			return
		}

		keyorder.Enable()
		defer keyorder.Disable()
		ordered, ok := roundTrip(t, data)
		if !ok {
			t.Fatalf("decoding succeeded without key order but failed with it for %q", data)
		}
		if !bytes.Equal(plain, ordered) {
			t.Fatalf("key order changed the decoded value for %q:\nplain:   %s\nordered: %s", data, plain, ordered)
		}
	})
}

// roundTrip decodes data, encodes the result and decodes it again. It fails
// the test if the second decode differs from the first and returns the value
// as JSON. ok is false when data is not a YAML document qq accepts, or when
// the value cannot be compared as JSON (NaN, infinities, non-string keys).
func roundTrip(t *testing.T, data []byte) (compared []byte, ok bool) {
	t.Helper()

	var c Codec
	var first any
	if err := c.Unmarshal(data, &first); err != nil {
		return nil, false
	}

	want, err := json.Marshal(first)
	if err != nil || hasNonFinite(first) {
		return nil, false
	}

	encoded, err := c.Marshal(first)
	if err != nil {
		t.Fatalf("Marshal failed for a value Unmarshal produced from %q: %v", data, err)
	}

	var second any
	if err := c.Unmarshal(encoded, &second); err != nil {
		t.Fatalf("output of Marshal cannot be read back.\ninput:   %q\noutput:  %q\nerror:   %v", data, encoded, err)
	}
	got, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("round-tripped value is not valid JSON for %q: %v", data, err)
	}
	if !bytes.Equal(want, got) {
		t.Fatalf("round trip changed the value.\ninput:  %q\noutput: %q\nbefore: %s\nafter:  %s", data, encoded, want, got)
	}
	return want, true
}

func hasNonFinite(v any) bool {
	switch x := v.(type) {
	case float64:
		return math.IsNaN(x) || math.IsInf(x, 0)
	case map[string]any:
		for _, e := range x {
			if hasNonFinite(e) {
				return true
			}
		}
	case []any:
		for _, e := range x {
			if hasNonFinite(e) {
				return true
			}
		}
	}
	return false
}
