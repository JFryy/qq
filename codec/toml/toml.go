package toml

import (
	"math"
	"math/big"

	"github.com/BurntSushi/toml"
)

type Codec struct{}

func (c Codec) Unmarshal(data []byte, v any) error {
	if err := toml.Unmarshal(data, v); err != nil {
		return err
	}
	// Preserve explicitly typed destinations, but make generic values queryable.
	switch ptr := v.(type) {
	case *any:
		*ptr = normalizeQueryValues(*ptr)
	case *map[string]any:
		normalizeQueryValues(*ptr)
	}
	return nil
}

// normalizeQueryValues converts generic TOML containers and integers to gojq
// types without a JSON round-trip, which could lose integer precision.
func normalizeQueryValues(value any) any {
	switch v := value.(type) {
	case int64:
		if n := int(v); int64(n) == v {
			return n
		}
		return big.NewInt(v)
	case map[string]any:
		for key, item := range v {
			v[key] = normalizeQueryValues(item)
		}
	case []map[string]any:
		items := make([]any, len(v))
		for i, item := range v {
			items[i] = normalizeQueryValues(item)
		}
		return items
	case []any:
		for i, item := range v {
			v[i] = normalizeQueryValues(item)
		}
	}
	return value
}

// Marshal serializes v as TOML. JSON-derived inputs encode all numbers as
// float64, which would otherwise render whole-valued numbers as "120.0".
// Convert whole-valued float64 values to int64 first so the TOML output
// preserves integer typing for round-trips through type-checked TOML.
func (c Codec) Marshal(v any) ([]byte, error) {
	// TOML has no null; an empty document matches how null keys are dropped.
	if v == nil {
		return []byte{}, nil
	}
	return toml.Marshal(normalizeIntegerFloats(v))
}

func normalizeIntegerFloats(val any) any {
	switch v := val.(type) {
	case *big.Int:
		// TOML has no integer type wider than int64, so keep the previous float output
		f, _ := new(big.Float).SetInt(v).Float64()
		return f
	case float64:
		if isWholeFloat(v) {
			return int64(v)
		}
		return v
	case float32:
		f := float64(v)
		if isWholeFloat(f) {
			return int64(f)
		}
		return v
	case map[string]any:
		result := make(map[string]any, len(v))
		for k, item := range v {
			result[k] = normalizeIntegerFloats(item)
		}
		return result
	case []any:
		// Keep arrays homogeneous: if any element is a non-whole float, leave
		// every float element alone so we don't emit a mixed int/float array
		// (invalid in TOML <1.0, surprising in 1.0). Otherwise normalize.
		if hasNonWholeFloat(v) {
			result := make([]any, len(v))
			for i, item := range v {
				if _, isFloat := item.(float64); isFloat {
					result[i] = item
					continue
				}
				if _, isFloat := item.(float32); isFloat {
					result[i] = item
					continue
				}
				result[i] = normalizeIntegerFloats(item)
			}
			return result
		}
		result := make([]any, len(v))
		for i, item := range v {
			result[i] = normalizeIntegerFloats(item)
		}
		return result
	default:
		return v
	}
}

func hasNonWholeFloat(items []any) bool {
	for _, item := range items {
		switch f := item.(type) {
		case float64:
			if !isWholeFloat(f) {
				return true
			}
		case float32:
			if !isWholeFloat(float64(f)) {
				return true
			}
		}
	}
	return false
}

func isWholeFloat(f float64) bool {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return false
	}
	if f != math.Trunc(f) {
		return false
	}
	// int64 range
	return f >= math.MinInt64 && f <= math.MaxInt64
}
