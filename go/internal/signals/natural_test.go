package signals

import (
	"encoding/json"
	"strings"
	"testing"
)

// The natural-experiment report over scripted dense records (timeline_test.go
// has the recognition rules it rests on).

func TestNaturalExperimentsReport(t *testing.T) {
	l := loadRun(t, "natural")
	samplesWith := func(extra ...*Obs) []*Obs { return append(onListSamples(), extra...) }
	good := dense(rec([]*Event{nav(0), click(t, 100, "AddButton")},
		samplesWith(ob("TodoItem", 300, row("id", "seed-1", "completed", "false"), row("id", "n9", "completed", "false")))...), [2]int{0, 3000})
	bad := dense(rec([]*Event{nav(0), click(t, 100, "AddButton")}, samplesWith()...), [2]int{0, 3000}) // nothing appears
	rep, err := l.NaturalExperiments([]NamedRecord{{"good", good}, {"bad", bad}}, "add-shows-row", "delete-row")
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]*NatCheck{}
	for _, c := range rep.Checks {
		by[c.Name] = c
	}
	add := by["add-shows-row"]
	if add.Status != NatStatusFail || add.Instances != 2 || add.Passed != 1 || add.Failed != 1 {
		t.Fatalf("one capture passes, the other fails: %+v", add)
	}
	var ev *NatInstance
	for i := range add.Found {
		if add.Found[i].Verdict == NatFail {
			ev = &add.Found[i]
		}
	}
	if ev == nil || ev.Capture != "bad" || len(ev.Evidence) == 0 || !strings.Contains(ev.Evidence[0].Saw, "appear") {
		t.Fatalf("a failure carries its evidence: %+v", ev)
	}
	if del := by["delete-row"]; del.Status != NatStatusNone || del.Instances != 0 {
		t.Fatalf("nobody deleted anything: that's no natural instance, not a failure: %+v", del)
	}
	if !rep.Failed() || rep.Failing != 1 || rep.NoInstance != 1 || rep.WithInstance != 1 {
		t.Fatalf("%+v", rep)
	}
	var sb strings.Builder
	rep.Render(&sb)
	has(t, sb.String(), "no natural instance")
	has(t, sb.String(), "1 of 2 checks have a natural instance")
	// The JSON is the report.
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	has(t, string(data), `"status":"no natural instance"`)
}

func TestConditionNotObservedIsNoInstanceNotAFailure(t *testing.T) {
	l := loadRun(t, "natural")
	// A refused-add check over a session in which the add went through: the
	// condition (a 5xx) never occurred, so the occurrence isn't an instance.
	ok := dense(rec([]*Event{nav(0), click(t, 100, "AddButton"), resp(300, "AddTodo", "POST → 201", row("status", "201"))}, onListSamples()...), [2]int{0, 3000})
	rep, _ := l.NaturalExperiments([]NamedRecord{{"ok", ok}}, "refused-adds-nothing")
	c := rep.Checks[0]
	if c.Status != NatStatusNone || c.Excluded != 1 || c.Failed != 0 {
		t.Fatalf("%+v", c)
	}
}

// A session is many spans, and a span's page settles when the person acts again,
// not when the capture ends (here plain samples, no coverage). `added-is-listed`
// reads the list once the add is over: a later delete mustn't make it fail.
func TestSampledSpanSettlesAtThePersonsNextAction(t *testing.T) {
	l := loadRun(t, "natural")
	chk := l.CheckNamed("added-is-listed")
	evs := []*Event{nav(0), fill(t, 100, "NewTodoField", "milk"), click(t, 110, "AddButton"),
		resp(200, "AddTodo", "POST → 201", row("status", "201", "text", "milk", "id", "n1")),
		click(t, 5000, "TodoItem[id=n1] TodoDeleteButton"), resp(5100, "DeleteTodo", "DELETE → 204", row("status", "204", "id", "n1"))}
	r := rec(evs, ob("FilterBar", 50, row()), ob("ListStatus", 50),
		ob("TodoItem", 300, row("id", "n1", "text", "milk", "completed", "false")),
		ob("TodoItem", 5300))
	rc := l.RecognizeCheck(r, chk)
	if rc.Status != RecMatched || rc.Spans[0].Verdict != "pass" {
		t.Fatalf("n1 was listed when the span settled, and gone only after the person deleted it: %+v", rc)
	}
}
