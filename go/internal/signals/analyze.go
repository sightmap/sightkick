package signals

import (
	"fmt"
	"sort"
	"strings"
)

// ResolvedYield is one output of a signal with its classification.
type ResolvedYield struct {
	Name string
	Kind CaptureKind
	Of   CaptureKind // what a list holds
	// Explicit is false for the default (every top-level capture).
	Explicit bool
}

// info is what the analysis learns about one signal.
type info struct {
	sig    *Signal
	caps   []*Capture
	byName map[string]*Capture
	yields []ResolvedYield
	// causes: the pattern contains an event the driver performs. ends is what
	// the procedure has done when it has run through the pattern, which a caller
	// carries on from.
	causes bool
	ends   cause
	// endFrom is what the procedure has done when it has run through the
	// pattern, for each state a caller can be in when it makes the call (indexed
	// by cause): the planner reads the callee in the caller's context, so a
	// navigate inside it is the driver's load or only observed by what came
	// before it. ends is endFrom[causeNone].
	endFrom [3]cause
	// arms are the `as:` names of a `one:`'s branches, in order.
	arms []string
	refs []string
}

// analyzer classifies captures for every signal, in dependency order.
type analyzer struct {
	sigs  map[string]*Signal
	s     *sink
	infos map[string]*info
	state map[string]int // 1 visiting, 2 done
	stack []string
	cyc   map[string]bool
}

func analyzeAll(d *Doc, sigs map[string]*Signal, s *sink) (map[string]*info, *analyzer) {
	a := &analyzer{sigs: sigs, s: s, infos: map[string]*info{}, state: map[string]int{}, cyc: map[string]bool{}}
	for _, sg := range d.Signals {
		if sigs[sg.Name] == sg {
			a.analyze(sg.Name)
		}
	}
	return a.infos, a
}

// analyze returns the info for a signal, analysing it first if needed. It
// returns nil for an unknown signal and for one caught in a cycle.
func (a *analyzer) analyze(name string) *info {
	sg := a.sigs[name]
	if sg == nil {
		return nil
	}
	switch a.state[name] {
	case 2:
		return a.infos[name]
	case 1:
		return nil
	}
	a.state[name] = 1
	a.stack = append(a.stack, name)
	in := &info{sig: sg, byName: map[string]*Capture{}}
	w := &walker{a: a, in: in}
	if sg.Match != nil {
		w.walk(sg.Match, &wstate{bound: map[string]*Capture{}}, false)
	}
	w.finish()
	a.stack = a.stack[:len(a.stack)-1]
	a.state[name] = 2
	a.infos[name] = in
	sg.Captures = in.caps
	sg.Refs = in.refs
	return in
}

// cycle records a reference cycle once, however many of its members close it.
func (a *analyzer) cycle(ref *Node, target string) {
	i := len(a.stack) - 1
	for i > 0 && a.stack[i] != target {
		i--
	}
	path := append([]string(nil), a.stack[i:]...)
	key := append([]string(nil), path...)
	sort.Strings(key)
	k := strings.Join(key, ",")
	for _, n := range path {
		if sg := a.sigs[n]; sg != nil {
			sg.Cyclic = true
		}
	}
	if a.cyc[k] {
		return
	}
	a.cyc[k] = true
	a.s.hinted(ref.Pos, "signal.cycle", "the language has no recursion: every reference must expand",
		"signal reference cycle: %s", strings.Join(append(path, target), " → "))
}

type wstate struct {
	bound map[string]*Capture
	cause cause
	rep   int
}

func (s *wstate) clone() *wstate {
	c := &wstate{cause: s.cause, rep: s.rep, bound: make(map[string]*Capture, len(s.bound))}
	for k, v := range s.bound {
		c.bound[k] = v
	}
	return c
}

type walker struct {
	a  *analyzer
	in *info
}

func (w *walker) record(c *Capture) {
	w.in.caps = append(w.in.caps, c)
	w.in.byName[c.Name] = c
}

// bind makes the first occurrence of a capture a binding of the given kind.
func (w *walker) bind(name string, kind CaptureKind, n *Node, st *wstate, source string, without bool) {
	if _, ok := st.bound[name]; ok {
		return
	}
	if c, ok := w.in.byName[name]; ok && !without {
		// bound in another branch of a one:/any: already
		st.bound[name] = c
		return
	}
	c := &Capture{Name: name, Kind: kind, Pos: n.Pos, Source: source, InRep: st.rep > 0}
	if kind == CList {
		c.Of = CRead
	}
	if st.rep > 0 && kind != CList {
		c.Of, c.Kind = kind, CList
	}
	st.bound[name] = c
	if !without {
		w.record(c)
	}
}

func (w *walker) use(name string, st *wstate, n *Node, where string, without bool) {
	if _, ok := st.bound[name]; ok || without {
		return
	}
	w.a.s.errorf(n.Pos, "capture.unbound", "%s reads `$%s`, which nothing binds before this point", where, name)
	// avoid a cascade
	st.bound[name] = &Capture{Name: name, Kind: CResult}
}

// valOcc handles a value written in a pattern: a whole `$x` binds or compares,
// `$x` inside a longer string is a use.
func (w *walker) valOcc(v *Val, kind CaptureKind, n *Node, st *wstate, source string, without bool) {
	if v == nil {
		return
	}
	if v.Capture != "" {
		w.bind(v.Capture, kind, n, st, source, without)
	}
	for _, u := range v.Interp {
		w.use(u, st, n, "`"+source+"`", without)
	}
}

func (w *walker) queryOcc(q *Query, kind CaptureKind, n *Node, st *wstate, source string, without bool) {
	if q == nil {
		return
	}
	for _, p := range q.Parts {
		for _, pr := range p.Preds {
			// A capture in a comparison other than equality can't bind a
			// value: it is a use.
			if pr.Op != "=" && pr.Val != nil && pr.Val.Capture != "" {
				w.use(pr.Val.Capture, st, n, "`"+source+"`", without)
				continue
			}
			w.valOcc(pr.Val, kind, n, st, source, without)
		}
	}
}

// stateOcc handles the captures in a state.
func (w *walker) stateOcc(s *State, n *Node, st *wstate, without bool) {
	if s == nil {
		return
	}
	kind := CResult
	if !st.cause.any() {
		kind = CRead
	}
	source := "state " + s.Describe()
	switch s.Form {
	case SQuery, SAt:
		w.queryOcc(s.Query, kind, n, st, source, without)
	case SStorage:
		w.valOcc(s.Equals, kind, n, st, source, without)
	case SList:
		w.queryOcc(s.Query, kind, n, st, source, without)
		if s.As != "" {
			if _, ok := st.bound[s.As]; !ok {
				w.bind(s.As, CList, n, st, source, without)
				if c := st.bound[s.As]; c != nil && !without {
					c.Of = kind
				}
			}
		}
	}
}

func (w *walker) walk(n *Node, st *wstate, without bool) {
	if n == nil {
		return
	}
	switch n.Kind {
	case KSeq, KNext, KEach:
		for _, c := range n.Children {
			w.walk(c, st, without)
		}
	case KOne, KAny:
		base := st.clone()
		merged := st.cause
		labelled := false
		for _, c := range n.Children {
			if c.As != "" {
				labelled = true
			}
		}
		if n.Kind == KOne && labelled && len(w.in.arms) == 0 {
			for _, c := range n.Children {
				if c.As != "" {
					w.in.arms = append(w.in.arms, c.As)
				}
			}
		}
		for _, c := range n.Children {
			b := base.clone()
			w.walk(c, b, without)
			merged = merged.merge(b.cause)
			for k, v := range b.bound {
				if _, ok := st.bound[k]; !ok {
					st.bound[k] = v
				}
			}
		}
		st.cause = merged
	case KOpt:
		w.walk(first(n.Children), st, without)
	case KRep:
		st.rep++
		w.walk(first(n.Children), st, without)
		st.rep--
	case KSignal:
		w.signalRef(n, st, without)
	case KClick, KFocus, KBlur, KHover, KInput, KSubmit, KKey, KNavigate:
		causedLeaf := causedNow(n.Kind, st.cause)
		kind := CResult
		if causedLeaf {
			kind = CParam
		}
		src := n.Describe()
		w.queryOcc(n.Query, kind, n, st, src, without)
		if n.Kind == KKey {
			w.queryOcc(n.In, kind, n, st, src, without)
		}
		if n.Kind == KInput {
			w.valOcc(n.Value, kind, n, st, src, without)
		}
		if causedLeaf && !without {
			st.cause = st.cause.after(n.Kind)
		}
	case KRequest, KResponse, KMessage, KAppear, KVanish:
		w.queryOcc(n.Query, CResult, n, st, n.Describe(), without)
	case KState:
		w.stateOcc(n.State, n, st, without)
	}

	if n.Kind != KState && n.Kind != KSignal && n.Kind != KClick && n.Kind != KFocus && n.Kind != KBlur && n.Kind != KHover && n.Kind != KInput && n.Kind != KSubmit && n.Kind != KKey && n.Kind != KNavigate && !n.Kind.isComposite() {
		// events handled above; reload/back/forward/end cause
		if !without {
			st.cause = st.cause.after(n.Kind)
		}
	}

	if n.Where != nil {
		w.checkExpr(n, st, without)
	}
	for _, wo := range n.Without {
		w.walk(wo, st.clone(), true)
	}
}

func first(ns []*Node) *Node {
	if len(ns) == 0 {
		return nil
	}
	return ns[0]
}

func (w *walker) signalRef(n *Node, st *wstate, without bool) {
	tgt := w.a.refInfo(n)
	if !without {
		w.in.refs = appendUnique(w.in.refs, n.Name)
	}
	bound := map[string]bool{}
	for _, b := range n.With {
		bound[b.Key] = true
		var tk, of CaptureKind
		found := false
		if tgt != nil {
			if b.Yield {
				tk, of, found = w.a.lookupYield(tgt, b.Key)
				if !found {
					w.a.s.unknownYield(b.Pos, n.Name, b.Key, tgt)
				}
			} else {
				tk, of, found = w.a.lookup(tgt, b.Key)
				if !found {
					w.a.s.unknownWith(b.Pos, n.Name, b.Key, tgt, w.a)
				}
			}
		}
		if b.Val == nil {
			continue
		}
		if b.Val.Capture != "" && found {
			w.bind(b.Val.Capture, tk, n, st, "signal: "+n.Name+" with "+b.Key, without)
			if c := st.bound[b.Val.Capture]; c != nil && !without && c.Kind == CList && of != "" && c.Of == CRead && tk == CList {
				c.Of = of
			}
		} else if b.Val.Capture != "" {
			w.bind(b.Val.Capture, CResult, n, st, "signal: "+n.Name+" with "+b.Key, without)
		}
		for _, u := range b.Val.Interp {
			w.use(u, st, n, "`with: "+b.Key+"`", without)
		}
	}
	if tgt == nil {
		return
	}
	// The part's parameters that nothing bound are this signal's derived
	// parameters, named by part.
	if !without {
		for _, c := range tgt.caps {
			isParam := c.Kind == CParam || (c.Kind == CList && c.Of == CParam)
			if !isParam {
				continue
			}
			if bound[c.Name] || bound[n.Name+"."+c.Name] {
				continue
			}
			name := n.Name + "." + c.Name
			if _, dup := w.in.byName[name]; dup {
				continue
			}
			d := &Capture{Name: name, Kind: c.Kind, Of: c.Of, Pos: n.Pos, Source: "signal: " + n.Name, Derived: true, InRep: c.InRep || st.rep > 0}
			if st.rep > 0 && d.Kind != CList {
				d.Of, d.Kind = d.Kind, CList
			}
			w.record(d)
		}
		// The callee is read from the state the caller is in, as the planner does:
		// an action before the call stays one (a load inside the callee doesn't
		// undo it), and a navigate inside it after an action is only observed.
		st.cause = tgt.endFrom[st.cause]
	}
}

func appendUnique(xs []string, x string) []string {
	for _, y := range xs {
		if y == x {
			return xs
		}
	}
	return append(xs, x)
}

// refInfo analyses the target of a `signal:` node, reporting a cycle if the
// reference closes one.
func (a *analyzer) refInfo(n *Node) *info {
	if a.sigs[n.Name] == nil {
		return nil
	}
	if a.state[n.Name] == 1 {
		a.cycle(n, n.Name)
		return nil
	}
	return a.analyze(n.Name)
}

// lookup finds what `with: {key: ...}` binds in a signal: a yield, a
// parameter (yielded or not), or `Part.name` for a part's.
func (a *analyzer) lookup(in *info, key string) (kind, of CaptureKind, ok bool) {
	for _, y := range in.yields {
		if y.Name == key {
			return y.Kind, y.Of, true
		}
	}
	if c, ok := in.byName[key]; ok && (c.Kind == CParam || (c.Kind == CList && c.Of == CParam)) {
		return c.Kind, c.Of, true
	}
	if part, rest, cut := strings.Cut(key, "."); cut {
		for _, r := range in.refs {
			if r == part {
				if sub := a.infos[r]; sub != nil {
					return a.lookup(sub, rest)
				}
			}
		}
	}
	return "", "", false
}

// lookupYield is lookup for a call-site `yields:`, which names only what the
// callee hands back: a yield of it, or `Part.name` for a yield of a part it calls.
func (a *analyzer) lookupYield(in *info, key string) (kind, of CaptureKind, ok bool) {
	for _, y := range in.yields {
		if y.Name == key {
			return y.Kind, y.Of, true
		}
	}
	if part, rest, cut := strings.Cut(key, "."); cut && contains(in.refs, part) {
		if sub := a.infos[part]; sub != nil {
			return a.lookupYield(sub, rest)
		}
	}
	return "", "", false
}

// unknownYield reports a call-site `yields:` key the callee doesn't yield.
func (s *sink) unknownYield(pos Pos, target, key string, in *info) {
	var have []string
	for _, y := range in.yields {
		have = append(have, y.Name)
	}
	hint := hintFor(key, have)
	if len(have) == 0 {
		hint = "the signal yields nothing"
	}
	if c, ok := in.byName[key]; ok {
		s.hinted(pos, "yields.unknown", hint, "`yields:` can't name %q of %q: it is a %s, which the signal doesn't yield", key, target, c.Kind)
		return
	}
	s.hinted(pos, "yields.unknown", hint, "signal %q has no yield %q", target, key)
}

func (s *sink) unknownWith(pos Pos, target, key string, in *info, a *analyzer) {
	var have []string
	for _, y := range in.yields {
		have = append(have, y.Name)
	}
	for _, c := range in.caps {
		if c.Kind == CParam || (c.Kind == CList && c.Of == CParam) {
			have = append(have, c.Name)
		}
	}
	hint := hintFor(key, have)
	msg := "signal %q has no yield or parameter %q to bind"
	if c, ok := in.byName[key]; ok {
		msg = "`with:` can't bind %q of %q: it is a " + string(c.Kind) + ", neither a parameter nor a yield"
		s.hinted(pos, "with.unknown", hint, msg, key, target)
		return
	}
	s.hinted(pos, "with.unknown", hint, msg, target, key)
}

// finish computes yields once the pattern has been walked.
func (w *walker) finish() {
	in := w.in
	sg := in.sig
	for c := range in.endFrom {
		in.endFrom[c] = w.causes(sg.Match, cause(c))
	}
	in.ends = in.endFrom[causeNone]
	in.causes = in.ends.any()
	if !sg.YieldsSet {
		for _, c := range in.caps {
			if c.Derived {
				continue
			}
			c.Yielded = true
			in.yields = append(in.yields, ResolvedYield{Name: c.Name, Kind: c.Kind, Of: c.Of})
		}
		return
	}
	for _, y := range sg.Yields {
		r := ResolvedYield{Name: y.Name, Explicit: true}
		switch {
		case y.Branch:
			r.Kind = CBranch
			if len(in.arms) == 0 {
				w.a.s.hinted(y.Pos, "yield.branch", "label the arms of a `one:` with `as:`", "yield %q is `branch`, but the pattern has no `one:` with labelled arms", y.Name)
			}
		case y.Single != "":
			c, ok := in.byName[y.Single]
			if !ok {
				w.a.s.errorf(y.Pos, "yield.unbound", "yield %q reads `$%s`, which the pattern never binds", y.Name, y.Single)
				continue
			}
			c.Yielded = true
			r.Kind, r.Of = c.Kind, c.Of
		default:
			r.Kind = CResult
			for _, cn := range y.Caps {
				c, ok := in.byName[cn]
				if !ok {
					w.a.s.errorf(y.Pos, "yield.unbound", "yield %q reads `$%s`, which the pattern never binds", y.Name, cn)
					continue
				}
				c.Yielded = true
				if c.Kind == CList {
					r.Kind, r.Of = CList, CResult
				}
			}
		}
		in.yields = append(in.yields, r)
	}
}

// causes walks n from a context where the procedure has already done `before`,
// and returns what it has done once n has run: before, unless n contains an
// event the driver performs.
func (w *walker) causes(n *Node, before cause) cause {
	if n == nil {
		return before
	}
	switch n.Kind {
	case KSeq, KNext, KEach:
		c := before
		for _, ch := range n.Children {
			c = w.causes(ch, c)
		}
		return c
	case KOne, KAny:
		merged := before
		for _, ch := range n.Children {
			merged = merged.merge(w.causes(ch, before))
		}
		return merged
	case KOpt, KRep:
		return w.causes(first(n.Children), before)
	case KSignal:
		if t := w.a.infos[n.Name]; t != nil {
			return t.endFrom[before]
		}
		return before
	}
	return before.after(n.Kind)
}

// listArgs is how many leading arguments of a list built-in are lists.
var listArgs = map[string]int{"seq": 1, "set": 1, "count": 1, "sorted_by": 1, "before": 1, "first": 1, "same_relative_order": 2, "disjoint": 2}

func describeOperand(x *ExprNode) string {
	if x.Kind == XList {
		return "a list"
	}
	return fmt.Sprintf("%q", x.Text)
}

// checkExpr checks a `where:` against what is bound at that element.
func (w *walker) checkExpr(n *Node, st *wstate, without bool) {
	ex := n.Where
	for _, c := range ex.Caps {
		w.use(c, st, &Node{Pos: ex.Pos}, "`where: "+ex.Raw+"`", without)
	}
	if without {
		return
	}
	var rec func(x *ExprNode)
	rec = func(x *ExprNode) {
		if x == nil {
			return
		}
		if x.Kind == XBin && (x.Text == "+" || x.Text == "-") {
			// Arithmetic reads numbers: a list, or a word that isn't one, is
			// a mistake (it would evaluate to "not a number", which no
			// comparison holds for).
			for _, a := range x.Args {
				_, finite := finiteNumber(a.Text)
				switch {
				case a.Kind == XList, a.Kind == XStr && !finite:
					w.a.s.errorf(ex.Pos, "expr.type", "`%s` reads numbers, but %s is not one", x.Text, describeOperand(a))
				case a.Kind == XCap:
					if c := st.bound[a.Text]; c != nil && c.Kind == CList && c.Name != "" && c.Source != "" {
						w.a.s.errorf(ex.Pos, "expr.type", "`%s` reads numbers, but `$%s` is a list (count($%s) is its number)", x.Text, a.Text, a.Text)
					}
				}
			}
		}
		if x.Kind == XCall {
			for i := 0; i < listArgs[x.Text] && i < len(x.Args); i++ {
				a := x.Args[i]
				if a.Kind == XList && i > 0 && x.Text == "disjoint" {
					continue // a list written out: disjoint($ids, ['z'])
				}
				if a.Kind != XCap {
					w.a.s.errorf(ex.Pos, "expr.type", "%s() reads a list: argument %d must be a list capture such as `$xs`", x.Text, i+1)
					continue
				}
				if c := st.bound[a.Text]; c != nil && c.Kind != CList && c.Name != "" && c.Source != "" {
					w.a.s.errorf(ex.Pos, "expr.type", "%s() reads a list, but `$%s` is a single %s", x.Text, a.Text, c.Kind)
				}
			}
		}
		if x.Kind == XCall && x.Text == "contains" && len(x.Args) == 2 {
			// contains() looks for one value. A list there reads as "" at run
			// time, so the check would hold for every string.
			switch a := x.Args[1]; {
			case a.Kind == XList:
				w.a.s.errorf(ex.Pos, "expr.type", "contains() looks for one value, but argument 2 is a list")
			case a.Kind == XCap:
				if c := st.bound[a.Text]; c != nil && c.Kind == CList && c.Name != "" && c.Source != "" {
					w.a.s.errorf(ex.Pos, "expr.type", "contains() looks for one value, but `$%s` is a list", a.Text)
				}
			}
		}
		for _, ar := range x.Args {
			rec(ar)
		}
	}
	rec(ex.Root)
}

// analyzeNode classifies the captures of a pattern that is not a declared
// signal: a check's drive, expect or without, or a precondition's holds. The
// names in pre are already bound (what a precondition yields, or the captures
// it inherits), so the pattern may read them.
func (a *analyzer) analyzeNode(label string, root *Node, pre []string) *info {
	sg := &Signal{Name: label, Match: root}
	in := &info{sig: sg, byName: map[string]*Capture{}}
	w := &walker{a: a, in: in}
	st := &wstate{bound: map[string]*Capture{}}
	for _, n := range pre {
		st.bound[n] = &Capture{Name: n, Kind: CRead, Source: "the precondition the check is given"}
	}
	w.walk(root, st, false)
	w.finish()
	return in
}
