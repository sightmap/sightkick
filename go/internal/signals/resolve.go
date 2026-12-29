package signals

import (
	"slices"
	"sort"
	"strings"
)

// resolver checks every name in a Doc against the corpus and against the
// document's own declarations.
type resolver struct {
	d     *Doc
	x     *index // nil when the corpus could not be loaded
	sigs  map[string]*Signal
	envs  map[string]*Environment
	infos map[string]*info
	s     *sink
	// preconds and conds are the declared preconditions and conditions;
	// precond.go and resolve_precond.go resolve them.
	preconds map[string]*Precondition
	conds    map[string]*Condition
	// an is the analyzer that classified the signals' captures; checks reuse it
	// for their inline patterns.
	an *analyzer
	// loose caches looseObserved; corpusRoutes maps request name to route.
	loose map[string]*Node
	// pcBound maps a precondition to the captures its states (and the ones it
	// extends) bind.
	pcBound       map[string][]string
	corpusRoutes  map[string]string
	corpusMethods map[string]string
}

func (r *resolver) signalNames() []string {
	var out []string
	for n := range r.sigs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------------------
// queries

func (r *resolver) query(q *Query) {
	if q == nil || r.x == nil {
		return
	}
	pos := q.Pos
	switch q.Kind {
	case QComponent:
		for _, part := range q.Parts {
			props, ok := r.x.comps[part.Name]
			if !ok {
				r.s.unknown(pos, "resolve.component", "component", part.Name, names(r.x.comps), "in query %q", q.Raw)
				continue
			}
			r.preds(pos, q, part, props, "component", part.Name, "resolve.property")
		}
	case QRequest:
		var props map[string]bool
		switch {
		case q.Wild:
			props = map[string]bool{}
			for k := range r.x.anyReq {
				props[k] = true
			}
		default:
			name := q.Parts[0].Name
			var ok bool
			props, ok = r.x.reqs[name]
			if !ok {
				r.s.unknown(pos, "resolve.request", "request", name, names(r.x.reqs), "in query %q", q.Raw)
				return
			}
		}
		props = withExtra(props, requestFields)
		for _, part := range q.Parts {
			name := part.Name
			r.preds(pos, q, part, props, "request", name, "resolve.request-property")
		}
	case QMessage:
		var props map[string]bool
		if q.Wild {
			props = map[string]bool{}
			for k := range r.x.anyMsg {
				props[k] = true
			}
		} else {
			name := q.Parts[0].Name
			var ok bool
			props, ok = r.x.msgs[name]
			if !ok {
				r.s.unknown(pos, "resolve.message", "message", name, names(r.x.msgs), "in query %q", q.Raw)
				return
			}
		}
		props = withExtra(props, messageFields)
		for _, part := range q.Parts {
			r.preds(pos, q, part, props, "message", part.Name, "resolve.message-property")
		}
	case QView:
		if q.Wild {
			return
		}
		for _, part := range q.Parts {
			props, ok := r.x.views[part.Name]
			if !ok {
				r.s.unknown(pos, "resolve.view", "view", part.Name, names(r.x.views), "in query %q", q.Raw)
				continue
			}
			r.preds(pos, q, part, props, "view", part.Name, "resolve.view-property")
		}
	}
}

func withExtra(m map[string]bool, extra []string) map[string]bool {
	out := make(map[string]bool, len(m)+len(extra))
	for k := range m {
		out[k] = true
	}
	for _, e := range extra {
		out[e] = true
	}
	return out
}

func (r *resolver) preds(pos Pos, q *Query, part QPart, props map[string]bool, what, name, code string) {
	for _, pr := range part.Preds {
		if props[pr.Prop] {
			continue
		}
		if isComputed(pr.Prop) {
			if why := computedProblem(pr.Prop); why != "" {
				r.s.errorf(pos, "resolve.computed", "%s in query %q", why, q.Raw)
			}
			continue
		}
		r.s.unknown(pos, code, "property", pr.Prop, keys(props), "on %s %q in query %q", what, name, q.Raw)
	}
}

// state checks a state's names.
func (r *resolver) state(s *State) {
	if s == nil || r.x == nil {
		return
	}
	r.query(s.Query)
	pos := s.Pos
	if s.Form == SAt {
		r.atProperties(s)
	}
	if s.Form == SList && s.Query != nil && len(s.Query.Parts) > 0 && s.Field != "" {
		last := s.Query.Parts[len(s.Query.Parts)-1]
		if props, ok := r.x.comps[last.Name]; ok && !props[s.Field] {
			r.s.unknown(pos, "resolve.property", "property", s.Field, keys(props), "on component %q (the `field:` of a list state)", last.Name)
		}
	}
}

// atProperties checks that an `at:` state asks a view only about what the
// page's URL holds: its route's `:name` parameters (unless a `url.path`
// property renames one) and its `url.query` properties. A property read from
// anywhere else can't be judged from the URL, so the state would pass without
// checking it (and leave a capture on it unbound). That is a static fact about
// the corpus, so it is an error here, not a pass at run time. A property the
// view doesn't declare at all is resolve.view-property's.
func (r *resolver) atProperties(s *State) {
	if s.Query == nil || s.Query.Wild {
		return
	}
	for _, part := range s.Query.Parts {
		declared, ok := r.x.views[part.Name]
		if !ok {
			continue
		}
		for _, pr := range part.Preds {
			if declared[pr.Prop] && !r.x.urlViews[part.Name][pr.Prop] {
				r.s.errorf(s.Pos, "resolve.at-property", "view %q property %q isn't read from the URL (only a `url.path` or `url.query` property, or a route parameter, is), so `at:` can't judge it in query %q", part.Name, pr.Prop, s.Query.Raw)
			}
		}
	}
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// environments

func (r *resolver) environments() {
	observeTokens := append(append([]string(nil), kindStrings(eventKinds)...), "state", "storage", "history")
	causeTokens := kindStrings(sortedCausable())
	for _, e := range r.d.Environments {
		if e.Platform != "" && e.Platform != PlatformWeb && e.Platform != PlatformIOS {
			r.s.unknown(e.Pos, "resolve.platform", "platform", e.Platform, []string{PlatformWeb, PlatformIOS}, "in `platform:`")
		}
		if e.Platform == PlatformIOS && e.Viewport != nil {
			r.s.errorf(e.Pos, "resolve.platform-viewport", "environment %q is an iOS environment and names a viewport: a simulator has the size of its device", e.Name)
		}
		for _, t := range e.Causes {
			if !contains(causeTokens, t) {
				r.s.unknown(e.Pos, "resolve.cause-kind", "event kind", t, causeTokens, "in `causes:` (only these can be caused)")
			}
		}
		if e.Platform == PlatformIOS {
			// A device has no pointer to rest over anything and no keyboard
			// focus to move, so it can't cause these: a check that drives them
			// there can't run, whatever it is told.
			for _, k := range []Kind{KHover, KFocus, KBlur} {
				if contains(e.Causes, string(k)) {
					r.s.errorf(e.Pos, "resolve.platform-"+string(k), "environment %q is an iOS environment and causes `%s`: %s", e.Name, k, iosCannot[k])
				}
			}
		}
		for _, t := range e.Observes {
			if !contains(observeTokens, t) {
				r.s.unknown(e.Pos, "resolve.observe-kind", "event or state kind", t, observeTokens, "in `observes:`")
			}
		}
		for _, t := range e.Offers {
			if !contains(offerKinds, t) {
				r.s.unknown(e.Pos, "resolve.offer-kind", "offering", t, offerKinds, "in `offers:`")
			}
		}
		r.bindings(e)
	}
}

// iosCannot says why a device can't cause an event, for each one it can't.
var iosCannot = map[Kind]string{
	KHover: "a touch screen has no pointer to rest over anything",
	KFocus: "a device can't move keyboard focus",
	KBlur:  "a device can't move keyboard focus",
}

func kindStrings(ks []Kind) []string {
	out := make([]string, len(ks))
	for i, k := range ks {
		out[i] = string(k)
	}
	return out
}

func sortedCausable() []Kind {
	var out []Kind
	for _, k := range eventKinds {
		if causableKinds[k] {
			out = append(out, k)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// patterns

// node resolves the names in one element and everything under it.
func (r *resolver) node(n *Node) {
	walkNodes(n, func(n *Node, _ bool) {
		pos := n.Pos
		switch n.Kind {
		case KSignal:
			if _, ok := r.sigs[n.Name]; !ok && n.Name != "" {
				r.s.unknown(pos, "resolve.signal", "signal", n.Name, r.signalNames(), "")
			}
		default:
			r.query(n.Query)
			r.query(n.In)
			r.state(n.State)
		}
		r.state(n.Gate)
	})
}

// anchors checks that every `from: NAME` names an `as:` somewhere in the signal.
func (r *resolver) anchors(root *Node) {
	named := map[string]bool{}
	walkNodes(root, func(n *Node, _ bool) {
		if n.As != "" {
			named[n.As] = true
		}
	})
	var all []string
	for k := range named {
		all = append(all, k)
	}
	walkNodes(root, func(n *Node, _ bool) {
		for _, t := range []*Timing{n.Within, n.After, n.Hold} {
			if t != nil && t.From != "" && !named[t.From] {
				r.s.unknown(n.Pos, "resolve.anchor", "timing anchor", t.From, all, "(`from:` names an element given `as:`)")
			}
		}
	})
}

func (r *resolver) signals() {
	for _, sg := range r.d.Signals {
		if sg.Match == nil {
			continue
		}
		r.node(sg.Match)
		r.anchors(sg.Match)
	}
}

// ---------------------------------------------------------------------------
// checks

func (r *resolver) checks() {
	seen := map[string]bool{}
	for _, c := range r.d.Checks {
		if c.Name != "" {
			if seen[c.Name] {
				r.s.errorf(c.Pos, "decl.duplicate", "duplicate check name %q", c.Name)
			}
			seen[c.Name] = true
		}
		// A check that names no environment runs in the default one when the
		// design has it; `--on` runs it anywhere.
		if c.Env == "" {
			if _, ok := r.envs[DefaultEnv]; ok {
				c.Env = DefaultEnv
			}
		}
		if c.Env != "" {
			if _, ok := r.envs[c.Env]; !ok {
				var have []string
				for n := range r.envs {
					have = append(have, n)
				}
				r.s.unknown(c.Pos, "resolve.environment", "environment", c.Env, have, "(declare it under `environments:`)")
			}
		}
		scope := map[string]bool{}
		if c.Given != "" {
			if _, ok := r.preconds[c.Given]; !ok {
				r.s.unknown(c.GivenPos, "resolve.precondition", "precondition", c.Given, r.preconditionNames(), "in the check's `given:` (declare it under `preconditions:`)")
			} else {
				for name := range r.pcYields(c.Given) {
					scope[name] = true
				}
			}
		}
		usedCond := map[string]bool{}
		for _, cu := range c.Condition {
			if usedCond[cu.Name] {
				r.s.errorf(cu.Pos, "condition.duplicate", "check %s names condition %q twice: an environment causes a condition once per run", c.Name, cu.Name)
			}
			usedCond[cu.Name] = true
			r.condUse(c, cu)
		}
		if c.Drive != nil {
			r.node(c.Drive)
			r.driveWith(c.Drive, scope)
		}
		pre := keys(scope)
		if c.Expect != nil {
			r.node(c.Expect)
			if r.an != nil {
				r.an.analyzeNode("check "+c.Name+" expect", c.Expect, pre)
			}
		}
		for _, w := range c.Without {
			r.node(w)
			if r.an != nil {
				r.an.analyzeNode("check "+c.Name+" without", w, pre)
			}
		}
	}
}

// outOfScope checks that every `out-of-scope:` entry is about something that
// exists, so a renamed signal or component can't leave an exclusion behind that
// silently covers nothing.
func (r *resolver) outOfScope() {
	seen := map[[2]string]bool{}
	in := "in `out-of-scope`"
	for _, sc := range r.d.OutOfScope {
		for _, sub := range sc.Subjects {
			key := [2]string{sc.Kind, sub}
			if seen[key] {
				r.s.errorf(sc.Pos, "decl.duplicate", "duplicate out-of-scope entry `%s: %s`", sc.Kind, sub)
				continue
			}
			seen[key] = true
			switch sc.Kind {
			case CovUnchecked, CovUnpinned:
				if _, ok := r.sigs[sub]; !ok {
					r.s.unknown(sc.Pos, "resolve.signal", "signal", sub, r.signalNames(), in)
				}
			case CovNoFailure:
				if r.x != nil {
					if _, ok := r.x.reqs[sub]; !ok {
						r.s.unknown(sc.Pos, "resolve.request", "request", sub, names(r.x.reqs), in)
					}
				}
			case CovUnordered:
				if r.x != nil {
					if _, ok := r.x.comps[sub]; !ok {
						r.s.unknown(sc.Pos, "resolve.component", "component", sub, names(r.x.comps), in)
					}
				}
			case CovUnused:
				_, isPC := r.preconds[sub]
				_, isCond := r.conds[sub]
				if !isPC && !isCond {
					r.s.unknown(sc.Pos, "resolve.name", "precondition or condition", sub, append(r.preconditionNames(), r.conditionNames()...), in)
				}
			case CovUnread:
				if r.x != nil && !r.x.subjects()[sub] {
					r.s.unknown(sc.Pos, "resolve.subject", "component, request or property", sub, keys(r.x.subjects()), in)
				}
			}
		}
	}
}

// driveWith enforces what a check's `drive:` may bind. It supplies the values
// the procedure acts with: literals, and captures the check has in scope (what
// its `given:` yields, or what an earlier step's result bound). A key that is a
// result of the signal may be bound to a capture, which puts it in scope for
// what follows and for `expect:` (that is how a check names "the row this step
// added"); a result can't be set to a literal from outside (an expectation about
// one belongs in `expect:`). scope is extended with the captures the drive binds.
func (r *resolver) driveWith(drive *Node, scope map[string]bool) {
	walkNodes(drive, func(n *Node, _ bool) {
		if n.Kind != KSignal {
			return
		}
		in := r.infos[n.Name]
		for _, b := range n.With {
			if b.Val == nil {
				continue
			}
			for _, u := range b.Val.Interp {
				if !scope[u] {
					r.s.errorf(b.Pos, "check.drive-capture", "`%s: %s` reads `$%s`, which neither the check's `given:` nor an earlier step binds", b.Key, b.Val.Raw, u)
				}
			}
			if in == nil {
				if b.Val.Capture != "" {
					scope[b.Val.Capture] = true
				}
				continue
			}
			if b.Yield {
				// A step's `yields:` names what the signal hands back, nothing else
				// (a parameter is `with:`).
				if _, _, found := r.an.lookupYield(in, b.Key); !found {
					r.s.unknownYield(b.Pos, n.Name, b.Key, in)
					continue
				}
				if b.Val.Capture == "" {
					// A literal is a comparison with what the signal gives back at the
					// end of the call. In a drive, a result can't be set to one (an
					// expectation about it belongs in `expect:`), and a parameter or a
					// read can only be pinned: the same rule as `with:`.
					r.paramOnly(b.Pos, n.Name, b.Key, in)
					continue
				}
				// A capture: what the runner does with it (Runner.returned). A key the
				// callee yields explicitly, a result, and a read nothing has bound are
				// handed back, and bind the capture; a parameter, or a read the
				// capture already has a value for, is an input the call is pinned by,
				// so the capture must be in scope as for `with:`.
				kind, of, _ := r.lookupAny(in, b.Key)
				isInput := kind == CParam || kind == CBranch || kind == CRead || kind == CList && (of == CParam || of == CRead)
				isRead := kind == CRead || kind == CList && of == CRead
				switch {
				case !isInput || r.yieldsExplicitly(n.Name, in, b.Key) || isRead && !scope[b.Val.Capture]:
					scope[b.Val.Capture] = true
				case !scope[b.Val.Capture]:
					r.s.hinted(b.Pos, "check.drive-capture", "a precondition `yields:` it, or an earlier step's result binds it; a parameter is an input the call is pinned by: bind the capture earlier, or give the value with `with:`",
						"`%s: %s` reads `$%s`, which neither the check's `given:` nor an earlier step binds", b.Key, b.Val.Raw, b.Val.Capture)
				}
				continue
			}
			kind, of, ok := r.lookupAny(in, b.Key)
			isInput := kind == CParam || kind == CBranch || kind == CRead || kind == CList && (of == CParam || of == CRead)
			switch {
			case ok && b.Val.Capture != "" && isInput:
				if !scope[b.Val.Capture] {
					r.s.hinted(b.Pos, "check.drive-capture", "a precondition `yields:` it, or an earlier step's result binds it (`with: {id: $x}` on a result)",
						"`%s: %s` reads `$%s`, which neither the check's `given:` nor an earlier step binds", b.Key, b.Val.Raw, b.Val.Capture)
				}
			case ok && b.Val.Capture != "":
				scope[b.Val.Capture] = true
			default:
				r.paramOnly(b.Pos, n.Name, b.Key, in)
			}
		}
	})
}

// yieldsExplicitly says whether the signal's own `yields:` hands key back: it
// names key, and does not shadow a capture of that name. This is the one
// definition of what a call hands back, read by lint and by the runner.
func (r *resolver) yieldsExplicitly(sig string, in *info, key string) bool {
	sg := r.sigs[sig]
	if sg == nil || !sg.YieldsSet {
		return false
	}
	return slices.ContainsFunc(sg.Yields, func(y Yield) bool {
		return y.Name == key && !shadows(y, in, key)
	})
}

// shadows says whether the yield y, named key, is hidden by a capture of the
// same name that it points elsewhere from (`yields: {n: $m}` where the signal
// also reads `$n`): a caller's `n` then means the capture, as every lookup of
// the signal's names does (lookupAny).
func shadows(y Yield, in *info, key string) bool {
	if _, captured := in.byName[key]; !captured {
		return false
	}
	return y.Branch || y.Single != "" && y.Single != key
}

// paramOnly reports a `with:` key that a drive can't set. A drive sets
// parameters (values on caused events) and may pin reads: a bound read narrows
// the state it is read from, selecting which instance the procedure acts on
// ("the row whose text is X"). Results can't be set; they are what the app
// decides, and an expectation about one belongs in `expect:`.
func (r *resolver) paramOnly(pos Pos, sig, key string, in *info) {
	kind, of, ok := r.lookupAny(in, key)
	switch {
	case !ok:
		var have []string
		for _, c := range allParams(in, r.infos) {
			have = append(have, c)
		}
		r.s.unknown(pos, "check.with-unknown", "parameter", key, have, "of signal %q", sig)
	case kind == CParam, kind == CBranch, kind == CRead, kind == CList && (of == CParam || of == CRead):
	default:
		desc := string(kind)
		if kind == CList {
			desc = "list of " + string(of) + "s"
		}
		c := in.byName[key]
		src := ""
		if c != nil && c.Source != "" {
			src = ", bound by " + c.Source
		}
		r.s.hinted(pos, "check.with-not-param", "a drive sets parameters (values on caused events) or pins reads; put expectations about results in `expect:`",
			"`with:` binds %q of signal %q, which is a %s, not a parameter or read%s", key, sig, desc, src)
	}
}

// lookupAny finds what a `with:` key names in a signal: a capture, a yield,
// or `Part.name`.
func (r *resolver) lookupAny(in *info, key string) (CaptureKind, CaptureKind, bool) {
	if c, ok := in.byName[key]; ok {
		return c.Kind, c.Of, true
	}
	for _, y := range in.yields {
		if y.Name == key {
			return y.Kind, y.Of, true
		}
	}
	if part, rest, cut := strings.Cut(key, "."); cut {
		for _, ref := range in.refs {
			if ref == part {
				if sub := r.infos[ref]; sub != nil {
					return r.lookupAny(sub, rest)
				}
			}
		}
	}
	return "", "", false
}

// allParams lists the parameter names of a signal, for hints.
func allParams(in *info, infos map[string]*info) []string {
	var out []string
	for _, c := range in.caps {
		if c.Kind == CParam || c.Kind == CList && c.Of == CParam {
			out = append(out, c.Name)
		}
	}
	for _, y := range in.yields {
		if y.Kind == CBranch {
			out = append(out, y.Name)
		}
	}
	return out
}
