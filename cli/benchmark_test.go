package cli

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/JFryy/qq/codec"
)

func benchRecords(n int) []any {
	records := make([]any, n)
	for i := range records {
		records[i] = map[string]any{
			"id":     i,
			"name":   fmt.Sprintf("user-%d", i),
			"active": i%2 == 0,
			"score":  float64(i) * 1.5,
		}
	}
	return records
}

func BenchmarkQueryEndToEnd(b *testing.B) {
	queries := []struct {
		name  string
		query string
	}{
		{"identity", "."},
		{"select", "map(select(.active))"},
		{"project", "map({id, name})"},
		{"aggregate", "map(.score) | add"},
	}

	for _, format := range []codec.EncodingType{codec.JSON, codec.YAML} {
		input, err := json.Marshal(benchRecords(5000))
		if err != nil {
			b.Fatal(err)
		}
		if format != codec.JSON {
			var v any
			if err := json.Unmarshal(input, &v); err != nil {
				b.Fatal(err)
			}
			if input, err = codec.Marshal(v, format); err != nil {
				b.Fatal(err)
			}
		}

		for _, q := range queries {
			b.Run(format.String()+"/"+q.name, func(b *testing.B) {
				env, err := newQueryEnv(nil)
				if err != nil {
					b.Fatal(err)
				}
				code, err := env.compile(q.query)
				if err != nil {
					b.Fatal(err)
				}
				b.SetBytes(int64(len(input)))
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					var data any
					if err := codec.Unmarshal(input, format, &data); err != nil {
						b.Fatal(err)
					}
					err := executeQuery(code, data, env.values, func(v any) error {
						_, err := codec.Marshal(v, codec.JSON)
						return err
					})
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
