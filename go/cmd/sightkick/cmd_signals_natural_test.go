package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// naturalApp is todo's corpus with the natural-experiment fixture's checks.
func naturalApp(t *testing.T) string {
	t.Helper()
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoDir, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../internal/signals/testdata/run/natural.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, ".sightkick", "signals.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return app
}

const denseCapture = `{
 "start": 1000,
 "actions": [{"at": 1100, "kind": "navigate", "target": "TodoList"}, {"at": 2000, "kind": "click", "target": "AddButton"}],
 "network": [], "console": [],
 "samples": [
  {"key": "FilterBar", "at": 1100, "rows": [{}]},
  {"key": "ListStatus", "at": 1100, "rows": []},
  {"key": "TodoItem", "at": 1100, "rows": [{"id": "seed-1", "completed": "false"}]},
  {"key": "TodoItem", "at": 2300, "rows": [{"id": "seed-1", "completed": "false"}, {"id": "n9", "completed": "false"}]}
 ],
 "coverage": [{"from": 1100, "to": 5000}]
}`

// A capture where nothing appears after the click: the check fails, with evidence.
const denseBad = `{
 "start": 1000,
 "actions": [{"at": 1100, "kind": "navigate", "target": "TodoList"}, {"at": 2000, "kind": "click", "target": "AddButton"}],
 "network": [], "console": [],
 "samples": [
  {"key": "FilterBar", "at": 1100, "rows": [{}]},
  {"key": "ListStatus", "at": 1100, "rows": []},
  {"key": "TodoItem", "at": 1100, "rows": [{"id": "seed-1", "completed": "false"}]}
 ],
 "coverage": [{"from": 1100, "to": 5000}]
}`

func writeCaps(t *testing.T, caps map[string]string) []string {
	t.Helper()
	dir := t.TempDir()
	var args []string
	for name, body := range caps {
		f := filepath.Join(dir, name+".json")
		if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, "--capture", f)
	}
	return args
}

// TestSignalsCheckCapture: `signals check --capture` judges the checks over
// recorded sessions, with no browser: instances per check, a failure's
// evidence, "no natural instance" for what nobody did, and a non-zero exit
// only for a failure.
func TestSignalsCheckCapture(t *testing.T) {
	app := naturalApp(t)

	var out, errOut bytes.Buffer
	args := append([]string{app, "add-shows-row", "delete-row", "--json"}, writeCaps(t, map[string]string{"good": denseCapture})...)
	if err := runSignalsCheck(&out, &errOut, args); err != nil {
		t.Fatalf("a passing session and an unperformed drive exit 0: %v\n%s", err, out.String())
	}
	var rep struct {
		Passing, Failing int
		NoInstance       int `json:"no_instance"`
		WithInstance     int `json:"with_instance"`
		Checks           []struct {
			Name, Status string
			Instances    int
		}
	}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("stdout is one JSON object: %v\n%s", err, out.String())
	}
	if rep.Passing != 1 || rep.NoInstance != 1 || rep.Failing != 0 || rep.WithInstance != 1 {
		t.Fatalf("%+v", rep)
	}

	out.Reset()
	args = append([]string{app, "add-shows-row"}, writeCaps(t, map[string]string{"bad": denseBad})...)
	err := runSignalsCheck(&out, &errOut, args)
	if err != errPrinted {
		t.Fatalf("a failed instance exits non-zero: %v", err)
	}
	for _, want := range []string{"✗ add-shows-row", "fail", "bad", "appear"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, out.String())
		}
	}

	// --capture takes no live-session flags.
	out.Reset()
	args = append([]string{app, "--url", "http://x"}, writeCaps(t, map[string]string{"good": denseCapture})...)
	if err := runSignalsCheck(&out, &errOut, args); err == nil || !strings.Contains(err.Error(), "--capture") {
		t.Fatalf("%v", err)
	}
}

// TestSignalsCheckSelection: the selectors are validated before any browser is
// needed, and --capture, which judges recorded sessions, takes none of them.
func TestSignalsCheckSelection(t *testing.T) {
	app := naturalApp(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--shard", "5/4"}, "--shard"},
		{[]string{"--shard", "x"}, "--shard"},
		{[]string{"--shard", "1/2/3"}, "--shard"},
		{[]string{"--shard", "1/2x"}, "--shard"},
		{[]string{"--shard", "1/"}, "--shard"},
		{[]string{"--shard", "0/2"}, "--shard"},
		{[]string{"--shard", " 1/2"}, "--shard"},
		{[]string{"--file", "nope.yaml"}, "files declaring checks: signals.yaml"},
		{[]string{"--match", "zzz*"}, "no checks to run"},
		{[]string{"--capture", "x.json", "--file", "signals.yaml"}, "--capture"},
	} {
		var out, errOut bytes.Buffer
		err := runSignalsCheck(&out, &errOut, append([]string{app}, tc.args...))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: got %v, want an error with %q", tc.args, err, tc.want)
		}
	}
}

// An empty shard is a success that reports "0 passed" without starting a
// session: with no sightmap binary to be found, the run still passes.
func TestSignalsCheckEmptyShardNeedsNoSession(t *testing.T) {
	app := naturalApp(t)
	t.Setenv("PATH", "")
	t.Setenv("SIGHTMAP_BIN", "")
	var out, errOut bytes.Buffer
	if err := runSignalsCheck(&out, &errOut, []string{app, "--match", "add-shows-row", "--shard", "2/2"}); err != nil {
		t.Fatalf("an empty shard should pass: %v", err)
	}
	if !strings.Contains(out.String(), "0 passed, 0 failed") {
		t.Errorf("report: %q", out.String())
	}
}
