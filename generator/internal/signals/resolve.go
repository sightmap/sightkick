package signals

import (
	"sort"
	"strings"
)

// resolver checks every name in a Doc against the corpus and against the
// document's own declarations.
type resolver struct {
	d     *Doc
	x     *index // nil when the corpus could not be loaded
	sigs  map[string]*Signal
	scens map[string]*Scenario
	envs  map[string]*Environment
	fixes map[string]*Fixture
	infos map[string]*info
	s     *sink
}

func (r *resolver) signalNames() []string {
	var out []string
	for n := range r.sigs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func (r *resolver) scenarioNames() []string {
	var out []string
	for n := range r.scens {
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
	if s.Form == SList && s.Query != nil && len(s.Query.Parts) > 0 && s.Field != "" {
		last := s.Query.Parts[len(s.Query.Parts)-1]
		if props, ok := r.x.comps[last.Name]; ok && !props[s.Field] {
			r.s.unknown(pos, "resolve.property", "property", s.Field, keys(props), "on component %q (the `field:` of a list state)", last.Name)
		}
	}
}

// ---------------------------------------------------------------------------
// scenarios

// scenarioSteps checks that armed scenarios are declared and given the right
// parameters.
func (r *resolver) scenarioSteps(steps []ScenStep) {
	for _, st := range steps {
		sc, ok := r.scens[st.Name]
		if !ok {
			r.s.unknown(st.Pos, "resolve.scenario", "scenario", st.Name, r.scenarioNames(), "(it is not declared under `scenarios:`)")
			continue
		}
		if st.Clear {
			continue
		}
		switch {
		case st.Arg != nil:
			if len(sc.Params) != 1 {
				r.s.errorf(st.Pos, "scenario.args", "scenario %q takes %d parameter(s) (%s); a single value fits exactly one", st.Name, len(sc.Params), strings.Join(sc.Params, ", "))
			}
		case st.Args != nil:
			given := map[string]bool{}
			for k := range st.Args {
				given[k] = true
				if !contains(sc.Params, k) {
					r.s.unknown(st.Pos, "scenario.args", "parameter", k, sc.Params, "of scenario %q", st.Name)
				}
			}
			for _, pn := range sc.Params {
				if !given[pn] {
					r.s.errorf(st.Pos, "scenario.args", "scenario %q needs parameter %q", st.Name, pn)
				}
			}
		default:
			if len(sc.Params) > 0 {
				r.s.errorf(st.Pos, "scenario.args", "scenario %q needs parameter(s) %s", st.Name, strings.Join(sc.Params, ", "))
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

func (r *resolver) scenarios() {
	for _, sc := range r.d.Scenarios {
		for _, e := range sc.Effects {
			r.node(e)
			walkTemplates(e, func(t string) {
				if !contains(sc.Params, t) {
					r.s.unknown(e.Pos, "scenario.template", "parameter", t, sc.Params, "in `{{%s}}`: the scenario declares no such param", t)
				}
			})
		}
		for _, t := range templateRe.FindAllStringSubmatch(sc.ArmURL, -1) {
			if !contains(sc.Params, t[1]) {
				r.s.unknown(sc.Pos, "scenario.template", "parameter", t[1], sc.Params, "in `arm.url`")
			}
		}
	}
}

func walkTemplates(n *Node, fn func(string)) {
	visit := func(q *Query) {
		if q == nil {
			return
		}
		for _, p := range q.Parts {
			for _, pr := range p.Preds {
				for _, t := range pr.Val.Templates {
					fn(t)
				}
			}
		}
	}
	walkNodes(n, func(n *Node, _ bool) {
		visit(n.Query)
		if n.State != nil {
			visit(n.State.Query)
		}
	})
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
		if e.Platform == PlatformIOS && e.Viewport != "" {
			r.s.errorf(e.Pos, "resolve.platform-viewport", "environment %q is an iOS environment and names viewport %q: a simulator has the size of its device, not a viewport's", e.Name, e.Viewport)
		}
		for _, t := range e.Causes {
			if !contains(causeTokens, t) {
				r.s.unknown(e.Pos, "resolve.cause-kind", "event kind", t, causeTokens, "in `causes:` (only these can be caused)")
			}
		}
		for _, t := range e.Observes {
			if !contains(observeTokens, t) {
				r.s.unknown(e.Pos, "resolve.observe-kind", "event or state kind", t, observeTokens, "in `observes:`")
			}
		}
		for _, sn := range e.Scenarios {
			if _, ok := r.scens[sn]; !ok {
				r.s.unknown(e.Pos, "resolve.scenario", "scenario", sn, r.scenarioNames(), "in the environment's `scenarios:`")
			}
		}
	}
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
		if causableKinds[k] && k != KScenario {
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
		case KScenario:
			r.scenarioSteps(n.Scen)
		default:
			r.query(n.Query)
			r.query(n.In)
			r.state(n.State)
		}
		r.state(n.Gate)
		r.scenarioSteps(n.Arm)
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
		if c.Env == "" {
			r.s.errorf(c.Pos, "check.env", "check has no `env:`")
		} else if _, ok := r.envs[c.Env]; !ok {
			var have []string
			for n := range r.envs {
				have = append(have, n)
			}
			r.s.unknown(c.Pos, "resolve.environment", "environment", c.Env, have, "(declare it under `environments:`)")
		}
		r.scenarioSteps(c.Arm)
		r.checkFixtures(c)
		if c.Drive != nil {
			r.node(c.Drive)
			r.driveWith(c.Drive)
		}
		if c.Expect != nil {
			r.node(c.Expect)
		}
		for _, w := range c.Without {
			if _, ok := r.sigs[w.Name]; !ok {
				r.s.unknown(w.Pos, "resolve.signal", "signal", w.Name, r.signalNames(), "in the check's `without:`")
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
				if _, ok := r.fixes[sub]; !ok {
					r.s.unknown(sc.Pos, "fixture.unknown", "fixture", sub, r.fixtureNames(), in)
				}
			case CovUnread:
				if r.x != nil && !r.x.subjects()[sub] {
					r.s.unknown(sc.Pos, "resolve.subject", "component, request or property", sub, keys(r.x.subjects()), in)
				}
			}
		}
	}
}

// driveWith enforces that a check's `drive:` binds only parameters: it
// supplies the values the procedure acts with, so a result or a read, which the
// run produces, can't be set from outside. (`expect:` is the other way round:
// there `with:` states what the run's results must be.)
func (r *resolver) driveWith(drive *Node) {
	walkNodes(drive, func(n *Node, _ bool) {
		if n.Kind != KSignal {
			return
		}
		in := r.infos[n.Name]
		for _, b := range n.With {
			if b.Val != nil && (b.Val.Capture != "" || len(b.Val.Interp) > 0) {
				r.s.errorf(b.Pos, "check.drive-capture", "a check's `drive:` binds values, not captures: `%s: %s`", b.Key, b.Val.Raw)
			}
			if in == nil {
				continue
			}
			r.paramOnly(b.Pos, n.Name, b.Key, in)
		}
	})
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
