package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const captureJSON = `{
 "start": 1000,
 "actions": [
  {"at": 1100, "kind": "input", "target": "NewTodoField", "value": "milk"},
  {"at": 1200, "kind": "click", "target": "AddButton"}
 ],
 "network": [{"method": "POST", "url": "http://localhost:1/api/todos", "status": 201, "ts": 1210, "durationMs": 90, "matches": ["AddTodo"],
   "props": [{"name": "text", "value": "milk"}, {"name": "id", "value": "n1"}]}],
 "console": [],
 "samples": [
  {"key": "TodoItem", "at": 1400, "rows": [{"id": "n1", "text": "milk", "completed": "false"}]},
  {"key": "NewTodoField", "at": 1400, "rows": [{}]},
  {"key": "NewTodoField", "at": 1900, "rows": [{}]}
 ]
}`

// TestSignalsRecognizeCapture: a capture is recognized with todo-next's own signals,
// the text report names the matches, and --json is one object whose refused
// signals say why.
func TestSignalsRecognizeCapture(t *testing.T) {
	file := filepath.Join(t.TempDir(), "capture.json")
	if err := os.WriteFile(file, []byte(captureJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if err := runSignalsRecognize(&out, &errOut, []string{todoNextDir, "--capture", file, "--json"}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	var rep struct {
		App     string
		Signals []struct {
			Name    string
			Status  string
			Reasons []string
			Matches []struct {
				Binds map[string]string
				First int
			}
		}
	}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", err, out.String())
	}
	by := map[string]int{}
	for i, s := range rep.Signals {
		by[s.Name] = i
	}
	if len(rep.Signals) != 14 {
		t.Fatalf("every signal is reported: %d", len(rep.Signals))
	}
	if s := rep.Signals[by["AddTodo"]]; s.Status != "matched" || len(s.Matches) != 1 || s.Matches[0].Binds["id"] != "n1" {
		t.Errorf("AddTodo: %+v", s)
	}
	if s := rep.Signals[by["Tidy"]]; s.Status != "not recognizable" || len(s.Reasons) == 0 || !strings.Contains(s.Reasons[0], "rep:") {
		t.Errorf("Tidy uses rep: and must be refused, not guessed: %+v", s)
	}

	out.Reset()
	if err := runSignalsRecognize(&out, &errOut, []string{todoNextDir, "--capture", file, "AddTodo", "Tidy"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"AddTodo: 1 match(es)", "$id=n1", "Tidy: not recognizable", "`rep:` isn't recognized yet"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("text report lacks %q:\n%s", want, out.String())
		}
	}
}

// TestSignalsRecognizeNeedsOneInput: exactly one of --record and --capture; an
// unreadable record is an error and --json says so as one object.
func TestSignalsRecognizeNeedsOneInput(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := runSignalsRecognize(&out, &errOut, []string{todoNextDir}); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Errorf("want the one-input error, got %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	os.WriteFile(bad, []byte(`{"nothing": true}`), 0o644)
	out.Reset()
	if err := runSignalsRecognize(&out, &errOut, []string{todoNextDir, "--record", bad, "--json"}); err != errPrinted {
		t.Fatalf("want errPrinted, got %v", err)
	}
	var f jsonFailure
	if err := json.Unmarshal(out.Bytes(), &f); err != nil || !strings.Contains(f.Error, "not a record") {
		t.Errorf("want a JSON failure naming the problem: %v %s", err, out.String())
	}
}

// TestSignalsRecognizeWatches: the reads a recorder takes come from the signals themselves.
func TestSignalsRecognizeWatches(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := runSignalsRecognize(&out, &errOut, []string{todoNextDir, "--watches"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"TodoItem  (props: ", "ItemCount  (props: count)", "NewTodoField  (props: value)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("watches lack %q:\n%s", want, out.String())
		}
	}
}
