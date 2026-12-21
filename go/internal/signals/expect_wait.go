package signals

import "time"

// An `expect:` that says how long the app may take (`within: 8s` on a state or
// a response) is a promise about the record: it is watched for that long. The
// settle that ends a drive stops at two equal reads and a quiet network, which
// can fall in a gap between two things the app does (it asks the server five
// times, a second apart, and shows its answer after the fifth), so the checker
// goes on observing until the time what it expects allows (ObserveFor) has run
// out, counted from the moment the drive ended, or until the expectation is met.

// ObserveFor is how long the app may take to satisfy a pattern, counted from
// the end of the drive: each element's `within:` runs from the one before it,
// so the windows of a sequence add up (a first state seen 2s into its 3s, then
// a second at 4s, is two consecutive 3s windows, 6s in all), the alternatives of
// a `one`/`any` are the longest of them, and a signal is what it matches. Only
// what the app has to satisfy counts (nothing under `without:`).
func (l *Loaded) ObserveFor(root *Node) time.Duration {
	return l.observeFor(root, map[string]bool{})
}

func (l *Loaded) observeFor(n *Node, active map[string]bool) time.Duration {
	if n == nil {
		return 0
	}
	var own time.Duration
	if n.Within != nil {
		own = n.Within.Dur
	}
	var kids time.Duration
	switch n.Kind {
	case KSignal:
		if sg := l.r.sigs[n.Name]; sg != nil && !active[n.Name] {
			active[n.Name] = true
			kids = l.observeFor(sg.Match, active)
			delete(active, n.Name)
		}
	case KOne, KAny:
		for _, ch := range n.Children {
			if d := l.observeFor(ch, active); d > kids {
				kids = d
			}
		}
	default: // a sequence, and the single child of an opt or a rep
		for _, ch := range n.Children {
			kids += l.observeFor(ch, active)
		}
	}
	return own + kids
}

// awaitExpect keeps sampling the watched states until the time the check's
// `expect:` allows (ObserveFor) has run out since `since`, stopping early when the
// expectation already holds in what has been recorded. met judges the record as
// it stands.
func (c *Checker) awaitExpect(watches []Watch, wait time.Duration, since time.Time, rec *Record, met func() bool) {
	if wait <= 0 {
		return
	}
	r := c.R
	end := since.Add(wait)
	for {
		if met() {
			return
		}
		for _, w := range watches {
			if rows, err := readWatch(r.B, w); err == nil {
				rec.Sample(w.Key, r.Now(), rows)
			}
		}
		// The deadline is read too: a sample at the deadline is one the matcher
		// accepts, and the last sleep is cut to the time that remains.
		left := end.Sub(r.Now())
		if left <= 0 {
			return
		}
		r.Sleep(min(r.Poll, left))
	}
}

// addLogs puts the network and console entries since the drive began into the
// record, as the daemon logged them.
func (c *Checker) addLogs(rec *Record, net0, con0 int) {
	r := c.R
	if es, err := r.B.Network(); err == nil {
		var keep []NetEntry
		for _, e := range es {
			if e.Index >= net0 {
				keep = append(keep, e)
			}
		}
		rec.AddNetwork(r.L.Corpus, keep)
	}
	if cs, err := r.B.Console(); err == nil {
		var keep []ConsoleEntry
		for _, e := range cs {
			if e.Index >= con0 {
				keep = append(keep, e)
			}
		}
		rec.AddConsole(keep)
	}
}

// snapshot is the record as it stands, sealed, with the logs read now: a copy,
// so the one being kept can go on being added to.
func (c *Checker) snapshot(rec *Record, net0, con0 int) *Record {
	snap := &Record{Start: rec.Start, End: rec.End, SettleAt: rec.SettleAt, DriveEnd: rec.DriveEnd, Cover: rec.Cover}
	snap.Events = append([]*Event(nil), rec.Events...)
	snap.Obs = append([]*Obs(nil), rec.Obs...)
	c.addLogs(snap, net0, con0)
	snap.Seal()
	return snap
}
