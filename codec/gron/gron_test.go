package gron

import (
	"reflect"
	"strings"
	"testing"

	"github.com/JFryy/qq/codec/util"
)

func TestEmptyAndNullRoundTrip(t *testing.T) {
	codec := &Codec{}
	for _, tt := range []struct {
		name  string
		input any
		want  string
	}{
		{"object fields", map[string]any{"a": []any{}, "b": map[string]any{}, "c": nil}, "a = [];\nb = {};\nc = null;\n"},
		{"list items", []any{[]any{}, map[string]any{}, nil}, "[0] = [];\n[1] = {};\n[2] = null;\n"},
		{"empty root array", []any{}, " = [];\n"},
		{"empty root object", map[string]any{}, " = {};\n"},
		{"null root", nil, " = null;\n"},
		{"quoted literals", map[string]any{"a": "[]", "b": "{}", "c": "null"}, "a = \"[]\";\nb = \"{}\";\nc = \"null\";\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data, err := codec.Marshal(tt.input)
			if err != nil || string(data) != tt.want {
				t.Fatalf("Marshal() = %q, %v; want %q", data, err, tt.want)
			}
			var got any
			if err := codec.Unmarshal(data, &got); err != nil || !reflect.DeepEqual(got, tt.input) {
				t.Fatalf("Unmarshal() = %#v, %v; want %#v", got, err, tt.input)
			}
		})
	}
}

func TestBasicGronMarshalUnmarshal(t *testing.T) {
	testData := map[string]any{
		"name":  "test",
		"value": 42,
	}

	codec := &Codec{}

	// Test marshaling
	data, err := codec.Marshal(testData)
	if err != nil {
		t.Fatalf("Failed to marshal gron data: %v", err)
	}

	if len(data) == 0 {
		t.Fatal("Marshaled data is empty")
	}

	// Test unmarshaling
	var result map[string]any
	err = codec.Unmarshal(data, &result)
	if err != nil {
		t.Fatalf("Failed to unmarshal gron data: %v", err)
	}

	if result["name"] != "test" {
		t.Errorf("Expected name 'test', got %v", result["name"])
	}
}

func TestRoundTripKeepsKeysAndStrings(t *testing.T) {
	input := map[string]any{
		"metadata": map[string]any{
			"labels": map[string]any{"app.kubernetes.io/name": "web"},
		},
		"key with space": 1,
		"x[1]":           5,
		"":               "empty key",
		`quote"key`:      "q",
		"env": []any{
			map[string]any{"name": "APP_VERSION", "value": "1.10"},
			map[string]any{"name": "FEATURE_FLAG", "value": "true"},
		},
		"zip":   "007",
		"date":  "2026-12-16",
		"lines": "a\nb",
		"said":  `say "hi"`,
		"count": 7,
		"ratio": 1.5,
		"on":    true,
	}
	codec := &Codec{}
	data, err := codec.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`metadata.labels["app.kubernetes.io/name"] = "web";`,
		`["key with space"] = 1;`,
		`["x[1]"] = 5;`,
		`[""] = "empty key";`,
	} {
		if !strings.Contains(string(data), line+"\n") {
			t.Errorf("Marshal() output has no line %q:\n%s", line, data)
		}
	}
	var got any
	if err := codec.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal() error: %v\n%s", err, data)
	}
	if !reflect.DeepEqual(got, input) {
		t.Fatalf("round trip changed the data:\n got %#v\nwant %#v\n%s", got, input, data)
	}
}

func TestQuotedValuesStayStringsWithoutAutoConvert(t *testing.T) {
	util.SetDisableAutoConvert(true)
	defer util.SetDisableAutoConvert(false)
	var got any
	if err := (&Codec{}).Unmarshal([]byte("a = \"007\";\nb = 7;\nc = true;\n"), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"a": "007", "b": 7, "c": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestUnmarshalReadsUnquotedLegacyKeys(t *testing.T) {
	var got any
	if err := (&Codec{}).Unmarshal([]byte("my-key = 1;\nlegacy key = 2;\na.io/name = \"x\";\n"), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"my-key": 1, "legacy key": 2, "a": map[string]any{"io/name": "x"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestUnmarshalReadsHandWrittenAndOlderLines(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		want  any
	}{
		{"spaces around the path", "  a = 1;\nb  = 2;\n\tc[0] = 3;\n", map[string]any{"a": 1, "b": 2, "c": []any{3}}},
		{"empty keys written by older versions", "a. = 1;\nb..c = 2;\n", map[string]any{"a": map[string]any{"": 1}, "b": map[string]any{"": map[string]any{"c": 2}}}},
		{"jq-style leading dot", ".a.b = 1;\n", map[string]any{"a": map[string]any{"b": 1}}},
		{"JSON escapes in quoted keys", "json[\"a\\/b\"] = 1;\njson[\"\\ud83d\\ude00\"] = 2;\n", map[string]any{"json": map[string]any{"a/b": 1, "😀": 2}}},
		{"unquoted text stays text", "a = T;\nb = 2026-12-16;\n", map[string]any{"a": "T", "b": "2026-12-16"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got any
			if err := (&Codec{}).Unmarshal([]byte(tt.input), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestUnmarshalNamesTheConflictingKey(t *testing.T) {
	for input, want := range map[string]string{
		"a = 1\na.b = 2\n":       `"a" is assigned both a value and nested fields`,
		"a = 1\na[0] = 2\n":      `"a" is assigned both a value and array elements`,
		"a[0] = 1\na[0].b = 2\n": `[0] is assigned both a value and nested fields`,
	} {
		var got any
		err := (&Codec{}).Unmarshal([]byte(input), &got)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Unmarshal(%q) error = %v, want it to contain %q", input, err, want)
		}
	}
}
