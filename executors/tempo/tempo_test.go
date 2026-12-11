package tempo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

const trace = `{"batches":[{"scopeSpans":[{"spans":[{"spanId":"a"},{"spanId":"b"}]}]}]}`

func TestSaveWaitsForIngestion(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) < 3 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Path != "/api/traces/0123456789abcdef0123456789abcdef" {
			t.Errorf("path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(trace))
	}))
	defer srv.Close()
	dir := t.TempDir()
	saved, file, spans := Save(context.Background(), srv.URL, dir, "0123456789abcdef0123456789abcdef", 5*time.Second)
	if saved != "yes" || spans != 2 {
		t.Fatalf("saved %s spans %d", saved, spans)
	}
	if file != filepath.Join(dir, "0123456789abcdef0123456789abcdef.json") {
		t.Fatalf("file %s", file)
	}
	body, err := os.ReadFile(file)
	if err != nil || string(body) != trace {
		t.Fatalf("body %q err %v", body, err)
	}
}

func TestSaveLateWhenNotIngested(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"batches":[]}`))
	}))
	defer srv.Close()
	saved, _, _ := Save(context.Background(), srv.URL, t.TempDir(), "0123456789abcdef0123456789abcdef", 600*time.Millisecond)
	if saved != "late" {
		t.Fatalf("saved %s", saved)
	}
}

// A trace Tempo answers with batches but no span yet is not saved: no empty tree is written (issue #37).
func TestSaveSkipsTraceWithoutSpans(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"batches":[{"scopeSpans":[]}]}`))
	}))
	defer srv.Close()
	dir := t.TempDir()
	saved, _, _ := Save(context.Background(), srv.URL, dir, "0123456789abcdef0123456789abcdef", 600*time.Millisecond)
	if saved != "late" {
		t.Fatalf("saved %s", saved)
	}
	if _, err := os.Stat(filepath.Join(dir, "0123456789abcdef0123456789abcdef.md")); !os.IsNotExist(err) {
		t.Fatalf("tree written: %v", err)
	}
}

func TestNewTraceID(t *testing.T) {
	if got := NewTraceID("0123456789abcdef0123456789abcdef"); got != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("kept id %s", got)
	}
	got := NewTraceID("auto")
	if !hex32.MatchString(got) || got == NewTraceID("auto") {
		t.Fatalf("new id %s", got)
	}
	if len(NewSpanID()) != 16 {
		t.Fatal("span id length")
	}
}

const treeTrace = `{"batches":[
{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-edge"}}]},
 "scopeSpans":[{"spans":[{"spanId":"r","name":"POST /v1/items","startTimeUnixNano":"1000000","endTimeUnixNano":"13000000"}]}]},
{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-a"}}]},
 "scopeSpans":[{"spans":[
  {"spanId":"b","parentSpanId":"a","name":"Insert","startTimeUnixNano":"3000000","endTimeUnixNano":"4000000","status":{"code":"STATUS_CODE_ERROR","message":"duplicate key"}},
  {"spanId":"a","parentSpanId":"r","name":"CreateItem","startTimeUnixNano":"2000000","endTimeUnixNano":"12000000","status":{"code":0}}]}]}]}`

func TestRenderTree(t *testing.T) {
	want := "### Trace `t1`\n\n| trace_id | root | duration, ms | spans | ❌ | source |\n| -- | -- | -- | -- | -- | -- |\n" +
		"| `t1` | svc-edge · POST /v1/items | 12.0 | 3 | 1 | `t1.json` |\n\n" +
		"summary: ✅ 2 spans · ❌ 1 spans · first problem: svc-a Insert — OTLP ERROR · duplicate key\n\n```text\n" +
		"└─ svc-edge · POST /v1/items · 12.0 ms · ✅\n" +
		"   └─ svc-a · CreateItem · 10.0 ms · ✅\n" +
		"      └─ svc-a · Insert · 1.0 ms · ❌\n" +
		"            problem: OTLP ERROR · duplicate key\n```\n"
	if got := Render("t1", "t1.json", []byte(treeTrace)); got != want {
		t.Fatalf("tree\n%s\nwant\n%s", got, want)
	}
}

func TestSaveWritesTree(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(treeTrace)) }))
	defer srv.Close()
	dir := t.TempDir()
	out, err := Executor{}.Run(context.Background(), map[string]interface{}{"trace_id": "0123456789abcdef0123456789abcdef", "tempo_url": srv.URL, "trace_dir": dir})
	if err != nil {
		t.Fatal(err)
	}
	r := out.(Result)
	if r.TreeFile != filepath.Join(dir, "0123456789abcdef0123456789abcdef.md") {
		t.Fatalf("tree file %q", r.TreeFile)
	}
	body, err := os.ReadFile(r.TreeFile)
	if err != nil || string(body) != Render("0123456789abcdef0123456789abcdef", "0123456789abcdef0123456789abcdef.json", []byte(treeTrace)) {
		t.Fatalf("tree %q err %v", body, err)
	}
}

const attrTrace = `{"batches":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"svc-crawler"}}]},
 "scopeSpans":[{"spans":[
  {"spanId":"a","name":"Publish","startTimeUnixNano":"1","endTimeUnixNano":"2","attributes":[
   {"key":"messaging.destination","value":{"stringValue":"crawler.tasks"}},{"key":"rows","value":{"intValue":"3"}},{"key":"retry","value":{"boolValue":false}}]},
  {"spanId":"b","parentSpanId":"a","name":"Store","startTimeUnixNano":"3","endTimeUnixNano":"4","status":{"code":2,"message":"timeout"}}]}]}]}`

func TestSpanLines(t *testing.T) {
	got := SpanLines([]byte(attrTrace))
	want := []string{"svc-crawler · Publish · ✅ · messaging.destination=crawler.tasks · retry=false · rows=3", "svc-crawler · Store · ❌ timeout"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("lines %q", got)
	}
}

func TestMismatch(t *testing.T) {
	lines := SpanLines([]byte(attrTrace))
	m, err := Mismatch(lines, Checks{Contains: []string{"Publish", "rows=3"}, NotContains: []string{"Delete"}, Matches: []string{`Store · ❌`}})
	if err != nil || m != "" {
		t.Fatalf("all hold, got %q %v", m, err)
	}
	m, err = Mismatch(lines, Checks{Contains: []string{"rows=4"}, NotContains: []string{"timeout"}, Matches: []string{`^svc-a`}})
	want := "no span contains \"rows=4\"\nspan \"svc-crawler · Store · ❌ timeout\" contains \"timeout\"\nno span matches \"^svc-a\""
	if err != nil || m != want {
		t.Fatalf("mismatch %q %v", m, err)
	}
	if _, err := Mismatch(lines, Checks{Matches: []string{"("}}); err == nil {
		t.Fatal("a bad regexp is an error")
	}
}

func TestRunChecksTheSavedTrace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(attrTrace)) }))
	defer srv.Close()
	step := map[string]interface{}{"trace_id": "0123456789abcdef0123456789abcdef", "tempo_url": srv.URL, "trace_dir": t.TempDir(),
		"contains": []string{"messaging.destination=crawler.tasks"}, "not_contains": []string{"❌"}}
	out, err := Executor{}.Run(context.Background(), step)
	if err != nil {
		t.Fatal(err)
	}
	if m := out.(Result).Mismatch; m != "span \"svc-crawler · Store · ❌ timeout\" contains \"❌\"" {
		t.Fatalf("mismatch %q", m)
	}
}
