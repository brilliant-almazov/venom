package grpc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fullstorydev/grpcurl"
	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/dynamic"
	"github.com/ovh/venom"
	"github.com/stretchr/testify/require"
)

func itemDescriptor(t *testing.T) (*desc.MessageDescriptor, grpcurl.Formatter) {
	t.Helper()
	dir := t.TempDir()
	proto := `syntax = "proto3";
package demo.v1;
message Item { int32 position = 1; string url = 2; }
message ListRequest {}
service ItemService { rpc List(ListRequest) returns (stream Item); }
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "demo.proto"), []byte(proto), 0o644))
	src, err := Executor{ProtoFiles: []string{"demo.proto"}, ImportPaths: []string{"."}}.fileSource(dir)
	require.NoError(t, err)
	d, err := src.FindSymbol("demo.v1.Item")
	require.NoError(t, err)
	md, ok := d.(*desc.MessageDescriptor)
	require.True(t, ok)
	_, formatter, err := grpcurl.RequestParserAndFormatterFor(grpcurl.FormatJSON, src, false, false, strings.NewReader("{}"))
	require.NoError(t, err)
	return md, formatter
}

func item(md *desc.MessageDescriptor, position int32, url string) *dynamic.Message {
	m := dynamic.NewMessage(md)
	m.SetFieldByName("position", position)
	m.SetFieldByName("url", url)
	return m
}

func TestServerStreamKeepsEveryMessage(t *testing.T) {
	md, formatter := itemDescriptor(t)
	res := Result{}
	h := customHandler{formatter: formatter, target: &res}
	h.OnReceiveResponse(item(md, 1, "https://example.com/one"))
	h.OnReceiveResponse(item(md, 2, "https://example.com/two"))
	require.Empty(t, h.err)

	var out []map[string]interface{}
	require.NoError(t, venom.JSONUnmarshal([]byte(res.Systemout), &out), res.Systemout)
	require.Len(t, out, 2, res.Systemout)
	require.Equal(t, "https://example.com/one", out[0]["url"])
	require.Equal(t, "https://example.com/two", out[1]["url"])
}

func TestSingleMessageStaysAnObject(t *testing.T) {
	md, formatter := itemDescriptor(t)
	res := Result{}
	h := customHandler{formatter: formatter, target: &res}
	h.OnReceiveResponse(item(md, 1, "https://example.com/one"))

	var out map[string]interface{}
	require.NoError(t, venom.JSONUnmarshal([]byte(res.Systemout), &out), res.Systemout)
	require.Equal(t, "https://example.com/one", out["url"])
}
