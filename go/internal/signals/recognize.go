package signals

import (
	"fmt"
	"net/url"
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
	// key: the key, and the focused component when one was named.
	Key string
	In  *Query
	// input: the value filled.
	Value string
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
}

// watchKey says how a state is sampled. A state is judged on rows of the last
// component of its query: the sample reads the query with that component's
// predicates removed (their properties are read, and the matcher applies the
// predicates and binds captures). Predicates on the components above stay in
// the query, so they must be literal: a capture on an ancestor
// (`TodoItem[id=$id] TodoCheckbox`) can't be read before it is bound, which
// leaves that state unobservable.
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
		for _, pr := range part.Preds {
			if pr.Val != nil && (pr.Val.Capture != "" || len(pr.Val.Interp) > 0) {
				return "", nil, false
			}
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

func stateWatch(s *State) (Watch, bool) {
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
			if x.Kind != KState {
				return
			}
			w, ok := stateWatch(x.State)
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
func (l *Loaded) unsupported(n *Node) string {
	switch n.Kind {
	case KRep:
		return "`rep:` isn't recognized yet"
	case KSubmit, KEnd:
		return fmt.Sprintf("`%s:` isn't recorded by the CLI driver", n.Kind)
	case KAppear, KVanish:
		return fmt.Sprintf("`%s:` is a state edge, and the trace has samples, not edges", n.Kind)
	case KState:
		if n.State == nil {
			return "a state with no form"
		}
		switch n.State.Form {
		case SStorage, SHistory:
			return fmt.Sprintf("%s isn't sampled from the page yet", n.State.Describe())
		case SAt:
			// Read from the record's navigations (state() below), not sampled.
			return ""
		}
		if _, ok := stateWatch(n.State); !ok {
			return fmt.Sprintf("state %s can't be sampled: it needs a capture or an index on a component above the last, which can't be read before it is bound", n.State.Describe())
		}
		if n.Hold != nil {
			return "`hold:` needs the state observed continuously; the trace has samples"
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
	if n.Kind.isComposite() && (n.Within != nil || n.After != nil) {
		return "a total `within:` or `after:` over a composite isn't recognized yet"
	}
	if n.Hold != nil && n.Kind != KState {
		return "`hold:` on something that isn't a state"
	}
	for _, w := range n.Without {
		why := ""
		walkNodes(w, func(x *Node, _ bool) {
			if why == "" && x.Kind == KState {
				why = "a state inside `without:` isn't recognized yet"
			}
		})
		if why != "" {
			return why
		}
	}
	return ""
}

// yieldCapture names the capture of a signal that `with: {key: ...}` binds:
// the capture of that name, or the one a plain yield (`name: $cap`) reads.
func yieldCapture(sg *Signal, in *info, key string) (string, bool) {
	if sg.YieldsSet {
		for _, y := range sg.Yields {
			if y.Name == key && y.Single != "" {
				return y.Single, true
			}
		}
		// A parameter or read pins what the drive did (`with: {text: milk}`): the
		// recognizer matches the occurrence that did exactly that.
		if c, ok := in.byName[key]; ok && (c.Kind == CParam || c.Kind == CRead) {
			return key, true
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
	var out []string
	seen := map[string]bool{}
	var visit func(n *Node, where string)
	visit = func(n *Node, where string) {
		walkNodes(n, func(x *Node, _ bool) {
			if why := l.unsupported(x); why != "" {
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
	m := &matcher{l: l, rec: rec, hi: len(rec.Events), start: -1}
	out := &Recognition{}
	if why := l.CanJudge(root); len(why) > 0 {
		out.Unjudged = why
		return out
	}
	m.settled = !l.hasEvents(root, map[string]bool{})
	newCtx := func() *mctx {
		f := newFrame("", nil)
		for k, v := range scope {
			f.Vars[k] = v
		}
		return &mctx{f: f}
	}
	done := func(first int, startAt time.Time) kont {
		return func(c *mctx, p pos) bool {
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
		for s := range rec.Events {
			m.start = s
			m.node(root, newCtx(), pos{idx: s, t: rec.Events[s].At}, done(s, rec.Events[s].At))
		}
	} else {
		m.node(root, newCtx(), pos{idx: len(rec.Events), t: rec.End, started: true}, done(-1, rec.End))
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
}

type mctx struct {
	f    *Frame
	anch map[string]time.Time
}

func (c *mctx) bind(name string, v Value) *mctx {
	nf := *c.f
	nf.Vars = make(map[string]Value, len(c.f.Vars)+1)
	for k, x := range c.f.Vars {
		nf.Vars[k] = x
	}
	nf.Vars[name] = v
	return &mctx{f: &nf, anch: c.anch}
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
	return &mctx{f: c.f, anch: na}
}

type kont func(c *mctx, p pos) bool

func (m *matcher) note(list *[]string, s string) { *list = appendUnique(*list, s) }

// node matches one element, with the modifiers every element may carry: a
// `without:` over its span, a `where:` on a composite, an `as:` anchor.
func (m *matcher) node(n *Node, c *mctx, p pos, k kont) bool {
	if why := m.l.unsupported(n); why != "" {
		m.note(&m.unsup, why)
		return false
	}
	p0 := p
	return m.inner(n, c, p, func(c2 *mctx, p2 pos) bool {
		if n.Where != nil && (n.Kind.isComposite() || n.Kind == KSignal) {
			ok, err := EvalExpr(n.Where, EvalEnv{Cap: c2.f.lookup})
			if err != nil || !ok {
				return m.fail(p2, "`where: %s` is false", n.Where.Raw)
			}
		}
		for _, w := range n.Without {
			if ev := m.inSpan(w, c2, p0.idx, p2.idx); ev != nil {
				return m.fail(p2, "without %s: %s happened", w.Describe(), ev.Desc)
			}
		}
		if n.As != "" {
			c2 = c2.anchor(n.As, p2.t)
		}
		return k(c2, p2)
	})
}

// inSpan returns an event of the span [lo, hi) that matches a `without:`
// pattern, or nil.
func (m *matcher) inSpan(w *Node, c *mctx, lo, hi int) *Event {
	sub := *m
	sub.hi = hi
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
				cc = &mctx{f: &nf, anch: c.anch}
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
	return m.node(ns[0], c, p, func(c2 *mctx, p2 pos) bool {
		if strict && len(ns) > 1 {
			p2.strict = true
		}
		return m.seq(ns[1:], c2, p2, k, strict)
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
		v, err := substVal(b.Val, c.f)
		if err != nil {
			m.note(&m.unsup, fmt.Sprintf("`with: %s`: %v", b.Key, err))
			return false
		}
		child.Vars[cp] = str(v)
	}
	m.depth++
	defer func() { m.depth-- }()
	return m.node(sg.Match, &mctx{f: child, anch: c.anch}, p, func(c2 *mctx, p2 pos) bool {
		nc := c
		for _, b := range n.With {
			if b.Val == nil || b.Val.Structured || b.Val.Capture == "" {
				continue
			}
			cp, _ := yieldCapture(sg, in, b.Key)
			v, ok := c2.f.lookup(cp)
			if !ok {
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
		hi = min(hi, lo+1)
	}
	var seen []string
	for i := lo; i < hi; i++ {
		ev := m.rec.Events[i]
		binds, ok := m.evMatch(n, ev, c)
		if !ok {
			if len(seen) < 3 && ev.Kind == n.Kind {
				seen = append(seen, ev.Desc)
			}
			continue
		}
		if n.Within != nil && ev.At.Sub(m.base(n.Within, c, p)) > n.Within.Dur {
			m.fail(p, "%s came after %s, not within %s", ev.Desc, ev.At.Sub(m.base(n.Within, c, p)).Round(time.Millisecond), n.Within.Raw)
			break // later events are later still
		}
		if n.After != nil && ev.At.Sub(m.base(n.After, c, p)) < n.After.Dur {
			m.fail(p, "%s came sooner than %s", ev.Desc, n.After.Raw)
			continue
		}
		c2 := c.bindAll(binds)
		if n.Where != nil {
			ok, err := EvalExpr(n.Where, EvalEnv{Cap: c2.f.lookup, Field: func(f string) (string, bool) { v, ok := ev.Fields[f]; return v, ok }})
			if err != nil || !ok {
				m.fail(p, "%s: `where: %s` is false", ev.Desc, n.Where.Raw)
				continue
			}
		}
		if k(c2, pos{idx: i + 1, t: ev.At, started: true, n: p.n + 1}) {
			return true
		}
	}
	if len(seen) > 0 {
		return m.fail(p, "no %s matched; the %ss it saw: %s", n.Describe(), n.Kind, strings.Join(seen, "; "))
	}
	return m.fail(p, "no event matched %s", n.Describe())
}

// evMatch says whether an event is what the element describes, and what it
// binds.
func (m *matcher) evMatch(n *Node, ev *Event, c *mctx) (map[string]string, bool) {
	if ev.Kind != n.Kind {
		return nil, false
	}
	switch n.Kind {
	case KResponse, KRequest, KMessage:
		if !nameMatches(n.Query, ev.Names) {
			return nil, false
		}
		binds, ok, err := recordMatch(n.Query, ev.Fields, c.f)
		return binds, ok && err == nil
	case KClick:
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
			if have == nil || pr.Op != "=" {
				return nil, false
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

// atView judges `at: VIEW`: the page is at the view the latest navigation at or
// before the point names. A record with no navigation says nothing about it.
func (m *matcher) atView(n *Node, c *mctx, p pos, k kont) bool {
	st := n.State
	var last *Event
	for _, e := range m.rec.Events {
		if e.Kind == KNavigate && !e.At.After(p.t) && e.Target != nil {
			last = e
		}
	}
	if last == nil || len(last.Target.Parts) == 0 {
		m.note(&m.unseen, fmt.Sprintf("%s: the record has no navigation before this point to say where the page was", st.Describe()))
		return m.fail(p, "%s: no navigation to judge it by", st.Describe())
	}
	at := last.Target.Parts[0].Name == st.Query.Parts[0].Name
	if at == st.Negate {
		return m.fail(p, "%s: the page was at %s", st.Describe(), last.Target.Parts[0].Name)
	}
	p2 := p
	p2.n++
	return k(c, p2)
}

func (m *matcher) state(n *Node, c *mctx, p pos, k kont) bool {
	st := n.State
	if st.Form == SAt {
		return m.atView(n, c, p, k)
	}
	w, _ := stateWatch(st)
	var samples []*Obs
	when := "after the previous element"
	switch {
	case m.settled:
		// The settled page: the last sample of the query.
		when = "on the settled page"
		for _, o := range m.rec.Obs {
			if o.Key == w.Key {
				samples = []*Obs{o}
			}
		}
	case !p.started:
		// A leading state is the precondition of the match: what the page
		// showed when the first event happened, that is, at the last sample
		// taken at or before it.
		when = "before the first event"
		for _, o := range m.rec.Obs {
			if o.Key == w.Key && !o.At.After(p.t) {
				samples = []*Obs{o}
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
		to := from.Add(dur)
		for _, o := range m.rec.Obs {
			if o.Key == w.Key && !o.At.Before(p.t) && !o.At.Before(from) && !o.At.After(to) {
				samples = append(samples, o)
			}
		}
	}
	if len(samples) == 0 {
		m.note(&m.unseen, fmt.Sprintf("%s was never sampled %s", st.Describe(), when))
		return m.fail(p, "%s: no sample of the page %s", st.Describe(), "to judge it by")
	}
	var last string
	for _, o := range samples {
		c2, why, ok := m.judgeRows(n, o, c)
		if !ok {
			last = why
			continue
		}
		t := p.t
		if o.At.After(t) {
			t = o.At
		}
		p2 := p
		p2.t, p2.n = t, p.n+1
		if k(c2, p2) {
			return true
		}
	}
	if last == "" {
		last = "the rest of the pattern failed"
	}
	return m.fail(p, "state %s: %s", st.Describe(), last)
}

// judgeRows says whether a sample satisfies a state, with what it binds.
func (m *matcher) judgeRows(n *Node, o *Obs, c *mctx) (*mctx, string, bool) {
	st := n.State
	if st.Form == SList {
		vals := make([]string, 0, len(o.Rows))
		for _, row := range o.Rows {
			vals = append(vals, row[st.Field])
		}
		if cur, ok := c.f.lookup(st.As); ok {
			if !cur.List || strings.Join(cur.L, "\x00") != strings.Join(vals, "\x00") {
				return nil, fmt.Sprintf("$%s = %v but the page showed %v", st.As, cur.Any(), vals), false
			}
		} else {
			c = c.bind(st.As, list(vals))
		}
		if n.Where != nil {
			ok, err := EvalExpr(n.Where, EvalEnv{Cap: c.f.lookup})
			if err != nil || !ok {
				return nil, fmt.Sprintf("`where: %s` is false for $%s = %v", n.Where.Raw, st.As, vals), false
			}
		}
		return c, "", true
	}
	var firstBinds map[string]string
	matched := false
	for _, row := range o.Rows {
		binds, ok, err := recordMatch(&Query{Parts: st.Query.Parts[len(st.Query.Parts)-1:]}, rowFields(st.Query, row), c.f)
		if err == nil && ok {
			matched = true
			firstBinds = binds
			break
		}
	}
	if st.Negate {
		if matched {
			return nil, fmt.Sprintf("still showing a match: %s", showRows(o.Rows)), false
		}
		return c, "", true
	}
	if !matched {
		if len(o.Rows) == 0 {
			return nil, "no such component on the page", false
		}
		return nil, "the page showed " + showRows(o.Rows), false
	}
	c = c.bindAll(firstBinds)
	if n.Where != nil {
		ok, err := EvalExpr(n.Where, EvalEnv{Cap: c.f.lookup})
		if err != nil || !ok {
			return nil, fmt.Sprintf("`where: %s` is false", n.Where.Raw), false
		}
	}
	return c, "", true
}

// rowFields is a sampled row as the fields recordMatch compares. sightmap
// omits an empty property, so a predicate on an empty value matches a row that
// lacks the property: the row gets that property as "" when the query asks for
// it.
func rowFields(q *Query, row map[string]string) map[string]string {
	out := make(map[string]string, len(row))
	for k, v := range row {
		out[k] = v
	}
	for _, pr := range q.Parts[len(q.Parts)-1].Preds {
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
