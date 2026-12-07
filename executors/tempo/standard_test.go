package tempo

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// gatewayTrace is one gateway span answering code with OTLP status error and gateway.error.source=source.
func gatewayTrace(code int, source string) []byte {
	return []byte(fmt.Sprintf(`{"batches":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-gateway"}}]},
 "scopeSpans":[{"spans":[{"spanId":"a","name":"POST /v1/x","startTimeUnixNano":"1","endTimeUnixNano":"2",
  "status":{"code":2,"message":"rejected"},
  "attributes":[{"key":"http.response.status_code","value":{"intValue":"%d"}},
   {"key":"gateway.error.source","value":{"stringValue":"%s"}}]}]}]}]}`, code, source))
}

// A 4xx the gateway gave itself is a standard answer: no culprit, no failed point, ✅ in the tree and the span lines.
// A 5xx of the gateway and a 4xx from another source stay failures.
func TestGatewayStandardAnswer(t *testing.T) {
	for _, code := range []int{400, 401, 403, 404, 409, 422, 429} {
		body := gatewayTrace(code, gatewaySource)
		_, _, ok := Culprit(body)
		assert.False(t, ok, "%d", code)
		for _, p := range Points(body) {
			assert.False(t, p.Failed, "%d", code)
		}
		assert.NotContains(t, Render("t", "tempo", body), "❌", "%d", code)
		assert.NotContains(t, strings.Join(SpanLines(body), "\n"), "❌", "%d", code)
	}

	for _, tc := range []struct {
		code   int
		source string
	}{{500, gatewaySource}, {502, gatewaySource}, {503, gatewaySource}, {404, "upstream"}} {
		body := gatewayTrace(tc.code, tc.source)
		service, _, ok := Culprit(body)
		assert.True(t, ok, "%d %s", tc.code, tc.source)
		assert.Equal(t, "svc-gateway", service)
		assert.Contains(t, Render("t", "tempo", body), "problem: OTLP ERROR · http "+fmt.Sprint(tc.code))
		assert.Contains(t, strings.Join(SpanLines(body), "\n"), "❌ rejected")
	}
}
