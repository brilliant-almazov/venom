package grpc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fullstorydev/grpcurl"
	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/dynamic"
	"github.com/mitchellh/mapstructure"
	"github.com/ovh/venom"
	"github.com/stretchr/testify/require"
)

func TestDefaultFieldsKeepZeroValues(t *testing.T) {
	dir := t.TempDir()
	proto := `syntax = "proto3";
package demo.v1;
message KillQueryResponse { int64 killed = 1; string write_shard = 2; bool done = 3; }
message Empty {}
service AdminService { rpc KillQuery(Empty) returns (KillQueryResponse); }
`
	path := filepath.Join(dir, "demo.proto")
	require.NoError(t, os.WriteFile(path, []byte(proto), 0o644))
	src, err := Executor{ProtoFiles: []string{"demo.proto"}, ImportPaths: []string{"."}}.fileSource(dir)
	require.NoError(t, err)
	d, err := src.FindSymbol("demo.v1.KillQueryResponse")
	require.NoError(t, err)
	md, ok := d.(*desc.MessageDescriptor)
	require.True(t, ok)

	var e Executor
	step := venom.TestStep{"default_fields": true}
	require.NoError(t, mapstructure.WeakDecode(step, &e))
	require.True(t, e.JSONDefaultFields)

	_, formatter, err := grpcurl.RequestParserAndFormatterFor(
		grpcurl.FormatJSON, src, e.JSONDefaultFields, false,
		strings.NewReader("{}"))
	require.NoError(t, err)
	res := Result{}
	h := customHandler{formatter: formatter, target: &res}
	h.OnReceiveResponse(dynamic.NewMessage(md))
	require.Empty(t, h.err)

	var out map[string]interface{}
	require.NoError(t, venom.JSONUnmarshal([]byte(res.Systemout), &out), res.Systemout)
	require.Contains(t, out, "killed", res.Systemout)
	require.Contains(t, out, "writeShard", res.Systemout)
	require.Contains(t, out, "done", res.Systemout)
}
