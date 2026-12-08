package interpolate

import (
	"encoding/json"
	"strconv"
	"strings"
)

const (
	dumpTypeKey   = "__Type__"
	dumpTypeMap   = "Map"
	dumpTypeArray = "Array"
)

type structuredEncoder struct {
	encode   func(interface{}) string
	fallback interface{}
}

func (s structuredEncoder) call(ps ...interface{}) interface{} {
	if len(ps) == 1 {
		structure, escaped, ok := structureOf(ps[0])
		if ok {
			return escapedAs(s.encode(structure), escaped)
		}
	}

	return s.fallback.(func(...interface{}) interface{})(ps...)
}

func structureOf(arg interface{}) (interface{}, bool, bool) {
	switch value := arg.(type) {
	case *val:
		return value.structure()

	case val:
		return value.structure()

	default:
		return nil, false, false
	}
}

func (v val) structure() (interface{}, bool, bool) {
	kind, _ := v[dumpTypeKey].(string)
	text, isText := v["_"].(string)

	if !isText || (kind != dumpTypeMap && kind != dumpTypeArray) {
		return nil, false, false
	}

	out, ok := decodeJSON(text)
	if ok {
		return out, false, true
	}

	unquoted, err := strconv.Unquote(`"` + text + `"`)
	if err != nil {
		return nil, false, false
	}

	out, ok = decodeJSON(unquoted)

	return out, true, ok
}

func decodeJSON(text string) (interface{}, bool) {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()

	var out interface{}

	if decoder.Decode(&out) != nil {
		return nil, false
	}

	return out, true
}

func escapedAs(text string, escaped bool) string {
	if !escaped {
		return text
	}

	quoted := strconv.Quote(text)

	return quoted[1 : len(quoted)-1]
}
