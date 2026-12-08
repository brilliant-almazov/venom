package grpc

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/ovh/venom"
)

func collect(_ interface{}, stream grpc.ServerStream) error {
	var got []string

	for {
		in := &structpb.Struct{}

		err := stream.RecvMsg(in)
		if errors.Is(err, io.EOF) {
			return stream.SendMsg(wrapperspb.String(strings.Join(got, ",")))
		}

		if err != nil {
			return err
		}

		got = append(got, in.GetFields()["part"].GetStringValue())
	}
}

var collectorDesc = grpc.ServiceDesc{
	ServiceName: "demo.v1.Collector",
	HandlerType: (*interface{})(nil),
	Streams: []grpc.StreamDesc{
		{StreamName: "Collect", Handler: collect, ClientStreams: true},
	},
}

func TestRunClientStreamSendsEveryMessageInOrder(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	srv := grpc.NewServer()
	srv.RegisterService(&collectorDesc, nil)

	go func() {
		_ = srv.Serve(lis)
	}()

	defer srv.Stop()

	out, err := Executor{}.Run(context.Background(), venom.TestStep{
		"url":          lis.Addr().String(),
		"method":       "demo.v1.Collector/Collect",
		"proto_files":  []string{"testdata/collector.proto"},
		"import_paths": []string{"."},
		"data": []interface{}{
			map[string]interface{}{"part": "header"},
			map[string]interface{}{"part": "chunk-1"},
			map[string]interface{}{"part": "chunk-2"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	r, ok := out.(Result)
	if !ok {
		t.Fatalf("result type %T", out)
	}

	if r.Status != "OK" || r.Systemout != `"header,chunk-1,chunk-2"` {
		t.Fatalf("status %q body %q err %q", r.Status, r.Systemout, r.Systemerr)
	}

	if sent, ok := r.Request.([]interface{}); !ok || len(sent) != 3 {
		t.Fatalf("request %#v", r.Request)
	}
}

func TestBodyOfAListIsOneJSONMessagePerLine(t *testing.T) {
	body, err := Executor{Data: []interface{}{
		map[string]interface{}{"name": "a.xml"},
		map[string]interface{}{"chunk": "PHg+"},
	}}.body()
	if err != nil {
		t.Fatal(err)
	}

	if string(body) != "{\"name\":\"a.xml\"}\n{\"chunk\":\"PHg+\"}\n" {
		t.Fatalf("body %q", body)
	}
}
