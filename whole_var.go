package venom

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/ovh/venom/interpolate"
)

const (
	dumpTypeSuffix = ".__Type__"
	dumpTypeMap    = "Map"
	dumpTypeArray  = "Array"
	stepPasses     = 10
)

var wholeVarRegex = regexp.MustCompile(`^\{\{\s*\.([A-Za-z0-9_.\-]+)\s*\}\}$`)

var bareWholeVarRegex = regexp.MustCompile(`(?m)^([ \t]*(?:-[ \t]+)?(?:-[ \t]+|[^\s"'#\-{][^:#{]*:[ \t]+))(\{\{\s*\.[A-Za-z0-9_.\-]+\s*\}\})[ \t]*$`)

type stepInterpolation struct {
	vars map[string]string
}

func quoteBareWholeVars(content string) string {
	return bareWholeVarRegex.ReplaceAllString(content, `$1"$2"`)
}

func (tc *TestCase) keepDeclaredVars() {
	if tc.declaredVars != nil {
		return
	}

	tc.declaredVars = tc.Vars.Clone()

	if tc.declaredVars == nil {
		tc.declaredVars = H{}
	}
}

func interpolateStep(raw json.RawMessage, vars map[string]string) (string, error) {
	step, err := decodeNumbered(raw)
	if err != nil {
		return "", err
	}

	filled, err := stepInterpolation{vars: vars}.node(step)
	if err != nil {
		return "", err
	}

	var out bytes.Buffer

	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(filled); err != nil {
		return "", err
	}

	return strings.TrimRight(out.String(), "\n"), nil
}

func (s stepInterpolation) node(node interface{}) (interface{}, error) {
	switch value := node.(type) {
	case string:
		return s.leaf(value)

	case map[string]interface{}:
		return s.object(value)

	case []interface{}:
		for i, child := range value {
			next, err := s.node(child)
			if err != nil {
				return nil, err
			}

			value[i] = next
		}

		return value, nil

	default:
		return node, nil
	}
}

func (s stepInterpolation) object(value map[string]interface{}) (interface{}, error) {
	out := make(map[string]interface{}, len(value))

	for k, child := range value {
		key, err := s.text(k)
		if err != nil {
			return nil, err
		}

		next, err := s.node(child)
		if err != nil {
			return nil, err
		}

		out[key] = next
	}

	return out, nil
}

func (s stepInterpolation) leaf(text string) (interface{}, error) {
	structure, ok := s.whole(text)
	if ok {
		return structure, nil
	}

	return s.text(text)
}

func (s stepInterpolation) text(text string) (string, error) {
	out := text

	for i := 0; i < stepPasses && strings.Contains(out, "{{"); i++ {
		next, err := interpolate.Do(out, s.vars)
		if err != nil {
			return "", err
		}

		if next == out {
			break
		}

		out = next
	}

	return out, nil
}

func (s stepInterpolation) whole(text string) (interface{}, bool) {
	match := wholeVarRegex.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil {
		return nil, false
	}

	kind := s.vars[match[1]+dumpTypeSuffix]

	if kind != dumpTypeMap && kind != dumpTypeArray {
		return nil, false
	}

	structure, err := decodeNumbered([]byte(s.vars[match[1]]))
	if err != nil {
		return nil, false
	}

	return structure, true
}

func decodeNumbered(raw []byte) (interface{}, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	var out interface{}

	if err := decoder.Decode(&out); err != nil {
		return nil, err
	}

	return out, nil
}
