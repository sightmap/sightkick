package signals

import (
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	sm "github.com/sightmap/sightmap/go/sightmap"
)

// This file recognizes a signal over a Record: the events that happened and
// the samples of the page somebody took. It reads nothing else, so it does not
// care where a Record came from. A check builds one from the run it just drove
// (check.go); recognizing a Fullstory capture would build one from the
// capture's events and DOM states and reuse everything here.
//
// The rules (dok §14):
//
//   - Events match by kind and corpus name, with captures bound and compared as
//     the driver does (recordMatch). From a given start event a signal takes
//     the earliest completion; every event may start a match.
//   - A state is judged only on samples. Untimed, it is the first sample at or
//     after the point it is reached; with `within: T`, any sample in the window.
//     The last sample is the settled page and ends the record. A state with no
//     sample to judge it by is *unobserved*, which is neither a match nor a
//     failure: the recognition reports it and the check says it can't judge.
//   - A pattern with no events is evaluated once, on the settled page.
//   - What the matcher doesn't cover is refused up front (CanJudge), never
//     matched loosely.

// Record is what a recognizer judges a signal against.
type Record struct {
	// Start is when the record begins, End when the last sample was taken once
	// the page had settled. Nothing outside is known.
	Start, End time.Time
	Events     []*Event
	Obs        []*Obs
	// Cover says when the samples are complete: every change of every watched
	// query made a sample (timeline.go). Empty: the samples are reads at
	// instants and nothing is known between them.
	Cover []Interval
	// SettleAt is when a span's settled page is read (zero: End). A span in the
	// middle of a session settles before the user's next action, not at the end.
	SettleAt time.Time
	// StorageErr is the last failed read of web storage while the record was
	// taken, for the report when it holds no read of storage at all.
	StorageErr string
	// DriveEnd is when the drive that made a check's record ended (zero for a
	// capture, which has no drive). A state-only sequence in time is read from
	// there: the sampler runs while the drive does, and a window that began with
	// the first read would spend the drive's own time.
	DriveEnd time.Time

	byKey    map[string][]*Obs
	byKeyN   int
	prepared bool
}

// Event is one thing that happened: an action, a request or response, a
// console message.
type Event struct {
	At   time.Time
	Kind Kind
	// Desc is the event as a person reads it, for reports.
	Desc string

	// request, response, message: the corpus names that classify it, and what
	// it can be asked about (status, method, path, level, text, and the
	// properties the corpus declares).
	Names  []string
	Fields map[string]string

	// click, input: the component acted on; navigate: the view. Every value is
	// literal: captures were substituted before the action.
	Target *Query
	// navigate: the URL the page went to, when the record knows it. A view's
	// route parameters are read off it (`{at: 'Issue[id=$id]'}`); a record that
	// holds only the view name can say which view the page was at, not which
	// parameters it had.
	URL string
	// navigate: how the page itself changed its history: "pushed", "replaced"
	// or "traversed". Empty for a load somebody caused (the driver, or a person
	// following a link). A navigation the page made is something the app did,
	// not something a person did: it ends neither a drive's actions nor a
	// span's window (userAction).
	Nav string
	// key: the key, and the focused component when one was named.
	Key string
	In  *Query
	// input: the value filled.
	Value string

	// edge: what one watched query's rows changed from and to. Derived from a
	// dense record's samples (Loaded.Prepare), never recorded.
	Edge *EdgeChange
}

// EdgeChange is one change of a watched query's rows between two consecutive
// samples of one coverage interval.
type EdgeChange struct {
	Key           string
	Before, After []map[string]string
}

// Obs is one sample of the page: the rows a watched query matched at an
// instant, with the properties that were read.
type Obs struct {
	Key  string
	At   time.Time
	Rows []map[string]string
}

// NewRecord starts an empty record.
func NewRecord(start time.Time) *Record { return &Record{Start: start, End: start} }

// Add appends events.
func (r *Record) Add(evs ...*Event) { r.Events = append(r.Events, evs...) }

// Sample adds a sample of a watched query and moves End to it.
func (r *Record) Sample(key string, at time.Time, rows []map[string]string) {
	r.Obs = append(r.Obs, &Obs{Key: key, At: at, Rows: rows})
	if at.After(r.End) {
		r.End = at
	}
}

// Seal puts the events in time order (insertion order breaks ties) and the
// samples in the order they were taken.
func (r *Record) Seal() {
	sort.SliceStable(r.Events, func(i, j int) bool { return r.Events[i].At.Before(r.Events[j].At) })
	sort.SliceStable(r.Obs, func(i, j int) bool { return r.Obs[i].At.Before(r.Obs[j].At) })
	r.byKey = nil
}

// AddNetwork records the daemon's network entries: a request at the time it
// was sent and, once answered, a response at the time the answer arrived.
func (r *Record) AddNetwork(c *sm.Corpus, es []NetEntry) {
	for _, e := range es {
		fields := netFields(c, e)
		uri := requestURI(e.URL)
		r.Add(&Event{At: time.UnixMilli(e.Ts), Kind: KRequest, Names: e.Matches, Fields: fields, Desc: e.Method + " " + uri})
		if e.Status == 0 {
			continue
		}
		desc := fmt.Sprintf("%s %s → %d", e.Method, uri, e.Status)
		var ps []string
		for _, p := range e.Props {
			ps = append(ps, p.Name+"="+p.Value)
		}
		if len(ps) > 0 {
			desc += " {" + strings.Join(ps, ", ") + "}"
		}
		r.Add(&Event{At: e.At(), Kind: KResponse, Names: e.Matches, Fields: fields, Desc: desc})
	}
}

// AddConsole records the daemon's console entries.
func (r *Record) AddConsole(cs []ConsoleEntry) {
	for _, c := range cs {
		r.Add(&Event{At: time.UnixMilli(c.Ts), Kind: KMessage, Names: c.Matches, Fields: consoleFields(c),
			Desc: fmt.Sprintf("console %s: %s", c.Level, firstLine(c.Text))})
	}
}

func requestURI(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.RequestURI()
	}
	return raw
}

// parseLiteralQuery reads a query the driver sent, every value literal.
func parseLiteralQuery(raw string, kind QueryKind) *Query {
	p := &parser{sink: &sink{}}
	return p.query(raw, kind, Pos{})
}

// ---------------------------------------------------------------------------
// what can be sampled

// Watch is a read of the page that lets a state be judged later: the query to
// read and the properties to take from every match.
type Watch struct {
	Key   string
	Query string
	Props []string
	// Storage, when set, makes this a read of web storage (the name `storage
	// get` is asked for) rather than a query of the page's components.
	Storage string
}

// watchKey says how a state is sampled. A state is judged on rows of the last
// component of its query: the sample reads the query with that component's
// predicates removed (their properties are read, and the matcher applies the
// predicates and binds captures). Predicates on the components above stay in
// the query when they are literal.
//
// A component above the last that carries a capture (`TodoItem[group=$group]
// TodoIcon`) can't be read before the capture is bound, so its predicates are
// removed too and read as properties of the row's ancestor, `TodoItem.group`
// (sightmap's `Component.property` field), which the matcher then applies with
// the captures bound by then: the sample holds every TodoIcon with the row it
// is in, and the rows under the bound row are picked when it is judged. The
// field names the nearest enclosing component of that name, so such an
// ancestor's name must be the only one of its kind in the chain.
// A sample reads the nearest enclosing component, while the driver's query
// matches any enclosing one, so the same component nested on the page isn't
// covered: with nested rows recognition can miss what the driver would match.
func watchKey(q *Query) (key string, props []string, ok bool) {
	if q == nil || len(q.Parts) == 0 {
		return "", nil, false
	}
	var b strings.Builder
	for i, part := range q.Parts {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(part.Name)
		if i == len(q.Parts)-1 {
			for _, pr := range part.Preds {
				if q.Index >= 0 && !isComputed(pr.Prop) {
					// `Name[prop=v]#N` is the N-th of the matches of the predicate, which a
					// sample (the query without its predicates) can't say.
					return "", nil, false
				}
				props = appendUnique(props, wireProp(pr.Prop))
			}
			break
		}
		if ancestorSampled(part) {
			if q.Index >= 0 {
				return "", nil, false
			}
			for j, other := range q.Parts[:len(q.Parts)-1] {
				if j != i && other.Name == part.Name {
					return "", nil, false // `Name.prop` couldn't say which of the two
				}
			}
			for _, pr := range part.Preds {
				if isComputed(pr.Prop) {
					return "", nil, false
				}
				props = appendUnique(props, part.Name+"."+pr.Prop)
			}
			continue
		}
		for _, pr := range part.Preds {
			ci := ""
			if pr.CI {
				ci = " i"
			}
			fmt.Fprintf(&b, "[%s%s%s%s]", pr.Prop, pr.Op, quoteVal(pr.Val.Raw), ci)
		}
	}
	key = b.String()
	if q.Index >= 0 {
		key += fmt.Sprintf("#%d", q.Index)
	}
	return key, props, true
}

// unsampleReason says why watchKey refuses a query, for a report.
func unsampleReason(q *Query) string {
	if q == nil || len(q.Parts) == 0 {
		return "it names no component"
	}
	last := len(q.Parts) - 1
	for i, part := range q.Parts {
		if i == last {
			if q.Index >= 0 {
				for _, pr := range part.Preds {
					if !isComputed(pr.Prop) {
						return "an index (`#N`) counts the matches of the predicate, which a sample of the component can't say"
					}
				}
			}
			continue
		}
		if !ancestorSampled(part) {
			continue
		}
		switch {
		case q.Index >= 0:
			return "an index (`#N`) with a capture above the last component can't be told from a sample"
		case slices.ContainsFunc(part.Preds, func(pr QPred) bool { return isComputed(pr.Prop) }):
			return fmt.Sprintf("a computed read (`style:`, `box:`) on %s, which carries a capture, can't be taken off its descendants", part.Name)
		}
		for j, other := range q.Parts[:last] {
			if j != i && other.Name == part.Name {
				return fmt.Sprintf("%s carries a capture and another component above the last is also %s, so `%s.property` couldn't say which", part.Name, part.Name, part.Name)
			}
		}
	}
	return "its predicates can't be read from a sample"
}

// ancestorSampled says whether a component above the last is read from the
// sample rather than by the query: one whose predicates name a capture or
// interpolate one.
func ancestorSampled(part QPart) bool {
	for _, pr := range part.Preds {
		if pr.Val != nil && (pr.Val.Capture != "" || len(pr.Val.Interp) > 0) {
			return true
		}
	}
	return false
}

// rowQuery is the query a sampled row is judged against: the last component's
// predicates, and those of every ancestor the sample reads (`TodoItem.group`),
// as one component's.
func rowQuery(q *Query) *Query {
	n := len(q.Parts) - 1
	preds := slices.Clone(q.Parts[n].Preds)
	for _, part := range q.Parts[:n] {
		if !ancestorSampled(part) {
			continue
		}
		for _, pr := range part.Preds {
			pr.Prop = part.Name + "." + pr.Prop
			preds = append(preds, pr)
		}
	}
	return &Query{Parts: []QPart{{Name: q.Parts[n].Name, Preds: preds}}, Index: -1}
}

func stateWatch(s *State) (Watch, bool) {
	if s != nil && s.Form == SStorage {
		return storageWatch(s)
	}
	if s == nil || (s.Form != SQuery && s.Form != SList) {
		return Watch{}, false
	}
	key, props, ok := watchKey(s.Query)
	if !ok {
		return Watch{}, false
	}
	if s.Form == SList {
		props = appendUnique(props, s.Field)
	}
	return Watch{Key: key, Query: key, Props: props}, true
}

// Watches lists the reads that let the states under roots be judged, with the
// properties of states that share a query merged. Signals the patterns refer
// to are included.
func (l *Loaded) Watches(roots ...*Node) []Watch {
	var out []Watch
	idx := map[string]int{}
	seen := map[string]bool{}
	var visit func(n *Node)
	visit = func(n *Node) {
		walkNodes(n, func(x *Node, _ bool) {
			if x.Kind == KSignal {
				if sg := l.r.sigs[x.Name]; sg != nil && !seen[x.Name] {
					seen[x.Name] = true
					visit(sg.Match)
				}
				return
			}
			var w Watch
			var ok bool
			switch x.Kind {
			case KState:
				w, ok = stateWatch(x.State)
			case KAppear, KVanish:
				var key string
				var props []string
				if key, props, ok = watchKey(x.Query); ok {
					w = Watch{Key: key, Query: key, Props: props}
				}
			}
			if !ok {
				return
			}
			if i, dup := idx[w.Key]; dup {
				for _, p := range w.Props {
					out[i].Props = appendUnique(out[i].Props, p)
				}
				return
			}
			idx[w.Key] = len(out)
			out = append(out, w)
		})
	}
	for _, n := range roots {
		visit(n)
	}
	return out
}

// ---------------------------------------------------------------------------
// what can be judged

// unsupported says why one node can't be recognized soundly, or "". It is the
// single list of what the matcher doesn't cover, used before driving (CanJudge)
// and again by the matcher itself.
//
// What a record can show depends on how its samples were taken. A record whose
// samples are a change-driven timeline (dense: it declares coverage,
// timeline.go) shows state edges and a state held over an interval; one whose
// samples are reads at instants shows neither.
func (l *Loaded) unsupported(n *Node, dense bool, storage storageReads) string {
	switch n.Kind {
	case KRep:
		return "`rep:` isn't recognized yet"
	case KSubmit, KEnd:
		return fmt.Sprintf("`%s:` isn't recorded by the CLI driver", n.Kind)
	case KAppear, KVanish:
		if !dense {
			return fmt.Sprintf("`%s:` is a state edge, and the trace has samples, not edges", n.Kind)
		}
		if _, _, ok := watchKey(n.Query); !ok {
			return fmt.Sprintf("`%s: %s` can't be sampled: %s", n.Kind, n.Query.Raw, unsampleReason(n.Query))
		}
		return ""
	case KState:
		if n.State == nil {
			return "a state with no form"
		}
		switch n.State.Form {
		case SStorage:
			// A driver reads web storage; a capture can't see it. A record says
			// which it is by holding reads of storage or not.
			if !storage.ok {
				return fmt.Sprintf("%s isn't in this record: a capture can't see web storage, and a driven record holds it only when the reads succeeded (they all fail on a sightmap older than v0.42.0, which has no `browser storage get`, and on a driver that can't read storage)%s", n.State.Describe(), storage.lastErr())
			}
			if _, ok := stateWatch(n.State); !ok {
				return fmt.Sprintf("%s names no storage key", n.State.Describe())
			}
			return ""
		case SHistory:
			return fmt.Sprintf("%s isn't sampled from the page yet", n.State.Describe())
		case SAt:
			// Read from the record's navigations (state() below), not sampled.
			return ""
		}
		if _, ok := stateWatch(n.State); !ok {
			return fmt.Sprintf("state %s can't be sampled: %s", n.State.Describe(), unsampleReason(n.State.Query))
		}
	case KSignal:
		sg, in := l.r.sigs[n.Name], l.r.infos[n.Name]
		if sg == nil || in == nil {
			return fmt.Sprintf("no signal %q", n.Name)
		}
		for _, b := range n.With {
			if _, ok := yieldCapture(sg, in, b.Key); !ok {
				return fmt.Sprintf("`with: %s` of %s isn't a capture the signal binds directly", b.Key, n.Name)
			}
		}
	}
	if n.Kind.isComposite() && n.After != nil {
		return "a total `after:` over a composite isn't recognized yet"
	}
	if n.Kind.isComposite() && n.Within != nil && !l.hasEvents(n, map[string]bool{}) {
		return "a total `within:` over a composite with no events has nothing to measure from"
	}
	if n.Hold != nil && n.Kind != KState {
		return "`hold:` on something that isn't a state"
	}
	for _, w := range n.Without {
		why := ""
		walkNodes(w, func(x *Node, _ bool) {
			if why != "" || x.Kind != KState {
				return
			}
			// A dense record can say a plain state never held over a span; a
			// negated, list or `at` state inside `without:` it can't.
			if !(dense && x == w && x.State != nil && x.State.Form == SQuery && !x.State.Negate) {
				why = "a state inside `without:` isn't recognized yet (only a plain state directly under `without:`, in a captured timeline)"
			}
		})
		if why != "" {
			return why
		}
	}
	return ""
}

// yieldCapture names the capture of a signal that `with: {key: ...}` binds:
// the capture of that name, or the one a plain yield (`name: $cap`) reads. A
// parameter or read of that name wins over a yield alias of it (`yields: {n:
// $m}` beside a read of `$n`): the driver looks the key up the same way
// (lookupAny), so a pin means the same capture in both.
func yieldCapture(sg *Signal, in *info, key string) (string, bool) {
	if sg.YieldsSet {
		// A parameter or read pins what the drive did (`with: {text: milk}`): the
		// recognizer matches the occurrence that did exactly that.
		if c, ok := in.byName[key]; ok && (c.Kind == CParam || c.Kind == CRead) {
			return key, true
		}
		for _, y := range sg.Yields {
			if y.Name == key && y.Single != "" {
				return y.Single, true
			}
		}
		return "", false
	}
	if _, ok := in.byName[key]; ok {
		return key, true
	}
	return "", false
}

// CanJudge lists why a pattern can't be recognized soundly: constructs the
// matcher doesn't cover. Empty means it can. (Whether the trace observed what
// a state needs is only known once it is matched: see Recognition.Unjudged.)
func (l *Loaded) CanJudge(root *Node) []string {
	return l.canJudgeWith(root, false, storageReads{ok: true})
}

// CanJudgeIn is CanJudge for a record: what it refuses depends on whether the
// record's samples are a change-driven timeline.
func (l *Loaded) CanJudgeIn(rec *Record, root *Node) []string {
	return l.canJudgeWith(root, rec.Dense(), rec.storageReads())
}

// canJudge is CanJudge for a pattern that will be recognized in a capture: one
// that took no reads of web storage.
func (l *Loaded) canJudge(root *Node, dense bool) []string {
	return l.canJudgeWith(root, dense, storageReads{})
}

func (l *Loaded) canJudgeWith(root *Node, dense bool, storage storageReads) []string {
	var out []string
	seen := map[string]bool{}
	var visit func(n *Node, where string)
	visit = func(n *Node, where string) {
		walkNodes(n, func(x *Node, _ bool) {
			if why := l.unsupported(x, dense, storage); why != "" {
				out = appendUnique(out, where+why)
			}
			if x.Kind == KSignal && !seen[x.Name] {
				seen[x.Name] = true
				if sg := l.r.sigs[x.Name]; sg != nil {
					visit(sg.Match, x.Name+": ")
				}
			}
		})
	}
	visit(root, "")
	return out
}

// hasEvents says whether a pattern contains an event at all.
func (l *Loaded) hasEvents(n *Node, seen map[string]bool) bool {
	found := false
	walkNodes(n, func(x *Node, without bool) {
		switch {
		case without || found:
		case x.Kind == KSignal:
			if sg := l.r.sigs[x.Name]; sg != nil && !seen[x.Name] {
				seen[x.Name] = true
				found = l.hasEvents(sg.Match, seen)
			}
		case !x.Kind.isComposite() && x.Kind != KState:
			found = true
		}
	})
	return found
}

// ---------------------------------------------------------------------------
// recognition

// Match is one recognized occurrence of a pattern.
type Match struct {
	StartAt, EndAt time.Time
	// First and Last index the events the match began and ended with (-1 for a
	// pattern with no events).
	First, Last int
	Binds       map[string]string
	// Events are the events the match consumed, in order.
	Events []*Event
}

// Recognition is what recognizing a pattern over a record found.
type Recognition struct {
	Matches []Match
	// Unjudged says why the record can't settle the question: the pattern uses
	// something the matcher doesn't cover, or a state it needs was never
	// sampled. Set only when nothing matched.
	Unjudged []string
	// Why says what the nearest attempt got stuck on when nothing matched.
	Why string
}

// RecognizeSignal recognizes a named signal.
// Its yields are the match's Binds.
func (l *Loaded) RecognizeSignal(rec *Record, name string) *Recognition {
	return l.recognizeSignalWith(rec, name, nil)
}

func (l *Loaded) recognizeSignalWith(rec *Record, name string, scope map[string]Value) *Recognition {
	n := &Node{Kind: KSignal, Name: name}
	if sg, in := l.r.sigs[name], l.r.infos[name]; sg != nil && in != nil {
		for _, y := range in.yields {
			if _, ok := yieldCapture(sg, in, y.Name); ok && y.Kind != CList && y.Kind != CBranch {
				n.With = append(n.With, Bind{Key: y.Name, Val: &Val{Raw: "$" + y.Name, Capture: y.Name}})
			}
		}
	}
	return l.RecognizeWith(rec, n, scope)
}

// Recognize finds the matches of a pattern in a record. Each event may start a
// match, and from a start the pattern takes its earliest completion. A pattern
// with no events is evaluated once, on the settled page.
func (l *Loaded) Recognize(rec *Record, root *Node) *Recognition {
	return l.RecognizeWith(rec, root, nil)
}

// RecognizeWith is Recognize with captures already bound: what a check's
// `given:` yielded and its drive bound, which its `expect:` reads.
func (l *Loaded) RecognizeWith(rec *Record, root *Node, scope map[string]Value) *Recognition {
	return l.recognize(rec, root, recOpts{scope: scope, only: -1})
}

// recOpts shapes one recognition. The zero value (with only: -1) is the plain
// one: every event may start a match.
type recOpts struct {
	scope map[string]Value
	// only: the match must start at this event (-1: any).
	only int
	// free: a `with:` that gives the text a drive types as a literal doesn't
	// pin it (freeTyped): that text is the test's data, and a person typed
	// their own.
	free bool
	// anchor: match only what somebody *did* (see matcher.anchor), still judging
	// the leading states, which are what the person started from.
	anchor bool
	// pace: a total `within:` over a composite that contains something a person
	// does is their pace, not the app's, and isn't enforced (the driver doesn't
	// either, dok §13).
	pace bool
	// judgeLead: in anchor mode, still judge the leading states (what the
	// person started from).
	judgeLead bool
	// hi: events from this index on don't exist for this recognition (the
	// span's window ends before them). 0: all.
	hi int
}

func (l *Loaded) recognize(rec *Record, root *Node, o recOpts) *Recognition {
	scope := o.scope
	l.prepare(rec) // before anything counts the record's events: it adds the edges
	m := &matcher{l: l, rec: rec, hi: len(rec.Events), start: -1, free: o.free, anchor: o.anchor, judgeLead: o.judgeLead, pace: o.pace}
	if o.hi > 0 && o.hi < m.hi {
		m.hi = o.hi
	}
	out := &Recognition{}
	if why := l.CanJudgeIn(rec, root); len(why) > 0 {
		out.Unjudged = why
		return out
	}
	m.settled = !l.hasEvents(root, map[string]bool{})
	// A pattern with no events whose states carry timings is a sequence in time
	// (`loading` within 1s, then `none` within 8s): read from where the record's
	// reads begin, each state waited for from the one before, and not as a
	// conjunction on the settled page.
	timelineAt, timeline := time.Time{}, false
	if m.settled {
		if timelineAt, timeline = l.timelineStart(rec, root); timeline {
			m.settled = false
		}
	}
	newCtx := func() *mctx {
		f := newFrame("", nil)
		for k, v := range scope {
			f.Vars[k] = v
		}
		return &mctx{f: f}
	}
	done := func(first int, startAt time.Time) kont {
		return func(c *mctx, p pos) bool {
			if o.anchor && p.idx <= first {
				return false // an anchor is somebody doing something
			}
			mt := Match{StartAt: startAt, EndAt: p.t, First: first, Last: p.idx - 1, Binds: map[string]string{}}
			for k, v := range c.f.Vars {
				if _, given := scope[k]; !v.List && !given {
					mt.Binds[k] = v.S
				}
			}
			if first >= 0 {
				mt.Events = rec.Events[first:p.idx]
			}
			out.Matches = append(out.Matches, mt)
			return true
		}
	}
	if l.hasEvents(root, map[string]bool{}) {
		for s := 0; s < m.hi; s++ {
			if o.only >= 0 && s != o.only {
				continue
			}
			m.start = s
			m.node(root, newCtx(), pos{idx: s, t: rec.Events[s].At}, done(s, rec.Events[s].At))
		}
	} else if timeline {
		m.node(root, newCtx(), pos{idx: len(rec.Events), t: timelineAt, started: true}, done(-1, timelineAt))
	} else {
		m.node(root, newCtx(), pos{idx: len(rec.Events), t: rec.SettleTime(), started: true}, done(-1, rec.SettleTime()))
	}
	if len(out.Matches) > 0 {
		return out
	}
	out.Unjudged = append(out.Unjudged, m.unsup...)
	if len(out.Unjudged) == 0 {
		out.Unjudged = m.unseen
	}
	if m.best != nil {
		out.Why = m.best.why
	}
	if out.Why == "" {
		out.Why = "nothing in the trace starts it"
	}
	return out
}

// timelineStart is where a state-only pattern with timed states (`within:` or
// `after:`) is read from: the first instant at which every query it watches has
// been read, so its first state has a read to stand on. ok is false when the
// pattern has no such state, or some query was never read.
func (l *Loaded) timelineStart(rec *Record, root *Node) (time.Time, bool) {
	timed := false
	seen := map[string]bool{}
	var visit func(n *Node)
	visit = func(n *Node) {
		walkNodes(n, func(x *Node, without bool) {
			switch {
			case without:
			case x.Kind == KSignal:
				if sg := l.r.sigs[x.Name]; sg != nil && !seen[x.Name] {
					seen[x.Name] = true
					visit(sg.Match)
				}
			case x.Kind == KState && (x.Within != nil || x.After != nil):
				timed = true
			}
		})
	}
	visit(root)
	if !timed {
		return time.Time{}, false
	}
	ws := l.Watches(root)
	if len(ws) == 0 {
		return time.Time{}, false
	}
	var at time.Time
	for _, w := range ws {
		ss := rec.samplesOf(w.Key)
		if len(ss) == 0 {
			return time.Time{}, false
		}
		if ss[0].At.After(at) {
			at = ss[0].At
		}
	}
	if rec.DriveEnd.After(at) {
		at = rec.DriveEnd
	}
	return at, true
}

// causes says whether a pattern contains an event somebody performs.
func (l *Loaded) causes(n *Node, seen map[string]bool) bool {
	found := false
	walkNodes(n, func(x *Node, without bool) {
		switch {
		case without || found:
		case x.Kind == KSignal:
			if sg := l.r.sigs[x.Name]; sg != nil && !seen[x.Name] {
				seen[x.Name] = true
				found = l.causes(sg.Match, seen)
			}
		case causableKinds[x.Kind] && x.Kind != KSubmit && x.Kind != KEnd:
			found = true
		}
	})
	return found
}

// textClass is what kind of text a value is: "blank" (nothing but white space)
// or "text".
func textClass(v string) string {
	if strings.TrimSpace(v) == "" {
		return "blank"
	}
	return "text"
}

// freeTyped says whether a signal's capture is the text a person types
// (`input: F, value: $cap`). A literal a check's drive gives for it is the
// data the test chose, not the behaviour under test, so in a natural
// experiment it is bound rather than pinned: whatever was typed counts, as
// long as it is the same kind of text (blank, or not) as the example: a check
// that adds "Call the plumber" is about adding a todo, not about adding
// nothing.
func freeTyped(sg *Signal, cp string) bool {
	found := false
	walkNodes(sg.Match, func(x *Node, _ bool) {
		if x.Kind == KInput && x.Value != nil && x.Value.Capture == cp {
			found = true
		}
	})
	return found
}

// matcher is one recognition. It is a backtracking search in continuation
// style: a node matches at a position and calls k for each way it can, and k
// returning true ends the search (the earliest completion from this start).
type matcher struct {
	l     *Loaded
	rec   *Record
	hi    int // events from this index on don't exist for this search
	start int // the event the match must begin with (-1: no constraint)
	// settled: the pattern has no events, so every state is judged on the last
	// sample of its query, the settled page.
	settled bool

	// anchor: find where the user *acted*. Only the caused events of the pattern
	// (click, input, key, navigation) are matched; states, responses, messages
	// and edges, the app's side of it, pass without being looked at, and timings
	// and `where:`s on anything else are left to the full pattern. What the app
	// did in answer is then judged by matching the whole pattern from there.
	anchor    bool
	judgeLead bool
	pace      bool
	// logComplete: an absence is being judged over the complete log, so a window
	// cut short by the user's next action doesn't make it unobserved.
	logComplete bool
	// free: a literal `with:` of text the drive types doesn't pin it (freeTyped).
	free bool

	unsup  []string
	unseen []string
	best   *failNote
	depth  int
}

type failNote struct {
	n   int
	why string
}

// fail records why a path died; the path that got furthest is reported.
func (m *matcher) fail(p pos, format string, a ...any) bool {
	if m.best == nil || p.n >= m.best.n {
		m.best = &failNote{n: p.n, why: fmt.Sprintf(format, a...)}
	}
	return false
}

// pos is where a match has got to.
type pos struct {
	idx     int       // the first event the next element may use
	t       time.Time // when the previous element happened
	started bool      // an event has been consumed
	strict  bool      // `next:` the next event must be exactly idx
	n       int       // elements matched on the way here
	// first is when the first event of the enclosing timed composite happened
	// (zero: none yet), which a total `within:` is measured from.
	first time.Time
}

type mctx struct {
	f    *Frame
	anch map[string]time.Time
	// shape: the class a typed value must have ("blank" or "text") for a capture
	// whose literal the check's example gave (freeTyped).
	shape map[string]string
}

func (c *mctx) bind(name string, v Value) *mctx {
	nf := *c.f
	nf.Vars = make(map[string]Value, len(c.f.Vars)+1)
	for k, x := range c.f.Vars {
		nf.Vars[k] = x
	}
	nf.Vars[name] = v
	return &mctx{f: &nf, anch: c.anch, shape: c.shape}
}

func (c *mctx) bindAll(binds map[string]string) *mctx {
	for _, k := range sortedKeys(binds) {
		c = c.bind(k, str(binds[k]))
	}
	return c
}

func (c *mctx) anchor(name string, t time.Time) *mctx {
	na := make(map[string]time.Time, len(c.anch)+1)
	for k, v := range c.anch {
		na[k] = v
	}
	na[name] = t
	return &mctx{f: c.f, anch: na, shape: c.shape}
}

type kont func(c *mctx, p pos) bool

func (m *matcher) note(list *[]string, s string) { *list = appendUnique(*list, s) }

// node matches one element, with the modifiers every element may carry: a
// `without:` over its span, a `where:` on a composite, an `as:` anchor.
func (m *matcher) node(n *Node, c *mctx, p pos, k kont) bool {
	if m.anchor {
		switch n.Kind {
		case KState:
			// What the person started from is judged (the given); the app's
			// answers are not looked at.
			if m.judgeLead && !p.started && n.State != nil && n.State.Form != SList {
				return m.state(n, c, p, k)
			}
			return k(c, p)
		case KResponse, KRequest, KMessage, KAppear, KVanish:
			return k(c, p)
		}
		if n.Kind.isComposite() || n.Kind == KSignal {
			return m.inner(n, c, p, k)
		}
		return m.event(n, c, p, k)
	}
	if why := m.l.unsupported(n, m.rec.Dense(), m.rec.storageReads()); why != "" {
		m.note(&m.unsup, why)
		return false
	}
	p0 := p
	timed := n.Kind.isComposite() && n.Within != nil && !(m.pace && m.l.causes(n, map[string]bool{}))
	if timed {
		p.first = time.Time{}
	}
	return m.inner(n, c, p, func(c2 *mctx, p2 pos) bool {
		if timed {
			if !p2.first.IsZero() && p2.t.Sub(p2.first) > n.Within.Dur {
				return m.fail(p2, "%s took %s, not within %s", n.Describe(), p2.t.Sub(p2.first).Round(time.Millisecond), n.Within.Raw)
			}
			// The enclosing composite's start is the earlier of the two.
			if !p0.first.IsZero() {
				p2.first = p0.first
			}
		}
		if n.Where != nil && (n.Kind.isComposite() || n.Kind == KSignal) {
			ok, err := EvalExpr(n.Where, EvalEnv{Cap: c2.f.lookup})
			if err != nil || !ok {
				return m.fail(p2, "`where: %s` is false", n.Where.Raw)
			}
		}
		for _, w := range n.Without {
			if bad := m.withoutHolds(w, c2, p0, p2); bad != "" {
				return m.fail(p2, "%s", bad)
			}
		}
		if n.As != "" {
			c2 = c2.anchor(n.As, p2.t)
		}
		return k(c2, p2)
	})
}

// withoutHolds is "" when the `without:` pattern w did not happen over the span
// of a node (p0 to p2), and why not otherwise. On a dense record the span runs
// to the last thing the node saw, a state as much as an event, and absence is
// shown only where the capture covers it: an edge or state the capture did not
// watch over the span is *unobserved*, which makes the node unjudged, never
// passed.
func (m *matcher) withoutHolds(w *Node, c *mctx, p0, p2 pos) string {
	rec := m.rec
	end := p2.idx
	if rec.Dense() {
		for end < len(rec.Events) && end < m.hi && !rec.Events[end].At.After(p2.t) {
			end++
		}
	}
	if ev := m.inSpan(w, c, p0.idx, end); ev != nil {
		return fmt.Sprintf("without %s: %s happened", w.Describe(), ev.Desc)
	}
	if !rec.Dense() {
		return ""
	}
	lo, to := p0.t, p2.t
	if w.Kind == KState {
		key, _, _ := watchKey(w.State.Query)
		if !rec.covers(key, lo, to) {
			m.note(&m.unseen, fmt.Sprintf("%s was not sampled over the whole span (%s), so \"it never held\" can't be shown", w.State.Describe(), spanText(rec, lo, to)))
			return "no coverage to judge without: " + w.Describe()
		}
		obs, _ := rec.window(key, lo, to)
		for _, o := range obs {
			if cands, _ := m.judgeRows(w, o, c); len(cands) > 0 {
				return fmt.Sprintf("without %s: the page showed it at %.2fs", w.Describe(), o.At.Sub(rec.Start).Seconds())
			}
		}
		return ""
	}
	var gap string
	walkNodes(w, func(x *Node, _ bool) {
		if gap != "" || (x.Kind != KAppear && x.Kind != KVanish) {
			return
		}
		key, _, _ := watchKey(x.Query)
		if why := rec.edgeGap(key, lo, to); why != "" {
			gap = fmt.Sprintf("%s: %s, so \"it didn't happen\" can't be shown", x.Describe(), why)
		}
	})
	if gap != "" {
		m.note(&m.unseen, gap)
		return "no coverage to judge without: " + w.Describe()
	}
	return ""
}

// inSpan returns an event of the span [lo, hi) that matches a `without:`
// pattern, or nil.
func (m *matcher) inSpan(w *Node, c *mctx, lo, hi int) *Event {
	sub := *m
	sub.hi = hi
	// The network and console logs are complete, not sampled: that nothing in
	// them matched over the span is shown, whatever the wait would have been.
	sub.logComplete = true
	var hit *Event
	for i := lo; i < hi && hit == nil; i++ {
		sub.start = i
		sub.node(w, c, pos{idx: i, t: m.rec.Events[i].At}, func(_ *mctx, p pos) bool {
			hit = m.rec.Events[p.idx-1]
			return true
		})
	}
	m.unsup = sub.unsup
	return hit
}

func (m *matcher) inner(n *Node, c *mctx, p pos, k kont) bool {
	switch n.Kind {
	case KSeq:
		return m.seq(n.Children, c, p, k, false)
	case KNext:
		return m.seq(n.Children, c, p, k, true)
	case KEach:
		if len(n.Children) > 5 {
			m.note(&m.unsup, "`each:` over more than five elements")
			return false
		}
		return m.each(n.Children, nil, c, p, k)
	case KOne, KAny:
		for i, ch := range n.Children {
			cc := c
			if n.Kind == KOne {
				nf := *c.f
				nf.Branch = armName(ch, i)
				cc = &mctx{f: &nf, anch: c.anch, shape: c.shape}
			}
			if m.node(ch, cc, p, k) {
				return true
			}
		}
		return false
	case KOpt:
		return m.node(first(n.Children), c, p, k) || k(c, p)
	case KSignal:
		return m.signalRef(n, c, p, k)
	case KState:
		return m.state(n, c, p, k)
	}
	return m.event(n, c, p, k)
}

func (m *matcher) seq(ns []*Node, c *mctx, p pos, k kont, strict bool) bool {
	if len(ns) == 0 {
		return k(c, p)
	}
	if m.readsBeforeAction(ns, p, strict) {
		return m.readThenAct(ns, c, p, k, strict)
	}
	return m.node(ns[0], c, p, func(c2 *mctx, p2 pos) bool {
		if strict && len(ns) > 1 {
			p2.strict = true
		}
		return m.seq(ns[1:], c2, p2, k, strict)
	})
}

// readsBeforeAction: a state written right before a click, focus, blur, hover,
// input or key is the page the person was looking at when they acted (`$was`
// in ToggleTodo), not a state to wait for. In a timeline it is read at the
// instant of the action; waiting for it in a window after the previous element
// would let it see the page the action itself produced.
func (m *matcher) readsBeforeAction(ns []*Node, p pos, strict bool) bool {
	if !m.rec.Dense() || m.anchor || strict || !p.started || len(ns) < 2 {
		return false
	}
	st := ns[0]
	if st.Kind != KState || st.State == nil || (st.State.Form != SQuery && st.State.Form != SList) ||
		st.Within != nil || st.After != nil || st.Hold != nil || len(st.Without) > 0 || st.As != "" {
		return false
	}
	switch ns[1].Kind {
	case KClick, KFocus, KBlur, KHover, KInput, KKey:
		return true
	}
	return false
}

func (m *matcher) readThenAct(ns []*Node, c *mctx, p pos, k kont, strict bool) bool {
	st := ns[0]
	if _, ok := stateWatch(st.State); !ok {
		m.note(&m.unsup, "state "+st.State.Describe()+" can't be sampled")
		return false
	}
	return m.node(ns[1], c, p, func(c2 *mctx, p2 pos) bool {
		w, _ := stateWatch(st.State)
		at := p2.t
		o, why := m.rec.valueAt(w.Key, at)
		if why != "" {
			m.note(&m.unseen, fmt.Sprintf("%s was never sampled before %s (%s)", st.State.Describe(), ns[1].Describe(), why))
			return m.fail(p, "%s: %s", st.State.Describe(), why)
		}
		cands, why := m.judgeRows(st, o, c2)
		if len(cands) == 0 {
			return m.fail(p, "state %s before %s: %s", st.State.Describe(), ns[1].Describe(), why)
		}
		for _, c3 := range cands {
			if m.seq(ns[2:], c3, p2, k, strict) {
				return true
			}
		}
		return false
	})
}

// each matches every element, in any order: some order of them in sequence.
func (m *matcher) each(rest, done []*Node, c *mctx, p pos, k kont) bool {
	if len(rest) == 0 {
		return k(c, p)
	}
	for i, n := range rest {
		others := append(append([]*Node(nil), rest[:i]...), rest[i+1:]...)
		if m.node(n, c, p, func(c2 *mctx, p2 pos) bool { return m.each(others, done, c2, p2, k) }) {
			return true
		}
	}
	return false
}

// signalRef matches another signal in a frame of its own. What the caller
// binds or pins (`with:`) is bound in the part first, so it constrains the
// match from the start; what the part binds that the caller hasn't is bound
// in the caller afterwards.
func (m *matcher) signalRef(n *Node, c *mctx, p pos, k kont) bool {
	sg, in := m.l.r.sigs[n.Name], m.l.r.infos[n.Name]
	if sg == nil || in == nil || m.depth > 24 {
		return false
	}
	child := newFrame(n.Name, in)
	var shape map[string]string
	for _, b := range n.With {
		cp, _ := yieldCapture(sg, in, b.Key)
		if b.Val == nil || b.Val.Structured {
			continue
		}
		if b.Val.Capture != "" {
			if v, ok := c.f.lookup(b.Val.Capture); ok {
				child.Vars[cp] = v
			}
			continue
		}
		if m.free && freeTyped(sg, cp) {
			if shape == nil {
				shape = map[string]string{}
			}
			if v, err := substVal(b.Val, c.f); err == nil {
				shape[cp] = textClass(v)
			}
			continue
		}
		v, err := substVal(b.Val, c.f)
		if err != nil {
			m.note(&m.unsup, fmt.Sprintf("`with: %s`: %v", b.Key, err))
			return false
		}
		child.Vars[cp] = str(v)
	}
	m.depth++
	defer func() { m.depth-- }()
	return m.node(sg.Match, &mctx{f: child, anch: c.anch, shape: shape}, p, func(c2 *mctx, p2 pos) bool {
		nc := c
		for _, b := range n.With {
			if b.Val == nil || b.Val.Structured || b.Val.Capture == "" {
				continue
			}
			cp, _ := yieldCapture(sg, in, b.Key)
			v, ok := c2.f.lookup(cp)
			if !ok {
				if m.anchor {
					continue // bound by the app's side, which an anchor doesn't look at
				}
				return m.fail(p2, "%s never bound %s", n.Name, b.Key)
			}
			if cur, bound := nc.f.lookup(b.Val.Capture); bound {
				if cur.S != v.S || cur.List != v.List {
					return m.fail(p2, "$%s = %v, but %s yielded %s = %v", b.Val.Capture, cur.Any(), n.Name, b.Key, v.Any())
				}
				continue
			}
			nc = nc.bind(b.Val.Capture, v)
		}
		return k(nc, p2)
	})
}

// ---------------------------------------------------------------------------
// events

// base is the moment a timing is measured from.
func (m *matcher) base(t *Timing, c *mctx, p pos) time.Time {
	if t != nil && t.From != "" {
		if at, ok := c.anch[t.From]; ok {
			return at
		}
	}
	return p.t
}

func (m *matcher) event(n *Node, c *mctx, p pos, k kont) bool {
	lo, hi := p.idx, m.hi
	switch {
	case !p.started && m.start >= 0:
		if m.start < lo || m.start >= hi {
			return false
		}
		lo, hi = m.start, m.start+1
	case p.strict:
		// `next:` means nothing the app or user did in between; edges derived from
		// samples are not something that happened, so they don't interrupt it. Nor
		// does a hover the element doesn't name: a recorder may log the pointer
		// crossing other things, and that is not another action (see userAction).
		for lo < hi {
			k := m.rec.Events[lo].Kind
			if !(k == KEdge && n.Kind != KAppear && n.Kind != KVanish) && !(k == KHover && n.Kind != KHover) {
				break
			}
			lo++
		}
		hi = min(hi, lo+1)
	}
	var seen []string
	candidate := false // an event of this name happened, whatever its timing or `where:` said
	for i := lo; i < hi; i++ {
		ev := m.rec.Events[i]
		binds, ok := m.evMatch(n, ev, c)
		if !ok && m.anchor && p.started && userAction(ev) {
			// A drive is its actions one after another: somebody doing something
			// else in between is a different session of the page.
			m.fail(p, "%s: another action (%s) came first", n.Describe(), ev.Desc)
			return false
		}
		if !ok {
			if len(seen) < 3 && ev.Kind == n.Kind {
				seen = append(seen, ev.Desc)
			}
			continue
		}
		candidate = true
		if !m.anchor && n.Within != nil && ev.At.Sub(m.base(n.Within, c, p)) > n.Within.Dur {
			m.fail(p, "%s came after %s, not within %s", ev.Desc, ev.At.Sub(m.base(n.Within, c, p)).Round(time.Millisecond), n.Within.Raw)
			break // later events are later still
		}
		if !m.anchor && n.After != nil && ev.At.Sub(m.base(n.After, c, p)) < n.After.Dur {
			m.fail(p, "%s came sooner than %s", ev.Desc, n.After.Raw)
			continue
		}
		c2 := c.bindAll(binds)
		if n.Where != nil {
			ok, err := EvalExpr(n.Where, EvalEnv{Cap: c2.f.lookup, Field: func(f string) (string, bool) { v, ok := ev.Fields[f]; return v, ok }})
			if m.anchor && err != nil {
				// reads something only the app's side binds: the full pattern judges it
				ok, err = true, nil
			}
			if err != nil || !ok {
				m.fail(p, "%s: `where: %s` is false", ev.Desc, n.Where.Raw)
				continue
			}
		}
		first := p.first
		if first.IsZero() {
			first = ev.At
		}
		if k(c2, pos{idx: i + 1, t: ev.At, started: true, n: p.n + 1, first: first}) {
			return true
		}
	}
	if lim := m.rec.SettleAt; !lim.IsZero() && !candidate && !m.anchor && !m.logComplete && observedKind(n.Kind) && hi == m.hi {
		dur := DefaultWait
		if n.Within != nil {
			dur = n.Within.Dur
		}
		if m.base(n.Within, c, p).Add(dur).After(lim) {
			m.note(&m.unseen, fmt.Sprintf("%s: the window ends at %.2fs (the user acted again, or the capture ends) before its wait of %s ran out, so its absence can't be shown", n.Describe(), lim.Sub(m.rec.Start).Seconds(), dur))
		}
	}
	if candidate {
		// An event of this name did happen and was turned down by its timing or
		// `where:`; that reason is the one worth reporting, not "none matched".
		return false
	}
	if len(seen) > 0 {
		return m.fail(p, "no %s matched; the %ss it saw: %s", n.Describe(), n.Kind, strings.Join(seen, "; "))
	}
	return m.fail(p, "no event matched %s", n.Describe())
}

// userAction says whether an event is something a person did that ends what
// came before: it interrupts a drive between two of its actions and settles the
// page for the action before it. A navigation the page made itself (a redirect,
// a router's pushState after a click) is the app's answer, not one. A hover is
// matched where a pattern names it, but is not one of these: a pointer passes
// over many things on its way to a click, and a recorder that logs that must
// not split every drive.
func userAction(ev *Event) bool {
	if ev.Nav != "" {
		return false
	}
	switch ev.Kind {
	case KClick, KFocus, KBlur, KInput, KKey, KNavigate, KReload, KBack, KForward:
		return true
	}
	return false
}

func observedKind(k Kind) bool {
	switch k {
	case KResponse, KRequest, KMessage, KAppear, KVanish:
		return true
	}
	return false
}

// evMatch says whether an event is what the element describes, and what it
// binds.
func (m *matcher) evMatch(n *Node, ev *Event, c *mctx) (map[string]string, bool) {
	if n.Kind == KAppear || n.Kind == KVanish {
		return edgeBinds(n, ev, c)
	}
	if ev.Kind != n.Kind || (ev.Nav == NavLanded && n.Kind == KNavigate) {
		return nil, false
	}
	switch n.Kind {
	case KResponse, KRequest, KMessage:
		if !nameMatches(n.Query, ev.Names) {
			return nil, false
		}
		binds, ok, err := recordMatch(n.Query, ev.Fields, c.f)
		return binds, ok && err == nil
	case KClick, KFocus, KBlur, KHover:
		return actionQuery(n.Query, ev.Target, c)
	case KInput:
		binds, ok := actionQuery(n.Query, ev.Target, c)
		if !ok {
			return nil, false
		}
		return bindLiteral(n.Value, ev.Value, binds, c)
	case KKey:
		if ev.Key != n.Name {
			return nil, false
		}
		if n.In == nil {
			return map[string]string{}, true
		}
		return actionQuery(n.In, ev.In, c)
	case KNavigate:
		if n.Query != nil && n.Query.Wild {
			return map[string]string{}, true
		}
		if n.Query == nil || ev.Target == nil || len(n.Query.Parts) == 0 || len(ev.Target.Parts) == 0 {
			return nil, false
		}
		return map[string]string{}, n.Query.Parts[0].Name == ev.Target.Parts[0].Name
	case KReload, KBack, KForward:
		return map[string]string{}, true
	}
	return nil, false
}

// actionQuery matches the query an action used against the query a pattern
// names: the same components, and every predicate of the pattern satisfied by
// a literal one of the action's. A capture binds (or compares with) that
// literal.
func actionQuery(pat, got *Query, c *mctx) (map[string]string, bool) {
	if pat == nil || got == nil || len(pat.Parts) != len(got.Parts) {
		return nil, false
	}
	binds := map[string]string{}
	for i, pp := range pat.Parts {
		gp := got.Parts[i]
		if pp.Name != gp.Name {
			return nil, false
		}
		for _, pr := range pp.Preds {
			var have *QPred
			for j := range gp.Preds {
				if gp.Preds[j].Prop == pr.Prop && gp.Preds[j].Op == "=" {
					have = &gp.Preds[j]
				}
			}
			if have == nil {
				return nil, false
			}
			if pr.Op != "=" {
				// `!=`, `^=`, `*=` and the orderings hold of the literal the
				// action used, against a value that is already known (a capture
				// under one can't bind, so one with no value yet fails).
				if pr.Val == nil || have.Val == nil {
					return nil, false
				}
				want, err := substVal(pr.Val, c.f)
				if err != nil || !cmpPred(pr.Op, have.Val.Raw, true, want, pr.CI) {
					return nil, false
				}
				continue
			}
			var ok bool
			if binds, ok = bindLiteral(pr.Val, have.Val.Raw, binds, c); !ok {
				return nil, false
			}
		}
	}
	return binds, true
}

// bindLiteral compares a pattern's value with what happened: a literal must
// equal it, a capture binds it or must equal what it was bound to.
func bindLiteral(v *Val, got string, binds map[string]string, c *mctx) (map[string]string, bool) {
	if v == nil {
		return binds, true
	}
	if v.Capture != "" {
		if cur, ok := c.f.lookup(v.Capture); ok {
			return binds, cur.S == got
		}
		if prev, ok := binds[v.Capture]; ok {
			return binds, prev == got
		}
		if want, ok := c.shape[v.Capture]; ok && textClass(got) != want {
			return nil, false
		}
		out := map[string]string{v.Capture: got}
		for k, x := range binds {
			out[k] = x
		}
		return out, true
	}
	want, err := substVal(v, c.f)
	if err != nil {
		return nil, false
	}
	return binds, want == got
}

// ---------------------------------------------------------------------------
// states

// atView judges `{at: VIEW[param=...]}`: where the page was, read from the
// record's navigations (the loads the driver or a person made, and the
// navigations the page made itself: a redirect, a router's push). Like any
// state after an event it is waited for: it holds if the page was at the view at
// the point it is reached, or went there within the state's window. A leading
// state is the page as it stood at the match's first event, and a pattern with
// no events is judged on the settled page.
//
// A view with route parameters is judged on the navigation's URL, by the view's
// route: `at: 'ItemList[tab=$tab]'` binds `tab` from `/lists/home/active`. A
// navigation the record holds only by view name can't say what the parameters
// were, so a state that reads one is unobserved on it, not held.
func (m *matcher) atView(n *Node, c *mctx, p pos, k kont) bool {
	st := n.State
	var navs []*Event
	for _, e := range m.rec.Events {
		if e.Kind == KNavigate && (e.Target != nil || e.URL != "") {
			navs = append(navs, e)
		}
	}
	if len(navs) == 0 {
		m.note(&m.unseen, fmt.Sprintf("%s: the record has no navigation to say where the page was", st.Describe()))
		return m.fail(p, "%s: no navigation to judge it by", st.Describe())
	}
	// The instants the state is judged at: the page as it stood at `from`, and
	// every navigation in the window after it.
	from, to := p.t, p.t
	switch {
	case m.settled:
		from = m.rec.SettleTime()
		to = from
	case !p.started:
	default:
		dur := DefaultWait
		if n.Within != nil {
			dur, from = n.Within.Dur, m.base(n.Within, c, p)
		}
		if from.Before(p.t) {
			from = p.t
		}
		to = from.Add(dur)
		if lim := m.rec.SettleAt; !lim.IsZero() && to.After(lim) {
			to = lim
		}
	}
	var cands []*Event
	var before *Event
	for _, e := range navs {
		switch {
		case !e.At.After(from):
			before = e
		case !e.At.After(to):
			cands = append(cands, e)
		}
	}
	if before != nil {
		cands = append([]*Event{before}, cands...)
	}
	if len(cands) == 0 {
		m.note(&m.unseen, fmt.Sprintf("%s: the record has no navigation before this point to say where the page was", st.Describe()))
		return m.fail(p, "%s: no navigation to judge it by", st.Describe())
	}
	last := ""
	for _, e := range cands {
		binds, at, why := m.atNavigation(st, e, c)
		if why != "" {
			last = why
			continue
		}
		if at == st.Negate {
			last = fmt.Sprintf("%s: the page was at %s", st.Describe(), m.navDescribe(e))
			continue
		}
		c2 := c.bindAll(binds)
		if n.Where != nil {
			if ok, err := EvalExpr(n.Where, EvalEnv{Cap: c2.f.lookup}); err != nil || !ok {
				last = fmt.Sprintf("`where: %s` is false", n.Where.Raw)
				continue
			}
		}
		p2 := p
		if e.At.After(p2.t) {
			p2.t = e.At
		}
		p2.n++
		if k(c2, p2) {
			return true
		}
		last = "the rest of the pattern failed"
	}
	return m.fail(p, "%s", last)
}

// navView is the view a navigation went to: the one the record names, else the
// one the corpus gives the URL.
func (m *matcher) navView(e *Event) string {
	if e.Target != nil && len(e.Target.Parts) > 0 {
		return e.Target.Parts[0].Name
	}
	if e.URL != "" && m.l.Corpus != nil {
		if v := m.l.Corpus.ViewForURL(e.URL); v != nil {
			return v.Name
		}
	}
	return ""
}

func (m *matcher) navDescribe(e *Event) string {
	name := m.navView(e)
	switch {
	case name == "" && e.URL != "":
		return requestURI(e.URL) + " (no view of the corpus)"
	case e.URL != "":
		return name + " (" + requestURI(e.URL) + ")"
	}
	return name
}

// atNavigation says whether the page, after navigation e, was at the view an
// `at:` state names, with what its parameters bind. why is set when the record
// can't say.
func (m *matcher) atNavigation(st *State, e *Event, c *mctx) (binds map[string]string, at bool, why string) {
	part := st.Query.Parts[0]
	if m.navView(e) != part.Name {
		return nil, false, ""
	}
	if len(part.Preds) == 0 {
		return map[string]string{}, true, ""
	}
	if e.URL == "" {
		m.note(&m.unseen, fmt.Sprintf("%s: the record's navigation to %s carries no URL, so the route parameters can't be read", st.Describe(), part.Name))
		return nil, false, fmt.Sprintf("%s: the navigation to %s has no URL to read parameters from", st.Describe(), part.Name)
	}
	props := m.l.viewProps(part.Name, e.URL)
	b, ok, err := recordMatch(&Query{Parts: []QPart{part}}, props, c.f)
	if err != nil {
		return nil, false, err.Error()
	}
	return b, ok, ""
}

func (m *matcher) state(n *Node, c *mctx, p pos, k kont) bool {
	st := n.State
	if st.Form == SAt {
		return m.atView(n, c, p, k)
	}
	w, _ := stateWatch(st)
	rec := m.rec
	dense := rec.Dense()
	var samples []*Obs
	var unseen string // why the samples can't settle the question, when they don't
	var full bool     // dense: every instant of the window has a value
	clamped := false  // the window was cut short by the end of the span
	when := "after the previous element"
	switch {
	case m.settled:
		// The settled page: the page as it stood when the span settled (the
		// user's next action, or the end of the record).
		when = "on the settled page"
		at := rec.SettleTime()
		if dense {
			if o, why := rec.valueAt(w.Key, at); why == "" {
				samples, full = []*Obs{o}, true
			} else {
				unseen = why
			}
		} else {
			for _, o := range rec.Obs {
				if o.Key == w.Key && !o.At.After(at) {
					samples = []*Obs{o}
				}
			}
		}
	case !p.started:
		// A leading state is the precondition of the match: what the page
		// showed when the first event happened, that is, the sample in force
		// then (dense), or the last one taken at or before it.
		when = "before the first event"
		if dense {
			if o, why := rec.valueAt(w.Key, p.t); why == "" {
				samples, full = []*Obs{o}, true
			} else {
				unseen = why
			}
		} else {
			for _, o := range rec.Obs {
				if o.Key == w.Key && !o.At.After(p.t) {
					samples = []*Obs{o}
				}
			}
		}
	default:
		// A state after an event is waited for, as the driver waits for it: it
		// holds if some sample in the window does. The window is the state's
		// `within:`, else DefaultWait, so a render that lands after the
		// sample that beat it still counts, and a state that never holds still fails.
		dur, from := DefaultWait, p.t
		switch {
		case n.Within != nil:
			dur, from = n.Within.Dur, m.base(n.Within, c, p)
			when = "within " + n.Within.Raw
		default:
			when = "within " + DefaultWait.String() + " of the previous element"
		}
		if from.Before(p.t) {
			from = p.t
		}
		to := from.Add(dur)
		if lim := rec.SettleAt; !lim.IsZero() && to.After(lim) {
			to, clamped = lim, true
			unseen = fmt.Sprintf("the window ends at %.2fs, before its wait of %s ran out", lim.Sub(rec.Start).Seconds(), dur)
		}
		if dense {
			samples, full = rec.window(w.Key, from, to)
			if !full {
				unseen = "the capture doesn't cover the whole window (" + spanText(rec, from, to) + ")"
			} else if !clamped {
				unseen = ""
			}
		} else {
			for _, o := range rec.Obs {
				if o.Key == w.Key && !o.At.Before(p.t) && !o.At.Before(from) && !o.At.After(to) {
					samples = append(samples, o)
				}
			}
		}
	}
	if len(samples) == 0 {
		why := "no sample of the page " + "to judge it by"
		if unseen != "" {
			why = unseen
		}
		m.note(&m.unseen, fmt.Sprintf("%s was never sampled %s", st.Describe(), when))
		return m.fail(p, "%s: %s", st.Describe(), why)
	}
	var last string
	satisfied := false // some sample showed the state; what failed was the rest of the pattern
	for _, o := range samples {
		cands, why := m.judgeRows(n, o, c)
		if len(cands) == 0 {
			last = why
			continue
		}
		satisfied = true
		t := p.t
		if o.At.After(t) {
			t = o.At
		}
		// A state on the settled page of a polled record has held through the
		// time before the page settled: nothing is read after the last read, so
		// the hold runs up to it. A dense record's sample in force at the settle
		// can be far older than the settle, and its hold runs forward from it.
		from := t
		if m.settled && n.Hold != nil && !dense {
			from = t.Add(-n.Hold.Dur)
		}
		if n.Hold != nil && !m.holdsFor(n, o, from, c, &unseen) {
			last = fmt.Sprintf("it didn't hold for %s from %.2fs", n.Hold.Raw, from.Sub(rec.Start).Seconds())
			continue
		}
		p2 := p
		p2.t, p2.n = t, p.n+1
		for _, c2 := range cands {
			if k(c2, p2) {
				return true
			}
		}
	}
	if last == "" {
		last = "the rest of the pattern failed"
	}
	if dense && !satisfied && unseen != "" && (!full || clamped) {
		// Not seen holding, and the capture can't say it didn't (it doesn't cover
		// the window, or the window was cut short): unobserved.
		m.note(&m.unseen, fmt.Sprintf("%s: %s, and no sample in it satisfied the state (%s)", st.Describe(), unseen, last))
	}
	return m.fail(p, "state %s: %s", st.Describe(), last)
}

// holdsFor says whether the state holds on every instant of [t, t+hold]: the
// capture covers all of it and every sample in it satisfies the state. A window
// the capture doesn't cover is unobserved (noted), never held.
func (m *matcher) holdsFor(n *Node, o *Obs, t time.Time, c *mctx, unseen *string) bool {
	w, _ := stateWatch(n.State)
	to := t.Add(n.Hold.Dur)
	var obs []*Obs
	var full bool
	if m.rec.Dense() {
		obs, full = m.rec.window(w.Key, t, to)
	} else {
		obs, full = m.rec.polledWindow(w.Key, t, to)
	}
	if !full {
		*unseen = "the record doesn't cover " + n.Hold.Raw + " from " + spanText(m.rec, t, to)
		m.note(&m.unseen, fmt.Sprintf("%s was not sampled over the whole `hold: %s` (%s)%s", n.State.Describe(), n.Hold.Raw, spanText(m.rec, t, to), polledWhy(m.rec)))
		return false
	}
	for _, x := range obs {
		if cands, _ := m.judgeRows(n, x, c); len(cands) == 0 {
			return false
		}
	}
	return true
}

// judgeRows says whether a sample satisfies a state, and with what each way of
// satisfying it binds. A capture on a state binds *some* matching row, so
// every row that matches, `where:` included, is a candidate: the rest of the
// pattern (the drive, which acts on one row) decides which. The driver reads
// the first such row (readState); in a recognition nobody picked the row, so
// the one acted on is the one that counts.
func (m *matcher) judgeRows(n *Node, o *Obs, c *mctx) ([]*mctx, string) {
	st := n.State
	if st.Form == SStorage {
		return m.judgeStorage(n, o, c)
	}
	// A sample whose rows never carry a property of an ancestor the query reads
	// (a recording from a sightmap that can't read `Component.property`, or none
	// of the rows under such an ancestor) selects nothing. For a state that is
	// no match; for a negation it would be a pass, a guess in the unsafe
	// direction, so the negation is unobserved: "nothing matches" can't be shown
	// by a sample that never read what it would match on.
	if why := ancestorsUnread(st.Query, o.Rows); why != "" {
		if st.Negate {
			m.note(&m.unseen, fmt.Sprintf("%s: %s, so \"nothing matches\" can't be shown", st.Describe(), why))
		}
		return nil, why
	}
	if st.Form == SList {
		// The sample holds every row of the last component: the list is the rows its
		// predicates select (and those of the ancestors the sample reads, as rowQuery
		// says). Each predicate's value is resolved once, before any row is read, as
		// the driver's query is (a capture nothing bound, or a list where a value is
		// wanted, is an error whatever the page showed). Computed predicates are
		// refused, as the driver refuses them: they are read off a record, not off a
		// sampled row.
		type want struct {
			pr  QPred
			val string
		}
		var wants []want
		for _, pr := range rowQuery(st.Query).Parts[0].Preds {
			if isComputed(pr.Prop) {
				return nil, fmt.Sprintf("`[%s%s…]` can't select the rows of %s: it is read from a record, in a check's `expect:`", pr.Prop, pr.Op, st.Describe())
			}
			v, err := substVal(pr.Val, c.f)
			if err != nil {
				return nil, fmt.Sprintf("%s in %s", err, st.Describe())
			}
			wants = append(wants, want{pr, v})
		}
		vals := make([]string, 0, len(o.Rows))
	rows:
		for _, row := range o.Rows {
			for _, w := range wants {
				fields := row
				if _, has := row[w.pr.Prop]; !has && w.val == "" && w.pr.Op == "=" {
					// sightmap omits an empty property, so an empty-string
					// predicate selects a row that lacks it, as the driver's read
					// does.
					fields = map[string]string{w.pr.Prop: ""}
				}
				if !predHolds(w.pr, fields, w.val) {
					continue rows
				}
			}
			vals = append(vals, row[st.Field])
		}
		if cur, ok := c.f.lookup(st.As); ok {
			if !cur.List || strings.Join(cur.L, "\x00") != strings.Join(vals, "\x00") {
				return nil, fmt.Sprintf("$%s = %v but the page showed %v", st.As, cur.Any(), vals)
			}
		} else {
			c = c.bind(st.As, list(vals))
		}
		if n.Where != nil {
			ok, err := EvalExpr(n.Where, EvalEnv{Cap: c.f.lookup})
			if err != nil || !ok {
				return nil, fmt.Sprintf("`where: %s` is false for $%s = %v", n.Where.Raw, st.As, vals)
			}
		}
		return []*mctx{c}, ""
	}
	var cands []*mctx
	var seen []map[string]string
	last := rowQuery(st.Query)
	for _, row := range o.Rows {
		binds, ok, err := recordMatch(last, rowFields(st.Query, row), c.f)
		if err != nil || !ok {
			continue
		}
		if st.Negate {
			return nil, fmt.Sprintf("still showing a match: %s", showRows(o.Rows))
		}
		dup := false
		for _, b := range seen {
			if bindsEqual(b, binds) {
				dup = true
			}
		}
		if dup || len(cands) >= 200 {
			continue
		}
		seen = append(seen, binds)
		c2 := c.bindAll(binds)
		if n.Where != nil {
			ok, err := EvalExpr(n.Where, EvalEnv{Cap: c2.f.lookup})
			if err != nil || !ok {
				continue
			}
		}
		cands = append(cands, c2)
	}
	if st.Negate {
		return []*mctx{c}, ""
	}
	if len(cands) == 0 {
		if len(o.Rows) == 0 {
			return nil, "no such component on the page"
		}
		if n.Where != nil {
			return nil, fmt.Sprintf("`where: %s` is false for every match in %s", n.Where.Raw, showRows(o.Rows))
		}
		return nil, "the page showed " + showRows(o.Rows)
	}
	return cands, ""
}

// ancestorsUnread says, when a sample has rows and none of them carries the
// property of an ancestor the query reads (`TodoItem.group`), why that may be:
// no row is under such an ancestor, or the sightmap that took the sample can't
// read an ancestor's properties. Nothing selects such rows either way; this is
// the reason the report gives.
func ancestorsUnread(q *Query, rows []map[string]string) string {
	if len(rows) == 0 {
		return ""
	}
	for _, part := range q.Parts[:len(q.Parts)-1] {
		if !ancestorSampled(part) {
			continue
		}
		for _, pr := range part.Preds {
			key := part.Name + "." + pr.Prop
			if !slices.ContainsFunc(rows, func(r map[string]string) bool { _, ok := r[key]; return ok }) {
				return fmt.Sprintf("none of the %d sampled rows carries %s: no %s encloses them with that property, or the sightmap that took the sample can't read an ancestor's properties (`sightmap browser get --props %s`)", len(rows), key, part.Name, key)
			}
		}
	}
	return ""
}

// rowFields is a sampled row as the fields recordMatch compares for a state
// that binds a row. sightmap omits an empty property, so a predicate on an
// empty value matches a row that lacks the property: the row gets that property
// as "" when the query asks for it.
func rowFields(q *Query, row map[string]string) map[string]string {
	out := make(map[string]string, len(row))
	for k, v := range row {
		out[k] = v
	}
	for _, pr := range rowQuery(q).Parts[0].Preds {
		if _, ok := out[pr.Prop]; !ok && pr.Op == "=" && pr.Val != nil && pr.Val.Capture == "" && pr.Val.Raw == "" {
			out[pr.Prop] = ""
		}
	}
	return out
}

func showRows(rows []map[string]string) string {
	var parts []string
	for i, r := range rows {
		if i == 4 {
			parts = append(parts, fmt.Sprintf("… %d more", len(rows)-4))
			break
		}
		var kv []string
		for _, k := range sortedMapKeys(r) {
			kv = append(kv, k+"="+quoteVal(r[k]))
		}
		parts = append(parts, "{"+strings.Join(kv, " ")+"}")
	}
	return fmt.Sprintf("%d row(s): %s", len(rows), strings.Join(parts, " "))
}

func sortedMapKeys(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
