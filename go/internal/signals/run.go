package signals

import (
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	sm "github.com/sightmap/sightmap/go/sightmap"
)

// Runner performs a Plan against a live session through a Backend.
//
// It is the CLI driver of the dok (§7): caused events go out as `sightmap
// browser` commands, states are checked with `expect` and read with `get`,
// and observed events are read from the session daemon's logs. It is not the
// IR and has no runtime on the page, so it can see responses, which the
// runtime can't.
type Runner struct {
	L    *Loaded
	B    Backend
	Base string // the app's origin, e.g. http://localhost:6841
	// Wait bounds what the driver waits for without being told how long: a
	// target to be actionable, an observed event or a state with no
	// `within:`. Default DefaultWait (5s).
	Wait time.Duration
	// Poll is how often the logs are read while waiting. Default 100ms.
	Poll time.Duration
	// OnAct, when set, is told about every caused event as it is performed:
	// how a check builds the record of what the drive did.
	OnAct func(*Event)
	// OnLanded, when set, is told the page's URL at the moment the navigation
	// log begins (a backend that keeps one): the page the record starts on,
	// read together with the log's start so no route change falls in between.
	OnLanded func(url string)
	// Viewport, when set, is the size the app is reset at (the environment's).
	Viewport *Size
	// Carry is the query the conditions in effect put on the page's URL (a
	// hook's `?fail=...`). A navigation or reload carries it, so a load doesn't
	// drop what the app was told. It is set per check, by the checker.
	Carry url.Values
	Now   func() time.Time
	Sleep func(time.Duration)

	trace   *Trace
	t0      time.Time
	netCur  int // a response must have an index at or past this
	conCur  int
	prev    time.Time            // when the previous element happened
	anchors map[string]time.Time // `as:` names
	depth   int
	binds   map[string]any // bound during the current step
	noted   map[string]bool
	// sig is the signal whose pattern the current step belongs to.
	sig string

	// navLog is the page's log of its own navigations while a record is being
	// kept (OnAct is set and the backend keeps one); acts when each caused event
	// began and when it was stamped, to put a navigation after the action that
	// made it.
	navLog NavigationLog
	acts   []actSpan
}

// actSpan is one caused event: when its command began, and the time it is
// recorded at.
type actSpan struct{ began, at time.Time }

// failure is what an element reports when it doesn't hold.
type failure struct {
	want string
	saw  string
	msg  string
}

func (e *failure) Error() string {
	if e.msg != "" {
		return e.msg
	}
	return "want " + e.want + "; saw " + e.saw
}

func failf(format string, a ...any) *failure { return &failure{msg: fmt.Sprintf(format, a...)} }

func (r *Runner) defaults() {
	if r.Wait == 0 {
		r.Wait = DefaultWait
	}
	if r.Poll == 0 {
		r.Poll = 100 * time.Millisecond
	}
	if r.Now == nil {
		r.Now = time.Now
	}
	if r.Sleep == nil {
		r.Sleep = time.Sleep
	}
}

// Run performs the plan. The trace always comes back; Trace.OK and
// Trace.Failure say how it went.
func (r *Runner) Run(p *Plan) *Trace {
	r.defaults()
	r.t0 = r.Now()
	r.sig = p.Signal
	r.depth, r.noted = 0, map[string]bool{}
	r.anchors = map[string]time.Time{}
	r.prev = r.t0
	t := &Trace{Signal: p.Signal, Env: p.Env, Policy: PolicyFirst, Base: r.Base, OK: true, Steps: []*TraceStep{}, Notes: append([]string(nil), p.Notes...)}
	r.trace = t
	finish := func(err error) *Trace {
		t.Ms = r.Now().Sub(r.t0).Milliseconds()
		if err != nil {
			t.OK = false
			t.Failure = r.failure(p, err)
		}
		return t
	}
	if err := r.resetCursors(); err != nil {
		return finish(err)
	}
	if h, ok := r.B.(Historian); ok && usesHistory(p.Root) {
		if err := h.WatchHistory(); err != nil {
			return finish(err)
		}
	}
	if err := r.startNavLog(); err != nil {
		return finish(err)
	}
	if len(r.Carry) > 0 && !p.LoadFirst {
		if err := r.armNow(p); err != nil {
			return finish(err)
		}
	}
	if err := r.execSteps(p.Root); err != nil {
		return finish(err)
	}
	t.Results = r.results(p)
	return finish(nil)
}

// startNavLog begins keeping the page's own navigations for the record: a
// redirect or a router's push is part of what the drive did and saw, and
// `{at: VIEW}` reads it. Only while a record is kept, by a backend that can.
// What the page did before the drive (the setup's loads) isn't the drive's;
// the page it was left on is told to OnLanded in the same call.
func (r *Runner) startNavLog() error {
	r.navLog, r.acts = nil, nil
	nl, ok := r.B.(NavigationLog)
	if !ok || r.OnAct == nil {
		return nil
	}
	if err := nl.WatchHistory(); errors.Is(err, ErrNoPersist) {
		// A sightmap without `browser inject --persist` can't watch the page:
		// the record holds the driver's own loads and acts, as before.
		r.note("the page's own navigations aren't recorded: " + err.Error())
		return nil
	} else if err != nil {
		return err
	}
	landed, err := nl.BeginNavigations()
	if err != nil {
		return err
	}
	if r.OnLanded != nil && landed != "" {
		r.OnLanded(landed)
	}
	r.navLog = nl
	return nil
}

// drainNavigations tells OnAct about the navigations the page made since the
// last read. They are read before the driver replaces the page (a document's
// log goes with it) and when the drive is over. A navigation the page made while
// an action's command was running is that action's effect and is recorded after
// it, though the page's clock and the driver's disagree by a command's latency.
func (r *Runner) drainNavigations() {
	if r.navLog == nil {
		return
	}
	navs, err := r.navLog.DrainNavigations()
	if err != nil {
		r.note("the page's navigations couldn't be read, so the record may miss some: " + err.Error())
		return
	}
	for _, nv := range navs {
		at := nv.At
		for _, a := range r.acts {
			if !a.began.After(at) && at.Before(a.at) {
				at = a.at
			}
		}
		ev := &Event{At: at, Kind: KNavigate, Nav: nv.Type, URL: nv.URL, Desc: "the page " + navVerb[nv.Type] + " " + requestURI(nv.URL)}
		if v := r.viewForURL(nv.URL); v != nil {
			ev.Target = viewTarget(v.Name)
		}
		r.OnAct(ev)
	}
}

var navVerb = map[string]string{NavPushed: "pushed", NavReplaced: "replaced its URL with", NavTraversed: "went back or forward to"}

// viewTarget is the Target of a navigate event: the view's name as a query.
func viewTarget(name string) *Query {
	return &Query{Raw: name, Kind: QView, Index: -1, Parts: []QPart{{Name: name}}}
}

// usesHistory says whether any step reads a history state, which the page can
// only answer if it was watching before the navigation.
func usesHistory(steps []*Step) bool {
	for _, s := range steps {
		if (s.Op == OpState && s.Node.State != nil && s.Node.State.Form == SHistory) || usesHistory(s.Children) {
			return true
		}
		for _, b := range s.Branches {
			if usesHistory(b.Steps) {
				return true
			}
		}
	}
	return false
}

// armNow reloads the current page with the conditions' query: the hook is read
// at load, and the procedure doesn't start with a navigation that would carry it.
func (r *Runner) armNow(p *Plan) error {
	ts := r.begin("arm", OpGroup, "carry the conditions' query "+r.Carry.Encode(), "")
	page, err := r.B.Page()
	if err != nil {
		return r.fin(ts, err)
	}
	target, err := r.carryQuery(page.URL)
	if err != nil {
		return r.fin(ts, err)
	}
	if err := r.load(target); err != nil {
		return r.fin(ts, err)
	}
	ts.Did = "reloaded " + target
	return r.fin(ts, nil)
}

// ---------------------------------------------------------------------------
// trace bookkeeping

func (r *Runner) begin(path string, op Op, element, branch string) *TraceStep {
	ts := &TraceStep{Path: path, Signal: r.sig, Depth: r.depth, Op: op, Element: element, AtMs: r.Now().Sub(r.t0).Milliseconds()}
	r.trace.Steps = append(r.trace.Steps, ts)
	r.binds = map[string]any{}
	r.B.Drain()
	return ts
}

// fin closes a step. A nil error is a pass.
func (r *Runner) fin(ts *TraceStep, err error) error {
	ts.Ms = r.Now().Sub(r.t0).Milliseconds() - ts.AtMs
	ts.Commands = r.B.Drain()
	if len(r.binds) > 0 {
		ts.Binds = r.binds
	}
	r.binds = map[string]any{}
	if err != nil {
		ts.OK = false
		ts.Error = err.Error()
		var se *stepError
		if errors.As(err, &se) {
			return err // an inner step (a gate) already says where it failed
		}
		return &stepError{step: ts, err: err}
	}
	ts.OK = true
	return nil
}

// stepError ties an error to the step that raised it.
type stepError struct {
	step *TraceStep
	err  error
}

func (e *stepError) Error() string { return e.err.Error() }
func (e *stepError) Unwrap() error { return e.err }

// note records something once.
func (r *Runner) note(s string) {
	if !r.noted[s] {
		r.noted[s] = true
		r.trace.Notes = append(r.trace.Notes, s)
	}
}

// failure builds the report for the step that failed: what was wanted, and
// what the page and the network showed.
func (r *Runner) failure(p *Plan, err error) *Failure {
	f := &Failure{Message: err.Error()}
	var se *stepError
	if errors.As(err, &se) {
		f.Path, f.Element = se.step.Path, se.step.Element
		err = se.err
	} else {
		se = nil
	}
	var fl *failure
	if errors.As(err, &fl) {
		f.Want, f.Saw, f.Message = fl.want, fl.saw, fl.Error()
	}
	f.Signal = p.Signal
	if se != nil && se.step.Signal != "" {
		f.Signal = se.step.Signal
	}
	if sg := r.L.r.sigs[f.Signal]; sg != nil {
		f.Description = sg.Description
	}
	if f.Saw != "" || f.Want != "" {
		if ctx := r.context(); ctx != "" {
			f.Saw += "\n" + ctx
		}
	}
	return f
}

// context says what the network and the console did since the step before.
func (r *Runner) context() string {
	var lines []string
	if es, err := r.B.Network(); err == nil {
		var n int
		for _, e := range es {
			if e.Index < r.netCur {
				continue
			}
			n++
			if n > 8 {
				break
			}
			lines = append(lines, "network: "+r.fmtEntry(e))
		}
		if n == 0 {
			lines = append(lines, "network: no request since the step before")
		}
	}
	if cs, err := r.B.Console(); err == nil {
		for _, c := range cs {
			if c.Index >= r.conCur && (c.Level == "error" || c.Level == "exception" || c.Level == "warn") {
				txt, _, _ := strings.Cut(c.Text, "\n")
				lines = append(lines, fmt.Sprintf("console %s: %s", c.Level, txt))
			}
		}
	}
	return strings.Join(lines, "\n")
}

func (r *Runner) fmtEntry(e NetEntry) string {
	s := fmt.Sprintf("%s %s → %d", e.Method, strings.TrimPrefix(e.URL, r.Base), e.Status)
	if len(e.Matches) > 0 {
		s += " [" + strings.Join(e.Matches, ", ") + "]"
	}
	var ps []string
	for _, p := range e.Props {
		ps = append(ps, p.Name+"="+p.Value)
	}
	if len(ps) > 0 {
		s += " {" + strings.Join(ps, ", ") + "}"
	}
	return s
}

// ---------------------------------------------------------------------------
// walking the steps

func (r *Runner) execSteps(steps []*Step) error {
	for _, s := range steps {
		if err := r.exec(s); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) exec(s *Step) error {
	r.sig = s.Sig
	switch s.Op {
	case OpEnter:
		ts := r.begin(s.Path, OpEnter, "signal: "+s.CallName, "")
		r.enter(s)
		ts.OK = true
		r.depth++
		err := r.execSteps(s.Children)
		r.depth--
		return err
	case OpLeave:
		return r.leave(s)
	case OpGroup:
		return r.group(s)
	case OpRace:
		return r.race(s)
	case OpCollect:
		r.collect(s)
		return nil
	}
	ts := r.begin(s.Path, s.Op, r.desc(s.Node, s.Frame), "")
	var err error
	switch s.Op {
	case OpAct:
		err = r.act(s, ts)
	case OpObserve:
		err = r.observe(s, ts)
	case OpState:
		err = r.state(s, ts)
	}
	if err == nil && s.Node.As != "" {
		r.anchors[s.Node.As] = r.prev
	}
	return r.fin(ts, err)
}

// desc renders an element with the captures that have values substituted.
func (r *Runner) desc(n *Node, f *Frame) string {
	if n == nil {
		return ""
	}
	d := n.Describe()
	if n.Kind == KState && n.State != nil && n.State.Negate {
		d = "state: no " + n.State.Describe()
	}
	return captureRe.ReplaceAllStringFunc(d, func(m string) string {
		if v, ok := f.lookup(m[1:]); ok && !v.List {
			return strconv_quote(v.S)
		}
		return m
	})
}

func strconv_quote(s string) string { return quoteVal(s) }

// enter hands a part the values its caller has for the part's parameters.
func (r *Runner) enter(s *Step) {
	for _, b := range s.Binds {
		if b.Val == nil || b.Val.Capture == "" {
			continue
		}
		if !r.isInput(s.Child, b.Key) {
			continue
		}
		if v, ok := s.Frame.lookup(b.Val.Capture); ok {
			if v.List {
				s.Child.Params[b.Key] = v.L
			} else {
				s.Child.Params[b.Key] = v.S
			}
		}
	}
}

func (r *Runner) isInput(child *Frame, key string) bool {
	kind, of, ok := r.L.r.lookupAny(child.info, key)
	return ok && (kind == CParam || kind == CBranch || kind == CRead || kind == CList && (of == CParam || of == CRead))
}

// leave unifies what the part yielded with the caller's captures. What a part
// yields is what it bound (a result), what its `yields:` names, and a read the
// caller asked for with a capture nothing has bound yet: `with: {until: $until}`
// (or `yields: {until: $until}`) on a call, where `until` is read off the page
// inside, is how the caller learns it. The capture is then bound, and every
// later step compares with it.
func (r *Runner) leave(s *Step) error {
	var pending []Bind
	for _, b := range s.Binds {
		if b.Val != nil && r.returned(s, b) {
			pending = append(pending, b)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	ts := r.begin(s.Path, OpLeave, "signal: "+s.CallName+" yields", "")
	for _, b := range pending {
		v, ok := r.callValue(s.Child, b.Key)
		if !ok {
			return r.fin(ts, failf("%s yielded no %q to bind", s.CallName, b.Key))
		}
		if b.Val.Capture != "" {
			if err := r.bindVal(s.Frame, b.Val.Capture, v); err != nil {
				return r.fin(ts, err)
			}
			continue
		}
		if v.List || v.S != b.Val.Raw {
			return r.fin(ts, &failure{want: fmt.Sprintf("%s yield %s = %s", s.CallName, b.Key, quoteVal(b.Val.Raw)), saw: fmt.Sprintf("%v", v.Any())})
		}
	}
	return r.fin(ts, nil)
}

// returned says whether a call's bind carries a value back from the part: a
// result, a capture of the signal's own `yields:`, or a read the caller has no
// value for (a parameter it has none for is an error elsewhere, not a yield).
func (r *Runner) returned(s *Step, b Bind) bool {
	if !r.isInput(s.Child, b.Key) || r.yielded(s.Child, b.Key) && !r.shadowed(s.Child, b.Key) {
		return true
	}
	kind, of, _ := r.L.r.lookupAny(s.Child.info, b.Key)
	read := kind == CRead || kind == CList && of == CRead
	if !read || b.Val == nil || b.Val.Capture == "" {
		return false
	}
	_, bound := s.Frame.lookup(b.Val.Capture)
	return !bound
}

// yielded says whether the signal the frame is of names key in its `yields:`.
func (r *Runner) yielded(f *Frame, key string) bool {
	if sg := r.L.r.sigs[f.Sig]; sg != nil && sg.YieldsSet {
		for _, y := range sg.Yields {
			if y.Name == key {
				return true
			}
		}
	}
	return false
}

// shadowed says whether key is both a capture of the part and a name its
// `yields:` gives to a different capture (`yields: {n: $m}` where the part also
// reads `$n`). A caller's `n` then means the capture, as every lookup of the
// part's names does (lookupAny): a `with: {n: 3}` pins `$n`, and what comes back
// under `n` is `$n`, not the alias.
func (r *Runner) shadowed(f *Frame, key string) bool {
	if _, ok := f.info.byName[key]; !ok {
		return false
	}
	if sg := r.L.r.sigs[f.Sig]; sg != nil && sg.YieldsSet {
		for _, y := range sg.Yields {
			if y.Name == key && (y.Branch || y.Single != "" && y.Single != key) {
				return true
			}
		}
	}
	return false
}

// callValue is what a part gives back to a call's `key`: the capture it is
// when the part has one of that name (the same resolution as the pin on the
// way in), else the yield or result of that name.
func (r *Runner) callValue(f *Frame, key string) (Value, bool) {
	if r.shadowed(f, key) {
		return f.lookup(key)
	}
	return r.yieldValue(f, key)
}

// yieldValue reads a signal's yield from the frame it ran in.
func (r *Runner) yieldValue(f *Frame, name string) (Value, bool) {
	sg := r.L.r.sigs[f.Sig]
	if sg != nil && sg.YieldsSet {
		for _, y := range sg.Yields {
			if y.Name != name {
				continue
			}
			switch {
			case y.Branch:
				return str(f.Branch), f.Branch != ""
			case y.Single != "":
				return f.lookup(y.Single)
			}
			return Value{}, false
		}
	}
	return f.lookup(name)
}

// bindVal binds a capture, or checks it equals what it was bound to.
func (r *Runner) bindVal(f *Frame, name string, v Value) error {
	if cur, ok := f.lookup(name); ok {
		if cur.List != v.List || cur.S != v.S || strings.Join(cur.L, "\x00") != strings.Join(v.L, "\x00") {
			return &failure{want: fmt.Sprintf("$%s = %v (as bound before)", name, cur.Any()), saw: fmt.Sprintf("%v", v.Any())}
		}
		return nil
	}
	f.bind(name, v)
	r.binds[name] = v.Any()
	return nil
}

// collect turns what each iteration of a rep bound into lists.
func (r *Runner) collect(s *Step) {
	var names []string
	seen := map[string]bool{}
	for _, it := range s.Iters {
		for n := range it.Vars {
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	sort.Strings(names)
	for _, n := range names {
		var xs []string
		for _, it := range s.Iters {
			if v, ok := it.Vars[n]; ok && !v.List {
				xs = append(xs, v.S)
			}
		}
		s.Frame.bind(n, list(xs))
	}
}

// results are the yields the app decided: the captures the run bound that
// the signal yields.
func (r *Runner) results(p *Plan) map[string]any {
	out := map[string]any{}
	sg := r.L.r.sigs[p.Signal]
	if sg != nil && sg.YieldsSet {
		for _, y := range sg.Yields {
			if v, ok := r.yieldValue(p.Frame, y.Name); ok && y.Single != "" || ok && y.Branch {
				out[y.Name] = v.Any()
				continue
			}
			if len(y.Caps) > 0 {
				m := map[string]any{}
				for _, c := range y.Caps {
					if v, ok := p.Frame.lookup(c); ok {
						m[c] = v.Any()
					}
				}
				if len(m) > 0 {
					out[y.Name] = m
				}
			}
		}
		return out
	}
	if p.info == nil {
		return out
	}
	for _, y := range p.info.yields {
		if y.Kind == CParam || y.Kind == CList && y.Of == CParam {
			continue
		}
		if v, ok := p.Frame.lookup(y.Name); ok {
			out[y.Name] = v.Any()
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// groups and races

// units splits a flat list of steps into the pieces `each:` may reorder: a
// single step, or a part from enter to its leave.
func units(steps []*Step) [][]*Step {
	var out [][]*Step
	var cur []*Step
	depth := 0
	for _, s := range steps {
		cur = append(cur, s)
		switch s.Op {
		case OpEnter:
			depth++
		case OpLeave:
			depth--
		}
		if depth == 0 {
			out = append(out, cur)
			cur = nil
		}
	}
	if cur != nil {
		out = append(out, cur)
	}
	return out
}

func hasAct(steps []*Step) bool {
	for _, s := range steps {
		if s.Op == OpAct || hasAct(s.Children) {
			return true
		}
		for _, b := range s.Branches {
			if hasAct(b.Steps) {
				return true
			}
		}
	}
	return false
}

// group runs a composite that has a span: `each:`, and anything carrying
// `without:` or a total timing.
func (r *Runner) group(s *Step) error {
	n := s.Node
	elem := string(n.Kind)
	if s.Unordered {
		elem += " (any order)"
	}
	ts := r.begin(s.Path, OpGroup, elem, "")
	startNet, startCon, started := r.netCur, r.conCur, r.Now()
	ts.OK = true
	r.depth++
	var err error
	if s.Unordered {
		// The observed children may happen in any order: each is looked for
		// from where the group began. The driver's own children run in written
		// order (policy first).
		maxNet, maxCon := startNet, startCon
		for _, u := range units(s.Children) {
			r.netCur, r.conCur = startNet, startCon
			if err = r.execSteps(u); err != nil {
				break
			}
			maxNet, maxCon = max(maxNet, r.netCur), max(maxCon, r.conCur)
		}
		if err == nil {
			r.netCur, r.conCur = maxNet, maxCon
		}
	} else {
		err = r.execSteps(s.Children)
	}
	r.depth--
	if err != nil {
		return err
	}
	for _, w := range s.Without {
		if werr := r.without(s, w, startNet, startCon); werr != nil {
			ts2 := r.begin(s.Path+"/without", OpState, "without: "+w.Describe(), "")
			return r.fin(ts2, werr)
		}
	}
	// A total span is measured on the clock. A span that holds a caused event
	// includes the driver's own commands, so it can't be held to the app's
	// time: it is noted, not enforced.
	if n.Within != nil && n.Kind.isComposite() {
		if hasAct(s.Children) {
			r.note(fmt.Sprintf("%s: `within: %s` over a span with caused events isn't enforced by the CLI driver (each command costs more)", s.Path, n.Within.Raw))
		} else if el := r.Now().Sub(started); el > n.Within.Dur {
			ts2 := r.begin(s.Path+"/within", OpState, "within: "+n.Within.Raw, "")
			return r.fin(ts2, &failure{want: "the span within " + n.Within.Raw, saw: fmt.Sprintf("it took %dms", el.Milliseconds())})
		}
	}
	return nil
}

// without asserts a pattern did not happen over the span of a group.
// Observed events are looked up in the logs from where the group began. A
// state edge (`appear:`) can't be seen between reads, so it is checked at the
// end: the query must not match then.
func (r *Runner) without(g *Step, w *Node, net, con int) error {
	f := g.Frame
	var bad error
	walkNodes(w, func(x *Node, _ bool) {
		if bad != nil {
			return
		}
		switch x.Kind {
		case KRequest, KResponse:
			es, err := r.B.Network()
			if err != nil {
				bad = err
				return
			}
			for _, e := range es {
				if e.Index < net || x.Kind == KResponse && e.Status == 0 || !nameMatches(x.Query, e.Matches) {
					continue
				}
				if _, ok, _ := recordMatch(x.Query, netFields(r.L.Corpus, e), f); ok {
					bad = &failure{want: "no " + r.desc(x, f) + " during the span", saw: r.fmtEntry(e)}
					return
				}
			}
		case KMessage:
			cs, err := r.B.Console()
			if err != nil {
				bad = err
				return
			}
			for _, c := range cs {
				if c.Index < con || !nameMatches(x.Query, c.Matches) {
					continue
				}
				if _, ok, _ := recordMatch(x.Query, consoleFields(c), f); ok {
					bad = &failure{want: "no " + r.desc(x, f) + " during the span", saw: fmt.Sprintf("console %s: %s", c.Level, c.Text)}
					return
				}
			}
		case KAppear:
			q, _, empties, err := buildQueryNoReads(x.Query, f)
			if err != nil {
				bad = err
				return
			}
			if len(empties) > 0 {
				bad = fmt.Errorf("without: appear: can't test an empty value")
				return
			}
			res, err := r.B.Expect(q, ExpectOpts{Gone: true, Timeout: minWait})
			if err != nil {
				bad = err
			} else if !res.OK {
				bad = &failure{want: "no " + r.desc(x, f) + " during the span", saw: res.Msg}
			}
			r.note("`without: appear:` is sampled at the end of the span: the CLI sees levels, not edges")
		}
	})
	return bad
}

func nameMatches(q *Query, matches []string) bool {
	if q == nil {
		return false
	}
	if q.Wild {
		return true // `*` alone has no parts: it still names every request or message
	}
	if len(q.Parts) == 0 {
		return false
	}
	return contains(matches, q.Parts[0].Name)
}

// race waits for whichever branch of a `one:` over observed elements shows
// first, then runs that branch, binding `branch`. The arms are polled in
// written order, so when two show at once the earlier one wins. The wait is
// the longest `within:` among the arms' first elements, at least the driver's
// default.
func (r *Runner) race(s *Step) error {
	ts := r.begin(s.Path, OpRace, "one: "+branchNames(s.Branches), "")
	wait := r.Wait
	for _, b := range s.Branches {
		if len(b.Steps) > 0 && b.Steps[0].Node != nil && b.Steps[0].Node.Within != nil {
			wait = max(wait, b.Steps[0].Node.Within.Dur)
		}
	}
	deadline := r.Now().Add(wait)
	chosen := -1
	for chosen < 0 {
		for i, b := range s.Branches {
			if len(b.Steps) == 0 {
				continue
			}
			ok, err := r.ready(b.Steps[0])
			if err != nil {
				return r.fin(ts, err)
			}
			if ok {
				chosen = i
				break
			}
		}
		if chosen >= 0 {
			break
		}
		if r.Now().After(deadline) {
			var want []string
			for _, b := range s.Branches {
				if len(b.Steps) > 0 {
					want = append(want, b.Name+": "+r.desc(b.Steps[0].Node, b.Steps[0].Frame))
				}
			}
			return r.fin(ts, &failure{want: "one of " + strings.Join(want, " | "), saw: "none of the arms showed within " + wait.String()})
		}
		r.Sleep(r.Poll)
	}
	b := s.Branches[chosen]
	key := "branch"
	if s.Frame.info != nil {
		for _, y := range s.Frame.info.yields {
			if y.Kind == CBranch {
				key = y.Name
			}
		}
	}
	s.Frame.Branch = b.Name
	ts.Branch = b.Name
	ts.Did = "arm " + b.Name + " showed first"
	r.binds[key] = b.Name
	s.Frame.bind(key, str(b.Name))
	r.fin(ts, nil)
	r.depth++
	err := r.execSteps(b.Steps)
	r.depth--
	return err
}

func branchNames(bs []Branch) string {
	var ns []string
	for _, b := range bs {
		ns = append(ns, b.Name)
	}
	return strings.Join(ns, " | ")
}

// ready says whether an observed element would hold right now, without
// waiting and without binding anything.
func (r *Runner) ready(s *Step) (bool, error) {
	n := s.Node
	switch {
	case s.Op == OpObserve && (n.Kind == KResponse || n.Kind == KRequest || n.Kind == KMessage):
		h, err := r.findLog(s)
		return h != nil, err
	case s.Op == OpState && n.State != nil && n.State.Form == SQuery, s.Op == OpObserve && (n.Kind == KAppear || n.Kind == KVanish):
		q, negate := n.Query, false
		if n.State != nil {
			q, negate = n.State.Query, n.State.Negate
		}
		if n.Kind == KVanish {
			negate = true
		}
		qs, _, empties, err := buildQuery(q, s.Frame, true)
		if err != nil {
			return false, err
		}
		res, err := r.B.Expect(qs, ExpectOpts{Props: absentProps(empties), Gone: negate, Timeout: minWait})
		return res.OK, err
	}
	return false, fmt.Errorf("%s: a `one:` over observed branches can only race responses, requests, messages and component states", s.Path)
}

func (r *Runner) viewForURL(u string) *sm.ViewDef {
	if r.L.Corpus == nil {
		return nil
	}
	return r.L.Corpus.ViewForURL(u)
}

// landedEvent is the page a record begins on, as a navigate event nobody made
// (NavLanded), at the record's start.
func landedEvent(l *Loaded, at time.Time, rawURL string) *Event {
	ev := &Event{At: at, Kind: KNavigate, Nav: NavLanded, URL: rawURL, Desc: "the page began at " + requestURI(rawURL)}
	if l.Corpus != nil {
		if v := l.Corpus.ViewForURL(rawURL); v != nil {
			ev.Target = viewTarget(v.Name)
		}
	}
	return ev
}
