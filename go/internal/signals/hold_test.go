package signals

import (
	"errors"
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
	// Each case is what the reads show after the click and what the signal
	// makes of them: matched, failed (the reads show it didn't hold), or
	// unjudged (they can't say).
	obsWithSpinner := every(100, 1500, 100, idle)
	obsWithSpinner[3] = ob("ListStatus", 400, loading)
	cases := []struct {
		name   string
		signal string
		obs    []*Obs
		want   string
		why    []string // in the unjudged note
	}{
		{"idle at every read", "QuietFor500", every(100, 700, 100, idle), "matched", nil},
		// A state that must start holding within 200ms of the click didn't: every
		// window it could have begun in has the spinner in it, a fail, not an
		// unobserved.
		{"spinner at 400ms, started within 200ms", "QuietSoonFor500", obsWithSpinner, "failed", nil},
		// With the default wait the state may begin to hold later, as 500ms of
		// quiet after the spinner goes, which the record then covers.
		{"spinner at 400ms, quiet again from 500ms", "QuietFor500", obsWithSpinner, "matched", nil},
		{"one early read", "QuietFor500", []*Obs{ob("ListStatus", 150, idle)}, "unjudged", []string{"hold: 500ms", "instants"}},
		{"reads 800ms apart", "QuietFor500", []*Obs{ob("ListStatus", 100, idle), ob("ListStatus", 900, idle)}, "unjudged", nil},
		{"the record ends before the window", "QuietFor500", every(100, 300, 100, idle), "unjudged", nil},
		// The record must reach the end of the window: ending just short of it is
		// unobserved (no evidence for the last stretch), ending exactly at it holds.
		{"the record ends at 500ms, the deadline is 600ms", "QuietFor500", every(100, 590, 100, idle), "unjudged", nil},
		{"the record ends exactly at the deadline", "QuietFor500", every(100, 600, 100, idle), "matched", nil},
	}
	for _, tc := range cases {
		res := l.RecognizeSignal(rec([]*Event{add}, tc.obs...), tc.signal)
		got := "unjudged"
		switch {
		case len(res.Matches) == 1:
			got = "matched"
		case len(res.Unjudged) == 0:
			got = "failed"
		}
		if got != tc.want {
			t.Errorf("%s: %s, want %s: %+v", tc.name, got, tc.want, res)
			continue
		}
		for _, w := range tc.why {
			has(t, res.Unjudged[0], w)
		}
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
	res := l.RecognizeSignal(rec([]*Event{add}, on...), "DisabledSoonFor300")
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

// On a dense record the settled page is judged as it always was: the hold runs
// forward from the settle, over what the timeline shows after it, and not back
// into the time before the state began. Here the span settles at 1000ms with
// the spinner gone since 900ms: quiet through 1500ms holds; a spinner again at
// 1200ms does not; a timeline that ends at the settle can't show any of it.
func TestHoldOnTheSettledPageOfADenseRecord(t *testing.T) {
	l := loadRun(t, "holds")
	idle, loading := row("status", "idle"), row("status", "loading")
	settled := func(cover int, more ...*Obs) *Recognition {
		obs := append([]*Obs{ob("ListStatus", 0, loading), ob("ListStatus", 900, idle)}, more...)
		r := dense(rec(nil, obs...), [2]int{0, cover})
		r.SettleAt = at(1000)
		return l.RecognizeSignal(r, "SettledQuiet")
	}
	if res := settled(3000); len(res.Matches) != 1 {
		t.Fatalf("quiet from the settle to 1500ms: %v %v", res.Why, res.Unjudged)
	}
	res := settled(3000, ob("ListStatus", 1200, loading))
	if len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("a spinner at 1200ms: %+v", res)
	}
	if res := settled(1000); len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("the timeline ends at the settle: %+v", res)
	}
}

// brokenClick is a page whose clicks find nothing, so a drive that clicks fails.
type brokenClick struct{ *fakeBackend }

func (brokenClick) Click(q string) error { return errors.New("no element matches " + q) }

// Run reads the held states through the longest hold after a drive that
// succeeded, and not after one that failed: a failed drive is a failure of its
// own, not a record to judge.
func TestCheckRunSamplesTheHeldStatesOnlyAfterADrive(t *testing.T) {
	run := func(broken bool) (reads int, res *CheckResult) {
		l := loadRun(t, "holds")
		f := &fakeBackend{}
		f.rows = func(q string, props []string) []map[string]string {
			if q == "ListStatus" {
				reads++
			}
			return []map[string]string{{"status": "idle"}}
		}
		var b Backend = f
		if broken {
			b = brokenClick{f}
		}
		res = (&Checker{R: newRunnerOn(l, b, f)}).Run(l.CheckNamed("stays-quiet"))
		return reads, res
	}
	reads, res := run(false)
	if res.Status != StatusPass {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
	// 500ms of reads, one every 50ms: well beyond the few the settle takes.
	if reads < 10 {
		t.Errorf("%d reads of the held state after the drive", reads)
	}
	if reads, res := run(true); reads != 0 || res.Status == StatusPass {
		t.Errorf("a failed drive: %d reads, %s", reads, res.Status)
	}
}
