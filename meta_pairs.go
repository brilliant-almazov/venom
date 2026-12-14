package venom

import (
	"fmt"
	"sort"
	"strconv"
)

// MetaPair is one leaf of a meta map: nested keys joined with dots, one pair per list item.
type MetaPair struct {
	Name  string
	Value string
}

// Pairs flattens the map, keys sorted: a nested key is "parent.child", a list gives one pair per item under the same name.
func (m Meta) Pairs() []MetaPair {
	var pairs []MetaPair

	flattenMeta("", map[string]interface{}(m), &pairs)

	return pairs
}

func flattenMeta(name string, v interface{}, pairs *[]MetaPair) {
	switch t := normalizeMeta(v).(type) {
	case map[string]interface{}:
		keys := make([]string, 0, len(t))

		for k := range t {
			keys = append(keys, k)
		}

		sort.Strings(keys)

		for _, k := range keys {
			flattenMeta(metaChild(name, k), t[k], pairs)
		}

	case []interface{}:
		for _, item := range t {
			flattenMeta(name, item, pairs)
		}

	default:
		*pairs = append(*pairs, MetaPair{Name: name, Value: metaScalar(t)})
	}
}

func metaChild(parent, key string) string {
	if parent == "" {
		return key
	}

	return parent + "." + key
}

// metaScalar prints a scalar meta value: a whole number with no decimal point, nil as an empty string.
func metaScalar(v interface{}) string {
	switch t := v.(type) {
	case nil:
		return ""

	case string:
		return t

	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)

	case float32:
		return strconv.FormatFloat(float64(t), 'f', -1, 32)

	default:
		return fmt.Sprint(v)
	}
}
