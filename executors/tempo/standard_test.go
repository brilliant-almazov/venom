package tempo

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// gatewayTrace is one gateway span answering code with OTLP status error and gateway.error.source=gateway.
func gatewayTrace(code int) []byte {
	return []byte(fmt.Sprintf(`{"batches":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-gateway"}}]},
 "scopeSpans":[{"spans":[{"spanId":"a","name":"GET /v1/tools/content/tasks","startTimeUnixNano":"1","endTimeUnixNano":"2",
  "status":{"code":2,"message":"rejected"},
  "attributes":[{"key":"http.response.status_code","value":{"intValue":"%d"}},
   {"key":"gateway.error.source","value":{"stringValue":"gateway"}}]}]}]}]}`, code))
}

// The trace states a gateway answer as it is, 4xx and 5xx alike: no code of the gateway is a pass or a failure by
// itself, the goal of the testcase decides (TestProtocolOutcomeByCaseGoal in the venom package).
func TestGatewayAnswerAsItIs(t *testing.T) {
	for _, code := range []int{422, 404, 500, 503} {
		body := gatewayTrace(code)
		service, _, ok := Culprit(body)
		assert.True(t, ok, "%d", code)
		assert.Equal(t, "svc-gateway", service)
		assert.Contains(t, Render("t", "tempo", body), "problem: OTLP ERROR · http "+fmt.Sprint(code))
		assert.Contains(t, strings.Join(SpanLines(body), "\n"), "❌ rejected")
	}
}
