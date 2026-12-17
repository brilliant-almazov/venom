package grpc

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/fullstorydev/grpcurl"
	"github.com/golang/protobuf/proto"
	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/grpcreflect"
	"github.com/mitchellh/mapstructure"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/ovh/venom"
	"github.com/ovh/venom/executors/tempo"
)

// Name for test exec
const Name = "grpc"

// New returns a new Test Exec
func New() venom.Executor {
	return &Executor{}
}

// Executor represents a Test Exec
type Executor struct {
	URL                  string `json:"url" yaml:"url"`
	Service              string `json:"service" yaml:"service"`
	Method               string `json:"method" yaml:"method"`
	JSONDefaultFields    bool   `json:"default_fields" yaml:"default_fields" mapstructure:"default_fields"`
	IncludeTextSeparator bool   `json:"include_text_separator" yaml:"include_text_separator" mapstructure:"include_text_separator"`
	// Data is the request: a map for one message, a list for a client stream (one message per item, sent in order,
	// then the stream is closed), or a JSON text.
	Data interface{} `json:"data" yaml:"data"`
	// DataJSON: the request as JSON text (a templated body, a client stream of one object per line); wins over Data.
	DataJSON        string            `json:"data_json" yaml:"data_json" mapstructure:"data_json"`
	Headers         map[string]string `json:"headers" yaml:"headers"`
	ConnectTimeout  *int64            `json:"connect_timeout" yaml:"connect_timeout" mapstructure:"connect_timeout"`
	TLSClientCert   string            `json:"tls_client_cert" yaml:"tls_client_cert" mapstructure:"tls_client_cert"`
	TLSClientKey    string            `json:"tls_client_key" yaml:"tls_client_key" mapstructure:"tls_client_key"`
	TLSRootCA       string            `json:"tls_root_ca" yaml:"tls_root_ca" mapstructure:"tls_root_ca"`
	IgnoreVerifySSL bool              `json:"ignore_verify_ssl" yaml:"ignore_verify_ssl" mapstructure:"ignore_verify_ssl"`
	// Trace: "auto" (a new W3C trace id) or a 32-hex trace id; sent as the traceparent header, returned as result.trace_id.
	Trace string `json:"trace" yaml:"trace" mapstructure:"trace"`
	// TempoURL and TraceDir: the trace of the call is saved to <trace_dir>/<trace_id>.json right after the answer
	// (executors/tempo), waiting up to TraceWait seconds (default 20) for Tempo to ingest it.
	TempoURL  string `json:"tempo_url" yaml:"tempo_url" mapstructure:"tempo_url"`
	TraceDir  string `json:"trace_dir" yaml:"trace_dir" mapstructure:"trace_dir"`
	TraceWait int    `json:"trace_wait" yaml:"trace_wait" mapstructure:"trace_wait"`
	// HostSuffix is appended to a URL host without a dot: svc-tool-server:50051 + stack.orb.local gives
	// svc-tool-server.stack.orb.local:50051 (OrbStack routes the host to compose services by that name).
	HostSuffix string `json:"host_suffix" yaml:"host_suffix" mapstructure:"host_suffix"`
	// ProtocolFile gets one JSON line per call: ts, case, trace_id, trace_file, trace_saved, call{method, addr, request,
	// code, message, response}.
	ProtocolFile string `json:"protocol_file" yaml:"protocol_file" mapstructure:"protocol_file"`
	Case         string `json:"case" yaml:"case" mapstructure:"case"`
	// Protoset (a FileDescriptorSet file, e.g. `buf build -o x.binpb`) or ProtoFiles with ImportPaths describe the service
	// for a server without reflection; relative paths are taken from the testsuite folder.
	Protoset    []string `json:"protoset" yaml:"protoset" mapstructure:"protoset"`
	ProtoFiles  []string `json:"proto_files" yaml:"proto_files" mapstructure:"proto_files"`
	ImportPaths []string `json:"import_paths" yaml:"import_paths" mapstructure:"import_paths"`
	// Parallel: N > 1 sends the same request N times at once and returns a ParallelResult (codes, bodies,
	// distinct_bodies, trace_ids and calls in call order; the first call as the plain fields).
	Parallel int `json:"parallel" yaml:"parallel" mapstructure:"parallel"`
	// RequestFromReflection builds the request message of the method from the descriptor source (BuildRequest), Fill
	// giving the value of a field by its dot-separated path; data or data_json, when given, are merged over it.
	RequestFromReflection bool              `json:"request_from_reflection" yaml:"request_from_reflection" mapstructure:"request_from_reflection"`
	Fill                  map[string]string `json:"fill" yaml:"fill" mapstructure:"fill"`
	// DataRepeat sets one request field to N items built from a template (DataRepeat.Expand); the result then keeps
	// only request_size and request_sha256 of the request, not the request itself.
	DataRepeat *DataRepeat `json:"data_repeat" yaml:"data_repeat" mapstructure:"data_repeat"`
	// Timeout is the deadline of the call itself (connect_timeout bounds only the dial): whole or fractional seconds,
	// or a Go duration such as 4s. A passed deadline ends the call with result.code 4 (DEADLINE_EXCEEDED).
	Timeout interface{} `json:"timeout" yaml:"timeout" mapstructure:"timeout"`
	// CancelAfterSend aborts a client stream once its last message is sent instead of closing it: the server sees the
	// client cancel, result.code is 1 (CANCELLED).
	CancelAfterSend bool `json:"cancel_after_send" yaml:"cancel_after_send" mapstructure:"cancel_after_send"`
}

// Result represents a step result
type Result struct {
	Systemout     string        `json:"systemout,omitempty" yaml:"systemout,omitempty"`
	SystemoutJSON interface{}   `json:"systemoutjson,omitempty" yaml:"systemoutjson,omitempty"`
	Systemerr     string        `json:"systemerr,omitempty" yaml:"systemerr,omitempty"`
	SystemerrJSON interface{}   `json:"systemerrjson,omitempty" yaml:"systemerrjson,omitempty"`
	Err           string        `json:"err,omitempty" yaml:"err,omitempty"`
	Code          string        `json:"code,omitempty" yaml:"code,omitempty"`
	Status        string        `json:"status,omitempty" yaml:"status,omitempty"`
	Message       string        `json:"message,omitempty" yaml:"message,omitempty"`
	Details       []interface{} `json:"details,omitempty" yaml:"details,omitempty"`
	TimeSeconds   float64       `json:"timeseconds,omitempty" yaml:"timeseconds,omitempty"`
	TraceID       string        `json:"trace_id,omitempty" yaml:"trace_id,omitempty"`
	TraceSaved    string        `json:"trace_saved,omitempty" yaml:"trace_saved,omitempty"`
	TraceFile     string        `json:"trace_file,omitempty" yaml:"trace_file,omitempty"`
	// Request is the request message sent, as JSON; left out with data_repeat.
	Request interface{} `json:"request,omitempty" yaml:"request,omitempty"`
	// RequestSize and RequestSHA256 are the size in bytes and the sha256 of the request body sent.
	RequestSize   int    `json:"request_size,omitempty" yaml:"request_size,omitempty"`
	RequestSHA256 string `json:"request_sha256,omitempty" yaml:"request_sha256,omitempty"`
}

type customHandler struct {
	formatter grpcurl.Formatter
	target    *Result
	err       error
	method    *desc.MethodDescriptor
	// messages holds every response message of the call, in the order received.
	messages []string
}

// OnResolveMethod is called with a descriptor of the method that is being invoked.
func (c *customHandler) OnResolveMethod(m *desc.MethodDescriptor) {
	c.method = m
}

// OnSendHeaders is called with the request metadata that is being sent.
func (*customHandler) OnSendHeaders(metadata.MD) {}

// OnReceiveHeaders is called when response headers have been received.
func (*customHandler) OnReceiveHeaders(m metadata.MD) {}

// OnReceiveResponse is called for each response message received.
func (c *customHandler) OnReceiveResponse(msg proto.Message) {
	res, err := c.formatter(msg)
	if err != nil || c.err != nil {
		c.err = err
		return
	}
	c.messages = append(c.messages, res)
	c.target.Systemout = joinMessages(c.messages)
}

// joinMessages keeps every message of a server stream: one message stays as it is, two or more become a JSON array
// in the order received, so systemoutjson holds them all and no message is lost to the next one.
func joinMessages(messages []string) string {
	if len(messages) == 1 {
		return messages[0]
	}
	return "[" + strings.Join(messages, ",") + "]"
}

// OnReceiveTrailers is called when response trailers and final RPC status have been received.
func (c *customHandler) OnReceiveTrailers(stat *status.Status, met metadata.MD) {
	if err := stat.Err(); err != nil {
		c.target.Systemerr = err.Error()

		// Extract gRPC error details
		for _, d := range stat.Details() {
			jsonBytes, err := json.Marshal(d)
			if err != nil {
				continue
			}
			var detailMap map[string]interface{}
			if err := json.Unmarshal(jsonBytes, &detailMap); err != nil {
				continue
			}
			c.target.Details = append(c.target.Details, detailMap)
		}
	}
	c.target.Code = strconv.Itoa(int(uint32(stat.Code())))
	c.target.Status = stat.Code().String()
	c.target.Message = stat.Message()
}

// ZeroValueResult return an empty implementation of this executor result
func (Executor) ZeroValueResult() interface{} {
	return Result{}
}

// GetDefaultAssertions return default assertions for type exec
func (Executor) GetDefaultAssertions() *venom.StepAssertions {
	return &venom.StepAssertions{Assertions: []venom.Assertion{"result.code ShouldEqual 0"}}
}

// Run execute TestStep of type exec
func (Executor) Run(ctx context.Context, step venom.TestStep) (interface{}, error) {
	// decode test
	var e Executor
	if err := mapstructure.WeakDecode(step, &e); err != nil {
		return nil, err
	}
	if e.Parallel > 1 {
		return runParallel(ctx, step, e.Parallel)
	}

	traceID := ""
	if e.Trace != "" {
		traceID = tempo.NewTraceID(e.Trace)
		if e.Headers == nil {
			e.Headers = map[string]string{}
		}
		e.Headers["traceparent"] = "00-" + traceID + "-" + tempo.NewSpanID() + "-01"
	}

	// prepare headers
	headers := make([]string, 0, len(e.Headers))
	for k, v := range e.Headers {
		headers = append(headers, fmt.Sprintf("%s: %s", k, v))
	}

	// prepare data
	data, err := e.body()
	if err != nil {
		return nil, err
	}
	if e.Service == "" {
		if i := strings.LastIndex(e.Method, "/"); i > 0 {
			e.Service, e.Method = e.Method[:i], e.Method[i+1:]
		}
	}
	e.URL = withHostSuffix(e.URL, e.HostSuffix)

	result := Result{}
	start := time.Now()

	// prepare dial function
	dial := func() (*grpc.ClientConn, error) {
		dialTime := 10 * time.Second
		if e.ConnectTimeout != nil && *e.ConnectTimeout > 0 {
			dialTime = time.Duration(*e.ConnectTimeout * int64(time.Second))
		}
		ctx, cancel := context.WithTimeout(ctx, dialTime)
		defer cancel()

		var creds credentials.TransportCredentials

		workdir := venom.StringVarFromCtx(ctx, "venom.testsuite.workdir")

		// connect to a TLS server
		if e.TLSRootCA != "" {
			TLSRootCAFilepath := e.TLSRootCA
			if !filepath.IsAbs(e.TLSRootCA) {
				TLSRootCAFilepath = filepath.Join(workdir, e.TLSRootCA)
			}
			var TLSRootCA []byte
			if _, err := os.Stat(TLSRootCAFilepath); err == nil {
				TLSRootCA, err = os.ReadFile(TLSRootCAFilepath)
				if err != nil {
					return nil, fmt.Errorf("unable to read TLSRootCA from file %s", TLSRootCAFilepath)
				}
			} else {
				TLSRootCA = []byte(e.TLSRootCA)
			}

			certPool := x509.NewCertPool()
			if ok := certPool.AppendCertsFromPEM(TLSRootCA); !ok {
				return nil, errors.New("failed to add root CA's certificate")
			}
			creds = credentials.NewTLS(&tls.Config{
				ClientCAs:          certPool,
				InsecureSkipVerify: e.IgnoreVerifySSL,
			})

			// connect to a mutual TLS server
			var TLSClientCert, TLSClientKey []byte
			if e.TLSClientCert != "" {
				TLSClientCertFilepath := e.TLSClientCert
				if !filepath.IsAbs(e.TLSClientCert) {
					TLSClientCertFilepath = filepath.Join(workdir, e.TLSClientCert)
				}
				if _, err := os.Stat(TLSClientCertFilepath); err == nil {
					TLSClientCert, err = os.ReadFile(TLSClientCertFilepath)
					if err != nil {
						return nil, fmt.Errorf("unable to read TLSClientCert from file %s", TLSClientCertFilepath)
					}
				} else {
					TLSClientCert = []byte(e.TLSClientCert)
				}
			}

			if e.TLSClientKey != "" {
				TLSClientKeyFilepath := e.TLSClientKey
				if !filepath.IsAbs(e.TLSClientKey) {
					TLSClientKeyFilepath = filepath.Join(workdir, e.TLSClientKey)
				}
				if _, err := os.Stat(TLSClientKeyFilepath); err == nil {
					TLSClientKey, err = os.ReadFile(TLSClientKeyFilepath)
					if err != nil {
						return nil, fmt.Errorf("unable to read TLSClientKey from file %s", TLSClientKeyFilepath)
					}
				} else {
					TLSClientKey = []byte(e.TLSClientKey)
				}
			}

			if len(TLSClientCert) > 0 && len(TLSClientKey) > 0 {
				cert, err := tls.X509KeyPair(TLSClientCert, TLSClientKey)
				if err != nil {
					return nil, fmt.Errorf("failed to parse x509 mTLS certificate or key: %s", err)
				}
				creds = credentials.NewTLS(&tls.Config{
					ClientCAs:          certPool,
					InsecureSkipVerify: e.IgnoreVerifySSL,
					Certificates:       []tls.Certificate{cert},
				})
			}
		}

		cc, err := grpcurl.BlockingDial(ctx, "tcp", e.URL, creds)
		if err != nil {
			return nil, fmt.Errorf("failed to dial grpc: %w", err)
		}
		return cc, nil
	}

	var cc *grpc.ClientConn
	var descSource grpcurl.DescriptorSource
	var refClient *grpcreflect.Client
	md := grpcurl.MetadataFromHeaders(headers)
	refCtx := metadata.NewOutgoingContext(ctx, md)
	cc, err = dial()
	if err != nil {
		return Result{Err: err.Error()}, fmt.Errorf("grpc dial error: %w", err)
	}
	if src, err := e.fileSource(venom.StringVarFromCtx(ctx, "venom.testsuite.workdir")); err != nil {
		return nil, err
	} else if src != nil {
		descSource = src
	} else {
		refClient = grpcreflect.NewClientAuto(refCtx, cc)
		descSource = grpcurl.DescriptorSourceFromServer(ctx, refClient)
	}

	// arrange for the RPCs to be cleanly shutdown
	defer func() {
		if refClient != nil {
			refClient.Reset()
			refClient = nil
		}
		if cc != nil {
			_ = cc.Close()
			cc = nil
		}
	}()

	if e.RequestFromReflection {
		over := data
		if !e.hasData() {
			over = nil
		}
		if data, err = requestFromReflection(descSource, e.Service, e.Method, e.Fill, over); err != nil {
			return nil, err
		}
	}
	if e.DataRepeat != nil {
		if data, err = e.DataRepeat.Expand(data); err != nil {
			return nil, err
		}
	} else if messages, ok := e.streamed(); ok {
		result.Request = messages
	} else {
		var sent interface{}
		if venom.JSONUnmarshal(data, &sent) == nil {
			result.Request = sent
		}
	}
	result.RequestSize, result.RequestSHA256 = digest(data)

	// prepare request and send
	in := bytes.NewReader(data)
	rf, formatter, err := grpcurl.RequestParserAndFormatterFor(
		grpcurl.FormatJSON,
		descSource,
		e.JSONDefaultFields,
		e.IncludeTextSeparator,
		in,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to construct request parser and formatter %s", err)
	}

	// prepare custom handler to handle response
	handle := customHandler{
		formatter: formatter,
		target:    &result,
	}

	// invoke the gRPC
	callCtx, cancelCall, err := e.callContext(ctx)
	if err != nil {
		return nil, err
	}

	defer cancelCall()

	supply := requestSupplier{next: rf.Next, handle: &handle, cancel: cancelCall, cancelAfterSend: e.CancelAfterSend}
	err = grpcurl.InvokeRPC(callCtx, descSource, cc, e.Service+"/"+e.Method, headers, &handle, supply.supply)
	if err != nil && supply.marshalErr != nil {
		result.Err = supply.marshalErr.Error()
		err = nil
	}
	if traceID != "" {
		result.TraceID = traceID
		wait := time.Duration(e.TraceWait) * time.Second
		if e.TraceWait <= 0 {
			wait = 20 * time.Second
		}
		result.TraceSaved, result.TraceFile, _ = tempo.Save(ctx, e.TempoURL, e.TraceDir, traceID, wait)
	}
	if e.ProtocolFile != "" {
		writeProtocol(e, data, &result, err)
	}
	if err != nil {
		return nil, fmt.Errorf("grpcurl.InvokeRPC() failed.\nUrl: %q\nService: %q\nMethod: %q\nData:%v: %v", e.URL, e.Service, e.Method, e.Data, err)
	}

	elapsed := time.Since(start)
	result.TimeSeconds = elapsed.Seconds()

	if handle.err != nil {
		result.Err = handle.err.Error()
	}

	// parse stdout as JSON
	var outJSONArray []interface{}
	if err := venom.JSONUnmarshal([]byte(result.Systemout), &outJSONArray); err != nil {
		outJSONMap := map[string]interface{}{}
		if err2 := venom.JSONUnmarshal([]byte(result.Systemout), &outJSONMap); err2 == nil {
			result.SystemoutJSON = outJSONMap
		}
	} else {
		result.SystemoutJSON = outJSONArray
	}

	// parse stderr output as JSON
	var errJSONArray []interface{}
	if err := venom.JSONUnmarshal([]byte(result.Systemerr), &errJSONArray); err != nil {
		errJSONMap := map[string]interface{}{}
		if err2 := venom.JSONUnmarshal([]byte(result.Systemerr), &errJSONMap); err2 == nil {
			result.SystemerrJSON = errJSONMap
		}
	} else {
		result.SystemerrJSON = errJSONArray
	}

	return result, nil
}
