package signals

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// An older sightmap prints `unknown subcommand "intercept"` on stderr and exits 0:
// that must read as "not supported", never as a rule that was added.
func TestInterceptReadsStderrWhateverTheExitStatus(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sightmap")
	script := func(body string) {
		t.Helper()
		if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	b := &CLIBackend{Bin: bin, CorpusDir: dir, Dir: dir}

	script(`echo 'sightmap browser: unknown subcommand "intercept"' >&2; echo 'usage...' >&2; exit 0`)
	if _, err := b.Intercept(InterceptRule{Request: "AddTodo", Status: 500}); !errors.Is(err, ErrNoIntercept) {
		t.Errorf("an old sightmap that exits 0: %v", err)
	}
	script(`exit 0`)
	if id, err := b.Intercept(InterceptRule{Request: "AddTodo", Status: 500}); err == nil {
		t.Errorf("no rule id printed: that is not an added rule (%q)", id)
	}
	script(`echo icpt-3`)
	if id, err := b.Intercept(InterceptRule{Request: "AddTodo", Status: 500, DelayMs: 10}); err != nil || id != "icpt-3" {
		t.Errorf("%q %v", id, err)
	}
	script(`echo 'no request "Nope" in the corpus' >&2; exit 1`)
	if _, err := b.Intercept(InterceptRule{Request: "Nope", Status: 500}); err == nil || errors.Is(err, ErrNoIntercept) {
		t.Errorf("a real failure is its own error: %v", err)
	}
}
