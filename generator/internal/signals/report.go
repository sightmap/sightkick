package signals

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Cell is what one environment can do with one signal.
type Cell struct {
	Recognize Verdict `json:"recognize"`
	Invert    Verdict `json:"invert"`
}

// Verdict is a yes or a no with reasons. Notes qualify a yes ("no response
// check"); Reasons explain a no.
type Verdict struct {
	OK      bool     `json:"ok"`
	Reasons []string `json:"reasons,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

// envEval evaluates signals in one environment.
type envEval struct {
	r    *resolver
	env  *Environment
	memo map[string]*Cell
	busy map[string]bool
}

func newEnvEval(r *resolver, e *Environment) *envEval {
	return &envEval{r: r, env: e, memo: map[string]*Cell{}, busy: map[string]bool{}}
}

func (e *envEval) observes(tok string) bool { return contains(e.env.Observes, tok) }
func (e *envEval) causes(tok string) bool   { return contains(e.env.Causes, tok) }
func (e *envEval) arms(sc string) bool      { return contains(e.env.Scenarios, sc) }

// cell evaluates a declared signal.
func (e *envEval) cell(name string) *Cell {
	if c, ok := e.memo[name]; ok {
		return c
	}
	sg := e.r.sigs[name]
	if sg == nil || sg.Match == nil {
		return &Cell{Recognize: no("signal has no pattern"), Invert: no("signal has no pattern")}
	}
	if e.busy[name] || sg.Cyclic {
		return &Cell{Recognize: no("signal is in a reference cycle"), Invert: no("signal is in a reference cycle")}
	}
	e.busy[name] = true
	c := &Cell{Recognize: e.recognize(sg.Match), Invert: e.invert(sg.Match)}
	delete(e.busy, name)
	e.memo[name] = c
	return c
}

func no(reasons ...string) Verdict { return Verdict{Reasons: reasons} }

// ---------------------------------------------------------------------------
// recognition

// observeToken is the entry in an environment's `observes:` that a node needs.
// Component, view and list states share `state`; storage and history are
// separate, because a Fullstory capture has neither.
func observeToken(n *Node) (tok, what string, ok bool) {
	switch n.Kind {
	case KState:
		if n.State == nil {
			return "", "", false
		}
		switch n.State.Form {
		case SStorage:
			return "storage", "storage state", true
		case SHistory:
			return "history", "history state", true
		}
		return "state", "state", true
	case KScenario, KSignal:
		return "", "", false
	}
	if n.Kind.isComposite() {
		return "", "", false
	}
	return string(n.Kind), string(n.Kind), true
}

// recognize says whether a recognizer in this environment sees everything the
// pattern is made of. Gates are ignored (a real trace implies them), and so are
// scenario steps, which arm things and are not observed.
func (e *envEval) recognize(root *Node) Verdict {
	need := map[string]string{} // token -> first element needing it
	var order []string
	var inner []string
	walkNodes(root, func(n *Node, _ bool) {
		if n.Kind == KSignal {
			if _, known := e.r.sigs[n.Name]; known {
				c := e.cell(n.Name)
				if !c.Recognize.OK {
					for _, rs := range c.Recognize.Reasons {
						inner = appendUnique(inner, rs+" (via "+n.Name+")")
					}
				}
			}
			return
		}
		tok, what, ok := observeToken(n)
		if !ok || e.observes(tok) {
			return
		}
		if _, seen := need[tok]; !seen {
			need[tok] = what
			order = append(order, tok)
		}
	})
	var reasons []string
	for _, tok := range order {
		reasons = append(reasons, fmt.Sprintf("%s not observable in %s", need[tok], e.env.Name))
	}
	reasons = append(reasons, inner...)
	if len(reasons) > 0 {
		return Verdict{Reasons: reasons}
	}
	return Verdict{OK: true}
}

// ---------------------------------------------------------------------------
// inversion

// inv is the inversion of a part of a pattern.
type inv struct {
	ok      bool
	acts    bool // it performs something: a caused event or a scenario
	reasons []string
	notes   []string
}

func (a *inv) merge(b inv) {
	a.reasons = append(a.reasons, b.reasons...)
	a.notes = append(a.notes, b.notes...)
}

// invert says whether a procedure can be derived in this environment: every
// caused event is causable, every response a fault produces can be armed, and
// something is actually done.
func (e *envEval) invert(root *Node) Verdict {
	if len(e.env.Causes) == 0 && len(e.env.Scenarios) == 0 {
		return no("causes nothing")
	}
	r, _ := e.inv(root, false, false)
	if r.ok && !r.acts {
		return no("nothing to cause: the pattern has no event the driver performs")
	}
	if !r.ok {
		return Verdict{Reasons: dedupe(r.reasons)}
	}
	return Verdict{OK: true, Notes: dedupe(r.notes)}
}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// inv inverts a node; `caused` is whether the procedure has already caused
// something, and `optional` whether this part is one the policy may skip.
// It returns the result and the caused-so-far state afterwards.
func (e *envEval) inv(n *Node, caused, optional bool) (inv, bool) {
	if n == nil {
		return inv{ok: true}, caused
	}
	out := inv{ok: true}
	switch n.Kind {
	case KSeq, KNext, KEach:
		c := caused
		for _, ch := range n.Children {
			var r inv
			r, c = e.inv(ch, c, optional)
			out.ok = out.ok && r.ok
			out.acts = out.acts || r.acts
			out.merge(r)
		}
		caused = c
	case KOne, KAny:
		out.ok = false
		after := caused
		for i, ch := range n.Children {
			r, c := e.inv(ch, caused, true)
			label := ch.As
			if label == "" {
				label = fmt.Sprintf("#%d", i+1)
			}
			if r.ok {
				out.ok = true
				out.acts = out.acts || r.acts
				out.notes = append(out.notes, r.notes...)
				after = after || c
			} else {
				for _, rs := range r.reasons {
					out.reasons = append(out.reasons, fmt.Sprintf("branch %s: %s", label, rs))
				}
			}
		}
		if out.ok {
			// a failing branch is only a note when another branch works
			for _, rs := range out.reasons {
				out.notes = append(out.notes, rs+" (branch unavailable)")
			}
			out.reasons = nil
		}
		caused = after
	case KOpt:
		r, c := e.inv(first(n.Children), caused, true)
		out.ok, out.acts = true, r.acts
		out.notes = append(out.notes, r.notes...)
		for _, rs := range r.reasons {
			out.notes = append(out.notes, "optional part unavailable: "+rs)
		}
		if r.ok {
			caused = c
		}
	case KRep:
		min := 1
		if n.Min != nil {
			min = *n.Min
		}
		r, c := e.inv(first(n.Children), caused, optional || min == 0)
		if min == 0 {
			out.ok, out.acts = true, r.acts
			out.notes = append(out.notes, r.notes...)
			for _, rs := range r.reasons {
				out.notes = append(out.notes, "repetition unavailable: "+rs)
			}
		} else {
			out = r
		}
		if r.ok {
			caused = c
		}
	case KSignal:
		if _, known := e.r.sigs[n.Name]; !known {
			break
		}
		c := e.cell(n.Name)
		if !c.Invert.OK {
			out.ok = false
			for _, rs := range c.Invert.Reasons {
				out.reasons = append(out.reasons, rs+" (via "+n.Name+")")
			}
		} else {
			out.acts = true
			out.notes = append(out.notes, c.Invert.Notes...)
			caused = true
		}
	case KScenario:
		out.acts = true
		for _, st := range n.Scen {
			if !st.Clear && !e.arms(st.Name) {
				out.ok = false
				out.reasons = append(out.reasons, fmt.Sprintf("scenario %s not armable in %s", st.Name, e.env.Name))
			}
		}
	default:
		out = e.leaf(n, caused, optional)
		if out.acts && out.ok {
			caused = true
		}
	}
	for _, st := range n.Arm {
		if !st.Clear && !e.arms(st.Name) {
			out.ok = false
			out.reasons = append(out.reasons, fmt.Sprintf("scenario %s not armable in %s", st.Name, e.env.Name))
		}
	}
	// `without:` over observed events is an assertion, over caused events a
	// promise not to act: neither needs anything caused.
	for _, w := range n.Without {
		walkNodes(w, func(x *Node, _ bool) {
			if tok, what, ok := observeToken(x); ok && !e.observes(tok) {
				out.notes = append(out.notes, fmt.Sprintf("`without:` %s not checked: not observable in %s", what, e.env.Name))
			}
		})
	}
	if n.Gate != nil {
		if n.Gate.Form != SQuery && n.Gate.Form != SAt || !e.observes("state") {
			if tok, what, ok := observeToken(&Node{Kind: KState, State: n.Gate}); ok && !e.observes(tok) {
				out.notes = append(out.notes, fmt.Sprintf("gate on %s not checked: not observable in %s", what, e.env.Name))
			}
		}
	}
	return out, caused
}

// leaf inverts a single event or state.
func (e *envEval) leaf(n *Node, caused, optional bool) inv {
	out := inv{ok: true}
	if n.Kind == KState {
		if tok, what, ok := observeToken(n); ok && !e.observes(tok) {
			out.notes = append(out.notes, fmt.Sprintf("%s not checked: not observable in %s", what, e.env.Name))
		}
		return out
	}
	if causedNow(n.Kind, caused) {
		out.acts = true
		if !e.causes(string(n.Kind)) {
			out.ok = false
			out.reasons = append(out.reasons, fmt.Sprintf("%s not causable in %s", n.Describe(), e.env.Name))
		}
		return out
	}
	// observed
	tok, what, _ := observeToken(n)
	if !e.observes(tok) {
		lost := capturesOf(n)
		msg := fmt.Sprintf("no %s check: %s not observable in %s", what, what, e.env.Name)
		if len(lost) > 0 {
			msg += " (results unavailable: " + strings.Join(lost, ", ") + ")"
		}
		out.notes = append(out.notes, msg)
	}
	if n.Kind == KResponse || n.Kind == KRequest {
		if status, fault := faultStatus(n.Query); fault {
			scs := e.r.covering(n)
			var armable, other []string
			for _, sc := range scs {
				if e.arms(sc) {
					armable = append(armable, sc)
				} else {
					other = append(other, sc)
				}
			}
			switch {
			case len(armable) > 0:
				out.acts = true
				out.notes = append(out.notes, fmt.Sprintf("`%s` causable only via scenario %s", n.Describe(), "`"+strings.Join(armable, "` or `")+"`"))
			case len(other) > 0:
				out.ok = false
				out.reasons = append(out.reasons, fmt.Sprintf("`%s` causable only via scenario %s, which %s can't arm", n.Describe(), "`"+strings.Join(other, "` or `")+"`", e.env.Name))
			default:
				out.ok = false
				out.reasons = append(out.reasons, fmt.Sprintf("%s (status %s): no declared scenario can cause it", n.Describe(), status))
			}
		}
	}
	return out
}

// capturesOf lists the captures a node binds.
func capturesOf(n *Node) []string {
	var out []string
	visit := func(q *Query) {
		if q == nil {
			return
		}
		for _, p := range q.Parts {
			for _, pr := range p.Preds {
				if pr.Op == "=" && pr.Val != nil && pr.Val.Capture != "" {
					out = appendUnique(out, "$"+pr.Val.Capture)
				}
			}
		}
	}
	visit(n.Query)
	return out
}

// faultStatus reports whether a request query asks for an error status (400
// and up): the responses an app doesn't produce on its own.
func faultStatus(q *Query) (string, bool) {
	if q == nil {
		return "", false
	}
	for _, p := range q.Parts {
		for _, pr := range p.Preds {
			if pr.Prop != "status" || pr.Val == nil || pr.Val.Capture != "" {
				continue
			}
			switch pr.Op {
			case "=", ">=", ">":
				if n, err := strconv.Atoi(pr.Val.Raw); err == nil && n >= 400 {
					return pr.Op + pr.Val.Raw, true
				}
			case "^=":
				if strings.HasPrefix(pr.Val.Raw, "4") || strings.HasPrefix(pr.Val.Raw, "5") {
					return pr.Op + pr.Val.Raw, true
				}
			}
		}
	}
	return "", false
}

// statusOf returns the literal status a scenario's response effect fixes.
func statusOf(q *Query) (int, bool) {
	if q == nil {
		return 0, false
	}
	for _, p := range q.Parts {
		for _, pr := range p.Preds {
			if pr.Prop == "status" && pr.Op == "=" && pr.Val != nil && pr.Val.Capture == "" {
				if n, err := strconv.Atoi(pr.Val.Raw); err == nil {
					return n, true
				}
			}
		}
	}
	return 0, false
}

// satisfiesStatus reports whether a response with status n matches the
// `status` predicates of q.
func satisfiesStatus(q *Query, n int) bool {
	for _, p := range q.Parts {
		for _, pr := range p.Preds {
			if pr.Prop != "status" || pr.Val == nil || pr.Val.Capture != "" {
				continue
			}
			v, err := strconv.Atoi(pr.Val.Raw)
			switch pr.Op {
			case "=":
				if err != nil || n != v {
					return false
				}
			case ">=":
				if err != nil || n < v {
					return false
				}
			case ">":
				if err != nil || n <= v {
					return false
				}
			case "<":
				if err != nil || n >= v {
					return false
				}
			case "<=":
				if err != nil || n > v {
					return false
				}
			case "^=":
				if !strings.HasPrefix(strconv.Itoa(n), pr.Val.Raw) {
					return false
				}
			}
		}
	}
	return true
}

// covering lists the scenarios whose effects produce a response element: the
// effect is a response for the same request (or any request) with a status the
// element accepts. A wildcard effect (`*[path*={{path}}]`) covers any request:
// its parameter says which, at arming time.
func (r *resolver) covering(n *Node) []string {
	var out []string
	for _, sc := range r.d.Scenarios {
		for _, ef := range sc.Effects {
			if ef.Kind != KResponse || ef.Query == nil || n.Query == nil {
				continue
			}
			if !(ef.Query.Wild || n.Query.Wild || ef.Query.Parts[0].Name == n.Query.Parts[0].Name) {
				continue
			}
			st, ok := statusOf(ef.Query)
			if !ok || !satisfiesStatus(n.Query, st) {
				continue
			}
			out = appendUnique(out, sc.Name)
		}
	}
	sort.Strings(out)
	return out
}
