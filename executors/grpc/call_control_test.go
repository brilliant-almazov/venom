package grpc

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/ovh/venom"
)

func serve(t *testing.T, register func(*grpc.Server)) string {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	srv := grpc.NewServer()
	register(srv)
	reflection.Register(srv)

	go func() {
		_ = srv.Serve(lis)
	}()

	t.Cleanup(srv.Stop)

	return lis.Addr().String()
}

func runStep(t *testing.T, step venom.TestStep) Result {
	t.Helper()

	out, err := Executor{}.Run(context.Background(), step)
	if err != nil {
		t.Fatal(err)
	}

	r, ok := out.(Result)
	if !ok {
		t.Fatalf("result type %T", out)
	}

	return r
}

func healthServer(srv *grpc.Server) {
	healthpb.RegisterHealthServer(srv, health.NewServer())
}

func TestRunMarshalErrorIsResultErr(t *testing.T) {
	addr := serve(t, healthServer)

	for name, data := range map[string]string{
		"unknown field": `{"unknown": "x"}`,
		"wrong type":    `{"service": {"a": 1}}`,
	} {
		r := runStep(t, venom.TestStep{
			"url":       addr,
			"method":    "grpc.health.v1.Health/Check",
			"data_json": data,
		})

		if r.Err == "" || r.Code != "" {
			t.Fatalf("%s: err %q code %q", name, r.Err, r.Code)
		}
	}
}

func TestRunTimeoutEndsServerStreamWithDeadlineExceeded(t *testing.T) {
	addr := serve(t, healthServer)

	r := runStep(t, venom.TestStep{
		"url":       addr,
		"method":    "grpc.health.v1.Health/Watch",
		"data_json": `{}`,
		"timeout":   "300ms",
	})

	if r.Code != "4" || r.Status != "DeadlineExceeded" {
		t.Fatalf("code %q status %q err %q", r.Code, r.Status, r.Systemerr)
	}
}

func TestRunCancelAfterSendAbortsClientStream(t *testing.T) {
	seen := make(chan error, 1)
	desc := grpc.ServiceDesc{
		ServiceName: "demo.v1.Collector",
		HandlerType: (*interface{})(nil),
		Streams: []grpc.StreamDesc{{
			StreamName:    "Collect",
			ClientStreams: true,
			Handler: func(_ interface{}, stream grpc.ServerStream) error {
				for {
					err := stream.RecvMsg(&structpb.Struct{})
					if err != nil {
						seen <- err

						return err
					}
				}
			},
		}},
	}

	addr := serve(t, func(srv *grpc.Server) {
		srv.RegisterService(&desc, nil)
	})

	r := runStep(t, venom.TestStep{
		"url":               addr,
		"method":            "demo.v1.Collector/Collect",
		"proto_files":       []string{"testdata/collector.proto"},
		"import_paths":      []string{"."},
		"cancel_after_send": true,
		"data": []interface{}{
			map[string]interface{}{"part": "header"},
			map[string]interface{}{"part": "chunk"},
		},
	})

	if r.Code != "1" {
		t.Fatalf("code %q status %q", r.Code, r.Status)
	}

	err := <-seen
	if errors.Is(err, io.EOF) || status.Code(err) != codes.Canceled {
		t.Fatalf("server saw %v, want the client cancel", err)
	}
}

func TestRunWithoutCancelClosesClientStream(t *testing.T) {
	addr := serve(t, func(srv *grpc.Server) {
		srv.RegisterService(&collectorDesc, nil)
	})

	r := runStep(t, venom.TestStep{
		"url":          addr,
		"method":       "demo.v1.Collector/Collect",
		"proto_files":  []string{"testdata/collector.proto"},
		"import_paths": []string{"."},
		"data":         []interface{}{map[string]interface{}{"part": "header"}},
	})

	if r.Code != "0" || !strings.Contains(r.Systemout, "header") {
		t.Fatalf("code %q body %q", r.Code, r.Systemout)
	}
}
