package runartifacts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ovh/venom"
)

const (
	traceOK   = "0af7651916cd43dd8448eb211c80319c"
	traceLost = "4bf92f3577b34da6a3ce929d0e0e4736"
)

// scheme is a template of the testsuite set with every form of anchor.
const scheme = `gateway ──► orders   ⟦*:orders⟧
S-001: ⟦S-001⟧ hop ⟦S-001:orders⟧ reason ⟦S-001:orders:reason⟧ ⟦S-001:protocol⟧ ⟦S-001:trace⟧
S-002: ⟦S-002⟧ hop ⟦S-002:orders⟧ reason ⟦S-002:orders:reason⟧ ⟦S-002:trace⟧
S-404: ⟦S-404⟧ ⟦S-404:orders:reason⟧
`

func call(status venom.Status, code int, trace, traceDir string, errs ...string) venom.TestStepResult {
	r := venom.TestStepResult{
		Name:   "call",
		Status: status,
		ComputedVars: venom.H{
			"result.statuscode": code,
			"result.trace_id":   trace,
		},
		Interpolated: []byte("type: http\ntrace_dir: " + traceDir + "\n"),
		ComputedInfo: []string{"hop: orders"},
	}

	for _, e := range errs {
		r.Errors = append(r.Errors, venom.Failure{Value: e})
	}

	return r
}

func TestRunFolder(t *testing.T) {
	root := t.TempDir()
	traces := filepath.Join(root, "saved")
	suiteFile := filepath.Join(root, "cases", "orders", "a", "suite.yml")
	require.NoError(t, os.MkdirAll(traces, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "cases", "orders", SchemesDir, "1-system"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(traces, traceOK+".md"), []byte("svc-orders ✅"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "cases", "orders", SchemesDir, "1-system", "system.md"), []byte(scheme), 0o644))

	ts := &venom.TestSuite{Name: "orders", ShortName: "orders", Filepath: suiteFile}
	ts.TestCases = []venom.TestCase{
		{TestCaseInput: venom.TestCaseInput{Name: "S-001 create"}, Status: venom.StatusPass,
			TestStepResults: []venom.TestStepResult{call(venom.StatusPass, 200, traceOK, traces)}},
		{TestCaseInput: venom.TestCaseInput{Name: "S-002 conflict"}, Status: venom.StatusFail,
			TestStepResults: []venom.TestStepResult{call(venom.StatusFail, 409, traceLost, traces, "expected 200 got 409")}},
	}

	run := filepath.Join(root, "run")
	w := New(run)
	ctx := context.Background()

	for i := range ts.TestCases {
		w.BeforeVerdict(ctx, ts, &ts.TestCases[i])
		w.Testcase(ctx, ts, &ts.TestCases[i])
	}

	require.NoError(t, w.Finish(ctx, &venom.Tests{}))

	read := func(rel string) string {
		body, err := os.ReadFile(filepath.Join(run, rel))
		require.NoError(t, err, rel)

		return string(body)
	}

	assert.Contains(t, read("protocols/partial-orders/S-001-ok-create.md"), "svc-orders ✅")
	assert.Contains(t, read("protocols/partial-orders/S-002-failed-conflict.md"), "- warning: trace not saved: "+traceLost)
	assert.Equal(t, "svc-orders ✅", read("protocols/traces/"+traceOK+".md"))

	index := read("protocols/INDEX.md")
	assert.Contains(t, index, "| orders | S-001 create | ✅ 200 | [0af76519](traces/"+traceOK+".md) | [protocol](partial-orders/S-001-ok-create.md) |")
	assert.Contains(t, index, "| orders | S-002 conflict | ❌ 409 | trace not saved `"+traceLost+"` | [protocol](partial-orders/S-002-failed-conflict.md) |")

	filled := read("schemes/1-system/system.md")
	assert.Equal(t, "gateway ──► orders   ❌ 1/2\n"+
		"S-001: ✅ 200 `0af76519` hop ✅ 200 `0af76519` reason — [protocol](../../protocols/partial-orders/S-001-ok-create.md) [0af76519](../../protocols/traces/"+traceOK+".md)\n"+
		"S-002: ❌ 409 `4bf92f35` hop ❌ 409 `4bf92f35` reason expected 200 got 409 trace not saved `"+traceLost+"`\n"+
		"S-404: ⏸ not run\n", filled)
}

// The schemes live with the case set, not with the testsuites: <set>/schemes for a run folder <set>/runs/<YYYY-MM>/<DD-n>;
// a case is found by the row id at the start of its testsuite name too.
func TestSchemesOfTheCaseSet(t *testing.T) {
	root := t.TempDir()
	set := filepath.Join(root, "cases", "alpha")
	require.NoError(t, os.MkdirAll(filepath.Join(set, SchemesDir, "3-cases"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(set, SchemesDir, "3-cases", "TC-01-02.md"), []byte("⟦TC-01-02⟧ ⟦TC-01-02:legacy-db⟧"), 0o644))

	ts := &venom.TestSuite{Name: "TC-01-02 sign up", ShortName: "sign-up", Filepath: filepath.Join(root, "scenarios", "suite.yml")}
	r := call(venom.StatusPass, 200, "", "")
	r.ComputedInfo = []string{"hop: legacy-db"}
	ts.TestCases = []venom.TestCase{{TestCaseInput: venom.TestCaseInput{Name: "user row"}, Status: venom.StatusPass,
		TestStepResults: []venom.TestStepResult{r}}}

	run := filepath.Join(set, "runs", "2026-11", "17-4")
	w := New(run)
	ctx := context.Background()
	w.Testcase(ctx, ts, &ts.TestCases[0])
	require.NoError(t, w.Finish(ctx, &venom.Tests{}))

	body, err := os.ReadFile(filepath.Join(run, SchemesDir, "3-cases", "TC-01-02.md"))
	require.NoError(t, err)
	assert.Equal(t, "✅ 200 ✅ 200", string(body))
}

// The scheme drawn at intake gets its progress bars after every testcase: a node over several case ids counts their
// testcases, a case of one testcase the steps of it; a case the run has not reached yet is failed.
func TestSchemeBarsAfterEveryTestcase(t *testing.T) {
	root := t.TempDir()
	set := filepath.Join(root, "cases", "orders")
	require.NoError(t, os.MkdirAll(filepath.Join(set, SchemesDir), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(set, SchemesDir, "SYSTEM.md"),
		[]byte("orders ⟦BL-01-01 BL-01-02:bar⟧\n├─ BL-01-01 ⟦BL-01-01:bar⟧\n└─ BL-01-02 ⟦BL-01-02:bar⟧\n"), 0o644))

	ts := &venom.TestSuite{Name: "BL-01 accounts", ShortName: "accounts", Filepath: filepath.Join(root, "scenarios", "suite.yml")}
	ts.TestCases = []venom.TestCase{
		{TestCaseInput: venom.TestCaseInput{Name: "BL-01-01 create"}, Status: venom.StatusPass,
			TestStepResults: []venom.TestStepResult{call(venom.StatusPass, 201, "", "")}},
		{TestCaseInput: venom.TestCaseInput{Name: "BL-01-02 read"}, Status: venom.StatusFail,
			TestStepResults: []venom.TestStepResult{call(venom.StatusFail, 500, "", "")}},
	}

	run := filepath.Join(set, "runs", "2026-11", "18-1")
	w := New(run)
	ctx := context.Background()
	w.Plan(&venom.Tests{TestSuites: []venom.TestSuite{*ts}})
	w.Testcase(ctx, ts, &ts.TestCases[0])

	body, err := os.ReadFile(filepath.Join(run, SchemesDir, "SYSTEM.md"))
	require.NoError(t, err)
	assert.Equal(t, "orders [██████████··········] 50 %  ⏸ 1/2\n"+
		"├─ BL-01-01 [████████████████████] 100 %  ✅ 201\n"+
		"└─ BL-01-02 [····················] 0 %  ⏸ pending\n", string(body))

	w.Testcase(ctx, ts, &ts.TestCases[1])
	require.NoError(t, w.Finish(ctx, &venom.Tests{}))

	body, err = os.ReadFile(filepath.Join(run, SchemesDir, "SYSTEM.md"))
	require.NoError(t, err)
	assert.Contains(t, string(body), "orders [██████████░░░░░░░░░░] 50 %  ❌ 1/2\n")
	assert.Contains(t, string(body), "└─ BL-01-02 [░░░░░░░░░░░░░░░░░░░░] 0 %  ❌ 500\n")
}

// The scheme of the suite drawn by hand at intake lives in QA, schemes/<suite>, and wins over a schemes folder of the
// scenario set: every run copies it next to the runs, cases/<suite>/schemes, filled live with its anchors kept, and its
// filled copy, bars and all, into <run>/schemes/ after every testcase.
func TestSchemeFromQA(t *testing.T) {
	root := t.TempDir()
	qa := filepath.Join(root, "qa-repo")
	drawn := "gateway ⟦TC-01-01:bar⟧\n"
	require.NoError(t, os.MkdirAll(filepath.Join(qa, SchemesDir, "alpha"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(qa, SchemesDir, "alpha", "1-system.md"), []byte(drawn), 0o644))
	scenarios := filepath.Join(root, "suites-repo", "scenarios", "alpha")
	require.NoError(t, os.MkdirAll(filepath.Join(scenarios, SchemesDir), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(scenarios, SchemesDir, "old.md"), []byte("⟦TC-01-01⟧"), 0o644))

	ts := &venom.TestSuite{Name: "TC-01 webhook", ShortName: "webhook", Filepath: filepath.Join(scenarios, "a", "suite.yml")}
	ts.TestCases = []venom.TestCase{{TestCaseInput: venom.TestCaseInput{Name: "TC-01-01 receive"}, Status: venom.StatusPass,
		TestStepResults: []venom.TestStepResult{call(venom.StatusPass, 200, "", "")}}}

	run := filepath.Join(qa, "cases", "alpha", "runs", "2026-11", "18-1")
	w := New(run)
	ctx := context.Background()
	w.Testcase(ctx, ts, &ts.TestCases[0])

	body, err := os.ReadFile(filepath.Join(run, SchemesDir, "1-system.md"))
	require.NoError(t, err)
	assert.Equal(t, "gateway [████████████████████] 100 %  ✅ 200\n", string(body))
	assert.NoFileExists(t, filepath.Join(run, SchemesDir, "old.md"))
	assert.NoFileExists(t, filepath.Join(run, SchemesDir, SystemFile))

	mirror, err := os.ReadFile(filepath.Join(qa, "cases", "alpha", SchemesDir, "1-system.md"))
	require.NoError(t, err)
	assert.Equal(t, "gateway ⟦TC-01-01:bar⟧⟪[████████████████████] 100 %  ✅ 200⟫\n", string(mirror))
	require.NoError(t, w.Finish(ctx, &venom.Tests{}))
}

// The scheme next to the runs, cases/<suite>/schemes, is the live one: after every testcase of the running run each
// anchor shows its value right after it, ⟦<anchor>⟧⟪<value>⟫, and the next run fills the same anchors again; the run
// folder keeps the final copy with the values alone.
func TestLiveSchemeNextToRuns(t *testing.T) {
	root := t.TempDir()
	set := filepath.Join(root, "cases", "alpha")
	live := filepath.Join(set, SchemesDir, "1-system.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(live), 0o755))
	require.NoError(t, os.WriteFile(live, []byte("gateway ⟦TC-01 TC-02:bar⟧\n├─ ⟦TC-01⟧\n└─ ⟦TC-02⟧\n"), 0o644))

	ts := &venom.TestSuite{Name: "SB webhook", ShortName: "webhook", Filepath: filepath.Join(root, "scenarios", "suite.yml")}
	ts.TestCases = []venom.TestCase{
		{TestCaseInput: venom.TestCaseInput{Name: "TC-01 receive"}, Status: venom.StatusPass,
			TestStepResults: []venom.TestStepResult{call(venom.StatusPass, 200, "", "")}},
		{TestCaseInput: venom.TestCaseInput{Name: "TC-02 read"}, Status: venom.StatusFail,
			TestStepResults: []venom.TestStepResult{call(venom.StatusFail, 500, "", "")}},
	}

	read := func(file string) string {
		body, err := os.ReadFile(file)
		require.NoError(t, err)

		return string(body)
	}

	ctx := context.Background()
	run := filepath.Join(set, "runs", "2026-11", "18-2")
	w := New(run)
	w.Plan(&venom.Tests{TestSuites: []venom.TestSuite{*ts}})
	w.Testcase(ctx, ts, &ts.TestCases[0])

	assert.Equal(t, "gateway ⟦TC-01 TC-02:bar⟧⟪[██████████··········] 50 %  ⏸ 1/2⟫\n├─ ⟦TC-01⟧⟪✅ 200⟫\n└─ ⟦TC-02⟧⟪⏸⟫\n",
		read(live))

	w.Testcase(ctx, ts, &ts.TestCases[1])
	require.NoError(t, w.Finish(ctx, &venom.Tests{}))

	assert.Equal(t, "gateway ⟦TC-01 TC-02:bar⟧⟪[██████████░░░░░░░░░░] 50 %  ❌ 1/2⟫\n├─ ⟦TC-01⟧⟪✅ 200⟫\n└─ ⟦TC-02⟧⟪❌ 500⟫\n",
		read(live))
	assert.Equal(t, "gateway [██████████░░░░░░░░░░] 50 %  ❌ 1/2\n├─ ✅ 200\n└─ ❌ 500\n", read(filepath.Join(run, SchemesDir, "1-system.md")))

	ts.TestCases[1].Status = venom.StatusPass
	ts.TestCases[1].TestStepResults = []venom.TestStepResult{call(venom.StatusPass, 200, "", "")}
	next := New(filepath.Join(set, "runs", "2026-11", "18-3"))
	next.Testcase(ctx, ts, &ts.TestCases[0])
	next.Testcase(ctx, ts, &ts.TestCases[1])
	require.NoError(t, next.Finish(ctx, &venom.Tests{}))

	assert.Equal(t, "gateway ⟦TC-01 TC-02:bar⟧⟪[████████████████████] 100 %  ✅ 2/2⟫\n├─ ⟦TC-01⟧⟪✅ 200⟫\n└─ ⟦TC-02⟧⟪✅ 200⟫\n",
		read(live))
}

// A call of a user executor names Tempo by tempo, not tempo_url, and its trace_save was given no traces folder: the
// span tree is fetched before the verdict and lies in the protocol and protocols/traces (run 17-7, TC-01-01).
func TestTraceFetchedByTempoOfUserExecutor(t *testing.T) {
	tempo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/traces/"+traceOK {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"batches":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-gateway"}}]},` +
			`"scopeSpans":[{"spans":[{"traceId":"` + traceOK + `","spanId":"a","name":"/api/alpha/webhook/{integration_hash_ids}",` +
			`"startTimeUnixNano":"1","endTimeUnixNano":"2"}]}]}]}`))
	}))
	defer tempo.Close()

	r := call(venom.StatusPass, 200, traceOK, "")
	r.Name = "http_call"
	r.Interpolated = []byte("type: http_call\ntempo: " + tempo.URL + "\ntraces: \"\"\n")
	save := venom.TestStepResult{Name: "trace_save", Status: venom.StatusPass,
		Interpolated: []byte("type: trace_save\ntrace: " + traceOK + "\ntempo: " + tempo.URL + "\ntraces: \"\"\n")}

	ts := &venom.TestSuite{Name: "TC-01-01", ShortName: "receive-webhook-ok", Filepath: filepath.Join(t.TempDir(), "suite.yml")}
	ts.TestCases = []venom.TestCase{{TestCaseInput: venom.TestCaseInput{Name: "TC-01-01 webhook"}, Status: venom.StatusPass,
		TestStepResults: []venom.TestStepResult{r, save}}}

	run := filepath.Join(t.TempDir(), "run")
	w := New(run)
	ctx := context.Background()
	tc := &ts.TestCases[0]
	w.BeforeVerdict(ctx, ts, tc)
	assert.Empty(t, venom.TracesWithoutTree(tc))
	w.Testcase(ctx, ts, tc)
	require.NoError(t, w.Finish(ctx, &venom.Tests{}))

	protocol, err := os.ReadFile(filepath.Join(run, "protocols", "ok-receive-webhook-ok", "TC-01-01-ok-webhook.md"))
	require.NoError(t, err)
	assert.Contains(t, string(protocol), "svc-gateway · /api/alpha/webhook/{integration_hash_ids}")
	assert.NotContains(t, string(protocol), "trace not saved")
	tree, err := os.ReadFile(filepath.Join(run, "protocols", "traces", traceOK+".md"))
	require.NoError(t, err)
	assert.Contains(t, string(tree), "svc-gateway")
}

// traceLate is the trace of the legacy webhook call of run 17-12 (TC-05-01): Tempo had its tree only after 10 s.
const traceLate = "ad817128211920d3d8990adef0cd4ebc"

// Every http_call step of a user executor with a trace id of its own has its span tree in the protocol, a tree Tempo
// ingests after 10 s too (run 17-12, TC-05-01 step 1: «trace ad817128… returned by the call has no saved span tree»).
func TestEveryStepTraceInProtocol(t *testing.T) {
	ready := time.Now().Add(11 * time.Second)
	tempo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := filepath.Base(r.URL.Path)
		if id != traceOK && (id != traceLate || time.Now().Before(ready)) {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"batches":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-` + id[:4] + `"}}]},` +
			`"scopeSpans":[{"spans":[{"traceId":"` + id + `","spanId":"a","name":"/v1/webhook","startTimeUnixNano":"1","endTimeUnixNano":"2"}]}]}]}`))
	}))
	defer tempo.Close()

	step := func(name, id string) venom.TestStepResult {
		r := call(venom.StatusPass, 200, id, "")
		r.Name = name
		r.Interpolated = []byte("type: http_call\ntempo: " + tempo.URL + "\ntraces: \"\"\n")

		return r
	}

	ts := &venom.TestSuite{Name: "TC-05-01", ShortName: "TC-05-01-legacy-webhook-receive-ok", Filepath: filepath.Join(t.TempDir(), "suite.yml")}
	ts.TestCases = []venom.TestCase{{TestCaseInput: venom.TestCaseInput{Name: "TC-05-01 webhook"}, Status: venom.StatusPass,
		TestStepResults: []venom.TestStepResult{step("legacy webhook", traceLate), step("gateway read", traceOK)}}}

	run := filepath.Join(t.TempDir(), "run")
	w := New(run)
	ctx := context.Background()
	tc := &ts.TestCases[0]
	w.BeforeVerdict(ctx, ts, tc)
	assert.Empty(t, venom.TracesWithoutTree(tc))
	w.Testcase(ctx, ts, tc)
	require.NoError(t, w.Finish(ctx, &venom.Tests{}))

	protocol, err := os.ReadFile(filepath.Join(run, "protocols", "TC-05-01-ok-legacy-webhook-receive-ok", "TC-05-01-ok-webhook.md"))
	require.NoError(t, err)
	assert.Contains(t, string(protocol), "svc-ad81 · /v1/webhook")
	assert.Contains(t, string(protocol), "svc-0af7 · /v1/webhook")
	assert.NotContains(t, string(protocol), "trace not saved")

	for _, id := range []string{traceLate, traceOK} {
		tree, err := os.ReadFile(filepath.Join(run, "protocols", "traces", id+".md"))
		require.NoError(t, err, id)
		assert.Contains(t, string(tree), "svc-"+id[:4])
	}
}

// The report names the service to fix: a call whose trace failed deep in orders names svc-orders with its span, a
// call with no trace names none with the reason — in the protocol, PROBLEMS.md and the testsuite row of REPORT.md
// explicitly.
func TestReportNamesServiceToFix(t *testing.T) {
	tempo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/traces/"+traceOK {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"batches":[
{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-gateway"}}]},"scopeSpans":[{"spans":[
 {"traceId":"` + traceOK + `","spanId":"a","name":"POST /api/orders/accounts","startTimeUnixNano":"1","endTimeUnixNano":"9","status":{"code":2}}]}]},
{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-orders"}}]},"scopeSpans":[{"spans":[
 {"traceId":"` + traceOK + `","spanId":"b","parentSpanId":"a","name":"orders.v1.Accounts/Create","startTimeUnixNano":"2","endTimeUnixNano":"8",
  "attributes":[{"key":"rpc.grpc.status_code","value":{"intValue":"13"}}]}]}]}]}`))
	}))
	defer tempo.Close()

	upstream := call(venom.StatusFail, 500, traceOK, "", "expected 200 got 500")
	upstream.Name = "http_call"
	upstream.Interpolated = []byte("type: http_call\ntempo: " + tempo.URL + "\n")
	legacy := venom.TestStepResult{Name: "legacy", Status: venom.StatusFail, ComputedVars: venom.H{"result.statuscode": 500},
		Interpolated: []byte("type: http\n"), Errors: []venom.Failure{{Value: "expected 200 got 500"}}}

	ts := &venom.TestSuite{Name: "TC-03-01 accounts", ShortName: "TC-03-01-accounts", Filepath: filepath.Join(t.TempDir(), "accounts", "suite.yml")}
	ts.TestCases = []venom.TestCase{
		{TestCaseInput: venom.TestCaseInput{Name: "TC-03-01-01 create"}, Status: venom.StatusFail, TestStepResults: []venom.TestStepResult{upstream}},
		{TestCaseInput: venom.TestCaseInput{Name: "TC-03-01-02 legacy"}, Status: venom.StatusFail, TestStepResults: []venom.TestStepResult{legacy}},
	}

	run := filepath.Join(t.TempDir(), "run")
	w := New(run)
	ctx := context.Background()

	for i := range ts.TestCases {
		w.BeforeVerdict(ctx, ts, &ts.TestCases[i])
		w.Testcase(ctx, ts, &ts.TestCases[i])
	}

	require.NoError(t, w.Finish(ctx, &venom.Tests{}))

	read := func(rel string) string {
		body, err := os.ReadFile(filepath.Join(run, rel))
		require.NoError(t, err, rel)

		return string(body)
	}

	const orders = "svc-orders · orders.v1.Accounts/Create — the deepest failed span of trace " + traceOK
	const unknown = "not established (the call returned no trace id)"
	assert.Contains(t, read("protocols/TC-03-01-failed-accounts/TC-03-01-01-failed-create.md"), "\n\nfix in: [" + orders + "](../../fixes/svc-orders/01-TC-03-01-01-create.md)\n\n## Links")
	assert.Contains(t, read("protocols/TC-03-01-failed-accounts/TC-03-01-02-failed-legacy.md"), "\n\nfix in: [" + unknown + "](../../fixes/not-established/01-TC-03-01-02-legacy.md)\n\n## Links")

	const ordersFix = "[" + orders + "](fixes/svc-orders/01-TC-03-01-01-create.md)"
	const unknownFix = "[" + unknown + "](fixes/not-established/01-TC-03-01-02-legacy.md)"
	problems := read(ProblemsFile)
	assert.Contains(t, problems, "| trace | fix in |")
	assert.Regexp(t, `\| TC-03-01-01 create \|.*\| `+regexp.QuoteMeta(ordersFix)+` \|`, problems)
	assert.Regexp(t, `\| TC-03-01-02 legacy \|.*\| `+regexp.QuoteMeta(unknownFix)+` \|`, problems)

	assert.Contains(t, read(ReportFile), "| ❌ 0/2 | "+emptyBar+" | "+ordersFix+"; "+unknownFix+" |")
}
