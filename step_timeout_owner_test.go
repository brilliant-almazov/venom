package venom

import (
	"context"
	"testing"
	"time"
)

type slowCall struct {
	owns bool
}

func (s slowCall) Run(context.Context, TestStep) (interface{}, error) {
	time.Sleep(100 * time.Millisecond)

	return "answered", nil
}

func (s slowCall) OwnsStepTimeout() bool {
	return s.owns
}

func TestStepTimeoutOwnedByTheExecutorDoesNotCutTheStep(t *testing.T) {
	e := newExecutorRunner(slowCall{owns: true}, "grpc", "builtin", 0, nil, 0, 20*time.Millisecond, nil)

	out, err := (&Venom{}).runTestStepExecutor(context.Background(), e, &TestCase{}, &TestStepResult{}, TestStep{})
	if err != nil || out != "answered" {
		t.Fatalf("out %v err %v", out, err)
	}
}

func TestStepTimeoutCutsAStepItsExecutorDoesNotOwn(t *testing.T) {
	e := newExecutorRunner(slowCall{}, "grpc", "builtin", 0, nil, 0, 20*time.Millisecond, nil)

	_, err := (&Venom{}).runTestStepExecutor(context.Background(), e, &TestCase{}, &TestStepResult{}, TestStep{})
	if err == nil {
		t.Fatal("the step timeout did not cut the step")
	}
}
