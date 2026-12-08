package grpc

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/golang/protobuf/proto"

	"github.com/ovh/venom"
)

// OwnsStepTimeout tells venom that the step timeout is the deadline of the call: a passed deadline is the result code
// 4, not a step cut short.
func (Executor) OwnsStepTimeout() bool {
	return true
}

// callContext is the context of the call, bounded by Timeout when one is set.
func (e Executor) callContext(ctx context.Context) (context.Context, context.CancelFunc, error) {
	timeout, err := venom.ParseWaitDuration(e.Timeout)
	if err != nil {
		return nil, nil, fmt.Errorf("grpc timeout: %w", err)
	}

	if timeout <= 0 {
		callCtx, cancel := context.WithCancel(ctx)

		return callCtx, cancel, nil
	}

	callCtx, cancel := context.WithTimeout(ctx, timeout)

	return callCtx, cancel, nil
}

// requestSupplier feeds the request messages to the call. A message that does not marshal is kept as marshalErr, so the
// step reports it as result.err. With cancelAfterSend a client stream is cancelled after its last message instead of
// being closed.
type requestSupplier struct {
	next            func(proto.Message) error
	handle          *customHandler
	cancel          context.CancelFunc
	cancelAfterSend bool
	marshalErr      error
}

func (s *requestSupplier) supply(m proto.Message) error {
	err := s.next(m)

	switch {
	case errors.Is(err, io.EOF):
		if s.cancelAfterSend && s.handle.method != nil && s.handle.method.IsClientStreaming() {
			s.cancel()
		}

	case err != nil:
		s.marshalErr = err

	default:
	}

	return err
}
