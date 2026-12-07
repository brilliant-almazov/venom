package venom

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A gateway 4xx is neither a pass nor a failure by itself: the goal of the testcase decides. A case that sends a wrong
// input and expects the 422 is ok; a case that sends a correct input and expects 200 but gets 422 is failed. The
// owner's rule: if the scenario causes the error, it is not an error of the scenario; a correct payload that gets an
// error is an error.
func TestProtocolOutcomeByCaseGoal(t *testing.T) {
	dir := runProtocolSuite(t, `name: suite
testcases:
- name: expects-422
  steps:
  - type: gateway
    code: 422
    trace_dir: %[1]s
    assertions:
    - result.statuscode ShouldEqual 422
- name: correct-input-got-422
  steps:
  - type: gateway
    code: 422
    trace_dir: %[1]s
    assertions:
    - result.statuscode ShouldEqual 200
`, false)

	for name, outcome := range map[string]string{"expects-422": protocolOutcomeOK, "correct-input-got-422": protocolOutcomeFailed} {
		_, err := os.Stat(filepath.Join(dir, "suite", protocolFileName(name)+protocolOutcomeSep+outcome+".md"))
		assert.NoError(t, err, "%s is %s", name, outcome)
	}
}
