package signals

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// This file performs one step at a time: caused events as commands, states as
// expects and reads, observed events from the daemon's logs.

func absentProps(props []string) []string {
	var out []string
	for _, p := range props {
		out = append(out, p+"=")
	}
	return out
}

// BaseURL is where an app lives when the caller doesn't say: the corpus's
// home view URL (route `/`), else the first view that declares one, reduced to
// its origin. Empty when the corpus names none.
func (l *Loaded) BaseURL() string {
	if l.Corpus == nil {
		return ""
	}
	pick := ""
	for _, v := range l.Corpus.Views {
		if v.URL == "" {
			continue
		}
		if v.Route == "/" {
			pick = v.URL
			break
		}
		if pick == "" {
			pick = v.URL
		}
	}
	if u, err := url.Parse(pick); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	return ""
}

func (r *Runner) cursorNow() (net, con int) {
	if es, err := r.B.Network(); err == nil {
		for _, e := range es {
			net = max(net, e.Index+1)
		}
	}
	if cs, err := r.B.Console(); err == nil {
		for _, c := range cs {
			con = max(con, c.Index+1)
		}
	}
	return net, con
}

// resetCursors starts the run past everything the logs already hold: a
// response must come after the step that should cause it.
func (r *Runner) resetCursors() error {
	if err := r.logsLive(); err != nil {
		return err
	}
	r.netCur, r.conCur = r.cursorNow()
	r.prev = r.Now()
	return nil
}

// logsLive checks the session daemon is still recording: it makes the page
// log a line and waits for it to show up in the console log. Without this, a
// daemon that stopped recording looks like an app that sent no request.
func (r *Runner) logsLive() error {
	// A backend that can say whether its logs are live without asking the app to write to them
	// (a device session: an app can't be asked to log a line) does.
	if lc, ok := r.B.(LiveChecker); ok {
		if err := lc.Live(); err != nil {
			return failf("%v", err)
		}
		return nil
	}
	if _, err := r.B.Network(); err != nil {
		return err
	}
	_, con := r.cursorNow()
	if err := r.B.Probe(); err != nil {
		return err
	}
	deadline := r.Now().Add(2 * time.Second)
	for {
		if cs, err := r.B.Console(); err == nil {
			for _, c := range cs {
				if c.Index >= con && strings.Contains(c.Text, probeText) {
					return nil
				}
			}
		}
		if r.Now().After(deadline) {
			return failf("the session daemon is not recording the page's console or network: restart the `sightmap browser` session")
		}
		r.Sleep(r.Poll)
	}
}

// load navigates and returns once the new page is in place.
func (r *Runner) load(target string) error { return r.B.Load(target) }

// ---------------------------------------------------------------------------
// caused events

// disabledAware says whether the last component of a query has a `disabled`
// property: then "actionable" includes "not disabled".
func (r *Runner) disabledAware(q *Query) bool {
	if q == nil || len(q.Parts) == 0 || r.L.r.x == nil {
		return false
	}
	return r.L.r.x.comps[q.Parts[len(q.Parts)-1].Name]["disabled"]
}

// actionable waits for the target of a caused event to be there, visible and
// (where the corpus can tell) enabled. This is the driver's own wait, so it
// never shows in the notation.
func (r *Runner) actionable(q *Query, qs string, timeout time.Duration) error {
	props := []string{"visible=true"}
	if r.disabledAware(q) {
		props = append(props, "disabled!=true")
	}
	res, err := r.B.Expect(qs, ExpectOpts{Props: props, Timeout: timeout})
	if err != nil {
		return err
	}
	if !res.OK {
		return &failure{want: qs + " to be actionable (present, visible, enabled)", saw: res.Msg}
	}
	return nil
}

func (r *Runner) act(s *Step, ts *TraceStep) error {
	n, f := s.Node, s.Frame
	timeout := r.Wait
	if n.Within != nil {
		timeout = n.Within.Dur // a deadline: the driver must act within it
	}
	if n.Gate != nil {
		if err := r.gate(s, n.Gate, timeout); err != nil {
			return err
		}
	}
	if n.After != nil {
		// A delay: the driver waits before acting.
		r.Sleep(n.After.Dur)
	}
	var did, value, loadedURL string
	var target, focus *Query
	began := r.Now()
	switch n.Kind {
	case KClick, KHover:
		qs, _, _, err := buildQuery(n.Query, f, false)
		if err != nil {
			return err
		}
		if err := r.actionable(n.Query, qs, timeout); err != nil {
			return err
		}
		r.beforeAct()
		if n.Kind == KHover {
			if err := r.B.Hover(qs); err != nil {
				return err
			}
			did = "hovered " + qs
		} else {
			if err := r.B.Click(qs); err != nil {
				return err
			}
			did = "clicked " + qs
		}
		target = parseLiteralQuery(qs, QComponent)
	case KInput:
		qs, _, _, err := buildQuery(n.Query, f, false)
		if err != nil {
			return err
		}
		val, err := substVal(n.Value, f)
		if err != nil {
			return err
		}
		if err := r.actionable(n.Query, qs, timeout); err != nil {
			return err
		}
		r.beforeAct()
		if err := r.B.Fill(qs, val); err != nil {
			return err
		}
		did = fmt.Sprintf("filled %s with %s", qs, quoteVal(val))
		target, value = parseLiteralQuery(qs, QComponent), val
	case KKey:
		fs := ""
		if n.In != nil {
			var err error
			if fs, _, _, err = buildQuery(n.In, f, false); err != nil {
				return err
			}
			if err := r.actionable(n.In, fs, timeout); err != nil {
				return err
			}
			focus = parseLiteralQuery(fs, QComponent)
		}
		r.beforeAct()
		if err := r.B.Keys(n.Name, fs); err != nil {
			return err
		}
		did = "pressed " + n.Name
		if fs != "" {
			did += " in " + fs
		}
	case KNavigate:
		dest, err := r.viewURL(n.Query, f)
		if err != nil {
			return err
		}
		if dest, err = r.carryQuery(dest); err != nil {
			return err
		}
		r.beforeAct()
		began = r.Now()
		if err := r.load(dest); err != nil {
			return err
		}
		did = "navigated to " + dest
		loadedURL = dest
		target = viewTarget(n.Query.Parts[0].Name)
	case KReload:
		page, err := r.B.Page()
		if err != nil {
			return err
		}
		target, err := r.carryQuery(page.URL)
		if err != nil {
			return err
		}
		r.beforeAct()
		began = r.Now()
		if err := r.load(target); err != nil {
			return err
		}
		did = "reloaded " + target
		loadedURL = target
	case KBack, KForward:
		r.beforeAct()
		began = r.Now()
		if err := r.B.History(string(n.Kind)); err != nil {
			return err
		}
		did = "went " + string(n.Kind)
	default:
		return failf("the CLI driver can't perform `%s:`", n.Kind)
	}
	ts.Did = did
	r.prev = r.Now()
	if r.OnAct != nil {
		// A load is stamped when it began: the page's own navigations during it
		// (a redirect while it boots) are its effect, and come after it.
		at := r.prev
		if n.Kind == KNavigate || n.Kind == KReload {
			at = began
		}
		r.acts = append(r.acts, actSpan{began: began, at: at})
		r.OnAct(&Event{At: at, Kind: n.Kind, Desc: did, Target: target, URL: loadedURL, In: focus, Key: keyName(n), Value: value})
	}
	return nil
}

// gate waits for a state the target alone doesn't show.
func (r *Runner) gate(s *Step, g *State, timeout time.Duration) error {
	n := &Node{Kind: KState, State: g, Pos: s.Node.Pos}
	gs := &Step{Op: OpState, Path: s.Path + "/gate", Sig: s.Sig, Node: n, Frame: s.Frame, Pre: true}
	ts := r.begin(gs.Path, OpState, "gate: "+r.desc(n, s.Frame), "")
	saved := r.Wait
	r.Wait = timeout
	err := r.state(gs, ts)
	r.Wait = saved
	return r.fin(ts, err)
}

// ---------------------------------------------------------------------------
// states

func (r *Runner) state(s *Step, ts *TraceStep) error {
	n, f, st := s.Node, s.Frame, s.Node.State
	// Every state is waited for, bounded by r.Wait when it has no `within:`: what
	// follows a response, an action or a load is rendered by the app, and a read
	// that beats the render would fail a healthy app (dok §13). An explicit
	// `within:` still bounds it, `hold:` and `after:` keep their meaning, and a
	// negated state waits for the negation to hold.
	w, err := Translate(n, r.Now(), r.prev, r.anchors, r.Wait)
	if err != nil {
		return err
	}
	start := r.Now()
	switch st.Form {
	case SQuery:
		qs, reads, empties, err := buildQuery(st.Query, f, true)
		if err != nil {
			return err
		}
		opts := ExpectOpts{Props: absentProps(empties), Gone: st.Negate, Timeout: w.Timeout, NotBefore: w.NotBefore, For: w.For}
		res, err := r.B.Expect(qs, opts)
		if err != nil {
			return err
		}
		if !res.OK {
			want := r.desc(n, f)
			if st.Negate {
				want = "no " + qs
			}
			return &failure{want: want + r.timingNote(n), saw: res.Msg + omittedNote(res.Msg)}
		}
		ts.Did = fmt.Sprintf("holds (%dms)", r.Now().Sub(start).Milliseconds())
		if len(reads) > 0 && !st.Negate {
			// The state holds when some match satisfies the reads and the
			// `where:` together; the first such match, in document order, binds.
			if err := r.readState(n, st.Query, f, reads, start.Add(w.Timeout)); err != nil {
				return err
			}
			if n.As != "" {
				r.anchors[n.As] = r.Now()
			}
			return nil
		}
	case SAt:
		return r.at(n, st, f, w, ts)
	case SList:
		return r.listState(n, st, f, w, ts)
	case SHistory:
		if err := r.historyState(n, st, f, w, ts); err != nil {
			return err
		}
	case SStorage:
		if err := r.storageState(n, st, f, w, ts); err != nil {
			return err
		}
	default:
		return failf("the CLI driver can't check a %s state yet", st.Form)
	}
	if n.Where != nil {
		ok, err := r.where(n, f, nil, nil)
		if err != nil {
			return err
		}
		if !ok {
			return &failure{want: "`where: " + n.Where.Raw + "`", saw: r.bindingsOf(n.Where, f)}
		}
	}
	if n.As != "" {
		r.anchors[n.As] = r.Now()
	}
	return nil
}

// readState finds the first match of a state's query, in document order, whose
// captured properties and the node's `where:` hold together, and binds them. A
// state with captures on several compounds is searched outside in: the
// ancestors' candidates come from the query up to that compound, each is
// substituted into the next, and a candidate whose ancestors have no
// descendant matching the rest of the query is dropped. A candidate is a set
// of captured values, not a node (the driver reads properties, not node
// identities): the candidates are taken in document order of their first
// appearance, and when several ancestors carry the same values, the descendant
// that satisfies the rest may be under a later one of them. What binds is
// always a complete match; it is the first in document order only among
// ancestors whose captured values differ. A match lacking a
// captured property is not a candidate (the capture asserts the property is
// present). It polls until the deadline, like the wait for the state itself:
// the rows that satisfy it may render after the first that match.
func (r *Runner) readState(n *Node, q *Query, f *Frame, reads []readBind, deadline time.Time) error {
	var levels []int // the compounds that carry reads, outermost first
	props := map[int][]string{}
	for _, rb := range reads {
		if len(levels) == 0 || levels[len(levels)-1] != rb.part {
			levels = append(levels, rb.part)
		}
		props[rb.part] = appendUnique(props[rb.part], rb.prop)
	}
	for {
		s := &stateSearch{r: r, n: n, q: q, f: f, reads: reads, levels: levels, props: props}
		got, err := s.find(0, map[string]string{})
		if err != nil {
			return err
		}
		if got != nil {
			for _, rb := range reads {
				if err := r.bindVal(f, rb.capture, str(got[rb.capture])); err != nil {
					return err
				}
			}
			return nil
		}
		if !r.Now().Before(deadline) {
			return s.failure()
		}
		r.Sleep(r.Poll)
	}
}

// stateSearch is one pass over the page for readState.
type stateSearch struct {
	r      *Runner
	n      *Node
	q      *Query
	f      *Frame
	reads  []readBind
	levels []int
	props  map[int][]string
	last   string // the full query, for the failure
	seen   []string
	judged bool // some candidate reached the `where:` or the final check
}

func (s *stateSearch) find(k int, local map[string]string) (map[string]string, error) {
	pi := s.levels[k]
	qs, _, empties, err := renderQuery(s.q, s.f, local, pi+1, true)
	if err != nil {
		return nil, err
	}
	props := s.props[pi]
	if pi == len(s.q.Parts)-1 {
		s.last = qs
		// An empty-property predicate (`[prop=""]`) is not in the query: it is
		// judged on the row that is a candidate, so a row where the property is
		// populated is no candidate, and the match that binds is one that
		// satisfies it together with the captures and the `where:`.
		props = append([]string(nil), props...)
		for _, e := range empties {
			props = appendUnique(props, e)
		}
	} else {
		empties = nil
	}
	rows, err := s.r.B.Get(qs, props)
	if err != nil {
		return nil, err
	}
	tried := map[string]bool{}
rows:
	for _, row := range rows {
		for _, e := range empties {
			if v, ok := row[e]; ok && v != "" {
				continue rows
			}
		}
		cand := make(map[string]string, len(local)+2)
		for c, v := range local {
			cand[c] = v
		}
		key := ""
		for _, rb := range s.reads {
			if rb.part != pi {
				continue
			}
			v, ok := row[rb.prop]
			if !ok {
				continue rows
			}
			if prev, bound := cand[rb.capture]; bound && prev != v {
				continue rows
			}
			cand[rb.capture] = v
			key += "\x00" + v
		}
		if tried[key] {
			continue
		}
		tried[key] = true
		if k+1 < len(s.levels) {
			if got, err := s.find(k+1, cand); got != nil || err != nil {
				return got, err
			}
			continue
		}
		s.judged = true
		if s.n.Where != nil {
			s.see(cand)
			ok, err := s.r.where(s.n, s.f, nil, valuesOf(cand))
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		if pi < len(s.q.Parts)-1 {
			// Only ancestors were read: some match of the whole query must lie
			// under the ancestor this candidate came from.
			full, _, empties, err := renderQuery(s.q, s.f, cand, len(s.q.Parts), true)
			if err != nil {
				return nil, err
			}
			s.last = full
			res, err := s.r.B.Expect(full, ExpectOpts{Props: absentProps(empties), Timeout: time.Millisecond})
			if err != nil {
				return nil, err
			}
			if !res.OK {
				continue
			}
		}
		return cand, nil
	}
	return nil, nil
}

// see remembers a candidate for the failure's account of what was tried.
func (s *stateSearch) see(c map[string]string) {
	if len(s.seen) >= 4 {
		return
	}
	var parts []string
	for _, rb := range s.reads {
		if v, ok := c[rb.capture]; ok {
			parts = appendUnique(parts, "$"+rb.capture+" = "+quoteVal(v))
		}
	}
	s.seen = append(s.seen, strings.Join(parts, ", "))
}

func (s *stateSearch) failure() error {
	names := make([]string, 0, len(s.reads))
	for _, rb := range s.reads {
		names = appendUnique(names, rb.prop)
	}
	switch {
	case s.n.Where != nil && len(s.seen) > 0:
		return &failure{want: "some match with `where: " + s.n.Where.Raw + "`", saw: "none of " + strings.Join(s.seen, "; ") + omittedMore(len(s.seen))}
	case s.judged:
		return &failure{want: s.last + " to show " + strings.Join(names, ", ") + " under one match", saw: "the ancestors read have no such match"}
	}
	return &failure{want: s.last + " to show " + strings.Join(names, ", "), saw: "no match shows them"}
}

func omittedMore(n int) string {
	if n >= 4 {
		return "; …"
	}
	return ""
}

func (r *Runner) timingNote(n *Node) string {
	var parts []string
	if n.Within != nil {
		parts = append(parts, "within "+n.Within.Raw)
	}
	if n.After != nil {
		parts = append(parts, "not before "+n.After.Raw)
	}
	if n.Hold != nil {
		parts = append(parts, "for "+n.Hold.Raw)
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// at checks the route of a view with parameters, binding what the URL holds.
func (r *Runner) at(n *Node, st *State, f *Frame, w Wait, ts *TraceStep) error {
	v := r.viewByName(st.Query.Parts[0].Name)
	if v == nil {
		return failf("no view %q in the corpus", st.Query.Parts[0].Name)
	}
	path, _, _ := strings.Cut(v.Route, "?")
	segs := strings.Split(path, "/")
	vals := map[string]string{}
	var unbound []readBind
	for _, pr := range st.Query.Parts[0].Preds {
		if pr.Val != nil && pr.Val.Capture != "" {
			if x, ok := f.lookup(pr.Val.Capture); ok {
				vals[pr.Prop] = x.S
			} else {
				unbound = append(unbound, readBind{0, pr.Prop, pr.Val.Capture})
			}
			continue
		}
		x, err := substVal(pr.Val, f)
		if err != nil {
			return err
		}
		vals[pr.Prop] = x
	}
	for i, seg := range segs {
		if m := routeParamRe.FindStringSubmatch(seg); m != nil {
			if x, ok := vals[m[1]]; ok {
				segs[i] = x
			} else {
				segs[i] = "*"
			}
		}
	}
	glob := strings.Join(segs, "/")
	res, err := r.B.Expect("", ExpectOpts{URL: glob, Timeout: w.Timeout, For: w.For, NotBefore: w.NotBefore})
	if err != nil {
		return err
	}
	if !res.OK {
		return &failure{want: "the route " + glob + r.timingNote(n), saw: res.Msg}
	}
	if len(unbound) > 0 {
		page, err := r.B.Page()
		if err != nil {
			return err
		}
		u, _ := url.Parse(page.URL)
		bound, _ := routeParamValues(path, u.Path)
		for _, rb := range unbound {
			if err := r.bindVal(f, rb.capture, str(bound[rb.prop])); err != nil {
				return err
			}
		}
	}
	ts.Did = "route " + glob
	return nil
}

// historyState waits for the page's most recent navigation to have been the
// push or replace the state names. "Most recent" is literal: a redirect after a
// load is the navigation, and the load before it no longer is. `hold:` asks for
// it to stay so, and `after:` for it not to hold before then: that is how a
// signal says "stays not replaced for 1s", since a negated state otherwise
// holds as soon as the page has loaded.
func (r *Runner) historyState(n *Node, st *State, f *Frame, w Wait, ts *TraceStep) error {
	h, ok := r.B.(Historian)
	if !ok {
		return failf("this driver can't read the history state")
	}
	return r.pollState(n, f, w, ts, func() stateRead {
		got, err := h.LastNavigation()
		// No recognized navigation (the page was loaded before the watcher, or
		// has none to report) is no observation: it satisfies neither polarity,
		// or a negated check would pass on a page it never saw.
		saw := "the most recent navigation was " + got
		if got == "" {
			saw = "the page records no navigations: it was loaded before the driver began watching"
		}
		return stateRead{holds: err == nil && got != "" && (got == st.History) != st.Negate, did: saw, saw: saw, err: err}
	})
}

// stateRead is one read of a state a driver polls for: whether it holds, what
// to say when it does (did) and when the wait ends without it (saw), the
// captures it binds, and the error if the read failed.
type stateRead struct {
	holds    bool
	did, saw string
	binds    map[string]string
	err      error
}

// pollState waits for a state, read by read, as `expect` would: until it holds
// (and, for `hold:`, has held that long, and for `after:` not before then) or
// the wait runs out. A read that fails (the document is being replaced) is no
// observation yet, as it is for a load; its error is what the wait ends with if
// it was the last read.
func (r *Runner) pollState(n *Node, f *Frame, w Wait, ts *TraceStep, read func() stateRead) error {
	start := r.Now()
	deadline := start.Add(w.Timeout)
	var since time.Time // when the state began to hold, for `hold:`
	for {
		now := r.Now()
		rd := read()
		done := false
		switch {
		case !rd.holds:
			since = time.Time{}
		case now.Sub(start) < w.NotBefore:
			return &failure{want: r.desc(n, f) + r.timingNote(n), saw: fmt.Sprintf("it already held after %dms: %s", Ms(now.Sub(start)), rd.saw)}
		case w.For == 0:
			done = true
		default:
			if since.IsZero() {
				since = now
			}
			done = now.Sub(since) >= w.For
		}
		if done {
			for _, k := range sortedKeys(rd.binds) {
				if err := r.bindVal(f, k, str(rd.binds[k])); err != nil {
					return err
				}
			}
			ts.Did = rd.did
			if w.For > 0 {
				ts.Did += " for " + w.For.String()
			}
			return nil
		}
		if !now.Before(deadline) && since.IsZero() {
			if rd.err != nil {
				return rd.err
			}
			return &failure{want: r.desc(n, f) + r.timingNote(n), saw: rd.saw}
		}
		r.Sleep(r.Poll)
	}
}

// listState reads a field off every match and judges the list with the
// node's `where:`. It polls until the judgement holds or the time is up: a
// list is an aggregate and settles after the rows do.
func (r *Runner) listState(n *Node, st *State, f *Frame, w Wait, ts *TraceStep) error {
	qs, _, _, err := buildQuery(st.Query, f, false)
	if err != nil {
		return err
	}
	deadline := r.Now().Add(w.Timeout)
	for {
		rows, err := r.B.Get(qs, []string{st.Field})
		if err != nil {
			return err
		}
		vals := make([]string, 0, len(rows))
		for _, row := range rows {
			vals = append(vals, row[st.Field])
		}
		var problem *failure
		if cur, ok := f.lookup(st.As); ok {
			if !cur.List || strings.Join(cur.L, "\x00") != strings.Join(vals, "\x00") {
				problem = &failure{want: fmt.Sprintf("$%s = %v", st.As, cur.Any()), saw: fmt.Sprintf("%v", vals)}
			}
		}
		if problem == nil && n.Where != nil {
			ok, err := r.where(n, f, nil, map[string]Value{st.As: list(vals)})
			if err != nil {
				return err
			}
			if !ok {
				problem = &failure{want: "`where: " + n.Where.Raw + "`", saw: fmt.Sprintf("$%s = %v, %s", st.As, vals, r.bindingsOf(n.Where, f))}
			}
		}
		if problem == nil {
			if _, ok := f.lookup(st.As); !ok {
				f.bind(st.As, list(vals))
				r.binds[st.As] = vals
			}
			ts.Did = fmt.Sprintf("read %d %s.%s", len(vals), qs, st.Field)
			return nil
		}
		if r.Now().After(deadline) {
			problem.want += r.timingNote(n)
			return problem
		}
		r.Sleep(r.Poll)
	}
}

// where evaluates a node's `where:`. extra holds captures bound by this very
// element (a list state's, a log entry's) and fields what the element itself
// carries.
func (r *Runner) where(n *Node, f *Frame, fields map[string]string, extra map[string]Value) (bool, error) {
	if n.Where == nil {
		return true, nil
	}
	env := EvalEnv{Cap: func(name string) (Value, bool) {
		if v, ok := extra[name]; ok {
			return v, true
		}
		return f.lookup(name)
	}}
	if fields != nil {
		env.Field = func(name string) (string, bool) { v, ok := fields[name]; return v, ok }
	}
	return EvalExpr(n.Where, env)
}

// bindingsOf shows the captures an expression read, with their values.
func (r *Runner) bindingsOf(ex *Expr, f *Frame) string {
	var parts []string
	for _, c := range ex.Caps {
		if v, ok := f.lookup(c); ok {
			parts = append(parts, fmt.Sprintf("$%s = %v", c, v.Any()))
		} else {
			parts = append(parts, "$"+c+" unbound")
		}
	}
	return strings.Join(parts, ", ")
}

// ---------------------------------------------------------------------------
// observed events

func (r *Runner) observe(s *Step, ts *TraceStep) error {
	n, f := s.Node, s.Frame
	switch n.Kind {
	case KResponse, KRequest, KMessage:
		return r.waitLog(s, ts)
	case KAppear, KVanish:
		w, err := Translate(n, r.Now(), r.prev, r.anchors, r.Wait)
		if err != nil {
			return err
		}
		qs, reads, empties, err := buildQuery(n.Query, f, true)
		if err != nil {
			return err
		}
		start := r.Now()
		res, err := r.B.Expect(qs, ExpectOpts{Props: absentProps(empties), Gone: n.Kind == KVanish, Timeout: w.Timeout, NotBefore: w.NotBefore})
		if err != nil {
			return err
		}
		if !res.OK {
			return &failure{want: r.desc(n, f) + r.timingNote(n), saw: res.Msg}
		}
		r.note("`appear:` and `vanish:` are checked as levels (present, gone): the CLI reads the page between commands and can't see the edge")
		if len(reads) > 0 {
			return failf("%s can't read %s: a captured value needs a state", n.Describe(), reads[0].capture)
		}
		r.prev = r.Now()
		ts.Did = fmt.Sprintf("%s after %dms", map[Kind]string{KAppear: "present", KVanish: "gone"}[n.Kind], r.Now().Sub(start).Milliseconds())
	case KNavigate:
		w, err := Translate(n, r.Now(), r.prev, r.anchors, r.Wait)
		if err != nil {
			return err
		}
		target, err := r.viewURL(n.Query, f)
		if err != nil {
			return err
		}
		u, _ := url.Parse(target)
		res, err := r.B.Expect("", ExpectOpts{URL: u.Path, Timeout: w.Timeout, NotBefore: w.NotBefore})
		if err != nil {
			return err
		}
		if !res.OK {
			return &failure{want: "the page at " + u.Path + r.timingNote(n), saw: res.Msg}
		}
		r.prev = r.Now()
		ts.Did = "at " + u.Path
	default:
		return failf("the CLI driver can't observe `%s:`", n.Kind)
	}
	return nil
}

type logHit struct {
	index int
	at    time.Time
	binds map[string]string
	desc  string
}

// findLog looks for the first record past the cursor that the element
// matches, `where:` included. Nothing is bound yet.
func (r *Runner) findLog(s *Step) (*logHit, error) {
	n, f := s.Node, s.Frame
	if n.Kind == KMessage {
		cs, err := r.B.Console()
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			if c.Index < r.conCur || !nameMatches(n.Query, c.Matches) {
				continue
			}
			fields := consoleFields(c)
			binds, ok, err := recordMatch(n.Query, fields, f)
			if err != nil {
				return nil, err
			}
			if ok {
				if ok, err := r.where(n, f, fields, valuesOf(binds)); err != nil {
					return nil, err
				} else if !ok {
					continue
				}
				return &logHit{index: c.Index, at: time.UnixMilli(c.Ts), binds: binds, desc: fmt.Sprintf("console %s: %s", c.Level, firstLine(c.Text))}, nil
			}
		}
		return nil, nil
	}
	es, err := r.B.Network()
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		if e.Index < r.netCur || !nameMatches(n.Query, e.Matches) {
			continue
		}
		if n.Kind == KResponse && e.Status == 0 {
			continue // not answered yet
		}
		fields := netFields(r.L.Corpus, e)
		binds, ok, err := recordMatch(n.Query, fields, f)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if ok, err := r.where(n, f, fields, valuesOf(binds)); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		at := e.At()
		if n.Kind == KRequest {
			at = time.UnixMilli(e.Ts)
		}
		return &logHit{index: e.Index, at: at, binds: binds, desc: r.fmtEntry(e)}, nil
	}
	return nil, nil
}

func valuesOf(m map[string]string) map[string]Value {
	out := make(map[string]Value, len(m))
	for k, v := range m {
		out[k] = str(v)
	}
	return out
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

// waitLog waits for a response, request or message that matches, then binds
// what it carries and moves the cursor past it.
func (r *Runner) waitLog(s *Step, ts *TraceStep) error {
	n, f := s.Node, s.Frame
	w, err := Translate(n, r.Now(), r.prev, r.anchors, r.Wait)
	if err != nil {
		return err
	}
	start := r.Now()
	var hit *logHit
	for {
		if hit, err = r.findLog(s); err != nil || hit != nil {
			break
		}
		if !r.Now().Before(w.Deadline) {
			break
		}
		r.Sleep(r.Poll)
	}
	if err != nil {
		return err
	}
	if hit == nil {
		return &failure{want: r.desc(n, f) + r.timingNote(n), saw: fmt.Sprintf("no matching %s within %s", n.Kind, w.Timeout.Round(time.Millisecond))}
	}
	if n.After != nil {
		// An observed `after:` is an assertion: it must not happen sooner.
		base := r.prev
		if n.After.From != "" {
			base = r.anchors[n.After.From]
		}
		if el := max(hit.at.Sub(base), 0); el < n.After.Dur {
			return &failure{want: r.desc(n, f) + " not before " + n.After.Raw, saw: fmt.Sprintf("it happened after %dms: %s", el.Milliseconds(), hit.desc)}
		}
	}
	for _, name := range sortedKeys(hit.binds) {
		if err := r.bindVal(f, name, str(hit.binds[name])); err != nil {
			return err
		}
	}
	if n.Kind == KMessage {
		r.conCur = hit.index + 1
	} else {
		r.netCur = hit.index + 1
	}
	r.prev = hit.at
	ts.Did = fmt.Sprintf("%s (%dms)", hit.desc, r.Now().Sub(start).Milliseconds())
	return nil
}

func sortedKeys(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sortStrings(ks)
	return ks
}

var omittedRe = regexp.MustCompile(`none has a "([a-z0-9_-]+)" property`)

// omittedNote explains a property that is missing: sightmap leaves out a
// property whose value is empty, so "has no value property" on a field means
// the field is empty (or the component doesn't carry it).
func omittedNote(msg string) string {
	m := omittedRe.FindStringSubmatch(msg)
	if m == nil {
		return ""
	}
	return fmt.Sprintf("\n(sightmap omits a property whose value is empty: %s is empty, or the component doesn't carry it)", m[1])
}

func keyName(n *Node) string {
	if n.Kind == KKey {
		return n.Name
	}
	return ""
}

// beforeAct marks the logs' cursors and reads the page's own navigations before
// the driver acts. An action can replace the document (a link, a form submit),
// and a document's navigation log goes with it, so what the page logged up to
// now is read first. (What it logs during the replacing action itself is lost
// with the document.)
func (r *Runner) beforeAct() {
	r.netCur, r.conCur = r.cursorNow()
	r.drainNavigations()
}
