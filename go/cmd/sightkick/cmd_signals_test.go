package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const todoNextDir = "../../internal/signals/testdata/todo-next"

// brokenApp is todo-next's corpus with one signal naming a component the
// corpus lacks.
func brokenApp(t *testing.T) string {
	t.Helper()
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoNextDir, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(app, ".sightkick"), os.DirFS(filepath.Join(todoNextDir, ".sightkick"))); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(app, ".sightkick", "broken.yaml"), []byte("signals:\n  - name: PressNothing\n    match: {click: AddButon}\n"), 0o644)
	return app
}

// TestSignalsLintCleanOnTodoNext: todo-next's signals and checks lint clean.
func TestSignalsLintCleanOnTodoNext(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := runSignalsLint(&out, &errOut, []string{todoNextDir}); err != nil {
		t.Fatalf("lint failed: %v\n%s", err, out.String())
	}
}

// TestSignalsLintExitsNonZeroOnErrors: a signal naming an unknown component
// fails lint, and --json still prints exactly one object on stdout.
func TestSignalsLintExitsNonZeroOnErrors(t *testing.T) {
	app := brokenApp(t)
	var out, errOut bytes.Buffer
	err := runSignalsLint(&out, &errOut, []string{app, "--json"})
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
	if len(rep.Signals) != 15 || len(rep.Diagnostics) == 0 {
		t.Fatalf("report: %d signals, %d diagnostics", len(rep.Signals), len(rep.Diagnostics))
	}

	out.Reset()
	err = runSignalsLint(&out, &errOut, []string{app})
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

// coverageApp is todo-next's corpus with a signals file that leaves a signal
// no check drives.
func coverageApp(t *testing.T, extra string) string {
	t.Helper()
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoNextDir, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	sk := filepath.Join(app, ".sightkick")
	os.MkdirAll(sk, 0o755)
	src := "environments:\n  test-cli:\n    causes: [click]\n    observes: [click, state]\nsignals:\n  - name: Press\n    match: {click: AddButton}\n" + extra
	os.WriteFile(filepath.Join(sk, "s.yaml"), []byte(src), 0o644)
	return app
}

// TestSignalsLintCoverage: --coverage adds the section and stays a warning
// (exit zero); --strict turns an open finding into a failure; plain lint says
// nothing about coverage.
func TestSignalsLintCoverage(t *testing.T) {
	app := coverageApp(t, "")

	var out, errOut bytes.Buffer
	if err := runSignalsLint(&out, &errOut, []string{app}); err != nil || strings.Contains(out.String(), "## Coverage") {
		t.Fatalf("plain lint: err %v, coverage section present: %v", err, strings.Contains(out.String(), "## Coverage"))
	}

	out.Reset()
	if err := runSignalsLint(&out, &errOut, []string{app, "--coverage"}); err != nil {
		t.Fatalf("--coverage is a warning, not a failure: %v", err)
	}
	for _, want := range []string{"## Coverage", "[unchecked] Press", "[no-failure] AddTodo"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	err := runSignalsLint(&out, &errOut, []string{app, "--strict"})
	if err == nil || !strings.Contains(err.Error(), "coverage finding(s) open") {
		t.Fatalf("--strict with open findings: want a failure, got %v", err)
	}

	out.Reset()
	err = runSignalsLint(&out, &errOut, []string{app, "--strict", "--json"})
	if err != errPrinted {
		t.Fatalf("--strict --json: want errPrinted, got %v", err)
	}
	var rep struct {
		Coverage struct {
			Findings []struct{ Kind, Subject string }
		}
		Counts map[string]int
	}
	if jerr := json.Unmarshal(out.Bytes(), &rep); jerr != nil || len(rep.Coverage.Findings) == 0 || rep.Counts["coverage"] != len(rep.Coverage.Findings) {
		t.Fatalf("json coverage: %v, %+v", jerr, rep)
	}
}

// TestSignalsLintStrictPassesWhenExcused: every finding closed or marked out of
// scope is a clean --strict run.
func TestSignalsLintStrictPassesWhenExcused(t *testing.T) {
	app := coverageApp(t, `checks:
  - name: press
    env: test-cli
    drive: {signal: Press}
out-of-scope:
  - no-failure: [ListTodos, AddTodo, UpdateTodo, DeleteTodo, ClearCompleted]
    why: failure behaviour is not specified for this fixture
  - unordered: TodoItem
    why: none
`)
	var out, errOut bytes.Buffer
	err := runSignalsLint(&out, &errOut, []string{app, "--strict"})
	// Everything the corpus has but this signal doesn't read is still open.
	if err == nil || !strings.Contains(out.String(), "[unread]") || strings.Contains(out.String(), "[no-failure] AddTodo:") {
		t.Fatalf("want only unread findings open, got %v\n%s", err, out.String())
	}
}
