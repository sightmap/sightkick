package signals

import (
	"strings"
	"testing"
)

// The driver: the part reads `n` (3) off the page and the app then answers with
// active_count (3, or 4 if the page were wrong). A later step compares with what
// the call brought back, however the caller asked for it.
func runYields(t *testing.T, sig string, shown, answered string) *Trace {
	t.Helper()
	l := loadRun(t, "yields")
	f := &fakeBackend{}
	f.rows = func(q string, props []string) []map[string]string {
		return []map[string]string{{"count": shown, "text": "items left"}}
	}
	f.onClick = func(f *fakeBackend, q string) {
		f.add("GET", "/api/todos", 200, "ListTodos", "active_count", answered)
	}
	return newRunner(l, f).Run(mustInvert(t, l, sig, Options{}))
}

func TestDriverComparesWhatACallYielded(t *testing.T) {
	for _, sig := range []string{"CountAgreesYields", "CountAgreesWith", "CountAgreesDeclared"} {
		if tr := runYields(t, sig, "3", "3"); !tr.OK {
			t.Errorf("%s: the page showed 3 and the app answered 3: %+v", sig, tr.Failure)
		}
		tr := runYields(t, sig, "3", "4")
		if tr.OK {
			t.Errorf("%s: the part read 3 and the answer says 4, and the check passed", sig)
			continue
		}
		has(t, tr.Failure.Want, "active_count")
		has(t, tr.Failure.Saw, "4")
	}
	// A state after the call compares too (`where:` reads `$n`).
	if tr := runYields(t, "CountAgreesInAState", "3", "3"); !tr.OK {
		t.Errorf("%+v", tr.Failure)
	}
	// The value is in the trace where the call ended.
	tr := runYields(t, "CountAgreesYields", "3", "3")
	var seen bool
	for _, st := range tr.Steps {
		if st.Op == OpLeave && st.Binds["n"] == "3" {
			seen = true
		}
	}
	if !seen {
		t.Errorf("the leave step doesn't show $n = 3: %+v", tr.Steps)
	}
}

// A capture the caller already had is still passed in, and the part reads the
// same value: the page shows 3, so a caller that says 3 passes and one that
// says otherwise fails inside the part.
func TestDriverPinsABoundCaptureOnEntry(t *testing.T) {
	for _, c := range []struct {
		name, shown string
		ok          bool
	}{
		{"the page agrees with the pin", "3", true},
		{"the page shows something else", "4", false},
	} {
		f := &fakeBackend{}
		l := loadRun(t, "yields")
		// The caller reads 3 off the page before the call, and passes it in; the
		// part's pinned read (`ItemCount[count=3]`) then holds only if the page
		// still shows what the caller read.
		f.rows = func(q string, props []string) []map[string]string {
			return []map[string]string{{"count": "3", "text": "items left"}}
		}
		f.expect = func(q string, o ExpectOpts) ExpectResult {
			return ExpectResult{OK: !strings.Contains(q, "count=") || strings.Contains(q, `count="`+c.shown+`"`)}
		}
		tr := newRunner(l, f).Run(mustInvert(t, l, "PinnedBeforeTheCall", Options{}))
		if tr.OK != c.ok {
			t.Errorf("%s: OK = %v: %+v", c.name, tr.OK, tr.Failure)
		}
	}
}

// A read the caller asked for in an `any:` arm the driver didn't take never
// came: the call fails saying which value is missing, rather than leaving it
// unbound.
func TestDriverFailsACallForAReadItsPathNeverBound(t *testing.T) {
	tr := runYields(t, "AsksForAReadOfAnUnchosenArm", "3", "3")
	if tr.OK {
		t.Fatalf("the part never read $n, and the check passed")
	}
	has(t, tr.Failure.Message+tr.Failure.Want+tr.Failure.Saw, `yielded no "n" to bind`)
}

// A yield alias that shadows a different capture of the part (`yields: {n: $m}`
// when the part also reads `$n`) does not turn the caller's `with: {n: 3}` into
// a comparison of `$m` with 3: the key means the capture, as everywhere else it
// is looked up, and the pin held.
func TestAYieldAliasDoesNotTurnAPinIntoAComparison(t *testing.T) {
	if tr := runYields(t, "PinsThroughAYieldAlias", "3", "3"); !tr.OK {
		t.Fatalf("the part read 3, so the pin holds: %+v", tr.Failure)
	}
	// The pin is the part's own read (the planner puts 3 in the query); the
	// leave has nothing to compare.
	tr := runYields(t, "PinsThroughAYieldAlias", "3", "3")
	for _, st := range tr.Steps {
		if st.Op == OpLeave {
			t.Errorf("a pin with no unbound capture brings nothing back: %+v", st)
		}
	}
}

// Recognition: the call's yield binds the caller's capture, and the response
// that disagrees with it is not a match.
func TestRecognitionComparesWhatACallYielded(t *testing.T) {
	l := loadRun(t, "yields")
	rows := func(n string) *Obs { return ob("ItemCount", 0, row("count", n)) }
	ev := func(answer string) []*Event {
		return []*Event{click(t, 100, "AddButton"), resp(300, "ListTodos", "GET /api/todos → 200", row("status", "200", "active_count", answer))}
	}
	for _, sig := range []string{"CountAgreesYields", "CountAgreesWith", "CountAgreesDeclared"} {
		if res := l.RecognizeSignal(rec(ev("3"), rows("3")), sig); len(res.Matches) != 1 {
			t.Errorf("%s: %v %v", sig, res.Why, res.Unjudged)
		}
		res := l.RecognizeSignal(rec(ev("4"), rows("3")), sig)
		if len(res.Matches) != 0 {
			t.Errorf("%s: the part read 3 and the answer says 4: %+v", sig, res.Matches)
			continue
		}
		if !strings.Contains(res.Why, "active_count") && !strings.Contains(res.Why, "ListTodos") {
			t.Errorf("%s: why = %q", sig, res.Why)
		}
	}
}

// Recognition resolves the same way: the part's `n` is the capture the caller
// pinned, whatever the part's `yields:` names `n`.
func TestRecognitionOfAPinThroughAYieldAlias(t *testing.T) {
	l := loadRun(t, "yields")
	rows := func(n string) *Obs { return ob("ItemCount", 0, row("count", n, "text", "items left")) }
	if res := l.RecognizeSignal(rec([]*Event{click(t, 100, "AddButton")}, rows("3")), "PinsThroughAYieldAlias"); len(res.Matches) != 1 {
		t.Fatalf("the page shows 3: %v %v", res.Why, res.Unjudged)
	}
	if res := l.RecognizeSignal(rec([]*Event{click(t, 100, "AddButton")}, rows("4")), "PinsThroughAYieldAlias"); len(res.Matches) != 0 {
		t.Fatalf("the page shows 4, the caller pinned 3: %+v", res.Matches)
	}
}
