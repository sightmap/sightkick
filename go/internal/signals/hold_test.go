package signals

import (
	"testing"
	"time"
)

// A record of reads at instants (a driven check's) judges `hold:` on reads close
// enough to stand for the window: every read in it satisfies the state, none is
// further from the next than holdPollGap, the first is within a gap of the
// start and the last within a gap of the end. A negated state is the same read
// the other way (no read shows a match). Fewer or sparser reads are unobserved,
// never a pass.
func TestHoldOverPolledReads(t *testing.T) {
	l := loadRun(t, "holds")
	add := click(t, 100, "AddButton")
	loading := row("status", "loading")
	idle := row("status", "idle")
	every := func(from, to, step int, rows ...map[string]string) []*Obs {
		var out []*Obs
		for ms := from; ms <= to; ms += step {
			out = append(out, ob("ListStatus", ms, rows...))
		}
		return out
	}
	judged := func(obs []*Obs) *Recognition {
		return l.RecognizeSignal(rec([]*Event{add}, obs...), "QuietFor500")
	}

	// Idle at every read for the half second after the click: held.
	if res := judged(every(100, 700, 100, idle)); len(res.Matches) != 1 {
		t.Fatalf("%v %v", res.Why, res.Unjudged)
	}
	// One read shows the spinner at 400ms. A state that must start holding
	// within 200ms of the click didn't: every window it could have begun in
	// has the spinner in it, and that is a fail, not an unobserved. (With the
	// default wait the state may begin to hold later, as 500ms of quiet after
	// the spinner goes, which the record must then cover.)
	obs := every(100, 1500, 100, idle)
	obs[3] = ob("ListStatus", 400, loading)
	res := l.RecognizeSignal(rec([]*Event{add}, obs...), "QuietSoonFor500")
	if len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("a spinner at 400ms: %+v", res)
	}
	if res := judged(obs); len(res.Matches) != 1 {
		t.Fatalf("quiet again from 500ms, within the default wait: %v %v", res.Why, res.Unjudged)
	}
	// The page was never read after the click: unobserved.
	res = judged([]*Obs{ob("ListStatus", 150, idle)})
	if len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("one early read can't show half a second: %+v", res)
	}
	has(t, res.Unjudged[0], "hold: 500ms")
	has(t, res.Unjudged[0], "instants")
	// Reads too far apart: unobserved, whatever they show.
	res = judged([]*Obs{ob("ListStatus", 100, idle), ob("ListStatus", 900, idle)})
	if len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("reads 800ms apart: %+v", res)
	}
	// The record ends before the window does: unobserved.
	res = judged(every(100, 300, 100, idle))
	if len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("the record ends at 300ms: %+v", res)
	}

	// The record must reach the end of the window: ending just short of it is
	// unobserved (no evidence for the last stretch), ending exactly at it holds.
	res = judged(every(100, 590, 100, idle)) // reads to 500; the record ends at 500
	if len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("the record ends at 500ms, the hold's deadline is 600ms: %+v", res)
	}
	if res := judged(every(100, 600, 100, idle)); len(res.Matches) != 1 {
		t.Fatalf("the record ends exactly at the deadline: %v %v", res.Why, res.Unjudged)
	}

	// A positive hold reads the same way.
	pos := func(obs ...*Obs) *Recognition {
		return l.RecognizeSignal(rec([]*Event{add}, obs...), "DisabledFor300")
	}
	dis, en := row("disabled", "true"), row("disabled", "false")
	var on []*Obs
	for ms := 100; ms <= 500; ms += 100 {
		on = append(on, ob("AddButton", ms, dis))
	}
	if res := pos(on...); len(res.Matches) != 1 {
		t.Fatalf("%v %v", res.Why, res.Unjudged)
	}
	on[2] = ob("AddButton", 300, en)
	res = l.RecognizeSignal(rec([]*Event{add}, on...), "DisabledSoonFor300")
	if len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("enabled again at 300ms, inside every window it could start in: %+v", res)
	}
}

// A state on the settled page (a pattern with no events) has held through the
// time before the page settled: the hold runs up to the last read.
func TestHoldOnTheSettledPage(t *testing.T) {
	l := loadRun(t, "holds")
	var obs []*Obs
	for ms := 0; ms <= 1000; ms += 200 {
		obs = append(obs, ob("ListStatus", ms, row("status", "idle")))
	}
	if res := l.RecognizeSignal(rec(nil, obs...), "SettledQuiet"); len(res.Matches) != 1 {
		t.Fatalf("%v %v", res.Why, res.Unjudged)
	}
	obs[4] = ob("ListStatus", 800, row("status", "loading"))
	if res := l.RecognizeSignal(rec(nil, obs...), "SettledQuiet"); len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("a spinner 200ms before it settled: %+v", res)
	}
	// One read in the half second: not enough to show it.
	res := l.RecognizeSignal(rec(nil, ob("ListStatus", 100, row("status", "idle")), ob("ListStatus", 1000, row("status", "idle"))), "SettledQuiet")
	if len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("%+v", res)
	}
}

// A read that lands exactly at the start of the window is the read in force
// there: the earlier read (a spinner that cleared at that instant) is not part
// of the hold. The same for a settled hold that starts a hold-duration before
// the last read.
func TestHoldStartsAtTheReadThatLandsOnTheWindowStart(t *testing.T) {
	l := loadRun(t, "holds")
	idle, loading := row("status", "idle"), row("status", "loading")
	obs := []*Obs{ob("ListStatus", 300, loading)}
	for ms := 500; ms <= 1000; ms += 100 {
		obs = append(obs, ob("ListStatus", ms, idle))
	}
	if res := l.RecognizeSignal(rec(nil, obs...), "SettledQuiet"); len(res.Matches) != 1 {
		t.Fatalf("idle from exactly 500ms, a hold-duration before the last read: %v %v", res.Why, res.Unjudged)
	}
	// One read earlier than the start is still the one in force when none lands on it.
	obs = []*Obs{ob("ListStatus", 300, loading)}
	for ms := 600; ms <= 1000; ms += 100 {
		obs = append(obs, ob("ListStatus", ms, idle))
	}
	if res := l.RecognizeSignal(rec(nil, obs...), "SettledQuiet"); len(res.Matches) != 0 {
		t.Fatalf("spinner in force at 500ms: %+v", res.Matches)
	}
}

// The checker reads the states a check asks to hold, and only those, for as long
// as the longest hold lasts once the page has settled: the settle's rounds read
// every watched query and are too far apart to show half a second of one.
func TestCheckerSamplesTheHeldStatesThroughTheHold(t *testing.T) {
	l := loadRun(t, "holds")
	chk := l.CheckNamed("stays-quiet")
	if d := l.LongestHold(chk); d != 500*time.Millisecond {
		t.Fatalf("LongestHold = %v", d)
	}
	hw := l.HoldWatches(chk)
	if len(hw) != 1 || hw[0].Key != "ListStatus" {
		t.Fatalf("the states that hold: %+v", hw)
	}
	f := &fakeBackend{}
	reads := 0
	f.rows = func(q string, props []string) []map[string]string {
		reads++
		f.now = f.now.Add(40 * time.Millisecond) // a read takes a while
		return []map[string]string{{"status": "idle"}}
	}
	r := newRunner(l, f)
	start := f.now
	rc := NewRecord(start)
	(&Checker{R: r}).sampleHolds(hw, 500*time.Millisecond, rc)
	if d := rc.End.Sub(start); d < 500*time.Millisecond {
		t.Errorf("the last read is at %v", d)
	}
	rc.Seal()
	if _, full := rc.polledWindow("ListStatus", start, start.Add(500*time.Millisecond)); !full {
		t.Errorf("%d reads over the hold don't stand for it", reads)
	}
}
