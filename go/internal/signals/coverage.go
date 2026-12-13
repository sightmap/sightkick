package signals

import (
	"fmt"
	"strconv"
	"strings"

	sm "github.com/sightmap/sightmap/go/sightmap"
)

// Coverage is the lint's third question, after "does it resolve" and "what can
// each environment do with it": what does the design leave unsaid? The spec is
// open-world, so where the corpus, the signals and the checks are silent a
// builder invents. Each finding names a silence; the author closes it (a signal,
// a check) or says out loud that it stays open (`out-of-scope:`, one list at
// the top of the signals file, each entry with a reason).

// The findings, and the keys of an `out-of-scope:` entry that excuses them. The
// subject of an entry is what the finding is about, as the finding prints it.
const (
	// CovUnchecked: a signal that no check drives, judges or reaches through
	// another signal. Subject: the signal.
	CovUnchecked = "unchecked"
	// CovUnpinned: a branch the policy never takes (an `any:` after the first)
	// or that no check names (a `one:` arm), and that no check performs some other
	// way. A planted "Enter doesn't submit" bug passes while the policy clicks.
	// Subject: the signal.
	CovUnpinned = "unpinned"
	// CovNoFailure: a corpus request that no signal observes failing.
	// Subject: the request.
	CovNoFailure = "no-failure"
	// CovUnordered: a component read as a list whose order no checked signal
	// reads. Subject: the component.
	CovUnordered = "unordered"
	// CovUnread: a corpus entity (component, request, view, message) or one of
	// its properties that no signal reads. Subject: `Name` or `Name.property`.
	CovUnread = "unread"
	// CovUnused: a precondition no check is given (and none extends), or a
	// condition no check runs under. Subject: its name.
	CovUnused = "unused"
	// CovStaleScope isn't a key: it reports an `out-of-scope:` entry that excuses
	// nothing, because the gap it named has been closed (or never existed).
	CovStaleScope = "stale-scope"
)

// Declared value sets plug in here. sightmap has none yet (an SEP: yak
// sightmap-2ff2), so there are two findings the report can't make:
//
//	declared values no check reaches   (`status` is loading|empty; nothing drives empty)
//	observed values not declared       (a build renders status=error; the corpus never said)
//
// When a property can declare its values, valueFindings reports both; each
// takes a kind (`unreached-value`, `undeclared-value`) added to coverageKinds,
// with the property as its subject and the value in the detail, so the
// `out-of-scope:` marker needs no new rule.
var coverageKinds = []string{CovUnchecked, CovUnpinned, CovNoFailure, CovUnordered, CovUnread, CovUnused}

// valueFindings is the seam for sightmap-2ff2: declared value sets.
func (c *coverage) valueFindings() []Finding {
	// TODO(sightmap-2ff2): once sightmap can declare a property's values, report
	// the declared values no reached signal pins (a `[prop=value]` predicate in a
	// driven or judged signal) and the values a check's record shows that the
	// corpus doesn't declare.
	return nil
}

// Finding is one silence in the design.
type Finding struct {
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Detail  string `json:"detail,omitempty"`
	// Why is the reason of the `out-of-scope:` entry that excuses it.
	Why string `json:"why,omitempty"`
	Pos
}

// Format renders a finding for the terminal, like a diagnostic: where it is
// (the signal's line, when it has one), its kind, its subject, and what is
// missing.
func (f Finding) Format() string {
	where := ""
	if f.File != "" {
		where = fmt.Sprintf(" (%s:%d)", f.File, f.Line)
	}
	return fmt.Sprintf("⚠ [%s] %s%s: %s", f.Kind, f.Subject, where, f.Detail)
}

// CoverageReport is every finding, split by whether the signals file excuses it.
type CoverageReport struct {
	Findings   []Finding `json:"findings"`
	OutOfScope []Finding `json:"outOfScope"`
}

// Coverage reads the loaded design for what it leaves unsaid. It needs the
// corpus and a design without errors (lint reports those first).
func Coverage(l *Loaded) *CoverageReport {
	c := &coverage{l: l, r: l.r, d: l.Doc,
		driven: map[string]bool{}, judged: map[string]bool{},
		pins: map[string]map[string]bool{}, performed: map[string]bool{}}
	c.reach()

	var all []Finding
	all = append(all, c.unchecked()...)
	all = append(all, c.unpinned()...)
	all = append(all, c.noFailure()...)
	all = append(all, c.unordered()...)
	all = append(all, c.unread()...)
	all = append(all, c.unused()...)
	all = append(all, c.valueFindings()...)

	rep := &CoverageReport{Findings: []Finding{}, OutOfScope: []Finding{}}
	why := map[[2]string]string{}
	used := map[[2]string]bool{}
	for _, sc := range c.d.OutOfScope {
		for _, sub := range sc.Subjects {
			why[[2]string{sc.Kind, sub}] = sc.Why
		}
	}
	for _, f := range all {
		// An entry for a component or request also excuses its properties:
		// `unread: TodoListBody` covers `TodoListBody.anything`.
		keys := [][2]string{{f.Kind, f.Subject}}
		if name, _, ok := strings.Cut(f.Subject, "."); ok && f.Kind == CovUnread {
			keys = append(keys, [2]string{f.Kind, name})
		}
		excused := false
		for _, key := range keys {
			if w, ok := why[key]; ok {
				used[key] = true
				if !excused {
					f.Why = w
					rep.OutOfScope = append(rep.OutOfScope, f)
				}
				excused = true
			}
		}
		if !excused {
			rep.Findings = append(rep.Findings, f)
		}
	}
	for _, sc := range c.d.OutOfScope {
		for _, sub := range sc.Subjects {
			if !used[[2]string{sc.Kind, sub}] {
				rep.Findings = append(rep.Findings, Finding{Kind: CovStaleScope, Subject: sc.Kind + ": " + sub,
					Detail: "excuses nothing: the gap is closed, or never was; remove the entry", Pos: sc.Pos})
			}
		}
	}
	return rep
}

type coverage struct {
	l *Loaded
	r *resolver
	d *Doc

	// driven: signals a check's `drive:` names or reaches through other
	// signals. judged: the same for `expect:` and `without:`.
	driven, judged map[string]bool
	// pins[signal][arm]: a check sets the signal's `branch` yield to arm.
	pins map[string]map[string]bool
	// performed: the caused events the checks perform with an observed effect
	// after them (see perform), by leafSig.
	performed map[string]bool
}

func (c *coverage) reached(name string) bool { return c.driven[name] || c.judged[name] }

// closure adds a signal and every signal it refers to.
func (c *coverage) closure(set map[string]bool, name string) {
	if set[name] {
		return
	}
	sg := c.r.sigs[name]
	if sg == nil {
		return
	}
	set[name] = true
	for _, ref := range sg.Refs {
		c.closure(set, ref)
	}
}

// reach finds what the checks drive and judge, which arms they name, and what
// the policy performs.
func (c *coverage) reach() {
	for _, chk := range c.d.Checks {
		if chk.Drive != nil {
			walkNodes(chk.Drive, func(n *Node, inWithout bool) {
				if n.Kind != KSignal {
					return
				}
				if inWithout {
					c.closure(c.judged, n.Name)
				} else {
					c.closure(c.driven, n.Name)
				}
			})
		}
		for _, root := range []*Node{chk.Drive, chk.Expect} {
			walkNodes(root, func(n *Node, inWithout bool) {
				if n.Kind == KSignal && root == chk.Expect {
					c.closure(c.judged, n.Name)
				}
				if n.Kind == KSignal {
					c.pin(n)
				}
			})
		}
		for _, w := range chk.Without {
			walkNodes(w, func(n *Node, _ bool) {
				if n.Kind == KSignal {
					c.closure(c.judged, n.Name)
				}
			})
		}
		// A condition's `observed:` is judged too, through the signals it names.
		for _, cu := range chk.Condition {
			walkNodes(cu.Observed, func(n *Node, _ bool) {
				if n.Kind == KSignal {
					c.closure(c.judged, n.Name)
				}
			})
		}
	}
	for _, chk := range c.d.Checks {
		if chk.Drive != nil {
			c.perform(chk.Drive)
		}
	}
}

// pin records the arms a `signal:` reference's `with:` names: a binding of the
// signal's `branch` yield, directly (`outcome: declined`) or through a part
// (`PlaceOrder.outcome: declined`).
func (c *coverage) pin(n *Node) {
	for _, b := range n.With {
		if b.Val == nil || b.Val.Capture != "" {
			continue
		}
		sig, key := n.Name, b.Key
		if i := strings.LastIndex(b.Key, "."); i >= 0 {
			sig = b.Key[:i]
			key = b.Key[i+1:]
			if j := strings.LastIndex(sig, "."); j >= 0 {
				sig = sig[j+1:]
			}
		}
		if in := c.r.infos[sig]; in != nil {
			for _, y := range in.yields {
				if y.Kind == CBranch && y.Name == key {
					if c.pins[sig] == nil {
						c.pins[sig] = map[string]bool{}
					}
					c.pins[sig][b.Val.Raw] = true
				}
			}
		}
	}
}

// perform records what a drive does under the policy that is worth a branch:
// the caused events that something observable follows. The drive is flattened
// the way the driver takes it (`any:` the first branch, a `one:` only the arms a
// check names, everything else in full), and a caused event counts when a
// later element of that run observes an effect (a response, a request, a
// navigation, an appearing or vanishing component, a state that must hold). An
// Enter that a check presses only to see that nothing happens (BlankIsIgnored)
// doesn't show Enter submits, so it doesn't pin the branch that says it does.
func (c *coverage) perform(root *Node) {
	leaves := c.flatten(root, "", 0, nil)
	for i, lf := range leaves {
		if lf.inWithout || !causableKinds[lf.n.Kind] {
			continue
		}
		for _, later := range leaves[i+1:] {
			if !later.inWithout && observesEffect(later.n) {
				c.performed[leafSig(lf.n)] = true
				break
			}
		}
	}
}

type flatLeaf struct {
	n         *Node
	inWithout bool
}

func (c *coverage) flatten(n *Node, sig string, depth int, out []flatLeaf) []flatLeaf {
	if n == nil || depth > 16 {
		return out
	}
	switch {
	case n.Kind == KSignal:
		out = append(out, flatLeaf{n: n})
		if sg := c.r.sigs[n.Name]; sg != nil {
			out = c.flatten(sg.Match, n.Name, depth+1, out)
		}
	case n.Kind == KAny:
		out = c.flatten(n.Children[0], sig, depth, out)
	case n.Kind == KOne:
		for i, ch := range n.Children {
			if c.pins[sig][armName(ch, i)] {
				out = c.flatten(ch, sig, depth, out)
			}
		}
	case n.Kind.isComposite():
		for _, ch := range n.Children {
			out = c.flatten(ch, sig, depth, out)
		}
	default:
		out = append(out, flatLeaf{n: n})
	}
	// `without:` forbids: it observes no effect and performs nothing.
	return out
}

// observesEffect says whether an element is an observation that something
// happened: not a caused event, not a negated state.
func observesEffect(n *Node) bool {
	switch n.Kind {
	case KResponse, KRequest, KAppear, KVanish:
		return true
	case KNavigate:
		return true
	case KState:
		return n.State != nil && !n.State.Negate
	}
	return false
}

// leafSig names a caused event or a signal reference, as written, so a branch
// of an `any:` can be compared with what the checks perform elsewhere.
func leafSig(n *Node) string {
	s := n.Describe()
	if n.Kind == KKey && n.In != nil {
		s += " in " + n.In.Raw
	}
	return s
}

// branchHead is the first thing a branch does: its first caused event or
// signal reference, else its first leaf.
func branchHead(n *Node) *Node {
	var act, any *Node
	walkNodes(n, func(x *Node, inWithout bool) {
		if inWithout || x.Kind.isComposite() {
			return
		}
		if any == nil {
			any = x
		}
		if act == nil && (x.Kind == KSignal || causableKinds[x.Kind]) {
			act = x
		}
	})
	if act != nil {
		return act
	}
	return any
}

func (c *coverage) declaredSignals() []*Signal {
	var out []*Signal
	for _, sg := range c.d.Signals {
		if c.r.sigs[sg.Name] == sg && sg.Match != nil {
			out = append(out, sg)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// 1. signals no check reaches

func (c *coverage) unchecked() []Finding {
	var out []Finding
	for _, sg := range c.declaredSignals() {
		if !c.reached(sg.Name) {
			out = append(out, Finding{Kind: CovUnchecked, Subject: sg.Name, Pos: sg.Pos,
				Detail: "no check drives it, judges it, or reaches it through a signal it does"})
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// 2. branches no check pins

func (c *coverage) unpinned() []Finding {
	var out []Finding
	for _, sg := range c.declaredSignals() {
		if !c.driven[sg.Name] {
			continue // a signal that is only recognized has no policy to settle
		}
		walkNodes(sg.Match, func(n *Node, inWithout bool) {
			if inWithout {
				return
			}
			switch n.Kind {
			case KAny:
				for i, ch := range n.Children {
					if i == 0 {
						continue
					}
					head := branchHead(ch)
					if head != nil && c.performed[leafSig(head)] {
						continue
					}
					what := ""
					if head != nil {
						what = " (" + leafSig(head) + ")"
					}
					out = append(out, Finding{Kind: CovUnpinned, Subject: sg.Name, Pos: n.Pos,
						Detail: fmt.Sprintf("`any:` branch #%d%s is never taken: the policy takes #1 and no check performs this one; give it a signal a check drives", i+1, what)})
				}
			case KOne:
				for i, ch := range n.Children {
					arm := armName(ch, i)
					if c.pins[sg.Name][arm] {
						continue
					}
					out = append(out, Finding{Kind: CovUnpinned, Subject: sg.Name, Pos: n.Pos,
						Detail: fmt.Sprintf("`one:` arm %q is named by no check: set the signal's branch yield to it in a `drive:` or `expect:`", arm)})
				}
			}
		})
	}
	return out
}

// ---------------------------------------------------------------------------
// 3. requests no signal observes failing

func (c *coverage) noFailure() []Finding {
	if c.l.Corpus == nil {
		return nil
	}
	covered := map[string]bool{}
	for _, sg := range c.declaredSignals() {
		walkNodes(sg.Match, func(n *Node, _ bool) {
			if n.Kind == KResponse && n.Query != nil && !n.Query.Wild && len(n.Query.Parts) > 0 && failureStatus(n.Query) {
				covered[n.Query.Parts[0].Name] = true
			}
		})
	}
	var out []Finding
	for _, rd := range corpusRequests(c.l.Corpus) {
		if covered[rd.Name] {
			continue
		}
		detail := "no signal has a `response:` of it with a failing status"
		if rd.Method != "" || rd.Route != "" {
			detail = strings.TrimSpace(rd.Method+" "+rd.Route) + ": " + detail
		}
		out = append(out, Finding{Kind: CovNoFailure, Subject: rd.Name, Detail: detail, Pos: Pos{}})
	}
	return out
}

// failureStatus says whether a response query asks for a failed response: a
// `status` predicate that can only hold for 4xx and 5xx (`=500`, `>=400`,
// `^=5`), or that excludes the 2xx it names (`!=200`).
func failureStatus(q *Query) bool {
	for _, pr := range q.Parts[0].Preds {
		if pr.Prop != "status" || pr.Val == nil || pr.Val.Capture != "" {
			continue
		}
		v := pr.Val.Raw
		n, err := strconv.Atoi(v)
		switch pr.Op {
		case "=", ">=":
			if err == nil && n >= 400 {
				return true
			}
		case ">":
			if err == nil && n >= 399 {
				return true
			}
		case "^=":
			if strings.HasPrefix(v, "4") || strings.HasPrefix(v, "5") {
				return true
			}
		case "!=":
			if err == nil && n >= 200 && n < 300 {
				return true
			}
		}
	}
	return false
}

// corpusRequests lists the corpus's requests once each: global, then each view's.
func corpusRequests(c *sm.Corpus) []sm.RequestDef {
	var out []sm.RequestDef
	seen := map[string]bool{}
	add := func(r sm.RequestDef) {
		if !seen[r.Name] {
			seen[r.Name] = true
			out = append(out, r)
		}
	}
	for _, r := range c.Requests {
		add(r)
	}
	for _, v := range c.Views {
		for _, r := range v.Requests {
			add(r)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// 4a. lists whose order nothing reads

// orderFuncs are the list predicates that care about order; `set` and `count`
// don't.
var orderFuncs = map[string]bool{"seq": true, "sorted_by": true, "before": true, "same_relative_order": true}

func (c *coverage) unordered() []Finding {
	type use struct {
		sigs    []string
		ordered bool
	}
	uses := map[string]*use{}
	var order []string
	scan := func(label string, root *Node) {
		ordering := map[string]bool{} // list captures an order predicate reads
		walkNodes(root, func(n *Node, _ bool) {
			if n.Where != nil {
				orderedCaps(n.Where.Root, ordering)
			}
		})
		walkNodes(root, func(n *Node, _ bool) {
			if n.Kind != KState || n.State == nil || n.State.Form != SList || n.State.Query == nil || len(n.State.Query.Parts) == 0 {
				return
			}
			comp := n.State.Query.Parts[len(n.State.Query.Parts)-1].Name
			u := uses[comp]
			if u == nil {
				u = &use{}
				uses[comp] = u
				order = append(order, comp)
			}
			u.sigs = appendUnique(u.sigs, label)
			if ordering[n.State.As] {
				u.ordered = true
			}
		})
	}
	for _, sg := range c.declaredSignals() {
		if c.reached(sg.Name) {
			scan(sg.Name, sg.Match)
		}
	}
	// A check's inline `expect:` may read a list's order too (the oldest-first
	// check), with the captures its drive bound.
	for _, chk := range c.d.Checks {
		scan("check "+chk.Name, chk.Expect)
	}
	var out []Finding
	for _, comp := range order {
		if u := uses[comp]; !u.ordered {
			out = append(out, Finding{Kind: CovUnordered, Subject: comp, Pos: Pos{},
				Detail: "read as a list by " + strings.Join(u.sigs, ", ") + ", but no checked signal reads its order (seq, before, sorted_by, same_relative_order)"})
		}
	}
	return out
}

// orderedCaps collects the captures an order-sensitive list predicate reads.
func orderedCaps(x *ExprNode, into map[string]bool) {
	if x == nil {
		return
	}
	if x.Kind == XCall && orderFuncs[x.Text] {
		for _, a := range x.Args {
			if a.Kind == XCap {
				into[a.Text] = true
			}
		}
	}
	for _, a := range x.Args {
		orderedCaps(a, into)
	}
}

// ---------------------------------------------------------------------------
// 4b. corpus entities no signal reads

// entity is one thing the corpus names that a signal can ask about.
type entity struct {
	kind string // component, request, view, message
	name string
	// props are its declared properties, in corpus order; a request's include
	// the `:name` bindings of its route.
	props []string
}

func (e *entity) key() string { return e.kind + ":" + e.name }

// through says a property is read through another component's: `TodoItem.text`
// is `TodoText.text`, so reading the first reads the second (and an empty prop
// means the child's existence).
type through struct{ comp, prop string }

func (c *coverage) unread() []Finding {
	cp := c.l.Corpus
	if cp == nil {
		return nil
	}
	var ents []*entity
	byKey := map[string]*entity{}
	addEnt := func(kind, name string, props ...string) {
		e := byKey[kind+":"+name]
		if e == nil {
			e = &entity{kind: kind, name: name}
			byKey[e.key()] = e
			ents = append(ents, e)
		}
		for _, p := range props {
			if !contains(e.props, p) {
				e.props = append(e.props, p)
			}
		}
	}
	chains := map[string][]string{}
	via := map[[2]string]through{}
	addComp := func(d sm.ComponentDef) {
		var ps []string
		for _, p := range d.Properties {
			ps = append(ps, p.Name)
			if p.Extract.From == sm.FromComponent {
				if child, prop, ok := strings.Cut(p.Extract.Path, "."); ok {
					via[[2]string{d.Name, p.Name}] = through{child, prop}
				} else if p.Extract.Path != "" {
					via[[2]string{d.Name, p.Name}] = through{p.Extract.Path, ""}
				}
			}
			if p.Extract.From == sm.FromComponentExists && p.Extract.Path != "" {
				via[[2]string{d.Name, p.Name}] = through{p.Extract.Path, ""}
			}
		}
		addEnt("component", d.Name, ps...)
		for _, a := range d.ParentChain {
			chains[d.Name] = appendUnique(chains[d.Name], a)
		}
	}
	for _, d := range cp.GlobalComponents {
		addComp(d)
	}
	for _, d := range cp.Definitions {
		addComp(d)
	}
	for _, v := range cp.Views {
		var ps []string
		for _, p := range v.Properties {
			ps = append(ps, p.Name)
		}
		addEnt("view", v.Name, append(routeParams(v.Route), ps...)...)
		for _, d := range v.Components {
			addComp(d)
		}
	}
	for _, rd := range corpusRequests(cp) {
		ps := routeParams(rd.Route)
		for _, p := range rd.Properties {
			ps = append(ps, p.Name)
		}
		addEnt("request", rd.Name, ps...)
	}
	for _, m := range cp.Messages {
		var ps []string
		for _, p := range m.Properties {
			ps = append(ps, p.Name)
		}
		addEnt("message", m.Name, ps...)
	}

	read := map[string]bool{}
	var markComp func(name string)
	markComp = func(name string) {
		read["component:"+name] = true
		for _, a := range chains[name] {
			read["component:"+a] = true
		}
	}
	var markCompProp func(comp, prop string, depth int)
	markCompProp = func(comp, prop string, depth int) {
		markComp(comp)
		read["component:"+comp+"."+prop] = true
		if t, ok := via[[2]string{comp, prop}]; ok && depth < 8 {
			if t.prop == "" {
				markComp(t.comp)
			} else {
				markCompProp(t.comp, t.prop, depth+1)
			}
		}
	}
	markQuery := func(q *Query) {
		if q == nil {
			return
		}
		switch q.Kind {
		case QComponent:
			for _, part := range q.Parts {
				markComp(part.Name)
				for _, pr := range part.Preds {
					markCompProp(part.Name, pr.Prop, 0)
				}
			}
		case QRequest, QMessage, QView:
			kind := string(q.Kind)
			if q.Wild {
				// `*[active_count=$n]` reads that property of every entity that declares it.
				for _, e := range ents {
					if e.kind != kind || len(q.Parts) == 0 {
						continue
					}
					for _, pr := range q.Parts[0].Preds {
						if contains(e.props, pr.Prop) {
							read[kind+":"+e.name+"."+pr.Prop] = true
						}
					}
				}
				return
			}
			if len(q.Parts) == 0 {
				return
			}
			read[kind+":"+q.Parts[0].Name] = true
			for _, pr := range q.Parts[0].Preds {
				read[kind+":"+q.Parts[0].Name+"."+pr.Prop] = true
			}
		}
	}
	markState := func(s *State) {
		if s == nil {
			return
		}
		markQuery(s.Query)
		if s.Form == SList && s.Query != nil && len(s.Query.Parts) > 0 && s.Field != "" {
			markCompProp(s.Query.Parts[len(s.Query.Parts)-1].Name, s.Field, 0)
		}
	}
	visit := func(n *Node, _ bool) {
		markQuery(n.Query)
		markQuery(n.In)
		markState(n.State)
		markState(n.Gate)
	}
	for _, sg := range c.d.Signals {
		walkNodes(sg.Match, visit)
	}
	for _, chk := range c.d.Checks {
		walkNodes(chk.Drive, visit)
		walkNodes(chk.Expect, visit)
		for _, w := range chk.Without {
			walkNodes(w, visit)
		}
		for _, cu := range chk.Condition {
			walkNodes(cu.Observed, visit)
		}
	}
	for _, pc := range c.d.Preconditions {
		for _, h := range pc.Holds {
			walkNodes(h, visit)
		}
	}
	// The style layer reads the components it constrains (their computed style,
	// not their corpus properties, so only the component is marked).
	if sd := c.d.Style; sd != nil {
		styled := func(es []*StyleEntry) {
			for _, e := range es {
				for _, part := range e.Query.Parts {
					markComp(part.Name)
				}
			}
		}
		styled(sd.Entries)
		for _, vp := range sd.Viewports {
			styled(vp.Entries)
		}
		for _, r := range sd.Rules {
			for _, q := range r.Between {
				for _, part := range q.Parts {
					markComp(part.Name)
				}
			}
		}
	}

	var out []Finding
	for _, e := range ents {
		if !read[e.key()] {
			detail := "that no signal reads"
			if len(e.props) > 0 {
				detail += " (nor its properties: " + strings.Join(e.props, ", ") + ")"
			}
			out = append(out, Finding{Kind: CovUnread, Subject: e.name, Pos: Pos{}, Detail: e.kind + " " + detail})
			continue
		}
		for _, p := range e.props {
			if !read[e.kind+":"+e.name+"."+p] {
				out = append(out, Finding{Kind: CovUnread, Subject: e.name + "." + p, Pos: Pos{},
					Detail: e.kind + " property that no signal reads"})
			}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// 5. preconditions and conditions nothing uses

// unused reports a precondition no check is given (and none extends, directly
// or through another) and a condition no check runs under.
func (c *coverage) unused() []Finding {
	givenUse := map[string]bool{}
	for _, chk := range c.d.Checks {
		for _, pc := range c.r.pcChain(chk.Given) {
			givenUse[pc.Name] = true
		}
	}
	// A precondition a procedure binding starts from is used by the binding.
	for _, e := range c.d.Environments {
		for _, name := range e.EstablishOrder {
			if b := e.Establish[name]; b != nil && b.Kind == BProcedure && givenUse[name] {
				for _, pc := range c.r.pcChain(b.From) {
					givenUse[pc.Name] = true
				}
			}
		}
	}
	var out []Finding
	for _, pc := range c.d.Preconditions {
		if c.r.preconds[pc.Name] == pc && !givenUse[pc.Name] {
			out = append(out, Finding{Kind: CovUnused, Subject: pc.Name, Pos: pc.Pos,
				Detail: "no check is given this precondition, and none that is extends it; remove it or add a check that starts from it"})
		}
	}
	condUse := map[string]bool{}
	for _, chk := range c.d.Checks {
		for _, cu := range chk.Condition {
			condUse[cu.Name] = true
		}
	}
	for _, cd := range c.d.Conditions {
		if c.r.conds[cd.Name] == cd && !condUse[cd.Name] {
			out = append(out, Finding{Kind: CovUnused, Subject: cd.Name, Pos: cd.Pos,
				Detail: "no check runs under this condition; remove it or add a check that does"})
		}
	}
	return out
}
