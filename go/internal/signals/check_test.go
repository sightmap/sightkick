package signals

import (
	"strings"
	"testing"
	"time"
)

// These tests judge scripted records: no browser, no daemon. They are the
// contract the later recognizer over a Fullstory capture shares.

var t0 = time.Unix(5000, 0)

func at(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }

func resp(ms int, name, desc string, fields map[string]string) *Event {
	return &Event{At: at(ms), Kind: KResponse, Names: []string{name}, Fields: fields, Desc: desc}
}

func query(t *testing.T, raw string) *Query {
	t.Helper()
	q := parseLiteralQuery(raw, QComponent)
	if q == nil {
		t.Fatalf("bad query %q", raw)
	}
	return q
}

func click(t *testing.T, ms int, raw string) *Event {
	return &Event{At: at(ms), Kind: KClick, Target: query(t, raw), Desc: "clicked " + raw}
}

func fill(t *testing.T, ms int, raw, val string) *Event {
	return &Event{At: at(ms), Kind: KInput, Target: query(t, raw), Value: val, Desc: "filled " + raw}
}

func row(kv ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

func rec(evs []*Event, obs ...*Obs) *Record {
	r := NewRecord(t0)
	r.Add(evs...)
	for _, o := range obs {
		r.Sample(o.Key, o.At, o.Rows)
	}
	r.Seal()
	return r
}

func ob(key string, ms int, rows ...map[string]string) *Obs {
	return &Obs{Key: key, At: at(ms), Rows: rows}
}

func addTrace(t *testing.T) []*Event {
	return []*Event{
		fill(t, 0, "NewTodoField", "milk"),
		click(t, 10, "AddButton"),
		resp(100, "AddTodo", "POST /api/todos → 201", row("status", "201", "text", "milk", "id", "n1")),
	}
}

func judge(t *testing.T, l *Loaded, chk *Check, r *Record) *Judgement {
	t.Helper()
	return l.Judge(chk, r)
}

func TestRecognizeMatchingExpect(t *testing.T) {
	l := loadRun(t, "check")
	chk := l.CheckNamed("counts")
	r := rec(append(addTrace(t),
		resp(300, "ListTodos", "GET /api/todos → 200", row("status", "200", "active_count", "4"))),
		ob("ItemCount", 350, row("count", "4", "text", "4 items left")),
		ob("ItemCount", 600, row("count", "4", "text", "4 items left")))
	j := judge(t, l, chk, r)
	if len(j.Problems) != 0 || j.Matches != 1 {
		t.Fatalf("problems %+v, matches %d", j.Problems, j.Matches)
	}
}

func TestRecognizeNonMatchingExpect(t *testing.T) {
	l := loadRun(t, "check")
	chk := l.CheckNamed("counts")
	// The server says 4 left; the page shows 3: the bug the signal exists for.
	r := rec(append(addTrace(t),
		resp(300, "ListTodos", "GET /api/todos → 200", row("status", "200", "active_count", "4"))),
		ob("ItemCount", 350, row("count", "3", "text", "3 items left")),
		ob("ItemCount", 600, row("count", "3", "text", "3 items left")))
	j := judge(t, l, chk, r)
	if len(j.Problems) != 1 || j.Problems[0].Unjudged || j.Problems[0].Phase != "expect" {
		t.Fatalf("problems %+v", j.Problems)
	}
	has(t, j.Problems[0].Saw, `ItemCount[count=$left]`)
	has(t, j.Problems[0].Saw, `count="3"`)
}

func TestRecognizeStateWithinWindow(t *testing.T) {
	l := loadRun(t, "check")
	chk := l.CheckNamed("counts")
	ev := append(addTrace(t), resp(300, "ListTodos", "GET → 200", row("status", "200", "active_count", "4")))
	// A sample that shows the count only after the 1 s the signal allows is no match.
	late := rec(ev,
		ob("ItemCount", 350, row("count", "3")),
		ob("ItemCount", 1700, row("count", "4")))
	if j := judge(t, l, chk, late); len(j.Problems) != 1 {
		t.Fatalf("a count that arrived 1.4s after the response must not match: %+v", j)
	}
	// One sample inside the window is enough: the page showed it.
	ok := rec(ev,
		ob("ItemCount", 350, row("count", "3")),
		ob("ItemCount", 700, row("count", "4")),
		ob("ItemCount", 1700, row("count", "4")))
	if j := judge(t, l, chk, ok); len(j.Problems) != 0 {
		t.Fatalf("%+v", j.Problems)
	}
}

func TestWithoutFires(t *testing.T) {
	l := loadRun(t, "check")
	chk := l.CheckNamed("counts")
	r := rec(append(addTrace(t),
		resp(300, "ListTodos", "GET → 200", row("status", "200", "active_count", "4")),
		&Event{At: at(310), Kind: KMessage, Fields: row("level", "exception", "text", "Error: boom"), Desc: "console exception: Error: boom"},
		&Event{At: at(320), Kind: KMessage, Fields: row("level", "error", "text", "Error: boom"), Desc: "console error: Error: boom"}),
		ob("ItemCount", 350, row("count", "4")),
		ob("ItemCount", 600, row("count", "4")))
	j := judge(t, l, chk, r)
	if len(j.Problems) != 1 || j.Problems[0].Phase != "without" || j.Problems[0].Element != "UncaughtError" {
		t.Fatalf("problems %+v", j.Problems)
	}
	has(t, j.Problems[0].Saw, "console exception: Error: boom")
	has(t, j.Problems[0].Saw, "and 1 more")
	if j.Matches != 1 {
		t.Errorf("expect still matched: %d", j.Matches)
	}
}

func TestSequenceSpreadAcrossTheTrace(t *testing.T) {
	l := loadRun(t, "check")
	evs := []*Event{
		resp(0, "AddTodo", "POST → 201", row("status", "201")),
		resp(50, "ListTodos", "GET → 200", row("status", "200", "active_count", "4")),
		&Event{At: at(60), Kind: KMessage, Fields: row("level", "log", "text", "noise")},
		click(t, 200, "ClearCompletedButton"),
		resp(300, "ClearCompleted", "POST → 200", row("status", "200", "active_count", "3")),
	}
	res := l.RecognizeSignal(rec(evs), "AddThenClear")
	if len(res.Matches) != 1 || res.Matches[0].First != 0 || res.Matches[0].Last != 4 {
		t.Fatalf("%+v %v", res.Matches, res.Why)
	}
	// `next:` allows nothing between: the list response comes between add and clear but is
	// exactly the next event here, so AddRightThenList matches; moving the noise between breaks it.
	if res := l.RecognizeSignal(rec(evs), "AddRightThenList"); len(res.Matches) != 1 {
		t.Fatalf("next: %v", res.Why)
	}
	gap := []*Event{evs[0], &Event{At: at(20), Kind: KMessage, Fields: row("level", "log")}, evs[1]}
	if res := l.RecognizeSignal(rec(gap), "AddRightThenList"); len(res.Matches) != 0 {
		t.Fatal("an event between breaks next:")
	}
	// Out of order is no match; the response must come after the click.
	rev := []*Event{
		resp(10, "ClearCompleted", "POST → 200", row("status", "200")),
		click(t, 20, "ClearCompletedButton"),
		resp(30, "AddTodo", "POST → 201", row("status", "201")),
	}
	if res := l.RecognizeSignal(rec(rev), "AddThenClear"); len(res.Matches) != 0 {
		t.Fatal("order matters")
	}
	// Each event may start a match: two adds then a clear is two starts, one earliest completion each.
	two := []*Event{evs[0], resp(20, "AddTodo", "POST → 201", row("status", "201")), evs[3], evs[4]}
	if res := l.RecognizeSignal(rec(two), "AddThenClear"); len(res.Matches) != 2 {
		t.Fatalf("matches = %d", len(res.Matches))
	}
	// within: 2s on the final response is measured from the click.
	slow := []*Event{evs[0], evs[3], resp(2500, "ClearCompleted", "POST → 200", row("status", "200"))}
	if res := l.RecognizeSignal(rec(slow), "AddThenClear"); len(res.Matches) != 0 {
		t.Fatal("answered after 2.3s: not within 2s")
	}
}

func TestAddCapturesBindAcrossActionsAndResponses(t *testing.T) {
	l := loadRun(t, "check")
	obs := []*Obs{ob("TodoItem", 150, row("id", "n1", "text", "milk")), ob("TodoItem", 400, row("id", "n1", "text", "milk"))}
	res := l.RecognizeSignal(rec(addTrace(t), obs...), "AddOne")
	if len(res.Matches) != 1 || res.Matches[0].Binds["id"] != "n1" {
		t.Fatalf("%+v %v", res.Matches, res.Why)
	}
	// The row the page shows has another id: the server's id isn't on the page.
	wrong := []*Obs{ob("TodoItem", 150, row("id", "zzz", "text", "milk")), ob("TodoItem", 400, row("id", "zzz", "text", "milk"))}
	if res := l.RecognizeSignal(rec(addTrace(t), wrong...), "AddOne"); len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("a page that shows another row is a non-match, not unjudged: %+v", res)
	}
}

func TestStateOnlyExpectIsJudgedOnTheSettledPage(t *testing.T) {
	l := loadRun(t, "check")
	chk := &Check{Name: "settled", Expect: &Node{Kind: KSignal, Name: "ThreeLeft"}}
	// An early sample that differs doesn't matter; the last one is the settled page.
	r := rec(nil, ob("ItemCount", 10, row("count", "4")), ob("ItemCount", 900, row("count", "3")))
	if j := judge(t, l, chk, r); len(j.Problems) != 0 || j.Matches != 1 {
		t.Fatalf("%+v", j)
	}
	r = rec(nil, ob("ItemCount", 10, row("count", "3")), ob("ItemCount", 900, row("count", "4")))
	if j := judge(t, l, chk, r); len(j.Problems) != 1 || j.Problems[0].Unjudged {
		t.Fatalf("%+v", j.Problems)
	}
}

func TestCantJudge(t *testing.T) {
	l := loadRun(t, "check")
	// An expect whose state was never sampled isn't a pass and isn't blamed on the app.
	chk := &Check{Name: "unseen", Expect: &Node{Kind: KSignal, Name: "ThreeLeft"}}
	j := judge(t, l, chk, rec(nil))
	if len(j.Problems) != 1 || !j.Problems[0].Unjudged || j.Matches != 0 {
		t.Fatalf("%+v", j)
	}
	has(t, j.Problems[0].Want, "never sampled")
	// Constructs the matcher doesn't cover are refused up front, by name.
	for sig, frag := range map[string]string{
		"Reps":  "`rep:`",
		"Edges": "state edge",
	} {
		chk := &Check{Name: sig, Expect: &Node{Kind: KSignal, Name: sig}}
		j := judge(t, l, chk, rec(addTrace(t)))
		if len(j.Problems) != 1 || !j.Problems[0].Unjudged {
			t.Fatalf("%s: %+v", sig, j)
		}
		has(t, j.Problems[0].Want, frag)
		if why := l.CanJudge(chk.Expect); len(why) == 0 {
			t.Errorf("%s: CanJudge says it can", sig)
		}
	}
	// A leading state is judged on the last sample at or before the first event: with none, it can't be.
	chk = &Check{Name: "lead", Expect: &Node{Kind: KSignal, Name: "StartsWithState"}}
	evs := []*Event{click(t, 100, "AddButton")}
	if j := judge(t, l, chk, rec(evs)); len(j.Problems) != 1 || !j.Problems[0].Unjudged {
		t.Fatalf("%+v", j)
	}
	if j := judge(t, l, chk, rec(evs, ob("ItemCount", 50, row("count", "3")))); len(j.Problems) != 0 {
		t.Fatalf("%+v", j.Problems)
	}
	// A `without:` signal that can't be recognized is "can't judge", not "none happened".
	chk = &Check{Name: "w", Drive: &Node{}, Without: []*Node{{Kind: KSignal, Name: "Reps"}}}
	if j := judge(t, l, chk, rec(addTrace(t))); len(j.Problems) != 1 || !j.Problems[0].Unjudged {
		t.Fatalf("%+v", j)
	}
}

func TestJudgeDoesNotKnowWhereTheRecordCameFrom(t *testing.T) {
	// The same record, built with no Runner at all, is judged identically: the matcher reads
	// Events and Obs and nothing else.
	l := loadRun(t, "check")
	res := l.RecognizeSignal(rec(addTrace(t), ob("TodoItem", 200, row("id", "n1", "text", "milk"))), "AddOne")
	if len(res.Matches) != 1 {
		t.Fatalf("%+v", res)
	}
}

func TestResultStatuses(t *testing.T) {
	cases := []struct {
		xfail string
		probs []Problem
		want  string
		fails bool
	}{
		{"", nil, StatusPass, false},
		{"", []Problem{{Phase: "expect"}}, StatusFail, true},
		{"", []Problem{{Phase: "expect", Unjudged: true}}, StatusError, true},
		{"known bug", []Problem{{Phase: "drive"}}, StatusXFail, false},
		{"known bug", nil, StatusXPass, true},
		{"known bug", []Problem{{Phase: "expect", Unjudged: true}}, StatusError, true},
	}
	for _, c := range cases {
		r := &CheckResult{Status: checkStatus(c.probs, c.xfail)}
		if r.Status != c.want || r.Failed() != c.fails {
			t.Errorf("xfail=%q %v: %s failed=%v, want %s %v", c.xfail, c.probs, r.Status, r.Failed(), c.want, c.fails)
		}
	}
	line := (&CheckResult{Name: "x", Status: StatusFail, Problems: []Problem{{Phase: "expect", Element: "Foo", Want: "a", Saw: "b"}}}).Line()
	if !strings.Contains(line, "expect: Foo") || !strings.Contains(line, "want: a") || !strings.Contains(line, "saw:  b") {
		t.Errorf("line = %q", line)
	}
}

// A corpus message names what a defect is: UncaughtError matches the entry that says level
// EXCEPTION, so an exception (an uncaught throw, an unhandled rejection) trips `without:` and a
// failure the page handled and logged with console.error does not.
func TestWithoutNamedMessageIgnoresHandledErrors(t *testing.T) {
	l := loadRun(t, "uncaught")
	chk := l.CheckNamed("counts")
	counted := func(evs ...*Event) *Record {
		return rec(append(append(addTrace(t),
			resp(300, "ListTodos", "GET /api/todos → 200", row("status", "200", "active_count", "4"))), evs...),
			ob("ItemCount", 350, row("count", "4")),
			ob("ItemCount", 600, row("count", "4")))
	}
	handled := &Event{At: at(310), Kind: KMessage, Names: nil, Fields: row("level", "error", "text", "Error: handled"), Desc: "console error: Error: handled"}
	if j := judge(t, l, chk, counted(handled)); len(j.Problems) != 0 {
		t.Fatalf("a console.error the page handled is not an uncaught error: %+v", j.Problems)
	}
	uncaught := &Event{At: at(320), Kind: KMessage, Names: []string{"UncaughtException"}, Fields: row("level", "exception", "text", "Error: boom"), Desc: "console exception: Error: boom"}
	j := judge(t, l, chk, counted(handled, uncaught))
	if len(j.Problems) != 1 || j.Problems[0].Phase != "without" || j.Problems[0].Element != "UncaughtError" {
		t.Fatalf("an exception must trip UncaughtError: %+v", j.Problems)
	}
	has(t, j.Problems[0].Saw, "console exception: Error: boom")
}
