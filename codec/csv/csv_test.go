package csv

import (
	"strings"
	"testing"
)

func TestBasicCSVMarshalUnmarshal(t *testing.T) {
	testData := []map[string]any{
		{
			"ID":         1,
			"Name":       "Alice",
			"Age":        30,
			"Active":     true,
			"Score":      95.5,
			"Department": "Engineering",
		},
		{
			"ID":         2,
			"Name":       "Bob",
			"Age":        25,
			"Active":     false,
			"Score":      87.2,
			"Department": "Sales",
		},
		{
			"ID":         3,
			"Name":       "Charlie",
			"Age":        35,
			"Active":     true,
			"Score":      92.0,
			"Department": "Engineering",
		},
	}

	codec := &Codec{}

	// Test marshaling
	data, err := codec.Marshal(testData)
	if err != nil {
		t.Fatalf("Failed to marshal CSV data: %v", err)
	}

	if len(data) == 0 {
		t.Fatal("Marshaled data is empty")
	}

	// Check that it contains headers
	csvStr := string(data)
	if !strings.Contains(csvStr, "ID") || !strings.Contains(csvStr, "Name") {
		t.Error("CSV output missing expected headers")
	}

	// Test unmarshaling
	var result []map[string]any
	err = codec.Unmarshal(data, &result)
	if err != nil {
		t.Fatalf("Failed to unmarshal CSV data: %v", err)
	}

	// Verify length
	if len(result) != 3 {
		t.Fatalf("Expected 3 records, got %d", len(result))
	}

	// Verify first record structure
	// Note: Numbers become float64 due to JSON round-trip in unmarshal process
	first := result[0]
	if first["ID"].(float64) != 1 {
		t.Errorf("Expected ID 1, got %v", first["ID"])
	}
	if first["Name"] != "Alice" {
		t.Errorf("Expected Name 'Alice', got %v", first["Name"])
	}
	if first["Age"].(float64) != 30 {
		t.Errorf("Expected Age 30, got %v", first["Age"])
	}
	if first["Active"] != true {
		t.Errorf("Expected Active true, got %v", first["Active"])
	}
	if first["Score"].(float64) != 95.5 {
		t.Errorf("Expected Score 95.5, got %v", first["Score"])
	}
}

func TestCSVWithSpecialCharacters(t *testing.T) {
	testData := []map[string]any{
		{
			"Name":        "John, Jr.",
			"Description": "He said \"Hello world\"",
			"Notes":       "Multi\nline\ntext",
		},
		{
			"Name":        "Jane",
			"Description": "Simple text",
			"Notes":       "Normal notes",
		},
	}

	codec := &Codec{}

	// Test marshaling
	data, err := codec.Marshal(testData)
	if err != nil {
		t.Fatalf("Failed to marshal CSV data with special chars: %v", err)
	}

	// Test unmarshaling
	var result []map[string]any
	err = codec.Unmarshal(data, &result)
	if err != nil {
		t.Fatalf("Failed to unmarshal CSV data with special chars: %v", err)
	}

	// Verify length
	if len(result) != 2 {
		t.Fatalf("Expected 2 records, got %d", len(result))
	}

	// Verify special characters are preserved
	first := result[0]
	if first["Name"] != "John, Jr." {
		t.Errorf("Expected Name 'John, Jr.', got %v", first["Name"])
	}
	if first["Description"] != "He said \"Hello world\"" {
		t.Errorf("Expected quoted text, got %v", first["Description"])
	}
}

func TestEmptyCSVData(t *testing.T) {
	codec := &Codec{}

	// Test empty slice
	emptyData := []map[string]any{}
	_, err := codec.Marshal(emptyData)
	if err == nil {
		t.Error("Expected error for empty data, got nil")
	}
}

func TestCSVDelimiterDetection(t *testing.T) {
	// Test with semicolon delimiter
	csvData := "Name;Age;City\nAlice;30;New York\nBob;25;London"

	codec := &Codec{}
	var result []map[string]any
	err := codec.Unmarshal([]byte(csvData), &result)
	if err != nil {
		t.Fatalf("Failed to unmarshal semicolon-delimited CSV: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("Expected 2 records, got %d", len(result))
	}

	if result[0]["Name"] != "Alice" {
		t.Errorf("Expected Name 'Alice', got %v", result[0]["Name"])
	}
	if result[0]["Age"].(float64) != 30 {
		t.Errorf("Expected Age 30, got %v", result[0]["Age"])
	}
}

func TestCSVWithMissingFields(t *testing.T) {
	csvData := "Name,Age,City\nAlice,30,New York\nBob,,London\nCharlie,35,"

	codec := &Codec{}
	var result []map[string]any
	err := codec.Unmarshal([]byte(csvData), &result)
	if err != nil {
		t.Fatalf("Failed to unmarshal CSV with missing fields: %v", err)
	}

	if len(result) != 3 {
		t.Fatalf("Expected 3 records, got %d", len(result))
	}

	// Check Bob's missing age
	if result[1]["Age"] != "" {
		t.Errorf("Expected empty Age for Bob, got %v", result[1]["Age"])
	}

	// Check Charlie's missing city
	if result[2]["City"] != "" {
		t.Errorf("Expected empty City for Charlie, got %v", result[2]["City"])
	}
}

func TestCSVRoundTrip(t *testing.T) {
	originalData := []map[string]any{
		{
			"StringField": "test string",
			"NumberField": 42,
			"FloatField":  3.14159,
			"BoolField":   true,
		},
		{
			"StringField": "another string",
			"NumberField": -17,
			"FloatField":  -2.718,
			"BoolField":   false,
		},
	}

	codec := &Codec{}

	// Marshal original data
	data, err := codec.Marshal(originalData)
	if err != nil {
		t.Fatalf("Failed to marshal data: %v", err)
	}

	// Unmarshal to get result
	var result []map[string]any
	err = codec.Unmarshal(data, &result)
	if err != nil {
		t.Fatalf("Failed to unmarshal data: %v", err)
	}

	// Verify structure is preserved
	if len(result) != 2 {
		t.Fatalf("Expected 2 records, got %d", len(result))
	}

	// Check first record
	first := result[0]
	if first["StringField"] != "test string" {
		t.Errorf("String field mismatch: %v", first["StringField"])
	}
	// Numbers become float64 due to JSON round-trip
	if first["NumberField"].(float64) != 42 {
		t.Errorf("Number field mismatch: %v", first["NumberField"])
	}
	if first["BoolField"] != true {
		t.Errorf("Bool field mismatch: %v", first["BoolField"])
	}
}

// A single-column record whose only value is empty must survive a round trip.
// The csv writer emits it as a blank line, and the reader skips blank lines,
// so the row disappears (#67 lists the dropped values this issue is about).
func TestCSVEmptySingleColumnRoundTrip(t *testing.T) {
	var c Codec
	input := []any{
		map[string]any{"a": ""},
		map[string]any{"a": "x"},
		map[string]any{"a": ""},
	}

	encoded, err := c.Marshal(input)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var decoded any
	if err := c.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	rows, ok := decoded.([]any)
	if !ok {
		t.Fatalf("decoded %T, want []any", decoded)
	}
	if len(rows) != len(input) {
		t.Fatalf("got %d rows, want %d (encoded as %q)", len(rows), len(input), encoded)
	}
	for i, row := range rows {
		record, ok := row.(map[string]any)
		if !ok {
			t.Fatalf("row %d is %T, want map[string]any", i, row)
		}
		if got, want := record["a"], input[i].(map[string]any)["a"]; got != want {
			t.Errorf("row %d: got %v, want %v", i, got, want)
		}
	}
}

// A quoted field can hold consecutive newlines, so a blank line inside the
// output is not necessarily a record of its own.
func TestCSVMultilineFieldWithBlankLineRoundTrip(t *testing.T) {
	var c Codec
	input := []any{map[string]any{"a": "x\n\ny", "b": 1}}

	encoded, err := c.Marshal(input)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var decoded any
	if err := c.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	rows, ok := decoded.([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("decoded %#v, want one row (encoded as %q)", decoded, encoded)
	}
	record := rows[0].(map[string]any)
	if got := record["a"]; got != "x\n\ny" {
		t.Errorf("a = %q, want %q", got, "x\n\ny")
	}
	if got := record["b"]; got != float64(1) {
		t.Errorf("b = %v, want 1", got)
	}
}

// A single-column record whose value is nil is written as an empty cell, so
// it must be quoted like any other empty single-field record.
func TestCSVNullSingleColumnRoundTrip(t *testing.T) {
	var c Codec
	input := []any{
		map[string]any{"a": nil},
		map[string]any{"a": "x"},
	}

	encoded, err := c.Marshal(input)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if want := "a\n\"\"\nx\n"; string(encoded) != want {
		t.Fatalf("Marshal() = %q, want %q", encoded, want)
	}

	var decoded any
	if err := c.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	rows, ok := decoded.([]any)
	if !ok || len(rows) != 2 {
		t.Fatalf("decoded %#v, want 2 rows", decoded)
	}
	if got := rows[0].(map[string]any)["a"]; got != "" {
		t.Errorf("row 0: a = %v, want empty string", got)
	}
	if got := rows[1].(map[string]any)["a"]; got != "x" {
		t.Errorf("row 1: a = %v, want x", got)
	}
}
