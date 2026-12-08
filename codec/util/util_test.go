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
	cases := []struct {
		input string
		want  string
	}{
		{"123", "123"},
		{"true", "true"},
		{"F", "F"},
		{"12.34", "12.34"},
		{" 007 ", "007"},
	}
	for _, tc := range cases {
		if v := ParseValue(tc.input); v != tc.want {
			t.Errorf("ParseValue(%q) with SetDisableAutoConvert(true) = %#v, want %q", tc.input, v, tc.want)
		}
	}
}
