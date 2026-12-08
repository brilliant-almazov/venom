package venom

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type valueRecorder struct {
	mu   *sync.Mutex
	seen *[]interface{}
}

func (r valueRecorder) Run(_ context.Context, step TestStep) (interface{}, error) {
	r.mu.Lock()
	*r.seen = append(*r.seen, step["value"])
	r.mu.Unlock()

	return map[string]interface{}{"value": step["value"]}, nil
}

func runRecorded(t *testing.T, suite string) []interface{} {
	dir := t.TempDir()
	file := filepath.Join(dir, "suite.yml")
	require.NoError(t, os.WriteFile(file, []byte(suite), 0o644))

	testLoggerOnce.Do(func() {
		InitTestLogger(t)
	})

	var seen []interface{}

	v := New()
	v.RegisterExecutorBuiltin("recorder", valueRecorder{mu: &sync.Mutex{}, seen: &seen})
	v.OutputDir = dir
	ctx := context.Background()
	require.NoError(t, v.Parse(ctx, []string{file}))
	require.NoError(t, v.Process(ctx, []string{file}))

	return seen
}

func TestMapVarKeepsItsStructure(t *testing.T) {
	seen := runRecorded(t, `name: suite
vars:
  payload:
    a: 1
    rows:
      - id: 1
testcases:
- name: maps
  vars:
    cpayload:
      b: 2
      xml: <a x="1"/>
    plain: hello
  steps:
  - type: recorder
    value: '{{.payload | toJSON}}'
  - type: recorder
    value: '{{.cpayload | toJSON}}'
  - type: recorder
    value: {{.payload}}
  - type: recorder
    value: {{.cpayload}}
  - type: recorder
    value: '{{.plain}}'
  - type: recorder
    value: '{{ toJson .payload }}'
`)
	require.Len(t, seen, 6)
	assert.JSONEq(t, `{"a":1,"rows":[{"id":1}]}`, seen[5].(string), "toJson of a suite map var is its JSON")

	assert.JSONEq(t, `{"a":1,"rows":[{"id":1}]}`, seen[0].(string), "toJSON of a suite map var is its JSON")
	assert.JSONEq(t, `{"b":2,"xml":"<a x=\"1\"/>"}`, seen[1].(string), "toJSON of a testcase map var is its JSON")
	assert.Equal(t, map[string]interface{}{"a": float64(1), "rows": []interface{}{map[string]interface{}{"id": float64(1)}}}, seen[2])
	assert.Equal(t, map[string]interface{}{"b": float64(2), "xml": `<a x="1"/>`}, seen[3], "a testcase map var as a whole")
	assert.Equal(t, "hello", seen[4], "a testcase var is interpolated")
}

func TestReadableVarEncodedByTheStep(t *testing.T) {
	seen := runRecorded(t, `name: suite
testcases:
- name: encoded
  vars:
    xml: |-
      <order id="7">
        <item>two</item>
      </order>
  steps:
  - type: recorder
    value: '{{.xml | gzip | b64enc}}'
    vars:
      body:
        from: value
  - type: recorder
    value: '{{.body | b64dec | gunzip}}'
`)
	require.Len(t, seen, 2)
	assert.NotContains(t, seen[0], "<")
	assert.Equal(t, "<order id=\"7\">\n  <item>two</item>\n</order>", seen[1])
}

func TestMapVarThroughToJSONRoundTrips(t *testing.T) {
	declared := `{"n":12,"f":1.5,"s":"q\"t","list":[1,{"deep":true}],"none":null}`

	var payload map[string]interface{}

	require.NoError(t, json.Unmarshal([]byte(declared), &payload))

	vars, err := DumpStringPreserveCase(H{"payload": payload})
	require.NoError(t, err)

	out, err := interpolateStep(json.RawMessage(`{"value":"{{.payload | toJSON}}"}`), vars)
	require.NoError(t, err)

	var step map[string]string

	require.NoError(t, json.Unmarshal([]byte(out), &step))
	assert.JSONEq(t, declared, step["value"])
}
