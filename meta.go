package venom

import (
	"fmt"
	"strings"
)

// Meta is the free-form `meta:` map of a testsuite or a testcase: any key, any number of keys, any value type
// (string, number, bool, list, nested map). No key is reserved or required.
type Meta map[string]interface{}

// mergeMeta returns the meta of a testcase: the map of its testsuite, then its own keys over it. Nil when both are empty.
func mergeMeta(suite, own Meta) Meta {
	if len(suite) == 0 && len(own) == 0 {
		return nil
	}

	merged := make(Meta, len(suite)+len(own))

	for k, v := range suite {
		merged[k] = normalizeMeta(v)
	}

	for k, v := range own {
		merged[k] = normalizeMeta(v)
	}

	return merged
}

// normalizeMeta turns the map[interface{}]interface{} a YAML decoder may give into map[string]interface{}, at any depth,
// so the JSON report, the flattening and the selection read one form.
func normalizeMeta(v interface{}) interface{} {
	switch t := v.(type) {
	case map[interface{}]interface{}:
		m := make(map[string]interface{}, len(t))

		for k, val := range t {
			m[fmt.Sprint(k)] = normalizeMeta(val)
		}

		return m

	case map[string]interface{}:
		m := make(map[string]interface{}, len(t))

		for k, val := range t {
			m[k] = normalizeMeta(val)
		}

		return m

	case Meta:
		return normalizeMeta(map[string]interface{}(t))

	case []interface{}:
		l := make([]interface{}, len(t))

		for i, val := range t {
			l[i] = normalizeMeta(val)
		}

		return l

	default:
		return v
	}
}

// lookup finds the value of a dotted key: the path through nested maps first, then the key as written.
func (m Meta) lookup(key string) (interface{}, bool) {
	var cur interface{} = map[string]interface{}(m)

	for _, part := range strings.Split(key, ".") {
		mm, ok := normalizeMeta(cur).(map[string]interface{})
		if !ok {
			return m.literal(key)
		}

		if cur, ok = mm[part]; !ok {
			return m.literal(key)
		}
	}

	return normalizeMeta(cur), true
}

// literal finds a top-level key holding dots as written.
func (m Meta) literal(key string) (interface{}, bool) {
	v, ok := m[key]

	return normalizeMeta(v), ok
}
