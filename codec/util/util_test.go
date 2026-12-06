package util

import "testing"

func TestParseValue(t *testing.T) {
	SetDisableAutoConvert(false)
	if v := ParseValue("123"); v != 123 {
		t.Errorf("expected 123, got %#v", v)
	}
	if v := ParseValue("true"); v != true {
		t.Errorf("expected true, got %#v", v)
	}
	if v := ParseValue("12.34"); v != 12.34 {
		t.Errorf("expected 12.34, got %#v", v)
	}
	if v := ParseValue("2026-10-12"); v == "2026-10-12" {
		t.Errorf("expected parsed date, got %#v", v)
	}

	SetDisableAutoConvert(true)
	defer SetDisableAutoConvert(false)
	for _, input := range []string{"123", "true", "F", "12.34", " 007 "} {
		if v := ParseValue(input); v != input {
			t.Errorf("ParseValue(%q) with SetDisableAutoConvert(true) = %#v, want %q", input, v, input)
		}
	}
}
