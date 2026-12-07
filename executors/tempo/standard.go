package tempo

import "strconv"

// httpStatusKeys name the HTTP status code of a span: the semantic conventions after and before 1.20.
var httpStatusKeys = []string{"http.response.status_code", "http.status_code"}

// httpStatus is the HTTP status code of a span, 0 when it has none. The trace states the code as it is: whether a 4xx
// is right or wrong is decided by the goal of the testcase (its assertions), never by the trace. The owner's rule:
// it all depends on the scenario.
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
