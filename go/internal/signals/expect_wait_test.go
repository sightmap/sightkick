package signals

import (
	"testing"
	"time"
)

// The app shows its answer a second and a half after the drive ends, with the
// page unchanged and the network quiet until then: the settle would close the
// record first. The expectation says it allows 3s, so the checker goes on
// observing, and stops as soon as the expectation holds.
func TestExpectIsWatchedForItsWithin(t *testing.T) {
	l := loadRun(t, "expectwait")
	run := func(name string, shows time.Duration) (*CheckResult, time.Duration) {
		f := &fakeBackend{}
		r := newRunnerOn(l, f, f)
		var start time.Time
		f.onClick = func(f *fakeBackend, q string) { start = f.now }
		f.rows = func(q string, props []string) []map[string]string {
			if start.IsZero() || f.now.Before(start.Add(shows)) {
				return []map[string]string{{"status": "loading"}}
			}
			return []map[string]string{{"status": "empty"}}
		}
		t0 := f.now
		res := (&Checker{R: r}).Run(l.CheckNamed(name))
		return res, f.now.Sub(t0)
	}
	res, took := run("late-but-within", 1500*time.Millisecond)
	if res.Status != StatusPass {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
	if took > 2500*time.Millisecond {
		t.Errorf("went on observing for %v after the answer was there (1.5s)", took)
	}
	// Shown after the 3s it allows: a fail, after waiting that long and no more.
	res, took = run("never", 10*time.Second)
	if res.Status != StatusFail {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
	if took < 3*time.Second || took > 4500*time.Millisecond {
		t.Errorf("waited %v for an expectation that allows 3s", took)
	}
	// With no within: today's settle, which closes the record on a quiet page.
	_, took = run("untimed", 10*time.Second)
	if took > 2*time.Second {
		t.Errorf("an untimed expectation waited %v", took)
	}
	if d := l.LongestWithin(l.CheckNamed("untimed").Expect); d != 0 {
		t.Errorf("LongestWithin = %v", d)
	}
	if d := l.LongestWithin(l.CheckNamed("never").Expect); d != 3*time.Second {
		t.Errorf("LongestWithin = %v", d)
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
