package signals

import (
	"fmt"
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
	// obs memoizes observesOnly per signal and caller context: a chain of
	// assertions that each reference the previous one twice is walked once.
	obs map[obsKey]inv
	// obsInversions counts the inversions observesOnly actually performed.
	obsInversions int
}

type obsKey struct {
	name     string
	caused   cause
	optional bool
}

func newEnvEval(r *resolver, e *Environment) *envEval {
	return &envEval{r: r, env: e, memo: map[string]*Cell{}, busy: map[string]bool{}, obs: map[obsKey]inv{}}
}

func (e *envEval) observes(tok string) bool { return contains(e.env.Observes, tok) }
func (e *envEval) causes(tok string) bool   { return contains(e.env.Causes, tok) }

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
	case KSignal:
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
		// A device's tree carries no computed style or box in CSS pixels: only a web environment reads them.
		if n.Kind == KState && n.State != nil && n.State.Query.hasComputed() && e.env.Platform == PlatformIOS {
			inner = appendUnique(inner, fmt.Sprintf("computed style (%s) isn't readable on %s: a %s environment has no CSS", n.State.Describe(), e.env.Name, e.env.Platform))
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
	if len(e.env.Causes) == 0 {
		return no("causes nothing")
	}
	r, _ := e.inv(root, causeNone, false)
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

// inv inverts a node; `caused` is what the procedure has already done
// something, and `optional` whether this part is one the policy may skip.
// It returns the result and the caused-so-far state afterwards.
func (e *envEval) inv(n *Node, caused cause, optional bool) (inv, cause) {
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
				after = after.merge(c)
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
			if r, ok := e.observesOnly(n.Name, caused, optional); ok {
				// A signal that causes nothing (a state or a response it waits for) is an
				// assertion inside a procedure, not a procedure of its own: the planner
				// inlines it as observations, so it needs nothing caused. What it could
				// not check in this environment is still a note, as it is written inline.
				out.notes = append(out.notes, r.notes...)
				break
			}
			out.ok = false
			for _, rs := range c.Invert.Reasons {
				out.reasons = append(out.reasons, rs+" (via "+n.Name+")")
			}
		} else {
			out.acts = true
			out.notes = append(out.notes, c.Invert.Notes...)
			end := causeAct
			if t := e.r.infos[n.Name]; t != nil {
				end = t.endFrom[caused]
			}
			caused = end
		}
	default:
		out = e.leaf(n, caused, optional)
		if out.acts && out.ok {
			caused = caused.after(n.Kind)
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

// observesOnly says whether the named signal inverts cleanly but performs
// nothing: an assertion a procedure can embed. It returns the inversion, whose
// notes the embedding procedure keeps.
func (e *envEval) observesOnly(name string, caused cause, optional bool) (inv, bool) {
	sg := e.r.sigs[name]
	if sg == nil || sg.Match == nil || sg.Cyclic || e.busy[name] {
		return inv{}, false
	}
	k := obsKey{name, caused, optional}
	r, done := e.obs[k]
	if !done {
		e.busy[name] = true
		e.obsInversions++
		r, _ = e.inv(sg.Match, caused, optional)
		delete(e.busy, name)
		e.obs[k] = r
	}
	return r, r.ok && !r.acts
}

// leaf inverts a single event or state.
func (e *envEval) leaf(n *Node, caused cause, optional bool) inv {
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
		} else if (n.Kind == KFocus || n.Kind == KBlur) && e.env.Platform == PlatformIOS {
			out.ok = false
			out.reasons = append(out.reasons, fmt.Sprintf("%s: %s can't move focus", n.Describe(), e.env.Name))
		} else if n.At != nil && e.env.Platform == PlatformIOS {
			out.ok = false
			out.reasons = append(out.reasons, fmt.Sprintf("%s at a point: a device taps an element, it has no point to click in %s", n.Describe(), e.env.Name))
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
