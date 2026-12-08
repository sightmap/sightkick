package signals

import (
	"testing"
	"time"
)

// These tests are about when a state after an event is read: the app renders
// what a response or an action caused some time later, and a read that beats the
// render must not fail a healthy app (dok §13, sightkick-5e9c).

// lateRender scripts a page whose state holds only once `delay` of the fake clock
// has passed since the last caused event. Expect advances the clock the way a
// wait would: to the render if its timeout reaches it, else to its own deadline.
func lateRender(f *fakeBackend, delay time.Duration) {
	var caused time.Time
	f.onClick = func(f *fakeBackend, q string) {
		caused = f.now
		f.add("POST", "/api/todos", 201, "AddTodo", "id", "n1")
	}
	f.expect = func(q string, o ExpectOpts) ExpectResult {
		if caused.IsZero() {
			return ExpectResult{OK: true} // the actionable wait before the click
		}
		render := caused.Add(delay)
		if f.now.Add(o.Timeout).Before(render) {
			f.now = f.now.Add(o.Timeout)
			return ExpectResult{Msg: "expect: timed out: saw no match"}
		}
		if f.now.Before(render) {
			f.now = render
		}
		return ExpectResult{OK: true}
	}
}

func TestUntimedStateAfterAResponseIsWaitedFor(t *testing.T) {
	l := loadRun(t, "wait")
	f := &fakeBackend{}
	lateRender(f, 300*time.Millisecond) // the driver's Wait here is 500ms
	tr := runSignal(t, l, f, "Rendered", Options{})
	if !tr.OK {
		t.Fatalf("a state rendered 300ms after the response must be waited for, not read once: %+v", tr.Failure)
	}
}

func TestStateThatNeverHoldsStillFailsAtTheDefaultBound(t *testing.T) {
	l := loadRun(t, "wait")
	f := &fakeBackend{}
	lateRender(f, time.Hour) // a real bug: the page never shows it
	start := time.Unix(2000, 0)
	tr := runSignal(t, l, f, "Rendered", Options{})
	if tr.OK {
		t.Fatal("a state that never holds must fail")
	}
	has(t, tr.Failure.Element, "state: TodoItem")
	// The wait is bounded by the driver's default (500ms in the tests), not unbounded.
	if d := f.now.Sub(start); d < 500*time.Millisecond || d > 2*time.Second {
		t.Errorf("gave up after %v, want about the default wait", d)
	}
}

func TestExplicitWithinStillBoundsAState(t *testing.T) {
	l := loadRun(t, "wait")
	f := &fakeBackend{}
	lateRender(f, 300*time.Millisecond)
	// `within: 100ms`: the render at 300ms is too late, even though the default would allow it.
	tr := runSignal(t, l, f, "RenderedWithin", Options{})
	if tr.OK {
		t.Fatal("within: 100ms must fail a state that renders at 300ms")
	}
	has(t, tr.Failure.Want, "within 100ms")
}

func TestNegatedStateWaitsForTheNegation(t *testing.T) {
	l := loadRun(t, "wait")
	f := &fakeBackend{}
	var caused time.Time
	f.onClick = func(f *fakeBackend, q string) {
		caused = f.now
		f.add("POST", "/api/todos/clear-completed", 200, "ClearCompleted")
	}
	var sawGone []bool
	f.expect = func(q string, o ExpectOpts) ExpectResult {
		if caused.IsZero() {
			return ExpectResult{OK: true}
		}
		sawGone = append(sawGone, o.Gone)
		if f.now.Add(o.Timeout).Before(caused.Add(300 * time.Millisecond)) {
			f.now = f.now.Add(o.Timeout)
			return ExpectResult{Msg: "still showing a completed row"}
		}
		return ExpectResult{OK: true}
	}
	tr := runSignal(t, l, f, "Gone", Options{})
	if !tr.OK {
		t.Fatalf("the completed rows go away 300ms after the response: %+v", tr.Failure)
	}
	if len(sawGone) == 0 || !sawGone[len(sawGone)-1] {
		t.Errorf("a negated state is waited for with --gone: %v", sawGone)
	}
}

func TestStateAfterACausedEventIsWaitedFor(t *testing.T) {
	l := loadRun(t, "wait")
	f := &fakeBackend{}
	lateRender(f, 200*time.Millisecond)
	tr := runSignal(t, l, f, "AfterClick", Options{})
	if !tr.OK {
		t.Fatalf("a state right after a click renders after the click: %+v", tr.Failure)
	}
}

// The drive can end the moment a response is seen, and the app answers it with
// a request of its own (a write is followed by a reload of the list). The page
// looks settled while that request is in flight, so settling must wait for it:
// the record would otherwise lack the response the check is about.
func TestSettleWaitsForTheRequestThatFollowsAResponse(t *testing.T) {
	l := loadRun(t, "check")
	f := &fakeBackend{}
	r := newRunner(l, f)
	start := f.now
	// The follow-up request is in flight (status 0) and is answered 1s later.
	f.add("GET", "/api/todos?filter=all", 0, "ListTodos")
	f.rows = func(q string, props []string) []map[string]string {
		if f.now.Sub(start) >= time.Second {
			f.net[0].Status, f.net[0].Ts, f.net[0].DurationMs = 200, start.UnixMilli(), 1000
		}
		return []map[string]string{{"count": "3"}} // the page doesn't change meanwhile
	}
	c := &Checker{R: r}
	c.settle([]Watch{{Key: "ItemCount", Query: "ItemCount", Props: []string{"count"}}}, NewRecord(start), 0)
	if d := f.now.Sub(start); d < time.Second+quietFor {
		t.Errorf("settled after %v, while a request was in flight or just answered", d)
	}

	// A request that is never answered doesn't hold the check forever.
	f2 := &fakeBackend{}
	r2 := newRunner(l, f2)
	start = f2.now
	f2.add("GET", "/api/todos?filter=all", 0, "ListTodos")
	f2.rows = func(q string, props []string) []map[string]string { return []map[string]string{{"count": "3"}} }
	c2 := &Checker{R: r2, Settle: 2 * time.Second}
	c2.settle([]Watch{{Key: "ItemCount", Query: "ItemCount", Props: []string{"count"}}}, NewRecord(start), 0)
	if d := f2.now.Sub(start); d < 2*time.Second || d > 3*time.Second {
		t.Errorf("gave up after %v, want the settle limit (2s)", d)
	}

	// A pending request the corpus doesn't name (a socket, an asset) isn't waited for.
	f3 := &fakeBackend{}
	r3 := newRunner(l, f3)
	start = f3.now
	f3.add("GET", "/socket", 0, "")
	f3.rows = f2.rows
	c3 := &Checker{R: r3}
	c3.settle([]Watch{{Key: "ItemCount", Query: "ItemCount", Props: []string{"count"}}}, NewRecord(start), 0)
	if d := f3.now.Sub(start); d > time.Second {
		t.Errorf("waited %v for a request no signal can match", d)
	}
}

func TestTranslateWaitsForUntimedStatesAndKeepsTheirTimings(t *testing.T) {
	now := time.Unix(1000, 0)
	cases := []struct {
		name                      string
		n                         *Node
		timeout, notBefore, holds time.Duration
	}{
		{"untimed: the default bound", timingNode("", "", "", ""), DefaultWait, 0, 0},
		{"within: its own bound, not the default", timingNode("700ms", "", "", ""), 700 * time.Millisecond, 0, 0},
		{"after: still a not-before, and still bounded", timingNode("", "300ms", "", ""), DefaultWait, 300 * time.Millisecond, 0},
		{"hold: still --for", timingNode("", "", "1s", ""), DefaultWait, 0, time.Second},
	}
	for _, c := range cases {
		w, err := Translate(c.n, now, now, nil, DefaultWait)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if w.Timeout != c.timeout || w.NotBefore != c.notBefore || w.For != c.holds {
			t.Errorf("%s: timeout=%v notBefore=%v for=%v, want %v %v %v", c.name, w.Timeout, w.NotBefore, w.For, c.timeout, c.notBefore, c.holds)
		}
	}
}

// The recognizer gives an untimed state the same window over its samples: the
// first sample after the response may have beaten the render.
func TestRecognizeUntimedStateIsAnyOfTheSamplesInTheWindow(t *testing.T) {
	l := loadRun(t, "check")
	chk := &Check{Name: "c", Expect: &Node{Kind: KSignal, Name: "CountFollowsUntimed"}}
	ev := []*Event{resp(100, "ListTodos", "GET /api/todos → 200", row("status", "200", "active_count", "4"))}

	late := rec(ev,
		ob("ItemCount", 110, row("count", "3")), // sampled before the render
		ob("ItemCount", 400, row("count", "4")),
		ob("ItemCount", 900, row("count", "4")))
	if j := judge(t, l, chk, late); len(j.Problems) != 0 {
		t.Fatalf("a sample that beat the render must not fail the check when a later one shows it: %+v", j.Problems)
	}

	never := rec(ev,
		ob("ItemCount", 110, row("count", "3")),
		ob("ItemCount", 400, row("count", "3")),
		ob("ItemCount", 900, row("count", "3")))
	j := judge(t, l, chk, never)
	if len(j.Problems) != 1 || j.Problems[0].Unjudged {
		t.Fatalf("a count that is wrong throughout is a failure: %+v", j.Problems)
	}

	// Only the default window counts: a render 6s later is not the app rendering the response.
	tooLate := rec(ev,
		ob("ItemCount", 110, row("count", "3")),
		ob("ItemCount", 6200, row("count", "4")))
	if j := judge(t, l, chk, tooLate); len(j.Problems) != 1 {
		t.Fatalf("%+v", j.Problems)
	}
}
