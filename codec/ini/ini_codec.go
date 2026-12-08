package ini

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/JFryy/qq/codec/util"
	"github.com/mitchellh/mapstructure"
	"gopkg.in/ini.v1"
)

type Codec struct{}

func (c *Codec) Unmarshal(input []byte, v any) error {
	cfg, err := ini.Load(input)
	if err != nil {
		return fmt.Errorf("error unmarshaling INI: %w", err)
	}

	data := make(map[string]any)
	for _, section := range cfg.Sections() {
		if section.Name() == ini.DefaultSection {
			continue
		}
		sectionMap := make(map[string]any)
		for _, key := range section.Keys() {
			sectionMap[key.Name()] = util.ParseValue(key.Value())
		}
		data[section.Name()] = sectionMap
	}

	return mapstructure.Decode(data, v)
}

func (c *Codec) Marshal(v any) ([]byte, error) {
	data, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("input data is not a map")
	}

	cfg := ini.Empty()
	defaultSection := cfg.Section("")

	for _, section := range slices.Sorted(maps.Keys(data)) {
		sectionValue := data[section]
		sectionMap, ok := sectionValue.(map[string]any)
		if !ok {
			// Handle scalar values by putting them in the default section
			if err := validateValue(sectionValue, section); err != nil {
				return nil, err
			}
			_, err := defaultSection.NewKey(section, fmt.Sprint(sectionValue))
			if err != nil {
				return nil, err
			}
			continue
		}

		sec, err := cfg.NewSection(section)
		if err != nil {
			return nil, err
		}

		for _, key := range slices.Sorted(maps.Keys(sectionMap)) {
			value := sectionMap[key]
			if err := validateValue(value, section+"."+key); err != nil {
				return nil, err
			}
			_, err := sec.NewKey(key, fmt.Sprint(value))
			if err != nil {
				return nil, err
			}
		}
	}

	var b strings.Builder
	_, err := cfg.WriteTo(&b)
	if err != nil {
		return nil, fmt.Errorf("error writing INI data: %w", err)
	}
	return []byte(b.String()), nil
}

func validateValue(value any, key string) error {
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Invalid:
		return fmt.Errorf("ini: cannot represent null at key %q", key)
	case reflect.Array, reflect.Slice:
		if v.Len() == 0 {
			return fmt.Errorf("ini: cannot represent empty array at key %q", key)
		}
	case reflect.Map:
		if v.Len() == 0 {
			return fmt.Errorf("ini: cannot represent empty object at key %q", key)
		}
	}
	return nil
}
