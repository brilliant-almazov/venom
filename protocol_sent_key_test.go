package venom

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestProtocolSentKey checks the column «key in the tested call» for a key `name=value` and for a label key: a label
// with no "=" is judged by the ids it names, so a call that carried them prints sent.
func TestProtocolSentKey(t *testing.T) {
	call := &TestStepResult{Interpolated: []byte("type: http\nmethod: GET\nurl: http://gw/v1/tasks/42/keywords/7/meta?days=7\n")}
	precondition := &TestStepResult{}

	cases := []struct {
		name string
		key  string
		want string
	}{
		{name: "name=value carried", key: "task_id=42", want: "`42` " + protocolKeySent},
		{name: "name=value absent", key: "task_id=99", want: "`99` " + protocolKeyNotSent},
		{name: "label naming a carried id", key: "first entity of task 42", want: "`42` " + protocolKeySent},
		{name: "label naming two carried ids", key: "keyword 7 of task 42", want: "`7 42` " + protocolKeySent},
		{name: "label naming an absent id", key: "first entity of task 99", want: "`99` " + protocolKeyNotSent},
		{name: "label with no id", key: "first entity", want: "`first entity` " + protocolKeyNotSent},
		{name: "empty value", key: "task_id=", want: "`` " + protocolKeyNotSent},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Contains(t, protocolSentKey(c.key, call, precondition), c.want)
		})
	}

	assert.Equal(t, "no tested call", protocolSentKey("task_id=42", nil, precondition))
	assert.Equal(t, "no tested call", protocolSentKey("task_id=42", precondition, precondition))
}
