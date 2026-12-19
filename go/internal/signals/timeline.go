package signals

import (
	"fmt"
	"sort"
	"time"
)

// A state timeline: what a change-driven capture lets the recognizer say about
// a state (dok §20, "Natural experiments").
//
// A record is *dense* when it declares coverage: intervals in which its samples
// are complete, every change of a watched query having produced a sample. In a
// dense record a sample holds from its time until the next sample of the same
// key, so a state has a value at every instant of a covered interval, a state
// that was never sampled in the interval is *unobserved*, and a transition
// (`appear:`, `vanish:`) is a pair of consecutive samples. Outside coverage, and
// across the boundary of two intervals, nothing is known: no value, no edge.
//
// A record without coverage keeps the older reading: samples are reads at
// instants, and nothing is known between them (dok §14).

// Interval is a stretch of time in which a record's samples are complete.
type Interval struct {
	From, To time.Time
}

// Dense says whether the record's samples are change-driven (it has coverage).
func (r *Record) Dense() bool { return len(r.Cover) > 0 }

// coverAt is the interval that contains t, or nil.
func (r *Record) coverAt(t time.Time) *Interval {
	for i := range r.Cover {
		if iv := &r.Cover[i]; !t.Before(iv.From) && !t.After(iv.To) {
			return iv
		}
	}
	return nil
}

// samplesOf is a key's samples in time order.
func (r *Record) samplesOf(key string) []*Obs {
	if r.byKey == nil || r.byKeyN != len(r.Obs) {
		r.byKey, r.byKeyN = map[string][]*Obs{}, len(r.Obs)
		for _, o := range r.Obs {
			r.byKey[o.Key] = append(r.byKey[o.Key], o)
		}
		for _, os := range r.byKey {
			sort.SliceStable(os, func(i, j int) bool { return os[i].At.Before(os[j].At) })
		}
	}
	return r.byKey[key]
}

// Why a value is not known.
const (
	notCovered = "the capture does not cover that time"
	notSampled = "the capture never sampled it in that stretch"
)

// valueAt is the sample in force for key at t: the last sample at or before t
// that lies in the same coverage interval. ok is false, with why, when t is
// outside coverage or the key was not sampled in the interval before t.
func (r *Record) valueAt(key string, t time.Time) (o *Obs, why string) {
	iv := r.coverAt(t)
	if iv == nil {
		return nil, notCovered
	}
	ss := r.samplesOf(key)
	i := sort.Search(len(ss), func(i int) bool { return ss[i].At.After(t) })
	if i == 0 || ss[i-1].At.Before(iv.From) {
		return nil, notSampled
	}
	return ss[i-1], ""
}

// covers says whether [from, to] lies inside one interval and key has a value
// at from, so every instant of the window has a value.
func (r *Record) covers(key string, from, to time.Time) bool {
	iv := r.coverAt(from)
	if iv == nil || iv.To.Before(to) {
		return false
	}
	_, why := r.valueAt(key, from)
	return why == ""
}

// gapBefore is the stretch with no coverage that ends at the interval starting
// at t: from the end of the previous interval (or the record's start).
func (r *Record) gapBefore(t time.Time) (from time.Time) {
	from = r.Start
	for _, iv := range r.Cover {
		if iv.To.Before(t) && iv.To.After(from) {
			from = iv.To
		}
	}
	return from
}

// replacedBefore says whether the document the capture was watching was
// replaced (a navigation, reload, back or forward) in the gap before the
// interval that starts at t. If so the gap is the page loading, not the
// watcher missing something, and what the new document showed before its first
// read is not known and not inferred: that read is a state, never an edge (the
// watcher marks it fresh).
func (r *Record) replacedBefore(t time.Time) bool {
	from := r.gapBefore(t)
	for _, e := range r.Events {
		if e.Nav != "" {
			continue // the page changed its own history: the document stayed (or is the one the record begins on)
		}
		switch e.Kind {
		case KNavigate, KReload, KBack, KForward:
			if !e.At.Before(from) && !e.At.After(t) {
				return true
			}
		}
	}
	return false
}

// resume is where a window that starts outside coverage can begin: the start of
// the next interval, when the document was replaced in the gap and the interval
// starts within the window.
func (r *Record) resume(from, to time.Time) (time.Time, bool) {
	if r.coverAt(from) != nil {
		return from, true
	}
	var next *Interval
	for i := range r.Cover {
		if r.Cover[i].From.After(from) && (next == nil || r.Cover[i].From.Before(next.From)) {
			next = &r.Cover[i]
		}
	}
	if next == nil || next.From.After(to) || !r.replacedBefore(next.From) {
		return from, false
	}
	return next.From, true
}

// window is what key's timeline shows over [from, to]: the sample in force at
// from (when known), then every later sample up to to. full says every instant
// of the window has a value; when it is false the window may have held values
// the record can't show. A window that starts while a new document is loading
// begins at the watcher's first read of it (resume).
func (r *Record) window(key string, from, to time.Time) (obs []*Obs, full bool) {
	from, ok := r.resume(from, to)
	if !ok {
		return nil, false
	}
	if o, why := r.valueAt(key, from); why == "" {
		obs = append(obs, o)
	}
	for _, o := range r.samplesOf(key) {
		if o.At.After(from) && !o.At.After(to) {
			obs = append(obs, o)
		}
	}
	return obs, r.covers(key, from, to)
}

// spanText says a stretch of the record in seconds from its start.
func spanText(r *Record, from, to time.Time) string {
	return fmt.Sprintf("%.2fs\u2013%.2fs", from.Sub(r.Start).Seconds(), to.Sub(r.Start).Seconds())
}

// edgeGap says why the record can't show that an edge of key did *not* happen
// over [lo, to]: a stretch no coverage spans, or one where the key was never
// sampled. "" means it can. A stretch between two coverage intervals is excused
// only when a navigation replaced the document in it (replacedIn).
func (r *Record) edgeGap(key string, lo, to time.Time) string {
	cursor := lo
	for step := 0; step < 64; step++ {
		at, ok := r.resume(cursor, to)
		if !ok {
			return fmt.Sprintf("the capture doesn't cover %s at %.2fs", key, cursor.Sub(r.Start).Seconds())
		}
		cursor = at
		iv := r.coverAt(cursor)
		if _, why := r.valueAt(key, cursor); why != "" {
			return fmt.Sprintf("the capture never sampled %s in the stretch around %.2fs", key, cursor.Sub(r.Start).Seconds())
		}
		if !iv.To.Before(to) {
			return ""
		}
		// the interval ends before the window does: carry on from the next one
		var nx *Interval
		for i := range r.Cover {
			if r.Cover[i].From.After(iv.To) && (nx == nil || r.Cover[i].From.Before(nx.From)) {
				nx = &r.Cover[i]
			}
		}
		if nx == nil {
			return fmt.Sprintf("the capture ends at %.2fs", iv.To.Sub(r.Start).Seconds())
		}
		if !r.replacedBefore(nx.From) {
			return fmt.Sprintf("the capture has a gap at %.2fs\u2013%.2fs", iv.To.Sub(r.Start).Seconds(), nx.From.Sub(r.Start).Seconds())
		}
		cursor = nx.From
	}
	return "too many coverage intervals"
}

// transition is a change of a key's rows between two consecutive samples of one
// coverage interval, at the time of the second.
type transition struct {
	At            time.Time
	Before, After *Obs
}

// transitions lists every change of key the record can show, in time order.
// Two samples either side of a discontinuity are not consecutive: a document
// that was replaced did not change, it was replaced.
func (r *Record) transitions(key string) []transition {
	var out []transition
	ss := r.samplesOf(key)
	for i := 1; i < len(ss); i++ {
		iv := r.coverAt(ss[i].At)
		if iv == nil || ss[i-1].At.Before(iv.From) {
			continue
		}
		out = append(out, transition{At: ss[i].At, Before: ss[i-1], After: ss[i]})
	}
	return out
}

// SettleTime is when a span's page is read as settled: Record.SettleAt when a
// span set it, else the end of the record.
func (r *Record) SettleTime() time.Time {
	if !r.SettleAt.IsZero() {
		return r.SettleAt
	}
	return r.End
}

// ---------------------------------------------------------------------------
// edges

// edgeKeys are the watch keys that some `appear:` or `vanish:` of the app's
// signals, preconditions, conditions and checks names: the only keys a record
// needs edges for.
func (l *Loaded) edgeKeys() map[string]bool {
	keys := map[string]bool{}
	visit := func(n *Node) {
		walkNodes(n, func(x *Node, _ bool) {
			if x.Kind == KAppear || x.Kind == KVanish {
				if key, _, ok := watchKey(x.Query); ok {
					keys[key] = true
				}
			}
		})
	}
	for _, sg := range l.Doc.Signals {
		visit(sg.Match)
	}
	for _, c := range l.Doc.Checks {
		visit(c.Drive)
		visit(c.Expect)
		for _, w := range c.Without {
			visit(w)
		}
		for _, cu := range c.Condition {
			visit(cu.Observed)
		}
	}
	return keys
}

// prepare derives, once, the edges a dense record's samples show: for every
// key an `appear:` or `vanish:` names, one event of kind edge at each change
// between two consecutive samples of a coverage interval. An edge is stamped
// with the time of the sample that showed it: the change happened at or before
// it, and after the sample before it. Events are put back in time order, so
// call it before anything indexes the record's events (Loaded.Record does).
func (l *Loaded) prepare(rec *Record) {
	if rec.prepared || !rec.Dense() {
		return
	}
	rec.prepared = true
	for key := range l.edgeKeys() {
		// A document the person loaded starts empty: what its first read shows
		// has appeared in it. (The watcher marks that read fresh; the capture
		// carries it as the first sample of a coverage interval.)
		for _, iv := range rec.Cover {
			if !rec.replacedBefore(iv.From) {
				continue
			}
			for _, o := range rec.samplesOf(key) {
				if o.At.Equal(iv.From) && len(o.Rows) > 0 {
					rec.Events = append(rec.Events, &Event{At: o.At, Kind: KEdge,
						Desc: fmt.Sprintf("%s: %d row(s) on the page as it loaded", key, len(o.Rows)),
						Edge: &EdgeChange{Key: key, After: o.Rows}})
				}
			}
		}
		for _, tr := range rec.transitions(key) {
			if rowsEqual(tr.Before.Rows, tr.After.Rows) {
				continue
			}
			rec.Events = append(rec.Events, &Event{At: tr.At, Kind: KEdge,
				Desc: fmt.Sprintf("%s: %d \u2192 %d row(s)", key, len(tr.Before.Rows), len(tr.After.Rows)),
				Edge: &EdgeChange{Key: key, Before: tr.Before.Rows, After: tr.After.Rows}})
		}
	}
	rec.Seal()
}

// Prepare is prepare for callers that build a record and then index its events
// (a report listing them).
func (l *Loaded) Prepare(rec *Record) { l.prepare(rec) }

// edgeBinds is what an `appear:` or `vanish:` binds in an edge event, or false
// when this event is not that edge. `appear: Q` happens when some row Q
// matches, with the captures already bound and the ones it binds, is in the
// rows after and not in the rows before; a Q that binds nothing is therefore
// "no match before, some match after" (dok §2.1). `vanish:` is the same
// read the other way.
func edgeBinds(n *Node, ev *Event, c *mctx) (map[string]string, bool) {
	if ev.Kind != KEdge || ev.Edge == nil {
		return nil, false
	}
	key, _, ok := watchKey(n.Query)
	if !ok || key != ev.Edge.Key {
		return nil, false
	}
	to, from := ev.Edge.After, ev.Edge.Before
	if n.Kind == KVanish {
		to, from = from, to
	}
	last := &Query{Parts: n.Query.Parts[len(n.Query.Parts)-1:]}
	matches := func(rows []map[string]string) []map[string]string {
		var out []map[string]string
		for _, row := range rows {
			if b, ok, err := recordMatch(last, rowFields(n.Query, row), c.f); err == nil && ok {
				out = append(out, b)
			}
		}
		return out
	}
	was := matches(from)
	for _, b := range matches(to) {
		seen := false
		for _, w := range was {
			if bindsEqual(b, w) {
				seen = true
				break
			}
		}
		if !seen {
			return b, true
		}
	}
	return nil, false
}

func bindsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// holdPollGap is the longest stretch between two reads of a polled record that
// still counts as having watched a state hold: a driver that samples while it
// drives reads again and again, about as often as `browser expect --for` does,
// but has no change-driven timeline (no coverage) to say it missed nothing.
const holdPollGap = 500 * time.Millisecond

// polledWindow is what a record of reads at instants shows over [from, to] for
// a state that has to hold throughout it (`hold:`): the read in force at from,
// then every read up to to. full says the reads are close enough to stand for
// the whole window: at least two of them lie inside it, the first within
// holdPollGap of from, no two further apart, the last within holdPollGap of to,
// and the record itself reaches to (within half a gap). A stretch with fewer or sparser reads is
// unobserved, and so a state shorter than the gap can be missed, as it can by
// the driver's own `--for`.
func (r *Record) polledWindow(key string, from, to time.Time) (obs []*Obs, full bool) {
	var inside int
	prev := from
	full = true
	for _, o := range r.samplesOf(key) {
		switch {
		case o.At.Before(from):
			obs = []*Obs{o} // the read in force at from
		case !o.At.After(to):
			obs = append(obs, o)
			inside++
			if o.At.Sub(prev) > holdPollGap {
				full = false
			}
			prev = o.At
		}
	}
	// The record must reach (nearly) the end of the window: nothing is known past
	// it, and the last read stands for no more than half a gap beyond itself.
	full = full && inside >= 2 && to.Sub(prev) <= holdPollGap && to.Sub(r.End) <= holdPollGap/2
	return obs, full
}

// polledWhy says, when the record is polled, why its reads may not be enough.
func polledWhy(r *Record) string {
	if r.Dense() {
		return ""
	}
	return fmt.Sprintf(": its reads are instants, and a hold needs one at least every %s", holdPollGap)
}
