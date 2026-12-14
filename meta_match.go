package venom

import (
	"strconv"
	"strings"
)

// matches reports whether the meta holds the key with a value the filter accepts. A list matches when one of its items
// does; "!=" matches when no item equals the value, and when the key is absent.
func (f metaFilter) matches(meta Meta) bool {
	v, ok := meta.lookup(f.key)

	if f.op == "!=" {
		return !ok || !f.anyItem(v, "=")
	}

	if !ok {
		return false
	}

	return f.anyItem(v, f.op)
}

func (f metaFilter) anyItem(v interface{}, op string) bool {
	items, isList := v.([]interface{})
	if !isList {
		return f.scalar(v, op)
	}

	for _, item := range items {
		if f.scalar(item, op) {
			return true
		}
	}

	return false
}

func (f metaFilter) scalar(v interface{}, op string) bool {
	if _, isMap := v.(map[string]interface{}); isMap {
		return false
	}

	text := metaScalar(v)

	switch op {
	case "=":
		return text == f.value || numbersEqual(text, f.value)

	case "~":
		return strings.Contains(text, f.value)

	default:
		return compareNumbers(text, f.value, op)
	}
}

func numbersEqual(a, b string) bool {
	return compareNumbers(a, b, "=")
}

// compareNumbers applies op to a and b read as numbers; false when either is not a number.
func compareNumbers(a, b, op string) bool {
	x, errA := strconv.ParseFloat(strings.TrimSpace(a), 64)
	y, errB := strconv.ParseFloat(strings.TrimSpace(b), 64)

	if errA != nil || errB != nil {
		return false
	}

	switch op {
	case "=":
		return x == y

	case ">=":
		return x >= y

	case "<=":
		return x <= y

	case ">":
		return x > y

	case "<":
		return x < y

	default:
		return false
	}
}
