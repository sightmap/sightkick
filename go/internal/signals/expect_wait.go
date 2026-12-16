package signals

import "time"

// An `expect:` that says how long the app may take (`within: 8s` on a state or
// a response) is a promise about the record: it is watched for that long. The
// settle that ends a drive stops at two equal reads and a quiet network, which
// can fall in a gap between two things the app does (it asks the server five
// times, a second apart, and shows its answer after the fifth), so the checker
// goes on observing until the longest `within:` of what it expects has run out,
// counted from the moment the drive ended, or until the expectation is met.

// LongestWithin is the longest `within:` among the elements of a pattern, through
// the signals it names, that the app has to satisfy (nothing under `without:`).
func (l *Loaded) LongestWithin(root *Node) time.Duration {
	var longest time.Duration
	seen := map[string]bool{}
	var visit func(n *Node)
	visit = func(n *Node) {
		walkNodes(n, func(x *Node, without bool) {
			if without {
				return
			}
			if x.Kind == KSignal {
				if sg := l.r.sigs[x.Name]; sg != nil && !seen[x.Name] {
					seen[x.Name] = true
					visit(sg.Match)
				}
			}
			if x.Within != nil && x.Within.Dur > longest {
				longest = x.Within.Dur
			}
		})
	}
	if root != nil {
		visit(root)
	}
	return longest
}

// awaitExpect keeps sampling the watched states until the longest `within:` of
// the check's `expect:` has run out since `since`, stopping early when the
// expectation already holds in what has been recorded. met judges the record as
// it stands.
func (c *Checker) awaitExpect(watches []Watch, wait time.Duration, since time.Time, rec *Record, met func() bool) {
	if wait <= 0 {
		return
	}
	r := c.R
	end := since.Add(wait)
	for r.Now().Before(end) {
		if met() {
			return
		}
		for _, w := range watches {
			if rows, err := readWatch(r.B, w); err == nil {
				rec.Sample(w.Key, r.Now(), rows)
			}
		}
		r.Sleep(r.Poll)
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
	snap := &Record{Start: rec.Start, End: rec.End, SettleAt: rec.SettleAt, Cover: rec.Cover}
	snap.Events = append([]*Event(nil), rec.Events...)
	snap.Obs = append([]*Obs(nil), rec.Obs...)
	c.addLogs(snap, net0, con0)
	snap.Seal()
	return snap
}
