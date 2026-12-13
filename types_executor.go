package venom

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/gosimple/slug"
	"github.com/ovh/venom/interpolate"
	"github.com/pkg/errors"
	"github.com/rockbears/yaml"
)

// Executor execute a testStep.
type Executor interface {
	// Run run a Test Step
	Run(context.Context, TestStep) (interface{}, error)
}

type ExecutorRunner interface {
	Executor
	executorWithDefaultAssertions
	executorWithZeroValueResult
	ExecutorWithSetup
	Name() string
	Retry() int
	RetryIf() []string
	Delay() int
	Timeout() int
	// DelayDuration is the wait between two retries, sub-second precision.
	DelayDuration() time.Duration
	// TimeoutDuration is the step timeout, sub-second precision.
	TimeoutDuration() time.Duration
	Info() []string
	Type() string
	GetExecutor() Executor
}

var _ Executor = new(executor)

// ExecutorWrap contains an executor implementation and some attributes
type executor struct {
	Executor
	name    string
	retry   int           // nb retry a test case if it is in failure.
	retryIf []string      // retry conditions to check before performing any retries
	delay   time.Duration // delay between two retries
	timeout time.Duration // timeout on executor
	info    []string      // info to display after the run and before the assertion
	stype   string        // builtin, plugin, user
}

func (e executor) Name() string {
	return e.name
}

func (e executor) Type() string {
	return e.stype
}

func (e executor) Retry() int {
	return e.retry
}

func (e executor) RetryIf() []string {
	return e.retryIf
}

// Delay is the retry delay in whole seconds, kept for compatibility with v1.3.0.
func (e executor) Delay() int {
	return int(e.delay / time.Second)
}

// Timeout is the step timeout in whole seconds, kept for compatibility with v1.3.0.
func (e executor) Timeout() int {
	return int(e.timeout / time.Second)
}

func (e executor) DelayDuration() time.Duration {
	return e.delay
}

func (e executor) TimeoutDuration() time.Duration {
	return e.timeout
}

func (e executor) Info() []string {
	return e.info
}

func (e executor) GetExecutor() Executor {
	return e.Executor
}

func (e executor) GetDefaultAssertions() *StepAssertions {
	if e.Executor == nil {
		return nil
	}
	x, ok := e.Executor.(executorWithDefaultAssertions)
	if ok {
		return x.GetDefaultAssertions()
	}
	return nil
}

func (e executor) ZeroValueResult() interface{} {
	if e.Executor == nil {
		return nil
	}
	x, ok := e.Executor.(executorWithZeroValueResult)
	if ok {
		return x.ZeroValueResult()
	}
	return nil
}

func (e executor) Setup(ctx context.Context, vars H) (context.Context, error) {
	if e.Executor == nil {
		return ctx, nil
	}
	x, ok := e.Executor.(ExecutorWithSetup)
	if ok {
		return x.Setup(ctx, vars)
	}
	return ctx, nil
}

func (e executor) TearDown(ctx context.Context) error {
	if e.Executor == nil {
		return nil
	}
	x, ok := e.Executor.(ExecutorWithSetup)
	if ok {
		return x.TearDown(ctx)
	}
	return nil
}

func (e executor) Run(ctx context.Context, step TestStep) (interface{}, error) {
	if e.Executor == nil {
		return nil, nil
	}
	return e.Executor.Run(ctx, step)
}

func newExecutorRunner(e Executor, name, stype string, retry int, retryIf []string, delay, timeout time.Duration, info []string) ExecutorRunner {
	return &executor{
		Executor: e,
		name:     name,
		retry:    retry,
		retryIf:  retryIf,
		delay:    delay,
		timeout:  timeout,
		info:     info,
		stype:    stype,
	}
}

// executorWithDefaultAssertions execute a testStep.
type executorWithDefaultAssertions interface {
	// GetDefaultAssertion returns default assertions
	GetDefaultAssertions() *StepAssertions
}

type executorWithZeroValueResult interface {
	ZeroValueResult() interface{}
}

// ExecutorWithCallTimeout is an executor that reads the step timeout as the deadline of its own call and reports the
// passed deadline in its result; such a step is not cut short by the step timeout.
type ExecutorWithCallTimeout interface {
	OwnsStepTimeout() bool
}

func ownsStepTimeout(e ExecutorRunner) bool {
	x, ok := e.GetExecutor().(ExecutorWithCallTimeout)
	return ok && x.OwnsStepTimeout()
}

type ExecutorWithSetup interface {
	Setup(ctx context.Context, vars H) (context.Context, error)
	TearDown(ctx context.Context) error
}

func GetExecutorResult(r interface{}) map[string]interface{} {
	d, err := Dump(r)
	if err != nil {
		panic(err)
	}
	return d
}

type UserExecutor struct {
	Executor  string
	Input     H                 `json:"input" yaml:"input"`
	TestSteps []json.RawMessage `json:"steps" yaml:"steps"`
	Raw       []byte            `json:"-" yaml:"-"` // the raw file content of the executor
	RawInputs []byte            `json:"-" yaml:"-"`
	Filename  string            `json:"-" yaml:"-"`
	Output    json.RawMessage   `json:"output" yaml:"output"`
}

// Run is not implemented on user executor
func (ux UserExecutor) Run(ctx context.Context, step TestStep) (interface{}, error) {
	return nil, errors.New("Run not implemented for user interface, use RunUserExecutor instead")
}

func (ux UserExecutor) ZeroValueResult() interface{} {
	type Output struct {
		Result interface{} `json:"result"`
	}
	output := &Output{
		Result: ux.Output,
	}
	outputS, err := json.Marshal(output)
	if err != nil {
		return ""
	}

	result := make(map[string]interface{})
	err = JSONUnmarshal(outputS, &result)
	if err != nil {
		return ""
	}
	return result
}

// RunUserExecutor runs a user executor with the given context, runner, test case, test step result, and step.
func (v *Venom) RunUserExecutor(ctx context.Context, runner ExecutorRunner, tcIn *TestCase, tsIn *TestStepResult, step TestStep) (interface{}, error) {
	vrs := tcIn.TestSuiteVars.Clone()
	ux := runner.GetExecutor().(UserExecutor)
	var tsVars map[string]string
	newUX := UserExecutor{}
	var err error

	// process inputs
	if len(ux.RawInputs) != 0 {
		tsVars, err = DumpString(vrs)
		if err != nil {
			return nil, errors.Wrapf(err, "error processing executor inputs: unable to dump testsuite vars")
		}

		interpolatedInput, err := interpolate.Do(string(ux.RawInputs), tsVars)
		if err != nil {
			return nil, errors.Wrapf(err, "unable to interpolate executor inputs %q", ux.Executor)
		}

		err = yaml.Unmarshal([]byte(interpolatedInput), &newUX)
		if err != nil {
			return nil, errors.Wrapf(err, "unable to unmarshal inputs for executor %q - raw interpolated:\n%v", ux.Executor, string(interpolatedInput))
		}

		for k, va := range newUX.Input {
			if strings.HasPrefix(k, "input.") {
				// do not reinject input.vars from parent user executor if exists
				continue
			} else if !strings.HasPrefix(k, "venom") {
				if vl, ok := step[k]; ok && vl != nil && vl != "" { // value from step and not nil/empty
					vrs.AddWithPrefix("input", k, vl)
				} else { // default value from executor
					vrs.AddWithPrefix("input", k, va)
				}
			} else {
				vrs.Add(k, va)
			}
		}
		tsVars, err = DumpString(vrs)
		if err != nil {
			return nil, errors.Wrapf(err, "error processing executor inputs: unable to dump testsuite vars")
		}
	}

	interpolatedFull, err := interpolate.Do(string(ux.Raw), tsVars)
	if err != nil {
		return nil, errors.Wrapf(err, "unable to interpolate executor %q", ux.Executor)
	}
	// quote any remaining template expressions to ensure proper YAML parsing
	sanitized := quoteTemplateExpressions([]byte(interpolatedFull))

	err = yaml.Unmarshal([]byte(sanitized), &newUX)
	if err != nil {
		return nil, errors.Wrapf(err, "unable to unmarshal executor %q - raw interpolated :\n%v", ux.Executor, string(sanitized))
	}
	ux.Output = newUX.Output

	tc := &TestCase{
		TestCaseInput: TestCaseInput{
			Name:         ux.Executor,
			Vars:         vrs,
			RawTestSteps: newUX.TestSteps,
		},
		number:          tcIn.number,
		TestSuiteVars:   tcIn.TestSuiteVars,
		IsExecutor:      true,
		TestStepResults: make([]TestStepResult, 0),
	}

	tc.originalName = tc.Name
	tc.Name = slug.Make(tc.Name)
	tc.Vars.Add("venom.testcase", tc.Name)
	tc.Vars.Add("venom.executor.filename", ux.Filename)
	tc.Vars.Add("venom.executor.name", ux.Executor)
	tc.computedVars = H{}

	Debug(ctx, "running user executor %v", tc.Name)
	Debug(ctx, "with vars: %v", vrs)

	v.runTestSteps(ctx, tc, tsIn)

	// Merge inner step results into the parent test step result so they
	// appear in JUnit XML, JSON, HTML, and other report outputs.
	for _, innerResult := range tc.TestStepResults {
		if len(innerResult.Errors) > 0 {
			tsIn.Errors = append(tsIn.Errors, innerResult.Errors...)
		}
		if len(innerResult.ComputedInfo) > 0 {
			tsIn.ComputedInfo = append(tsIn.ComputedInfo, innerResult.ComputedInfo...)
		}
		if strings.TrimSpace(innerResult.Systemout) != "" {
			tsIn.Systemout += innerResult.Systemout
		}
		if strings.TrimSpace(innerResult.Systemerr) != "" {
			tsIn.Systemerr += innerResult.Systemerr
		}
	}

	keepUserExecutorCall(tcIn, tc, tsIn)

	computedVars, err := DumpStringPreserveCase(tc.computedVars)
	if err != nil {
		return nil, errors.Wrapf(err, "unable to dump testcase computedVars")
	}

	type Output struct {
		Result json.RawMessage `json:"result"`
	}
	output := Output{
		Result: ux.Output,
	}
	outputString, err := json.Marshal(output)
	if err != nil {
		return nil, err
	}

	// Evaluate each JSON string with raw variables, then encode the result so
	// helpers run before newlines and other special characters are escaped.
	jsonString := regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	outputS := jsonString.ReplaceAllStringFunc(string(outputString), func(quoted string) string {
		if err != nil {
			return quoted
		}
		var value string
		if err = json.Unmarshal([]byte(quoted), &value); err != nil {
			return quoted
		}
		value, err = interpolate.Do(value, computedVars)
		if err != nil {
			return quoted
		}
		var encoded []byte
		encoded, err = json.Marshal(value)
		return string(encoded)
	})
	if err != nil {
		return nil, err
	}

	var outputResult interface{}
	if err := yaml.Unmarshal([]byte(outputS), &outputResult); err != nil {
		return nil, errors.Wrapf(err, "unable to unmarshal")
	}

	// here, we have the user executor results.
	// and for each key in output, we try to add the json version
	// this will allow user to use json version of output (map, etc...)
	// because, it's not possible to to that:
	// output:
	//   therawout: {{.result.systemout}}
	//
	// test is in file user_executor.yml

	result, err := Dump(outputResult)
	if err != nil {
		return nil, errors.Wrapf(err, "unable to compute result")
	}

	if len(tsIn.Errors) > 0 {
		Error(ctx, "user executor %q failed - raw interpolated:\n%v\n", ux.Executor, string(sanitized))
		return outputResult, fmt.Errorf("executor %q failed", ux.Executor)
	}

	for k, v := range result {
		switch z := v.(type) {
		case string:
			var outJSON interface{}
			if err := JSONUnmarshal([]byte(z), &outJSON); err == nil {
				result[k+"json"] = outJSON
				// Now we have to dump this object, but the key will change if this is a array or not
				if reflect.ValueOf(outJSON).Kind() == reflect.Slice {
					prefix := k + "json"
					splitPrefix := strings.Split(prefix, ".")
					prefix += "." + splitPrefix[len(splitPrefix)-1]
					outJSONDump, err := Dump(outJSON)
					if err != nil {
						return nil, errors.Wrapf(err, "unable to compute result")
					}
					for ko, vo := range outJSONDump {
						result[prefix+ko] = vo
					}
				} else {
					outJSONDump, err := DumpWithPrefix(outJSON, k+"json")
					if err != nil {
						return nil, errors.Wrapf(err, "unable to compute result")
					}
					for ko, vo := range outJSONDump {
						result[ko] = vo
					}
				}
			}
		}
	}
	return result, nil
}

// quoteTemplateExpressions adds double quotes around template expressions in YAML content.
// It specifically targets expressions that follow a colon and whitespace like 'key: {{.variable}}'
// and are not already enclosed in quotes. This ensures proper YAML parsing of template variables.
func quoteTemplateExpressions(content []byte) []byte {
	// First capture group matches everything up to the colon, checking the last non-whitespace
	// character isn't a quote (to skip JSON keys)
	re := regexp.MustCompile(`(?m)(^.*[^"\s][\s]*)(:\s+)({{.*?}})(.*?)(?:\s*)$`)

	// Put quotes around the template expression and what follows it
	return re.ReplaceAll(content, []byte(`$1$2"$3$4"`))
}

// keepUserExecutorCall puts the result of the call made inside a user executor — its request, code, answer and trace id —
// on the step of the executor, and the trace folders of its steps on the testcase, whatever the outcome. A user executor
// that checks the answer inside itself fails before its output is built, so without it the protocol of a call that did
// not answer 200 had no request, no answer and no trace (runs 17-1…17-3). The output of a passed executor is added over
// it (RunTestStep), so its keys win.
func keepUserExecutorCall(tcIn, inner *TestCase, tsIn *TestStepResult) {
	tcIn.traceDirs = append(tcIn.traceDirs, protocolTraceDirs(inner)...)
	call, _ := protocolLastCall(inner, nil)
	if call == nil {
		return
	}
	if tsIn.ComputedVars == nil {
		tsIn.ComputedVars = H{}
	}
	for k, val := range call.ComputedVars {
		if strings.HasPrefix(k, "result.") {
			tsIn.ComputedVars[k] = val
		}
	}
}
