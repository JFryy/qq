package gron

import (
	"reflect"
	"testing"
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
