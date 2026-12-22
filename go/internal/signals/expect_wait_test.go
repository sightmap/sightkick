package signals

import (
	"testing"
	"time"
)

// How long a check's `expect:` is watched: each element's `within:` runs from
// the one before it, so a sequence's windows add up, and the arms of a `one:`
// or an `any:` take the longest.
func TestObserveFor(t *testing.T) {
	l := loadRun(t, "expectwait")
	for _, c := range []struct {
		check string
		want  time.Duration
	}{
		{"untimed", 0},
		{"late-but-within", 3 * time.Second},
		{"two-windows", 6 * time.Second},
		{"response-only", 2 * time.Second},
		{"one-arm", 5 * time.Second},
		{"any-arm", 5 * time.Second},
	} {
		if d := l.ObserveFor(l.CheckNamed(c.check).Expect); d != c.want {
			t.Errorf("%s: ObserveFor = %v, want %v", c.check, d, c.want)
		}
	}
}

// The app shows its answer some time after the drive ends, with the page
// unchanged and the network quiet until then: the settle would close the record
// first. The expectation says it allows 3s, so the checker goes on observing,
// stops as soon as the expectation holds, and gives up after the 3s. With no
// `within:` the settle ends the record on a quiet page, as before.
func TestExpectIsWatchedForItsWithin(t *testing.T) {
	l := loadRun(t, "expectwait")
	for _, c := range []struct {
		name, check      string
		shows            time.Duration // after the click
		wantStatus       string
		minWait, maxWait time.Duration
	}{
		{"within the window", "late-but-within", 1500 * time.Millisecond, StatusPass, 0, 2500 * time.Millisecond},
		{"after the window", "late-but-within", 10 * time.Second, StatusFail, 3 * time.Second, 4500 * time.Millisecond},
		{"untimed", "untimed", 10 * time.Second, StatusFail, 0, 2 * time.Second},
	} {
		f := &fakeBackend{}
		r := newRunnerOn(l, f, f)
		var start time.Time
		f.onClick = func(f *fakeBackend, q string) { start = f.now }
		f.rows = func(q string, props []string) []map[string]string {
			if start.IsZero() || f.now.Before(start.Add(c.shows)) {
				return []map[string]string{{"status": "loading"}}
			}
			return []map[string]string{{"status": "empty"}}
		}
		t0 := f.now
		res := (&Checker{R: r}).Run(l.CheckNamed(c.check))
		took := f.now.Sub(t0)
		if res.Status != c.wantStatus {
			t.Errorf("%s: %s %+v, want %s", c.name, res.Status, res.Problems, c.wantStatus)
		}
		if took < c.minWait || took > c.maxWait {
			t.Errorf("%s: took %v, want between %v and %v", c.name, took, c.minWait, c.maxWait)
		}
	}
}

// An `expect:` whose only timed element is a response has no state to sample:
// it is still waited for, and fails when the response never comes.
func TestExpectOfOnlyAResponseIsWaitedFor(t *testing.T) {
	l := loadRun(t, "expectwait")
	f := &fakeBackend{}
	r := newRunnerOn(l, f, f)
	t0 := f.now
	res := (&Checker{R: r}).Run(l.CheckNamed("response-only"))
	if res.Status != StatusFail {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
	if took := f.now.Sub(t0); took < 2*time.Second || took > 3500*time.Millisecond {
		t.Errorf("waited %v for a response that allows 2s", took)
	}
}

// A pattern with no events but timed states is a sequence in time: the page
// loads, then (within 8s) shows its answer. It is not "loading and empty at once
// on the settled page", which no page can satisfy.
func TestStateOnlySequenceWithTimingsIsReadInTime(t *testing.T) {
	l := loadRun(t, "expectwait")
	loading, empty := row("status", "loading"), row("status", "empty")
	reads := func(rows ...map[string]string) *Record {
		var obs []*Obs
		for i, r := range rows {
			obs = append(obs, ob("ListStatus", 100+i*500, r))
		}
		return rec(nil, obs...)
	}
	if res := l.RecognizeSignal(reads(loading, loading, empty, empty), "LoadingThenEmpty"); len(res.Matches) != 1 {
		t.Fatalf("loading, then empty: %v %v", res.Why, res.Unjudged)
	}
	res := l.RecognizeSignal(reads(empty, empty, empty), "LoadingThenEmpty")
	if len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("never loading: %+v", res)
	}
	res = l.RecognizeSignal(reads(loading, loading, loading), "LoadingThenEmpty")
	if len(res.Matches) != 0 {
		t.Fatalf("never empty: %+v", res.Matches)
	}
	// Empty only after the 8s it allows.
	late := rec(nil, ob("ListStatus", 100, loading), ob("ListStatus", 9000, empty))
	if res := l.RecognizeSignal(late, "LoadingThenEmpty"); len(res.Matches) != 0 {
		t.Fatalf("answered after 8.9s: %+v", res.Matches)
	}
	// Nothing read: unobserved, as ever.
	if res := l.RecognizeSignal(rec(nil), "LoadingThenEmpty"); len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("%+v", res)
	}
}

// The two together, as a check: the app asks five times and shows its answer
// after the fifth; the checker goes on observing past the settle and the
// sequence is found in what it read.
func TestCheckFindsALateSequence(t *testing.T) {
	l := loadRun(t, "expectwait")
	f := &fakeBackend{}
	r := newRunnerOn(l, f, f)
	start := f.now
	f.rows = func(q string, props []string) []map[string]string {
		if f.now.Before(start.Add(4300 * time.Millisecond)) {
			return []map[string]string{{"status": "loading"}}
		}
		return []map[string]string{{"status": "empty"}}
	}
	res := (&Checker{R: r}).Run(l.CheckNamed("loads-then-empties"))
	if res.Status != StatusPass {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
}

// Each state of a sequence is waited for from the one before it: the first
// seen 2s into its 3s window and the second 2.5s after that are two windows,
// not one, so the checker goes on observing for their sum.
func TestExpectIsWatchedThroughEveryWindowOfASequence(t *testing.T) {
	l := loadRun(t, "expectwait")
	f := &fakeBackend{}
	r := newRunnerOn(l, f, f)
	var start time.Time
	f.onClick = func(f *fakeBackend, q string) { start = f.now }
	f.rows = func(q string, props []string) []map[string]string {
		since := f.now.Sub(start)
		switch {
		case start.IsZero() || since < 2*time.Second:
			return []map[string]string{{"status": "idle"}}
		case since < 4500*time.Millisecond:
			return []map[string]string{{"status": "loading"}}
		}
		return []map[string]string{{"status": "empty"}}
	}
	res := (&Checker{R: r}).Run(l.CheckNamed("two-windows"))
	if res.Status != StatusPass {
		t.Fatalf("loading at 2s, empty at 4.5s: %s %+v", res.Status, res.Problems)
	}
}

// The last poll lands on the deadline: an answer that appears exactly then is
// seen, however the poll interval divides the wait.
func TestExpectIsSampledAtItsDeadline(t *testing.T) {
	l := loadRun(t, "expectwait")
	f := &fakeBackend{}
	r := newRunnerOn(l, f, f)
	r.Poll = 700 * time.Millisecond
	var start time.Time
	f.onClick = func(f *fakeBackend, q string) { start = f.now }
	f.rows = func(q string, props []string) []map[string]string {
		if start.IsZero() || f.now.Before(start.Add(3*time.Second)) {
			return []map[string]string{{"status": "loading"}}
		}
		return []map[string]string{{"status": "empty"}}
	}
	res := (&Checker{R: r}).Run(l.CheckNamed("late-but-within"))
	if res.Status != StatusPass {
		t.Fatalf("an answer at exactly 3s, on a 700ms poll: %s %+v", res.Status, res.Problems)
	}
}

// A check's state-only sequence in time starts at the end of the drive, not at
// the first read the sampler took while the drive ran: a page that was already
// showing the answer when the drive ended has not first loaded, and an answer
// that comes after a long drive is still within its window.
func TestStateOnlySequenceOfACheckStartsAtTheDriveEnd(t *testing.T) {
	l := loadRun(t, "expectwait")
	loading, empty := row("status", "loading"), row("status", "empty")
	mk := func(driveEnd int, obs ...*Obs) *Record {
		r := rec(nil, obs...)
		if driveEnd > 0 {
			r.DriveEnd = at(driveEnd)
		}
		return r
	}
	// Loading at the start of a long drive, the answer well after the drive's
	// end: standalone, the 8s window runs from the first read and misses it.
	late := []*Obs{ob("ListStatus", 100, loading), ob("ListStatus", 3000, loading), ob("ListStatus", 9500, empty)}
	if res := l.RecognizeSignal(mk(0, late...), "LoadingThenEmpty"); len(res.Matches) != 0 {
		t.Fatalf("standalone, empty is 9.4s after the first read: %+v", res.Matches)
	}
	if res := l.RecognizeSignal(mk(3000, late...), "LoadingThenEmpty"); len(res.Matches) != 1 {
		t.Fatalf("empty came 6.5s after the drive ended: %v %v", res.Why, res.Unjudged)
	}
	// A read from before the drive's end can't stand for the loading the sequence
	// begins with: the page showed the answer already when the drive ended.
	stale := []*Obs{ob("ListStatus", 100, loading), ob("ListStatus", 500, empty), ob("ListStatus", 5000, empty)}
	if res := l.RecognizeSignal(mk(0, stale...), "LoadingThenEmpty"); len(res.Matches) != 1 {
		t.Fatalf("standalone: loading at the start, then empty: %v", res.Why)
	}
	if res := l.RecognizeSignal(mk(4000, stale...), "LoadingThenEmpty"); len(res.Matches) != 0 {
		t.Fatalf("the page was already empty at the drive's end: %+v", res.Matches)
	}
}
