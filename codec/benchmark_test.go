package codec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var benchFormats = []struct {
	name string
	typ  EncodingType
	file string
}{
	{"json", JSON, "test.json"},
	{"yaml", YAML, "test.yaml"},
	{"toml", TOML, "test.toml"},
	{"csv", CSV, "test.csv"},
	{"parquet", PARQUET, "test.parquet"},
}

func loadFixture(b *testing.B, name string) []byte {
	b.Helper()
	data, err := os.ReadFile(filepath.Join("..", "tests", name))
	if err != nil {
		b.Fatalf("read fixture %s: %v", name, err)
	}
	return stripLeadingComments(data)
}

// stripLeadingComments drops the "# ..." query examples some fixtures start with.
func stripLeadingComments(data []byte) []byte {
	for bytes.HasPrefix(data, []byte("#")) {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			return nil
		}
		data = data[i+1:]
	}
	return data
}

// largeRecords builds n flat records. Tabular formats take a top-level array;
// the others take the records under a key so TOML can represent them.
func largeRecords(typ EncodingType, n int) any {
	records := make([]any, n)
	for i := range records {
		records[i] = map[string]any{
			"id":     i,
			"name":   fmt.Sprintf("user-%d", i),
			"email":  fmt.Sprintf("user-%d@example.com", i),
			"active": i%2 == 0,
			"score":  float64(i) * 1.5,
		}
	}
	if typ == CSV || typ == PARQUET {
		return records
	}
	return map[string]any{"records": records}
}

func largeFixture(b *testing.B, typ EncodingType, n int) []byte {
	b.Helper()
	data, err := Marshal(largeRecords(typ, n), typ)
	if err != nil {
		b.Skipf("cannot build large %s fixture: %v", typ, err)
	}
	return data
}

func BenchmarkUnmarshalSmall(b *testing.B) {
	for _, f := range benchFormats {
		b.Run(f.name, func(b *testing.B) {
			input := loadFixture(b, f.file)
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				var v any
				if err := Unmarshal(input, f.typ, &v); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkUnmarshalLarge(b *testing.B) {
	for _, f := range benchFormats {
		b.Run(f.name, func(b *testing.B) {
			input := largeFixture(b, f.typ, 5000)
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				var v any
				if err := Unmarshal(input, f.typ, &v); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkMarshalSmall(b *testing.B) {
	for _, f := range benchFormats {
		b.Run(f.name, func(b *testing.B) {
			input := loadFixture(b, f.file)
			var v any
			if err := Unmarshal(input, f.typ, &v); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := Marshal(v, f.typ); err != nil {
					b.Skipf("marshal %s: %v", f.name, err)
				}
			}
		})
	}
}

func BenchmarkMarshalLarge(b *testing.B) {
	for _, f := range benchFormats {
		b.Run(f.name, func(b *testing.B) {
			records := largeRecords(f.typ, 5000)
			if _, err := Marshal(records, f.typ); err != nil {
				b.Skipf("marshal %s: %v", f.name, err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := Marshal(records, f.typ); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkConvertLarge(b *testing.B) {
	for _, out := range benchFormats {
		b.Run("json-to-"+strings.ToLower(out.name), func(b *testing.B) {
			input, err := json.Marshal(largeRecords(out.typ, 5000))
			if err != nil {
				b.Fatal(err)
			}
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				var v any
				if err := Unmarshal(input, JSON, &v); err != nil {
					b.Fatal(err)
				}
				if _, err := Marshal(v, out.typ); err != nil {
					b.Skipf("marshal %s: %v", out.name, err)
				}
			}
		})
	}
}
