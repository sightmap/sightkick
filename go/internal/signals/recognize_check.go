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
	Verdict string `json:"verdict"`
	// Given says how the precondition fared where the span started: "held",
	// "not held" or "unobserved" ("" when the check has none).
	Given string `json:"given,omitempty"`
	// Why says what kept a span from counting or from being judged.
	Why      string    `json:"why,omitempty"`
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
	if c.Given != "" {
		read := checkCaptures(c)
		for _, y := range l.r.Supplied(c.Given) {
			if read[y] {
				why = append(why, fmt.Sprintf("it reads `$%s`, which an environment's binding of %s supplies and no page shows", y, c.Given))
			}
		}
	}
	for _, n := range append(append([]*Node{root}, c.Expect), c.Without...) {
		if n != nil {
			why = append(why, l.CanJudgeIn(rec, n)...)
		}
	}
	for _, cu := range c.Condition {
		if cu.Observed != nil {
			why = append(why, l.CanJudgeIn(rec, cu.Observed)...)
		}
	}
	if len(why) > 0 {
		rc.Status, rc.Reasons = RecRefused, dedupe(why)
		return rc
	}
	if rec.Dense() {
		return l.recognizeCheckDense(rec, c, rc)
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

// spanRecord is the record restricted to one match's window: from its first
// event to the person's next action (or the end of the record), with the page's
// samples untouched (a state is judged in a window of them). The same window the
// dense path uses: what the app did in answer to the last thing the drive did
// (the reload that follows a write) is part of it, and the page "settles" at its
// end, not at the end of the whole capture.
func spanRecord(rec *Record, m Match) *Record {
	sub := &Record{Start: m.StartAt, End: rec.End, Obs: rec.Obs, Cover: rec.Cover, byKey: rec.byKey, byKeyN: rec.byKeyN, prepared: rec.prepared}
	if m.First >= 0 {
		hi := m.Last + 1
		for i := hi; i < len(rec.Events); i++ {
			if userAction(rec.Events[i]) {
				sub.SettleAt = rec.Events[i].At
				break
			}
			hi = i + 1
		}
		sub.Events = rec.Events[m.First:hi]
	}
	if sub.End.Before(m.EndAt) {
		sub.End = m.EndAt
	}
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
		// What a recorder samples is for a change-driven capture, which can show
		// edges and held states (timeline.go).
		ok := len(l.canJudge(root, true)) == 0
		if c.Expect != nil && len(l.canJudge(c.Expect, true)) > 0 {
			ok = false
		}
		for _, w := range c.Without {
			if len(l.canJudge(w, true)) > 0 {
				ok = false
			}
		}
		for _, cu := range c.Condition {
			if cu.Observed != nil && len(l.canJudge(cu.Observed, true)) > 0 {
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

// ---------------------------------------------------------------------------
// natural experiments over a change-driven capture

// The unit of a natural experiment is an *occurrence of what the person did*:
// the drive's caused events (clicks, typed values, keys, navigations), found
// without looking at how the app answered. Then, for each:
//
//  1. The window runs from its first action to the person's next action (or
//     the end of the capture): what the app did in answer is judged inside it,
//     and the page "settles" at its end.
//  2. `given:` is judged at the start (the state in force at the first action).
//     A state the capture never covered is unobserved, never held.
//  3. The condition must be observed in the window, or the occurrence is not an
//     instance of this check at all (it is excluded, with the reason).
//  4. The whole drive is recognized from the first action. If the app did not
//     answer as the drive's signals say, the check fails: the drive is part of
//     what is judged (as `signals check` fails a drive step), not just the
//     `expect:`.
//  5. `expect:` and `without:` are judged over the window with the captures the
//     given and the drive bound.
//
// A text a person typed is the data of the occurrence: a `with: {text: ...}` in
// the check's drive is its example and doesn't pin it (freeTyped).
func (l *Loaded) recognizeCheckDense(rec *Record, c *Check, rc *RecCheck) *RecCheck {
	root := l.recRoot(c)
	anchors := l.recognize(rec, c.Drive, recOpts{only: -1, free: true, anchor: true}).Matches
	if len(anchors) == 0 {
		rc.Status, rc.Why = RecNone, "the drive's actions don't occur in this session"
		return rc
	}
	userIdx := func(after int) int {
		for i := after + 1; i < len(rec.Events); i++ {
			if userAction(rec.Events[i]) {
				return i
			}
		}
		return len(rec.Events)
	}
	for _, an := range anchors {
		hi := userIdx(an.Last)
		settle := rec.End
		if hi < len(rec.Events) {
			settle = rec.Events[hi].At
		}
		view := rec.windowed(settle)
		sp := RecSpan{StartMs: an.StartAt.Sub(rec.Start).Milliseconds(), EndMs: settle.Sub(rec.Start).Milliseconds(), First: an.First, Last: hi - 1}
		sp.Binds = map[string]string{}

		// 2. given, at the start.
		if c.Given != "" {
			g := l.recognize(view, root, recOpts{only: an.First, free: true, anchor: true, judgeLead: true, hi: hi})
			switch {
			case len(g.Matches) > 0:
				sp.Given = "held"
				for k, v := range g.Matches[0].Binds {
					sp.Binds[k] = v
				}
			case len(g.Unjudged) > 0:
				sp.Given, sp.Verdict, sp.Why = "unobserved", "unjudged", "given "+c.Given+" is unobserved: "+strings.Join(g.Unjudged, "; ")
				rc.Spans = append(rc.Spans, sp)
				continue
			default:
				sp.Given, sp.Verdict, sp.Why = "not held", "uncounted", "given "+c.Given+" did not hold where it started: "+g.Why
				rc.Spans = append(rc.Spans, sp)
				continue
			}
			rc.GivenHeld = true
		}

		// 3. condition, in the window.
		sub := spanView(view, an.First, hi)
		if len(c.Condition) == 0 {
			// A check that names no condition describes the app answering as it
			// should: a window in which the app was faulted (a declared condition
			// observed on a request the drive makes) is not an instance of it.
			if cu, ok := l.faulted(c, sub); ok {
				sp.Verdict = "uncounted"
				sp.Why = "the app was faulted (" + cu + "), which this check doesn't run under: no condition declared"
				rc.Spans = append(rc.Spans, sp)
				continue
			}
		}
		if probs := l.conditionProblems(c, sub, nil); len(probs) > 0 {
			sp.Verdict, sp.Problems = "uncounted", probs
			sp.Why = "condition " + rc.Condition + " did not occur in the window: " + probs[0].Want
			for _, pr := range probs {
				if pr.Saw != "" && strings.Contains(pr.Want, "recognizable") {
					sp.Verdict, sp.Why = "unjudged", pr.Saw
				}
			}
			rc.Spans = append(rc.Spans, sp)
			continue
		}
		sp.Counted = true

		// 4. the drive, as the app answered it.
		d := l.recognize(view, root, recOpts{only: an.First, free: true, pace: true, hi: hi})
		if len(d.Matches) == 0 {
			if len(d.Unjudged) > 0 {
				sp.Verdict, sp.Why = "unjudged", strings.Join(d.Unjudged, "; ")
				sp.Problems = []Problem{{Phase: "drive", Element: c.Drive.Describe(), Want: strings.Join(d.Unjudged, "; "), Unjudged: true}}
			} else {
				sp.Verdict = "fail"
				sp.Problems = []Problem{{Phase: "drive", Element: driveName(c), Want: "the app to answer as " + driveName(c) + " says", Saw: d.Why}}
			}
			rc.Spans = append(rc.Spans, sp)
			continue
		}
		scope := map[string]Value{}
		for k, v := range d.Matches[0].Binds {
			sp.Binds[k] = v
			scope[k] = str(v)
		}
		sp.EndMs = d.Matches[0].EndAt.Sub(rec.Start).Milliseconds()

		// 5. expect and without, over the window.
		j := l.JudgeWith(c, sub, scope)
		var real, unjudged []Problem
		for _, pr := range j.Problems {
			if pr.Phase == "condition" {
				continue
			}
			if pr.Unjudged {
				unjudged = append(unjudged, pr)
			} else {
				real = append(real, pr)
			}
		}
		switch {
		case len(real) > 0:
			sp.Verdict, sp.Problems = "fail", append(real, unjudged...)
		case len(unjudged) > 0:
			sp.Verdict, sp.Problems = "unjudged", unjudged
			sp.Why = unjudged[0].Want
		default:
			sp.Verdict = "pass"
		}
		rc.Spans = append(rc.Spans, sp)
	}

	rc.Status = RecNone
	counted, unjudged := 0, 0
	for _, sp := range rc.Spans {
		if sp.Counted {
			counted++
		}
		if sp.Verdict == "unjudged" {
			unjudged++
		}
	}
	switch {
	case counted > 0:
		rc.Status = RecMatched
	case unjudged > 0:
		rc.Status = RecUnobserved
		for _, sp := range rc.Spans {
			if sp.Verdict == "unjudged" {
				rc.Reasons = append(rc.Reasons, sp.Why)
			}
		}
		rc.Reasons = dedupe(rc.Reasons)
	default:
		rc.Status = RecNone
		rc.Why = fmt.Sprintf("the drive occurs %d time(s), but none is an instance: %s", len(rc.Spans), rc.Spans[0].Why)
	}
	return rc
}

func driveName(c *Check) string {
	if c.Drive.Kind == KSignal {
		return c.Drive.Name
	}
	var names []string
	walkNodes(c.Drive, func(x *Node, _ bool) {
		if x.Kind == KSignal {
			names = append(names, x.Name)
		}
	})
	if len(names) > 0 {
		return strings.Join(names, " then ")
	}
	return c.Drive.Describe()
}

// windowed is the record with its settled page (and the end of every wait) at
// t: a window of a session ends at the person's next action.
func (r *Record) windowed(t time.Time) *Record {
	v := *r
	v.SettleAt, v.prepared = t, true
	return &v
}

// spanView is the record restricted to the events [first, hi) of a window.
func spanView(view *Record, first, hi int) *Record {
	sub := *view
	sub.Events = view.Events[first:hi]
	return &sub
}

// conditionProblems are the problems of a check's conditions in a record: each
// condition's `observed:` must be recognized in it.
func (l *Loaded) conditionProblems(c *Check, rec *Record, scope map[string]Value) []Problem {
	// A condition is *observed*: a fault the log shows or doesn't, over the whole
	// window. The log is complete, so there is nothing to wait out.
	whole := *rec
	whole.SettleAt = time.Time{}
	rec = &whole
	var out []Problem
	for _, cu := range c.Condition {
		if cu.Observed == nil {
			continue
		}
		res := l.RecognizeWith(rec, cu.Observed, scope)
		switch {
		case len(res.Matches) > 0:
		case len(res.Unjudged) > 0:
			out = append(out, Problem{Phase: "condition", Element: cu.Describe(), Want: "observed: " + describeObserved(cu.Observed) + " to be recognizable", Saw: strings.Join(res.Unjudged, "; ")})
		default:
			out = append(out, Problem{Phase: "condition", Element: cu.Describe(), Want: "observed: " + describeObserved(cu.Observed) + " in what the drive did", Saw: res.Why + ": the environment's binding did not cause it"})
		}
	}
	return out
}

// faulted says whether, in the window, some declared condition (one whose only
// parameter is a request) was observed on a request the check's drive makes.
func (l *Loaded) faulted(c *Check, rec *Record) (string, bool) {
	reqs := l.requestsOf(c.Drive, map[string]bool{})
	for _, cd := range l.Doc.Conditions {
		if len(cd.Params) != 1 || cd.Params[0] != "request" {
			continue
		}
		for _, rq := range reqs {
			obs, err := l.instantiate(cd, map[string]string{"request": rq})
			if err != nil || obs == nil {
				continue
			}
			if res := l.RecognizeWith(rec, obs, nil); len(res.Matches) > 0 {
				return fmt.Sprintf("%s(request=%s)", cd.Name, rq), true
			}
		}
	}
	return "", false
}

// requestsOf names the corpus requests a pattern's responses and requests are
// about, through the signals it refers to.
func (l *Loaded) requestsOf(n *Node, seen map[string]bool) []string {
	var out []string
	walkNodes(n, func(x *Node, _ bool) {
		switch x.Kind {
		case KResponse, KRequest:
			if x.Query != nil && len(x.Query.Parts) > 0 && !x.Query.Wild {
				out = appendUnique(out, x.Query.Parts[0].Name)
			}
		case KSignal:
			if sg := l.r.sigs[x.Name]; sg != nil && !seen[x.Name] {
				seen[x.Name] = true
				for _, r := range l.requestsOf(sg.Match, seen) {
					out = appendUnique(out, r)
				}
			}
		}
	})
	return out
}

// instantiate is a condition's `observed:` with its parameters given.
func (l *Loaded) instantiate(cd *Condition, values map[string]string) (*Node, error) {
	n, ds := l.r.parseObserved(cd, func(name string) string { return values[name] })
	for _, d := range ds {
		if d.Severity == "error" {
			return nil, fmt.Errorf("%s", d.Message)
		}
	}
	return n, nil
}
