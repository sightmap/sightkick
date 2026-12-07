package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const todoNextDir = "internal/signals/testdata/todo-next"

// TestSignalsLintExitsNonZeroOnErrors: todo-next's committed checks have
// errors (see the golden in internal/signals), so lint fails, and --json still
// prints exactly one object on stdout.
func TestSignalsLintExitsNonZeroOnErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	err := runSignalsLint(&out, &errOut, []string{todoNextDir, "--json"})
	if err != errPrinted {
		t.Fatalf("want errPrinted (exit non-zero), got %v", err)
	}
	var rep struct {
		Diagnostics []struct{ Severity, Code string }
		Signals     []struct{ Name string }
	}
	if jerr := json.Unmarshal(out.Bytes(), &rep); jerr != nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", jerr, out.String())
	}
	if len(rep.Signals) != 13 || len(rep.Diagnostics) == 0 {
		t.Fatalf("report: %d signals, %d diagnostics", len(rep.Signals), len(rep.Diagnostics))
	}

	out.Reset()
	err = runSignalsLint(&out, &errOut, []string{todoNextDir})
	if err == nil || !strings.Contains(err.Error(), "error(s) in the signals") {
		t.Fatalf("text mode: want an error count, got %v", err)
	}
	if !strings.Contains(out.String(), "## Environments") {
		t.Errorf("text report lacks the environment table:\n%s", out.String())
	}
}

// TestSignalsLintNeedsNoTools: a directory with signals and no `tools:` lints
// clean, where `build` reports "defines no tools".
func TestSignalsLintNeedsNoTools(t *testing.T) {
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoNextDir, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	sk := filepath.Join(app, ".sightkick")
	os.MkdirAll(sk, 0o755)
	os.WriteFile(filepath.Join(sk, "s.yaml"), []byte("signals:\n  - name: Press\n    match: {click: AddButton}\n"), 0o644)
	var out, errOut bytes.Buffer
	if err := runSignalsLint(&out, &errOut, []string{app}); err != nil {
		t.Fatalf("lint failed: %v\n%s", err, out.String())
	}
}
