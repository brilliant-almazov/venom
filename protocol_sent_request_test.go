package venom

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A user executor step declares no body: the request block shows the message its grpc call sent, the optional field
// given by the step among it (issue #38).
func TestProtocolSentRequestOfUserExecutor(t *testing.T) {
	r := &TestStepResult{
		Interpolated: []byte("type: create_item\nkind: KIND_SUB\nnote: set\n"),
		ComputedVars: H{
			"result.request.kind": "KIND_SUB",
			"result.request.note": "set",
			"result.code":         "0",
		},
	}

	block := protocolRequestBlock(r)
	assert.Contains(t, block, "- executor: create_item\n")
	assert.Contains(t, block, "- sent request:\n  - kind: KIND_SUB\n  - note: set\n")
}

// A step with a body of its own keeps showing that body only.
func TestProtocolSentRequestSkippedWithBody(t *testing.T) {
	r := &TestStepResult{
		Interpolated: []byte("type: grpc\ndata:\n  kind: KIND_SUB\n"),
		ComputedVars: H{"result.request.kind": "KIND_SUB"},
	}

	assert.NotContains(t, protocolRequestBlock(r), "- sent request:")
}
