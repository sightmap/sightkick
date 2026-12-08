package signals

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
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
	// target to be actionable, a precondition, an observed event with no
	// `within:`. Default 5s.
	Wait time.Duration
	// Poll is how often the logs are read while waiting. Default 100ms.
	Poll time.Duration
	// OnAct, when set, is told about every caused event as it is performed:
	// how a check builds the record of what the drive did.
	OnAct func(*Event)
	Now   func() time.Time
	Sleep func(time.Duration)

	trace   *Trace
	t0      time.Time
	armed   []ScenStep
	netCur  int // a response must have an index at or past this
	conCur  int
	prev    time.Time            // when the previous element happened
	anchors map[string]time.Time // `as:` names
	depth   int
	binds   map[string]any // bound during the current step
	noted   map[string]bool
	// afterLoad is true from a navigation until the next state or observed
	// element holds: a page that is loading has no state yet, so the first
	// state after a load is waited for, not read once.
	afterLoad bool
	// sig is the signal whose pattern the current step belongs to.
	sig string
}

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
		r.Wait = 5 * time.Second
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
	r.armed, r.depth, r.noted, r.afterLoad = nil, 0, map[string]bool{}, false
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
	for _, st := range p.Hoisted {
		r.applyStep(st)
		t.Scenarios = append(t.Scenarios, describeStep(st))
	}
	if err := r.resetCursors(); err != nil {
		return finish(err)
	}
	if len(r.armed) > 0 && !p.LoadFirst {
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

// armNow reloads the current page with the hoisted scenarios armed: a
// scenario takes effect at the next load, and the procedure doesn't start with
// one.
func (r *Runner) armNow(p *Plan) error {
	ts := r.begin("arm", OpArm, "scenario "+strings.Join(r.trace.Scenarios, ", "), "")
	page, err := r.B.Page()
	if err != nil {
		return r.fin(ts, err)
	}
	target, err := r.applyArmed(page.URL)
	if err != nil {
		return r.fin(ts, err)
	}
	if err := r.load(target); err != nil {
		return r.fin(ts, err)
	}
	ts.Did = "reloaded " + target + " with the scenario armed"
	return r.fin(ts, nil)
}

func (r *Runner) applyStep(st ScenStep) {
	out := r.armed[:0:0]
	for _, a := range r.armed {
		if a.Name != st.Name {
			out = append(out, a)
		}
	}
	if !st.Clear {
		out = append(out, st)
	}
	r.armed = out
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
	case OpArm:
		ts := r.begin(s.Path, OpArm, "scenario: "+describeScenSteps(s.Arm), "")
		for _, st := range s.Arm {
			r.applyStep(st)
		}
		ts.Did = "armed; takes effect at the next load"
		return r.fin(ts, nil)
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
	if err == nil && (s.Op == OpState || s.Op == OpObserve) {
		r.afterLoad = false
	}
	if err == nil && s.Node.As != "" {
		r.anchors[s.Node.As] = r.prev
	}
	return r.fin(ts, err)
}

func describeScenSteps(steps []ScenStep) string {
	var parts []string
	for _, st := range steps {
		parts = append(parts, describeStep(st))
	}
	return strings.Join(parts, ", ")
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

// leave unifies what the part yielded with the caller's captures.
func (r *Runner) leave(s *Step) error {
	var pending []Bind
	for _, b := range s.Binds {
		if b.Val != nil && !r.isInput(s.Child, b.Key) {
			pending = append(pending, b)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	ts := r.begin(s.Path, OpLeave, "signal: "+s.CallName+" yields", "")
	for _, b := range pending {
		v, ok := r.yieldValue(s.Child, b.Key)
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
		if s.Op == OpAct || s.Op == OpArm || hasAct(s.Children) {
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
