package signals

import (
	"fmt"
	"strings"
	"time"
)

// Recognizing a check over a record that already happened: a natural
// experiment (dok §19). The check's drive is found in the record, its `given:`
// must hold where the drive starts (the precondition's states are judged on the
// page as it was at the span's first event), and a condition counts the span
// only if its `observed:` occurs inside it. What `expect:` and `without:` say is
// judged over that span.

// RecSpan is one occurrence of a check's drive.
type RecSpan struct {
	StartMs int64             `json:"start_ms"`
	EndMs   int64             `json:"end_ms"`
	First   int               `json:"first"`
	Last    int               `json:"last"`
	Binds   map[string]string `json:"binds,omitempty"`
	// Counted: the given held at the start and every condition was observed.
	Counted bool `json:"counted"`
	// Verdict is pass or fail for a counted span (what `expect:` and `without:`
	// say over it), "uncounted" for the rest.
	Verdict  string    `json:"verdict"`
	Problems []Problem `json:"problems,omitempty"`
}

// RecCheck is one check's recognition over a record.
type RecCheck struct {
	Name      string `json:"name"`
	Given     string `json:"given,omitempty"`
	Condition string `json:"condition,omitempty"`
	// Status is matched (at least one counted span), none (the drive isn't
	// there, or no occurrence of it starts from the given or runs under the
	// condition), not recognizable or unobserved.
	Status  string    `json:"status"`
	Spans   []RecSpan `json:"spans,omitempty"`
	Reasons []string  `json:"reasons,omitempty"`
	Why     string    `json:"why,omitempty"`
	// GivenHeld says the check's given was recognized at the start of some
	// occurrence of its drive.
	GivenHeld bool `json:"given_held,omitempty"`
}

// recRoot is the pattern recognizing a check's drive starts from its `given:`:
// the precondition's states lead, then the drive.
func (l *Loaded) recRoot(c *Check) *Node {
	holds := l.r.Holds(c.Given)
	if len(holds) == 0 {
		return c.Drive
	}
	kids := append(append([]*Node(nil), holds...), c.Drive)
	return &Node{Pos: c.Pos, Kind: KSeq, Children: kids}
}

// RecognizeCheck finds a check in a record.
func (l *Loaded) RecognizeCheck(rec *Record, c *Check) *RecCheck {
	rc := &RecCheck{Name: c.Name, Given: c.Given}
	var conds []string
	for _, cu := range c.Condition {
		conds = append(conds, cu.Describe())
	}
	rc.Condition = strings.Join(conds, ", ")
	if c.Drive == nil {
		rc.Status, rc.Reasons = RecRefused, []string{"the check drives nothing"}
		return rc
	}
	root := l.recRoot(c)
	var why []string
	for _, n := range append(append([]*Node{root}, c.Expect), c.Without...) {
		if n != nil {
			why = append(why, l.CanJudge(n)...)
		}
	}
	for _, cu := range c.Condition {
		if cu.Observed != nil {
			why = append(why, l.CanJudge(cu.Observed)...)
		}
	}
	if len(why) > 0 {
		rc.Status, rc.Reasons = RecRefused, dedupe(why)
		return rc
	}
	res := l.Recognize(rec, root)
	if len(res.Matches) == 0 {
		if len(res.Unjudged) > 0 {
			rc.Status, rc.Reasons = RecUnobserved, res.Unjudged
			return rc
		}
		rc.Status, rc.Why = RecNone, res.Why
		// The drive alone may be there, started from something else.
		if c.Given != "" {
			if alone := l.Recognize(rec, c.Drive); len(alone.Matches) > 0 {
				rc.Why = fmt.Sprintf("the drive occurs %d time(s), but given %s did not hold where it started: %s", len(alone.Matches), c.Given, res.Why)
			}
		}
		return rc
	}
	rc.GivenHeld = true
	idx := map[*Event]int{}
	for i, e := range rec.Events {
		idx[e] = i
	}
	for _, m := range res.Matches {
		sp := RecSpan{StartMs: m.StartAt.Sub(rec.Start).Milliseconds(), EndMs: m.EndAt.Sub(rec.Start).Milliseconds(), First: m.First, Last: m.Last, Binds: m.Binds}
		sub := spanRecord(rec, m)
		scope := map[string]Value{}
		for k, v := range m.Binds {
			scope[k] = str(v)
		}
		j := l.JudgeWith(c, sub, scope)
		var conditionMissing bool
		for _, p := range j.Problems {
			if p.Phase == "condition" {
				conditionMissing = true
			}
		}
		switch {
		case conditionMissing:
			sp.Verdict = "uncounted"
			for _, p := range j.Problems {
				if p.Phase == "condition" {
					sp.Problems = append(sp.Problems, p)
				}
			}
		case len(j.Problems) == 0:
			sp.Counted, sp.Verdict = true, "pass"
		default:
			sp.Counted, sp.Verdict, sp.Problems = true, "fail", j.Problems
			for _, p := range j.Problems {
				if p.Unjudged {
					sp.Verdict = "unjudged"
				}
			}
		}
		rc.Spans = append(rc.Spans, sp)
	}
	rc.Status = RecNone
	for _, sp := range rc.Spans {
		if sp.Counted {
			rc.Status = RecMatched
		}
	}
	if rc.Status == RecNone {
		rc.Why = "the drive occurs, but no occurrence runs under " + rc.Condition + ": " + rc.Spans[0].Problems[0].Want
	}
	return rc
}

// spanRecord is the record restricted to one match's events, with the page's
// samples untouched (a state is judged in a window of them).
func spanRecord(rec *Record, m Match) *Record {
	sub := &Record{Start: m.StartAt, End: rec.End, Obs: rec.Obs}
	if m.First >= 0 {
		sub.Events = rec.Events[m.First : m.Last+1]
	}
	if sub.End.Before(m.EndAt) {
		sub.End = m.EndAt
	}
	_ = time.Time{}
	return sub
}

// RecognizeChecks finds the named checks (default: all) in a record.
func (l *Loaded) RecognizeChecks(rec *Record, names ...string) ([]*RecCheck, error) {
	var out []*RecCheck
	if len(names) == 0 {
		for _, c := range l.Doc.Checks {
			out = append(out, l.RecognizeCheck(rec, c))
		}
		return out, nil
	}
	for _, n := range names {
		c := l.CheckNamed(n)
		if c == nil {
			return nil, fmt.Errorf("no check %q", n)
		}
		out = append(out, l.RecognizeCheck(rec, c))
	}
	return out, nil
}

// CheckWatchRoots are the patterns a recorder must sample for the checks:
// their given's states and their conditions' observed patterns.
func (l *Loaded) checkRoots() []*Node {
	var roots []*Node
	for _, c := range l.Doc.Checks {
		if c.Drive == nil {
			continue
		}
		root := l.recRoot(c)
		ok := len(l.CanJudge(root)) == 0
		if c.Expect != nil && len(l.CanJudge(c.Expect)) > 0 {
			ok = false
		}
		for _, w := range c.Without {
			if len(l.CanJudge(w)) > 0 {
				ok = false
			}
		}
		for _, cu := range c.Condition {
			if cu.Observed != nil && len(l.CanJudge(cu.Observed)) > 0 {
				ok = false
			}
		}
		if !ok {
			continue
		}
		roots = append(roots, root)
		if c.Expect != nil {
			roots = append(roots, c.Expect)
		}
		roots = append(roots, c.Without...)
		for _, cu := range c.Condition {
			if cu.Observed != nil {
				roots = append(roots, cu.Observed)
			}
		}
	}
	return roots
}

// Render prints a check's recognition for a person.
func (rc *RecCheck) Render(w func(string, ...any)) {
	head := rc.Name
	if rc.Given != "" {
		head += "  given " + rc.Given
	}
	if rc.Condition != "" {
		head += "  condition " + rc.Condition
	}
	switch rc.Status {
	case RecMatched:
		counted := 0
		for _, sp := range rc.Spans {
			if sp.Counted {
				counted++
			}
		}
		w("\n%s: %d span(s) counted\n", head, counted)
		for _, sp := range rc.Spans {
			var bs []string
			for _, k := range sortedMapKeys(sp.Binds) {
				bs = append(bs, "$"+k+"="+sp.Binds[k])
			}
			label := sp.Verdict
			if !sp.Counted {
				label = "not counted"
			}
			span := "settled page"
			if sp.First >= 0 {
				span = fmt.Sprintf("events %d–%d", sp.First, sp.Last)
			}
			w("  %.2fs–%.2fs  %s  %s  %s\n", float64(sp.StartMs)/1000, float64(sp.EndMs)/1000, span, label, strings.Join(bs, " "))
			for _, p := range sp.Problems {
				w("    %s\n", strings.ReplaceAll(p.Format(), "\n", "\n    "))
			}
		}
		if rc.GivenHeld && rc.Given != "" {
			w("  given %s held where the drive started\n", rc.Given)
		}
	default:
		w("\n%s: %s\n", head, rc.Status)
		for _, why := range rc.Reasons {
			w("  %s\n", why)
		}
		if rc.Why != "" {
			w("  %s\n", rc.Why)
		}
	}
}
