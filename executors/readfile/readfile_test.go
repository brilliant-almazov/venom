package readfile

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ovh/venom"
)

func run(t *testing.T, step venom.TestStep) Result {
	t.Helper()

	ctx := context.WithValue(context.Background(), venom.ContextKey("var.venom.testsuite.workdir"), t.TempDir())

	out, err := Executor{}.Run(ctx, step)
	if err != nil {
		t.Fatal(err)
	}

	r, ok := out.(Result)
	if !ok {
		t.Fatalf("result type %T", out)
	}

	return r
}

func TestEmptyGlobWithAllowEmptyIsCountZero(t *testing.T) {
	dir := t.TempDir()

	r := run(t, venom.TestStep{"path": filepath.Join(dir, "*"), "allow_empty": true})

	if r.Err != "" || r.Count != 0 {
		t.Fatalf("err %q count %d", r.Err, r.Count)
	}
}

func TestEmptyGlobWithoutAllowEmptyIsAnError(t *testing.T) {
	dir := t.TempDir()

	r := run(t, venom.TestStep{"path": filepath.Join(dir, "*")})

	if r.Err == "" || r.Count != 0 {
		t.Fatalf("err %q count %d", r.Err, r.Count)
	}
}

func TestCountIsTheNumberOfMatchedFiles(t *testing.T) {
	dir := t.TempDir()

	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	r := run(t, venom.TestStep{"path": filepath.Join(dir, "*"), "allow_empty": true})

	if r.Err != "" || r.Count != 2 {
		t.Fatalf("err %q count %d", r.Err, r.Count)
	}
}
