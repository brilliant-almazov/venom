package venom

import "fmt"

// metaSkipReason is the skip reason of a testcase whose meta does not match a --meta expression.
const metaSkipReason = "meta: does not match --meta %s"

// selectByMeta skips, in every testsuite, the testcases whose merged meta does not match every --meta expression
// (AND). A skipped testcase does not run and does not fail. No expression skips nothing.
func (v *Venom) selectByMeta() error {
	if len(v.MetaFilters) == 0 {
		return nil
	}

	filters, err := parseMetaFilters(v.MetaFilters)
	if err != nil {
		return err
	}

	for i := range v.Tests.TestSuites {
		ts := &v.Tests.TestSuites[i]

		for j := range ts.TestCases {
			skipByMeta(&ts.TestCases[j], filters)
		}
	}

	return nil
}

func skipByMeta(tc *TestCase, filters []metaFilter) {
	f, mismatch := firstMismatch(tc.Meta, filters)
	if !mismatch {
		return
	}

	tc.Status = StatusSkip
	tc.Skipped = append(tc.Skipped, Skipped{Value: fmt.Sprintf(metaSkipReason, f.text)})
}
