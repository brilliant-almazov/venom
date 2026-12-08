package interpolate

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var envelopeVars = map[string]string{
	"rk":                "orders.created",
	"msg":               `{"id":7,"tags":["a"]}`,
	"msg.__Type__":      "Map",
	"msg.__Len__":       "2",
	"msg.id":            "7",
	"msg.tags":          `["a"]`,
	"msg.tags.__Type__": "Array",
	"msg.tags.tags0":    "a",
}

func TestDictWithANestedMapVarPipedToJSON(t *testing.T) {
	out, err := Do(`{{ dict "routing_key" .rk "payload" (.msg | toJSON) "payload_encoding" "string" | toJSON }}`, envelopeVars)
	require.NoError(t, err)

	var envelope map[string]interface{}

	require.NoError(t, json.Unmarshal([]byte(out), &envelope), out)
	assert.Equal(t, "orders.created", envelope["routing_key"])
	assert.Equal(t, "string", envelope["payload_encoding"])

	payload, ok := envelope["payload"].(string)
	require.True(t, ok, "payload is the JSON text of the var")
	assert.JSONEq(t, `{"id":7,"tags":["a"]}`, payload)
}

func TestDictKeepsAMapVarAsItsStructure(t *testing.T) {
	out, err := Do(`{{ dict "payload" .msg | toJSON }}`, envelopeVars)
	require.NoError(t, err)
	assert.JSONEq(t, `{"payload":{"id":7,"tags":["a"]}}`, out)
}

func TestDictWithAMissingLastValue(t *testing.T) {
	out, err := Do(`{{ dict "a" | toJSON }}`, nil)
	require.NoError(t, err)
	assert.JSONEq(t, `{"a":""}`, out)
}
