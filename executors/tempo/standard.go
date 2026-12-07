package tempo

import "strconv"

// gatewaySourceKey is the attribute the gateway marks its own error with; gatewaySource is its value for an answer
// the gateway gave itself.
const (
	gatewaySourceKey = "gateway.error.source"
	gatewaySource    = "gateway"
)

// httpStatusKeys name the HTTP status code of a span: the semantic conventions after and before 1.20.
var httpStatusKeys = []string{"http.response.status_code", "http.status_code"}

// httpStatus is the HTTP status code of a span, 0 when it has none.
func httpStatus(s renderSpan) int {
	for _, k := range httpStatusKeys {
		if v, ok := s.attr(k); ok {
			if n, err := strconv.Atoi(v); err == nil {
				return n
			}
		}
	}
	return 0
}

// standardAnswer: a 4xx the gateway gave itself (gateway.error.source=gateway) is a standard answer of the gateway, not
// a failure — the span is not ❌, not a problem and not a culprit; a 5xx stays a failure. The owner's rule: standard
// errors of the gateway are not counted as errors.
func standardAnswer(s renderSpan) bool {
	if v, ok := s.attr(gatewaySourceKey); !ok || v != gatewaySource {
		return false
	}
	code := httpStatus(s)
	return code >= 400 && code < 500
}
