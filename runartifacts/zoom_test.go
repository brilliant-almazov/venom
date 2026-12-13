package runartifacts

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ovh/venom"
)

// emptyBar is the bar of a block where every testcase failed.
const emptyBar = "[░░░░░░░░░░░░░░░░░░░░] 0 %"

// noTestcaseBar is the bar of a block with no testcase: all not-run.
const noTestcaseBar = "[····················] 0 %"

func TestProgress(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    count
		want string
	}{
		{"largest remainder", count{all: 88, ok: 80, notOK: 8}, "[██████████████████░░] 91 %"},
		{"three glyphs", count{all: 10, ok: 5, partial: 3, notOK: 2}, "[██████████▒▒▒▒▒▒░░░░] 50 %"},
		{"a share gets a cell", count{all: 100, ok: 1, notOK: 99}, "[█░░░░░░░░░░░░░░░░░░░] 1 %"},
		{"partial from the largest", count{all: 100, ok: 98, partial: 1, notOK: 1}, "[██████████████████▒░] 98 %"},
		{"half up", count{all: 8, ok: 1, notOK: 7}, "[███░░░░░░░░░░░░░░░░░] 13 %"},
		{"no testcase", count{}, noTestcaseBar},
		{"every testcase ok", count{all: 3, ok: 3}, "[████████████████████] 100 %"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := progress(tc.c)
			assert.Equal(t, tc.want, got)
			cells := strings.TrimSuffix(strings.SplitN(got, "]", 2)[0], "[")
			assert.Equal(t, barCells, len([]rune(strings.TrimPrefix(cells, "["))))
		})
	}
}

func TestRunBefore(t *testing.T) {
	assert.True(t, runBefore("2026-11/17-9", "2026-11/17-13"))
	assert.True(t, runBefore("2026-10/30-2", "2026-11/1-1"))
	assert.False(t, runBefore("2026-11/17-13", "2026-11/17-13"))
	assert.False(t, runBefore("2026-11/17-16", "2026-11/17-14"))
}

// A REPORT.md before the bars, as the runs 17-13…17-16 carry it, and one with them read the same.
func TestReadReport(t *testing.T) {
	old := "# Run report\n\n- verdict: ❌ 35/88\n- testcases: 88 testcases · ✅ 35 · ❌ 53 · ⏸ 0 · ok 40% · partial 10% · failed 50%\n" +
		"\n## Paths\n\n| path | folder | testcases | verdict | scheme |\n| -- | -- | -- | -- | -- |\n" +
		"| rows | `scenarios/alpha/rows` | 4 testcases · ✅ 3 · ❌ 1 · ⏸ 0 · ok 75% · partial 0% · failed 25% | ❌ 3/4 | [rows](x) |\n" +
		"\n## Testsuites\n\n| testsuite | protocols | testcases | verdict | fix in |\n| -- | -- | -- | -- | -- |\n" +
		"| TC-01 a \\| b | [x/](x) | 2 testcases · ✅ 2 · ❌ 0 · ⏸ 0 · ok 100% · partial 0% · failed 0% | ✅ 2/2 | — |\n" +
		"\n## Schemes\n\n| slice | scheme | verdict | share |\n| -- | -- | -- | -- |\n| path | [rows](x) | ❌ 9/9 | ok 1% |\n"

	run := readReport("2026-11/17-13", old)
	assert.Equal(t, count{all: 88, passed: 35, failed: 53, ok: 35, partial: 9, notOK: 44}, run.total)
	assert.Equal(t, count{all: 4, passed: 3, failed: 1, ok: 3, notOK: 1}, run.paths["rows"])
	assert.Equal(t, count{all: 2, passed: 2, ok: 2}, run.suites["TC-01 a | b"])
	assert.Len(t, run.paths, 1)
}

// trace is a Tempo trace of the gateway calling the orders server, which writes a table and publishes, and its
// worker consuming the queue.
const trace = `{"batches":[` +
	`{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-gateway"}}]},"scopeSpans":[{"spans":[` +
	`{"spanId":"a","name":"POST /api/accounts","kind":"SPAN_KIND_SERVER","startTimeUnixNano":"1","endTimeUnixNano":"9","attributes":[` +
	`{"key":"http.request.method","value":{"stringValue":"POST"}},{"key":"http.route","value":{"stringValue":"/api/accounts"}}]},` +
	`{"spanId":"b","parentSpanId":"a","name":"orders.v1.Accounts/Create","kind":3,"startTimeUnixNano":"2","endTimeUnixNano":"8",` +
	`"attributes":[{"key":"rpc.method","value":{"stringValue":"orders.v1.Accounts/Create"}}]}]}]},` +
	`{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-orders-server"}}]},"scopeSpans":[{"spans":[` +
	`{"spanId":"c","parentSpanId":"b","name":"orders.v1.Accounts/Create","kind":2,"startTimeUnixNano":"3","endTimeUnixNano":"7",` +
	`"status":{"code":"STATUS_CODE_ERROR","message":"boom"},` +
	`"attributes":[{"key":"rpc.method","value":{"stringValue":"orders.v1.Accounts/Create"}}]},` +
	`{"spanId":"d","parentSpanId":"c","name":"INSERT","kind":3,"startTimeUnixNano":"4","endTimeUnixNano":"5","attributes":[` +
	`{"key":"db.query.text","value":{"stringValue":"INSERT INTO account (id) VALUES ($1)"}}]},` +
	`{"spanId":"e","parentSpanId":"c","name":"publish","kind":4,"startTimeUnixNano":"5","endTimeUnixNano":"6","attributes":[` +
	`{"key":"messaging.destination.name","value":{"stringValue":"orders.account.created"}}]}]}]},` +
	`{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-orders-worker"}}]},"scopeSpans":[{"spans":[` +
	`{"spanId":"f","parentSpanId":"e","name":"consume","kind":5,"startTimeUnixNano":"6","endTimeUnixNano":"7","attributes":[` +
	`{"key":"messaging.destination.name","value":{"stringValue":"orders.account.created"}}]}]}]}]}`

// suiteOfZoom is a testsuite of an http call with its trace and an sql check, the second testcase failed.
func suiteOfZoom(t *testing.T, root string) *venom.TestSuite {
	traces := filepath.Join(root, "saved")
	require.NoError(t, os.MkdirAll(traces, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(traces, traceOK+".md"), []byte("tree"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(traces, traceOK+".json"), []byte(trace), 0o644))

	http := call(venom.StatusPass, 201, traceOK, traces)
	http.ComputedVars["result.request.method"] = "POST"
	http.ComputedVars["result.request.url"] = "https://gw.stand/api/accounts"
	http.Interpolated = []byte("type: http\ntrace_dir: " + traces + "\nassertions:\n  - result.statuscode ShouldEqual 201\n")
	sql := venom.TestStepResult{Name: "row", Status: venom.StatusPass, Number: 2,
		Interpolated: []byte("type: sql\ndriver: postgres\ndsn: postgres://u:secret@db:5432/orders\ncommands:\n" +
			"  - |\n    SELECT id\n    FROM account\n    WHERE id = 1\nassertions:\n  - result.queries.__len__ ShouldEqual 1\n")}
	failedSQL := sql
	failedSQL.Status = venom.StatusFail
	failedSQL.Errors = []venom.Failure{{Value: "expected 1 got 0"}}

	ts := &venom.TestSuite{Name: "TC-03-01 accounts", ShortName: "TC-03-01-accounts",
		Filepath: filepath.Join(root, "scenarios", "accounts", "TC-03-01-accounts.yml")}
	ts.TestCases = []venom.TestCase{
		{TestCaseInput: venom.TestCaseInput{Name: "TC-03-01-01 create"}, Status: venom.StatusPass,
			TestStepResults: []venom.TestStepResult{http, sql}},
		{TestCaseInput: venom.TestCaseInput{Name: "TC-03-01-02 row"}, Status: venom.StatusFail,
			TestStepResults: []venom.TestStepResult{failedSQL}},
	}

	return ts
}

// The zoom set is in schemes/ of the run folder after every finished testcase, with the history of the earlier runs of
// the set, the nodes of the steps, the processes of the traces and every step down to its SQL text.
func TestZoomSet(t *testing.T) {
	root := t.TempDir()
	runs := filepath.Join(root, "cases", "alpha", "runs", "2026-11")
	past := "# Run report\n\n- verdict: ❌ 0/2\n- testcases: 2 testcases · ✅ 0 · ❌ 2 · ⏸ 0 · ok 0% · partial 0% · failed 100%\n" +
		"\n## Testsuites\n\n| testsuite | protocols | testcases | verdict | fix in |\n| -- | -- | -- | -- | -- |\n" +
		"| TC-03-01 accounts | [x/](x) | 2 testcases · ✅ 0 · ❌ 2 · ⏸ 0 · ok 0% · partial 0% · failed 100% | ❌ 0/2 | — |\n"
	require.NoError(t, os.MkdirAll(filepath.Join(runs, "17-9"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(runs, "17-9", ReportFile), []byte(past), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(runs, "17-20"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(runs, "17-20", ReportFile), []byte(past), 0o644))

	ts := suiteOfZoom(t, root)
	run := filepath.Join(runs, "17-13")
	w := New(run)
	ctx := context.Background()
	read := func(rel string) string {
		body, err := os.ReadFile(filepath.Join(run, SchemesDir, rel))
		require.NoError(t, err, rel)

		return string(body)
	}

	w.Plan(&venom.Tests{TestSuites: []venom.TestSuite{*ts}})
	w.Testcase(ctx, ts, &ts.TestCases[0])
	assert.Contains(t, read(ZoomRunFile), "run 2026-11/17-13  [██████████··········] 50 %  ⏸ 1/2")

	w.Testcase(ctx, ts, &ts.TestCases[1])
	require.NoError(t, w.Finish(ctx, &venom.Tests{}))

	runText := read(ZoomRunFile)
	assert.Contains(t, runText, "2026-11/17-9              "+emptyBar+"  ❌ 0/2")
	assert.Contains(t, runText, "2026-11/17-13 (this run)  [██████████░░░░░░░░░░] 50 %  ❌ 1/2    +50.0      +1")
	assert.NotContains(t, runText, "17-20")

	system := read(ZoomSystemFile)
	assert.Contains(t, system, "├─► http gw.stand  [████████████████████] 100 %  ✅ 1/1")
	assert.Contains(t, system, "└─► sql postgres orders  [██████████░░░░░░░░░░] 50 %  ❌ 1/2  ◄ red")
	assert.Contains(t, system, "   └─ table account  ")
	assert.Contains(t, system, "| 2 | http gw.stand | sql postgres orders | 1 | ✅ 1/1 |")
	assert.Contains(t, system, "├─ in  grpc orders.v1.Accounts/Create  [████████████████████] 100 %  ✅ 1/1  ◄ red  · TC-03-01-01")
	assert.Contains(t, system, "├─ out table account written")
	assert.Contains(t, system, "└─ out queue orders.account.created")
	assert.Contains(t, system, "svc-orders-worker  [████████████████████] 100 %  ✅ 1/1\n└─ in  queue orders.account.created")
	assert.Contains(t, system, "| svc-gateway | in | http POST /api/accounts | 1 | ✅ 1/1 | [████████████████████] 100 % | 0 | TC-03-01-01 | 100 % |")
	assert.NotContains(t, system, "secret")

	suite := read(filepath.Join(ZoomSuitesDir, "TC-03-01-accounts.md"))
	assert.Contains(t, suite, "2026-11/17-9              "+emptyBar+"  ❌ 0/2")
	assert.Contains(t, suite, "│     call: POST https://gw.stand/api/accounts")
	assert.Contains(t, suite, "│     assert: result.statuscode ShouldEqual 201")
	assert.Contains(t, suite, "      sql:\n        SELECT id\n        FROM account\n        WHERE id = 1")
	assert.Contains(t, suite, "      reason: expected 1 got 0")
	assert.Contains(t, suite, "### Processes of TC-03-01-01")
	assert.Contains(t, suite, "TC-03-01-accounts.yml](../../../../../../../scenarios/accounts/TC-03-01-accounts.yml)")
	assert.Contains(t, suite, "| 1 | http | POST | `https://gw.stand/api/accounts` | ✅ | 201 |")

	path := read(filepath.Join(ZoomPathsDir, "accounts.md"))
	assert.Contains(t, path, "testsuite TC-03-01 accounts  [██████████░░░░░░░░░░] 50 %  ❌ 1/2")
	assert.Contains(t, path, "└─ TC-03-01-02 row  [░░░░░░░░░░░░░░░░░░░░] 0 %  ❌")

	index := read(IndexFile)
	assert.Contains(t, index, "- [00-run.md](00-run.md) — run · [██████████░░░░░░░░░░] 50 %  ❌ 1/2")
	assert.Contains(t, index, "  - [02-paths/accounts.md](02-paths/accounts.md) — path")
	assert.Contains(t, index, "    - [03-suites/TC-03-01-accounts.md](03-suites/TC-03-01-accounts.md) — testsuite TC-03-01 accounts")

	report, err := os.ReadFile(filepath.Join(run, ReportFile))
	require.NoError(t, err)
	assert.Contains(t, string(report), "- verdict: ❌ 1/2 · [██████████░░░░░░░░░░] 50 %")
}

// The history of a point is read from the same zoom file of the earlier run.
func TestPointHistory(t *testing.T) {
	body := "## Processes\n\n| process | direction | point | testcases | verdict | bar | failed spans | cases | history |\n" +
		"| -- | -- | -- | -- | -- | -- | -- | -- | -- |\n" +
		"| svc-gateway | in | http POST /api/accounts | 4 | ❌ 1/4 | [█████░░░░░░░░░░░░░░░] 25 % | 0 | A B C D | 25 % |\n" +
		"\n## Nodes\n\n| svc-x | in | y | 1 | ✅ 1/1 | [x] 100 % | 0 | A | 100 % |\n"
	points := readPoints(body)
	assert.Len(t, points, 1)

	key := "svc-gateway\x00in\x00http POST /api/accounts"
	assert.Equal(t, count{all: 4, passed: 1, failed: 3, ok: 1, notOK: 3}, points[key])
	assert.Equal(t, "25 % → 100 % (Δ +75.0)", pointHistory([]map[string]count{nil, points}, key, count{all: 2, ok: 2}))
}
