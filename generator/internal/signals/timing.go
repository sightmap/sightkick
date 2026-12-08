package signals

import (
	"fmt"
	"time"
)

// Wait is what a node's timing becomes for `browser expect` (dok §7):
//
//	within: T  -> --timeout-ms   (wait up to T, then fail)
//	after: T   -> --not-before   (it must not hold sooner)
//	hold: T    -> --for          (it keeps holding)
//
// Every time is measured from an anchor: the previous element, or the element
// named by `from:`. Time already spent since the anchor is taken off, so a
// `from:` that names an early element leaves less to wait. The CLI spawns a
// process for every check; that cost is not the app's, so a wait never goes
// below one read.
type Wait struct {
	Timeout   time.Duration
	NotBefore time.Duration
	For       time.Duration
	// Deadline is when the wait ends, for polling code that doesn't use expect.
	Deadline time.Time
}

// minWait is the shortest timeout `expect` takes: one read.
const minWait = time.Millisecond

// Translate turns the timings of n into a Wait. prev is the previous element's
// time and anchors the named ones; now is the clock. def is the bound for an
// untimed wait (a precondition, or an observed event with no `within:`); an
// untimed state that is not a wait (def == 0) is read once.
func Translate(n *Node, now, prev time.Time, anchors map[string]time.Time, def time.Duration) (Wait, error) {
	base := func(t *Timing) (time.Time, error) {
		if t.From == "" {
			return prev, nil
		}
		at, ok := anchors[t.From]
		if !ok {
			return time.Time{}, fmt.Errorf("`from: %s` names an element that has not happened yet", t.From)
		}
		return at, nil
	}
	var w Wait
	w.Timeout = def
	if n.Within != nil {
		b, err := base(n.Within)
		if err != nil {
			return w, err
		}
		w.Timeout = b.Add(n.Within.Dur).Sub(now)
		if n.Within.From == "" {
			// From the previous element, measured as of this check: the driver's
			// own latency between elements is not charged to the app.
			w.Timeout = n.Within.Dur
		}
	}
	if n.After != nil {
		b, err := base(n.After)
		if err != nil {
			return w, err
		}
		w.NotBefore = b.Add(n.After.Dur).Sub(now)
		if n.After.From == "" {
			w.NotBefore = n.After.Dur
		}
		if w.NotBefore < 0 {
			w.NotBefore = 0
		}
	}
	if n.Hold != nil {
		w.For = n.Hold.Dur
	}
	if w.Timeout < minWait {
		w.Timeout = minWait
	}
	if w.NotBefore > 0 {
		if n.Within != nil && w.Timeout <= w.NotBefore {
			return w, fmt.Errorf("`after: %s` is not before `within: %s`", n.After.Raw, n.Within.Raw)
		}
		if n.Within == nil && w.Timeout <= w.NotBefore {
			w.Timeout = w.NotBefore + def
			if def == 0 {
				w.Timeout = w.NotBefore + time.Second
			}
		}
	}
	w.Deadline = now.Add(w.Timeout)
	return w, nil
}

// Ms is a duration in whole milliseconds, rounded up, for expect's flags.
func Ms(d time.Duration) int {
	return int((d + time.Millisecond - 1) / time.Millisecond)
}
