package signals

import (
	"encoding/json"
	"reflect"
	"testing"
)

// A Record leaves the process as JSON and comes back recognizing the same.
func TestRecordJSONRoundTrip(t *testing.T) {
	l := loadRun(t, "check")
	r := rec(append(addTrace(t),
		resp(300, "ListTodos", "GET /api/todos → 200", row("status", "200", "active_count", "4")),
		&Event{At: at(320), Kind: KKey, Key: "Enter", In: query(t, "NewTodoField"), Desc: "pressed Enter"}),
		ob("ItemCount", 350, row("count", "4")), ob("ItemCount", 600, row("count", "4")),
		ob("TodoItem", 400, row("id", "n1", "text", "milk")), ob("TodoItem", 700, row("id", "n1", "text", "milk")))
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var back Record
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if len(back.Events) != len(r.Events) || len(back.Obs) != len(r.Obs) || !back.Start.Equal(r.Start) || !back.End.Equal(r.End) {
		t.Fatalf("shape changed: %d/%d events, %d/%d samples", len(back.Events), len(r.Events), len(back.Obs), len(r.Obs))
	}
	for _, name := range []string{"AddOne", "CountFollows"} {
		want, got := l.RecognizeSignal(r, name), l.RecognizeSignal(&back, name)
		if len(want.Matches) == 0 {
			t.Fatalf("%s: the original doesn't match, the test proves nothing", name)
		}
		if len(want.Matches) != len(got.Matches) || !reflect.DeepEqual(want.Matches[0].Binds, got.Matches[0].Binds) {
			t.Errorf("%s: %+v vs %+v", name, want.Matches, got.Matches)
		}
	}
	var key *Event
	for _, e := range back.Events {
		if e.Kind == KKey {
			key = e
		}
	}
	if key == nil || key.Key != "Enter" || key.In == nil || key.In.Parts[0].Name != "NewTodoField" {
		t.Errorf("the key event lost its focus: %+v", key)
	}
}

// A capture is classified with the corpus: the daemon's entries become the
// events the matcher reads, and the signals are recognized with their captures.
func TestCaptureBecomesARecord(t *testing.T) {
	l := loadRun(t, "check")
	c := &SessionCapture{
		Start: 1000,
		Actions: []CaptureAction{
			{At: 1100, Kind: KInput, Target: "NewTodoField", Value: "milk"},
			{At: 1200, Kind: KClick, Target: "AddButton"},
		},
		Network: []NetEntry{
			{Method: "POST", URL: "http://x/api/todos", Status: 201, Ts: 1210, DurationMs: 90, Matches: []string{"AddTodo"}, Props: []PropValue{{Name: "text", Value: "milk"}, {Name: "id", Value: "n1"}}},
		},
		Console: []ConsoleEntry{{Level: "exception", Text: "Error: boom", Ts: 1500}},
		Samples: []CaptureSample{
			{Key: "TodoItem", At: 1400, Rows: []map[string]string{{"id": "n1", "text": "milk"}}},
			{Key: "TodoItem", At: 1900, Rows: []map[string]string{{"id": "n1", "text": "milk"}}},
		},
	}
	recd, err := l.Record(c)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := l.RecognizeAll(recd, "AddOne", "UncaughtError")
	if err != nil {
		t.Fatal(err)
	}
	add := rep.Signals[0]
	if add.Status != RecMatched || len(add.Matches) != 1 || add.Matches[0].Binds["id"] != "n1" {
		t.Fatalf("AddOne: %+v", add)
	}
	if m := add.Matches[0]; m.StartMs != 100 || m.First != 0 || len(m.Events) != 4 {
		t.Errorf("span: %+v", m)
	}
	if u := rep.Signals[1]; u.Status != RecMatched {
		t.Errorf("UncaughtError: %+v", u)
	}
	if _, err := l.Record(&SessionCapture{Actions: []CaptureAction{{Kind: KResponse}}}); err == nil {
		t.Error("a capture can't carry a response as an action: those are the logs")
	}
}

// What the matcher refuses is reported as such, never matched loosely; what it
// could judge but found nothing for is a plain none; a state nobody sampled is
// unobserved.
func TestRecognizeAllStatuses(t *testing.T) {
	l := loadRun(t, "check")
	recd := rec(addTrace(t))
	rep, err := l.RecognizeAll(recd, "Reps", "Edges", "AddThenClear", "ThreeLeft")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*RecSignal{}
	for _, s := range rep.Signals {
		got[s.Name] = s
	}
	for _, n := range []string{"Reps", "Edges"} {
		if got[n].Status != RecRefused || len(got[n].Reasons) == 0 || len(got[n].Matches) != 0 {
			t.Errorf("%s: %+v", n, got[n])
		}
	}
	if got["AddThenClear"].Status != RecNone || got["AddThenClear"].Why == "" {
		t.Errorf("AddThenClear: %+v", got["AddThenClear"])
	}
	if got["ThreeLeft"].Status != RecUnobserved {
		t.Errorf("ThreeLeft: %+v", got["ThreeLeft"])
	}
	if _, err := l.RecognizeAll(recd, "Nope"); err == nil {
		t.Error("an unknown signal is an error")
	}
}

// The reads a recorder must take are those of the signals that can be judged.
func TestRecognizeWatchesSkipRefusedSignals(t *testing.T) {
	l := loadRun(t, "check")
	keys := map[string]bool{}
	for _, w := range l.RecognizeWatches() {
		keys[w.Key] = true
	}
	for _, k := range []string{"TodoItem", "ItemCount"} {
		if !keys[k] {
			t.Errorf("no watch for %s: %v", k, keys)
		}
	}
}
