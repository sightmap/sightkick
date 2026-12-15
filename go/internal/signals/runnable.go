package signals

import (
	"fmt"
	"strings"
)

// Runnability: what each environment can do with each check (dok §19). A check
// is a test in an environment that causes things (the drive is performed, its
// `given:` established by a binding and verified, its conditions caused by a
// binding and verified), or a recognition in an environment that only observes
// (captured sessions: the `given:` recognized at the start of the drive's span,
// the condition's `observed:` recognized in it), or neither.

// Run modes, as the lint table prints them.
const (
	ModeTest      = "test"
	ModeProcedure = "test (procedure)"
	ModeDriver    = "test (driver)"
	ModeBoth      = "test (procedure, driver)"
	ModeRecognize = "recognize"
	ModeNone      = "-"
)

// Runnability is one check in one environment.
type Runnability struct {
	Mode string
	// TestReasons say why the check can't be a test here; RecognizeReasons why
	// it can't be recognized.
	TestReasons      []string
	RecognizeReasons []string
	Notes            []string
}

// Test says the check can be run as a test.
func (r Runnability) Test() bool { return strings.HasPrefix(r.Mode, "test") }

// Reasons is why the check can't run in the environment, whichever way was
// possible for it.
func (r Runnability) Reasons() []string {
	if len(r.TestReasons) > 0 {
		return r.TestReasons
	}
	return r.RecognizeReasons
}

// runnability decides one check in one environment. An environment that causes
// nothing is a recognition environment; any other is a test environment, and
// a check it can't establish or cause is `-` there (not "recognize": no
// session was captured in a test environment).
func (r *resolver) runnability(c *Check, e *Environment) Runnability {
	if c.Drive == nil && c.Expect == nil {
		return Runnability{Mode: ModeNone, TestReasons: []string{"the check drives nothing"}}
	}
	if len(e.Causes) == 0 {
		return r.recognizable(c, e)
	}
	return r.testable(c, e)
}

func (r *resolver) testable(c *Check, e *Environment) Runnability {
	ev := newEnvEval(r, e)
	var out Runnability
	var why []string
	procedure, driver := false, false

	// A check with no drive observes the state its `given:` establishes: nothing to cause.
	if c.Drive != nil {
		if v := ev.invert(c.Drive); !v.OK {
			why = append(why, v.Reasons...)
		} else {
			out.Notes = append(out.Notes, v.Notes...)
		}
	} else if v := ev.recognize(c.Expect); !v.OK {
		why = append(why, v.Reasons...)
	}
	if c.Given != "" {
		if _, ok := r.preconds[c.Given]; ok {
			links, w := r.chain(e, c.Given)
			if w != "" {
				why = append(why, w)
			}
			for i, lk := range links {
				if lk.Binding.Kind == BProcedure {
					procedure = true
					if i == 0 {
						why = append(why, fmt.Sprintf("the procedure for %s has nothing to start from", lk.Name))
					}
					root := &Node{Kind: KSeq}
					for _, st := range lk.Binding.Steps {
						root.Children = append(root.Children, &Node{Kind: KSignal, Name: st.Name})
					}
					if v := ev.invert(root); !v.OK {
						for _, rs := range v.Reasons {
							why = append(why, fmt.Sprintf("procedure for %s: %s", lk.Name, rs))
						}
					}
				}
			}
			if !holdsObservable(r, ev, c.Given) {
				why = append(why, fmt.Sprintf("%s can't observe what %s holds", e.Name, c.Given))
			}
		}
	}
	for _, cu := range c.Condition {
		if r.conds[cu.Name] == nil {
			continue
		}
		b := e.Condition[cu.Name]
		switch {
		case b == nil:
			why = append(why, fmt.Sprintf("no binding for condition %s in %s", cu.Name, e.Name))
		case b.Kind == BDriver:
			driver = true
		case b.Kind == BProcedure:
			why = append(why, fmt.Sprintf("condition %s is bound by a procedure", cu.Name))
		}
		if cu.Observed != nil {
			if v := ev.recognize(cu.Observed); !v.OK {
				why = append(why, fmt.Sprintf("%s can't verify condition %s: %s", e.Name, cu.Name, strings.Join(v.Reasons, "; ")))
			}
		}
	}
	if len(why) > 0 {
		out.Mode = ModeNone
		out.TestReasons = dedupe(why)
		return out
	}
	switch {
	case procedure && driver:
		out.Mode = ModeBoth
	case procedure:
		out.Mode = ModeProcedure
	case driver:
		out.Mode = ModeDriver
	default:
		out.Mode = ModeTest
	}
	return out
}

// holdsObservable says whether the environment observes every kind of state a
// precondition holds (it can't verify one it can't read).
func holdsObservable(r *resolver, ev *envEval, name string) bool {
	for _, h := range r.Holds(name) {
		if tok, _, ok := observeToken(h); ok && !ev.observes(tok) {
			return false
		}
	}
	return true
}

func (r *resolver) recognizable(c *Check, e *Environment) Runnability {
	ev := newEnvEval(r, e)
	var why []string
	add := func(what string, v Verdict) {
		for _, rs := range v.Reasons {
			why = append(why, what+rs)
		}
	}
	if c.Drive != nil {
		add("", ev.recognize(c.Drive))
	} else {
		why = append(why, "the check drives nothing: there is no span of a session to find it in")
	}
	if c.Expect != nil {
		add("expect: ", ev.recognize(c.Expect))
	}
	for _, w := range c.Without {
		add("without: ", ev.recognize(w))
	}
	if c.Given != "" && r.preconds[c.Given] != nil {
		// A value a binding supplies is in no page, so none is in a captured
		// session: a check that reads one can't be recognized.
		read := checkCaptures(c)
		for _, y := range r.Supplied(c.Given) {
			if read[y] {
				why = append(why, fmt.Sprintf("it reads `$%s`, which an environment's binding of %s supplies and no page shows: a captured session has no such value", y, c.Given))
			}
		}
		if !holdsObservable(r, ev, c.Given) {
			why = append(why, fmt.Sprintf("%s can't observe what %s holds", e.Name, c.Given))
		}
	}
	for _, cu := range c.Condition {
		if cu.Observed != nil {
			add("condition "+cu.Name+": ", ev.recognize(cu.Observed))
		}
	}
	if len(why) > 0 {
		return Runnability{Mode: ModeNone, RecognizeReasons: dedupe(why)}
	}
	return Runnability{Mode: ModeRecognize}
}

// Runs is the runnability of a check in the named environment.
func (l *Loaded) Runs(c *Check, env string) Runnability {
	e := l.r.envs[env]
	if e == nil {
		return Runnability{Mode: ModeNone, TestReasons: []string{"no environment " + env}}
	}
	return l.r.runnability(c, e)
}

// checkCaptures lists the captures a check's patterns read or bind.
func checkCaptures(c *Check) map[string]bool {
	out := map[string]bool{}
	visit := func(n *Node, _ bool) {
		for _, name := range capturesOfNode(n) {
			out[name] = true
		}
		for _, name := range interpCaptures(n) {
			out[name] = true
		}
		for _, w := range n.With {
			if w.Val != nil {
				if w.Val.Capture != "" {
					out[w.Val.Capture] = true
				}
				for _, u := range w.Val.Interp {
					out[u] = true
				}
			}
		}
		if n.Where != nil {
			for _, name := range n.Where.Caps {
				out[name] = true
			}
		}
	}
	walkNodes(c.Drive, visit)
	walkNodes(c.Expect, visit)
	for _, w := range c.Without {
		walkNodes(w, visit)
	}
	return out
}
