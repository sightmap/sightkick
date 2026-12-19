package signals

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// A check is drive plus judge (dok §6, §14). Check runs the drive with the
// Runner, records what the drive did and what the page showed, and then judges
// that Record: the driven signals' own expectations (the Runner already did),
// the check's `expect:` by recognition, and its `without:` signals over the
// whole span.

// Check statuses.
const (
	StatusPass  = "pass"
	StatusFail  = "fail"  // the app didn't behave as the check says
	StatusError = "error" // the check couldn't be judged: it says why
	StatusXFail = "xfail" // failed, and the check says it is expected to
	StatusXPass = "xpass" // passed, though the check says it is expected to fail
	// StatusSkip: the environment lint says the check can't run in the environment it was asked to
	// run in (it needs something that environment can't cause or arm). That is the environment's
	// limit, declared, not the app's failure and not the check's: it never fails a run.
	StatusSkip = "skip"
)

// Problem is one element of a check that didn't hold.
type Problem struct {
	// Phase is where: setup, precondition, condition, drive, expect or without.
	// A setup, precondition or condition problem is an error: the check wasn't
	// driven under what it says (dok §19).
	Phase   string `json:"phase"`
	Element string `json:"element"`
	Want    string `json:"want,omitempty"`
	Saw     string `json:"saw,omitempty"`
	// Unjudged marks a problem that is the check's, not the app's: it couldn't
	// be judged.
	Unjudged bool `json:"unjudged,omitempty"`
}

// CheckResult is the outcome of one check.
type CheckResult struct {
	Name     string    `json:"name"`
	Status   string    `json:"status"`
	Problems []Problem `json:"problems,omitempty"`
	XFail    string    `json:"xfail,omitempty"`
	Ms       int64     `json:"ms"`
	// Drive is the driven run's trace.
	Drive *Trace `json:"drive,omitempty"`
	// Matches counts the matches of the check's `expect:` in the record.
	Matches int `json:"matches,omitempty"`
	// Setup says what the bindings did before the drive.
	Setup []string `json:"setup,omitempty"`
	// Record is what the drive did and the page showed, as it was judged. It can
	// be recognized again later (`sightkick signals recognize --record`).
	Record *Record `json:"record,omitempty"`
}

// Failed says whether the result should make a run exit non-zero: a failure,
// an error, or an expected failure that didn't happen.
func (r *CheckResult) Failed() bool {
	return r.Status == StatusFail || r.Status == StatusError || r.Status == StatusXPass
}

// Line is the one-line report.
func (r *CheckResult) Line() string {
	mark := map[string]string{StatusPass: "✓ pass ", StatusFail: "✗ fail ", StatusError: "! error", StatusXFail: "~ xfail", StatusXPass: "✗ xpass", StatusSkip: "- skip "}[r.Status]
	line := fmt.Sprintf("%s %s (%.1fs)", mark, r.Name, float64(r.Ms)/1000)
	switch r.Status {
	case StatusXPass:
		return line + " — expected to fail (" + r.XFail + "), but passed: remove `xfail:`"
	case StatusXFail:
		line += " — expected: " + r.XFail
	}
	for _, p := range r.Problems {
		line += "\n    " + p.Format()
	}
	return line
}

// Format renders a problem for a person.
func (p Problem) Format() string {
	if p.Unjudged {
		return fmt.Sprintf("can't judge %s: %s", p.Element, p.Want)
	}
	s := p.Phase + ": " + p.Element
	if p.Phase == "precondition" || p.Phase == "condition" {
		s = p.Phase + " not met: " + p.Element
	}
	if p.Want != "" {
		s += "\n      want: " + strings.ReplaceAll(p.Want, "\n", "\n            ")
	}
	if p.Saw != "" {
		s += "\n      saw:  " + strings.ReplaceAll(p.Saw, "\n", "\n            ")
	}
	return s
}

// statusOf says how a check went. A problem that is the check's own (it
// couldn't be judged, or couldn't be set up) is an error, never an expected
// failure: xfail covers what the app does, not what the checker can't see.
func checkStatus(problems []Problem, xfail string) string {
	st := StatusPass
	for i, p := range problems {
		if p.Unjudged || p.Phase == "setup" || p.Phase == "precondition" || p.Phase == "condition" {
			return StatusError
		}
		if i == 0 {
			st = StatusFail
		}
	}
	if xfail != "" {
		switch st {
		case StatusPass:
			return StatusXPass
		case StatusFail:
			return StatusXFail
		}
	}
	return st
}

// RunsIn is the runnability verdict for a check in an environment (the table
// `signals lint` prints): whether the check can be run there as a test, with
// the reasons when it can't. A `--on` run skips a check that can't be tested.
func (l *Loaded) RunsIn(c *Check, env string) Verdict {
	e := l.r.envs[env]
	if e == nil {
		return no("no environment " + env)
	}
	run := l.r.runnability(c, e)
	if run.Test() {
		return Verdict{OK: true, Notes: run.Notes}
	}
	return Verdict{Reasons: run.TestReasons}
}

// EnvPlatform is what an environment drives: "web" unless it says "ios".
func (l *Loaded) EnvPlatform(env string) string {
	if e := l.r.envs[env]; e != nil && e.Platform != "" {
		return e.Platform
	}
	return PlatformWeb
}

// Judgement is what judging a record found.
type Judgement struct {
	Problems []Problem
	Matches  int // of the check's `expect:`
}

// Judge applies a check's `expect:` and `without:` to a record. It does not
// know whether the record came from a drive. A check that can't be judged says
// so, as a problem marked Unjudged, rather than passing.
func (l *Loaded) Judge(chk *Check, rec *Record) *Judgement { return l.JudgeWith(chk, rec, nil) }

// JudgeWith is Judge with captures already in scope: what the check's `given:`
// yielded and what its drive bound. They are the values `expect:` and
// `without:` read.
func (l *Loaded) JudgeWith(chk *Check, rec *Record, scope map[string]Value) *Judgement {
	j := &Judgement{}
	j.Problems = append(j.Problems, l.conditionProblems(chk, rec, scope)...)
	if chk.Expect != nil {
		desc := describeExpect(chk.Expect)
		res := l.RecognizeWith(rec, chk.Expect, scope)
		switch {
		case len(res.Matches) > 0:
			j.Matches = len(res.Matches)
		case len(res.Unjudged) > 0:
			j.Problems = append(j.Problems, Problem{Phase: "expect", Element: desc, Want: strings.Join(res.Unjudged, "; "), Unjudged: true})
		default:
			j.Problems = append(j.Problems, Problem{Phase: "expect", Element: desc, Want: "a match of " + desc + " in what the drive did", Saw: res.Why})
		}
	}
	// What a `without:` forbids is shown absent by a log that is complete over the
	// span: a wait cut short by the user's next action is the business of
	// `expect:`, which waits for something to happen, not of absence.
	whole := *rec
	whole.SettleAt = time.Time{}
	for _, w := range chk.Without {
		name := describeExpect(w)
		var res *Recognition
		if w.Kind == KSignal {
			res = l.recognizeSignalWith(&whole, w.Name, scope)
		} else {
			res = l.RecognizeWith(&whole, w, scope)
		}
		switch {
		case len(res.Matches) > 0:
			mt := res.Matches[0]
			saw := "it matched"
			if len(mt.Events) > 0 {
				var ds []string
				for _, e := range mt.Events {
					ds = append(ds, e.Desc)
				}
				saw = strings.Join(ds, "; ")
			}
			if n := len(res.Matches); n > 1 {
				saw += fmt.Sprintf(" (and %d more)", n-1)
			}
			j.Problems = append(j.Problems, Problem{Phase: "without", Element: name, Want: "no match of " + name + " during the drive", Saw: saw})
		case len(res.Unjudged) > 0:
			// Absence can't be shown by a trace that didn't observe what the
			// signal is about.
			j.Problems = append(j.Problems, Problem{Phase: "without", Element: name, Want: strings.Join(res.Unjudged, "; "), Unjudged: true})
		}
	}
	return j
}

func describeExpect(n *Node) string {
	if n.Kind == KSignal {
		return n.Name
	}
	return describeObserved(n)
}

// describeObserved renders an inline pattern for reports: its head and, for a
// composite, what it is made of.
func describeObserved(n *Node) string {
	if n == nil {
		return ""
	}
	if !n.Kind.isComposite() {
		return n.Describe()
	}
	var parts []string
	for _, c := range n.Children {
		parts = append(parts, describeObserved(c))
	}
	return string(n.Kind) + " [" + strings.Join(parts, ", ") + "]"
}

// HoldWatches are the reads of the states the check's patterns ask to `hold:`.
func (l *Loaded) HoldWatches(chk *Check) []Watch {
	var out []Watch
	seen := map[string]bool{}
	sigs := map[string]bool{}
	var visit func(n *Node)
	visit = func(n *Node) {
		walkNodes(n, func(x *Node, _ bool) {
			if x.Kind == KSignal {
				if sg := l.r.sigs[x.Name]; sg != nil && !sigs[x.Name] {
					sigs[x.Name] = true
					visit(sg.Match)
				}
				return
			}
			if x.Kind != KState || x.Hold == nil {
				return
			}
			if w, ok := stateWatch(x.State); ok && !seen[w.Key] {
				seen[w.Key] = true
				out = append(out, w)
			}
		})
	}
	if chk.Expect != nil {
		visit(chk.Expect)
	}
	for _, w := range chk.Without {
		visit(w)
	}
	for _, cu := range chk.Condition {
		if cu.Observed != nil {
			visit(cu.Observed)
		}
	}
	return out
}

// sampleHolds reads the states a check asks to hold, and only those, again and
// again for as long as the longest hold lasts, once the page has settled. The
// rounds of the settle read every watched query and are too far apart to show
// half a second of a state (a hold's window opens at a read and has to be read
// through to its end); a read of the few states that must hold is as quick as
// the driver's own `--for` polling.
func (c *Checker) sampleHolds(ws []Watch, d time.Duration, rec *Record) {
	if len(ws) == 0 || d <= 0 {
		return
	}
	r := c.R
	end := r.Now().Add(d)
	for {
		for _, w := range ws {
			if rows, err := readWatch(r.B, w); err == nil {
				rec.Sample(w.Key, r.Now(), rows)
			}
		}
		if !r.Now().Before(end) {
			return
		}
		r.Sleep(r.Poll)
	}
}

// LongestHold is the longest `hold:` any state of the check's `expect:`,
// `without:` and conditions asks for, through the signals they name.
func (l *Loaded) LongestHold(chk *Check) time.Duration {
	var longest time.Duration
	seen := map[string]bool{}
	var visit func(n *Node)
	visit = func(n *Node) {
		walkNodes(n, func(x *Node, _ bool) {
			if x.Kind == KSignal {
				if sg := l.r.sigs[x.Name]; sg != nil && !seen[x.Name] {
					seen[x.Name] = true
					visit(sg.Match)
				}
				return
			}
			if x.Hold != nil && x.Hold.Dur > longest {
				longest = x.Hold.Dur
			}
		})
	}
	if chk.Expect != nil {
		visit(chk.Expect)
	}
	for _, w := range chk.Without {
		visit(w)
	}
	for _, cu := range chk.Condition {
		if cu.Observed != nil {
			visit(cu.Observed)
		}
	}
	return longest
}

// CheckWatches are the reads a check needs while it drives, so that the states
// its `expect:` and `without:` mention can be judged: the driver's own states
// are judged by the driver.
func (l *Loaded) CheckWatches(chk *Check) []Watch {
	roots := []*Node{}
	if chk.Expect != nil {
		roots = append(roots, chk.Expect)
	}
	for _, w := range chk.Without {
		roots = append(roots, w)
	}
	for _, cu := range chk.Condition {
		if cu.Observed != nil {
			roots = append(roots, cu.Observed)
		}
	}
	return l.Watches(roots...)
}

// Checker runs checks against a live session.
type Checker struct {
	R *Runner
	// Sampler makes a second connection to the session for the watcher that
	// samples the page while the drive runs. Without it the page is sampled
	// only once the drive has settled.
	Sampler func() Backend
	Env     string
	// Settle bounds how long the page is given to stop changing after the
	// drive. Default DefaultWait.
	Settle time.Duration
	// On, when set, is the environment every check runs in instead of its own `env:`: the same
	// checks against another platform. A check the environment can't perform is skipped.
	On string
}

// envOf is the environment a check runs in.
func (c *Checker) envOf(chk *Check) string {
	if c.On != "" {
		return c.On
	}
	return c.R.L.EnvOf(chk)
}

// CheckNamed finds a check by name.
func (l *Loaded) CheckNamed(name string) *Check {
	for _, c := range l.Doc.Checks {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Run sets the app up (the environment's bindings, then verification), drives
// the check, and judges what happened.
func (c *Checker) Run(chk *Check) *CheckResult {
	r := c.R
	r.defaults()
	l := r.L
	started := r.Now()
	res := &CheckResult{Name: chk.Name, XFail: chk.XFail}
	finish := func(problems ...Problem) *CheckResult {
		res.Problems = append(res.Problems, problems...)
		res.Ms = r.Now().Sub(started).Milliseconds()
		res.Status = checkStatus(res.Problems, chk.XFail)
		return res
	}
	setup := func(err error) *CheckResult {
		return finish(Problem{Phase: "setup", Element: chk.Name, Want: err.Error()})
	}

	// The environment lint's answer comes first: a check the environment can't
	// perform is skipped, whatever else it would have said.
	if c.On != "" {
		if v := l.RunsIn(chk, c.On); !v.OK {
			res.Status = StatusSkip
			res.Problems = []Problem{{Phase: "setup", Element: chk.Name, Want: "can't run in " + c.On + ": " + strings.Join(v.Reasons, "; ")}}
			res.Ms = r.Now().Sub(started).Milliseconds()
			return res
		}
	}

	// What can't be judged is said before anything is driven.
	var unj []Problem
	if chk.Expect != nil {
		if why := l.CanJudge(chk.Expect); len(why) > 0 {
			unj = append(unj, Problem{Phase: "expect", Element: describeExpect(chk.Expect), Want: strings.Join(why, "; "), Unjudged: true})
		}
	}
	for _, w := range chk.Without {
		if why := l.CanJudge(w); len(why) > 0 {
			unj = append(unj, Problem{Phase: "without", Element: describeExpect(w), Want: strings.Join(why, "; "), Unjudged: true})
		}
	}
	for _, cu := range chk.Condition {
		if cu.Observed != nil {
			if why := l.CanJudge(cu.Observed); len(why) > 0 {
				unj = append(unj, Problem{Phase: "condition", Element: cu.Describe(), Want: strings.Join(why, "; "), Unjudged: true})
			}
		}
	}
	if len(unj) > 0 {
		return finish(unj...)
	}

	// Set up: reset, establish the precondition, cause the conditions, and
	// verify what the precondition holds. Not meeting it is an error, not a fail.
	env := c.envOf(chk)
	r.Viewport = l.EnvViewport(env)
	su := r.Setup(env, chk.Given, chk.Condition)
	defer r.Teardown(su)
	res.Setup = su.Notes
	if len(su.Problems) > 0 {
		return finish(su.Problems...)
	}

	// A check with no drive judges the page as the setup left it: its `expect:` is read from
	// the settled page (how a look is checked, in the state its `given:` establishes).
	var plan *Plan
	if chk.Drive != nil {
		drive := *chk.Drive
		var err error
		plan, err = InvertDrive(l, "check "+chk.Name, &drive, Options{Env: env, Captures: su.Captures})
		if err != nil {
			return setup(err)
		}
	} else {
		plan = &Plan{Frame: newFrame("", nil)}
	}

	rec := NewRecord(r.Now())
	// The page the drive begins on is where `{at: VIEW}` reads before the drive
	// has navigated anywhere: a `url:` binding landed it (setup's load isn't the
	// drive's). A driver that keeps the page's navigation log reads it together
	// with the log's start (Runner.OnLanded), so a route change right after the
	// setup is in the log and not lost to an older URL; otherwise it is read here.
	_, logs := r.B.(NavigationLog)
	if chk.Drive != nil && logs {
		r.OnLanded = func(u string) { rec.Add(landedEvent(l, rec.Start, u)) }
	} else if page, err := r.B.Page(); err == nil && page.URL != "" {
		rec.Add(landedEvent(l, rec.Start, page.URL))
	}
	r.OnAct = func(e *Event) { rec.Add(e) }
	r.navLog, r.acts = nil, nil
	defer func() { r.OnAct, r.OnLanded, r.navLog = nil, nil, nil }()
	net0, con0 := r.cursorNow()
	watches := l.CheckWatches(chk)
	smp := c.startSampler(watches, rec)
	tr := &Trace{OK: true}
	if chk.Drive != nil {
		tr = r.Run(plan)
		res.Drive = tr
	}
	smp.stop()
	if tr.OK {
		c.settle(watches, rec, net0)
		c.sampleHolds(l.HoldWatches(chk), l.LongestHold(chk), rec)
	}
	// What the page did to its own history after the drive's last step (a
	// redirect the drive didn't wait for) is part of what it showed.
	r.drainNavigations()
	if es, err := r.B.Network(); err == nil {
		var keep []NetEntry
		for _, e := range es {
			if e.Index >= net0 {
				keep = append(keep, e)
			}
		}
		rec.AddNetwork(l.Corpus, keep)
	}
	if cs, err := r.B.Console(); err == nil {
		var keep []ConsoleEntry
		for _, e := range cs {
			if e.Index >= con0 {
				keep = append(keep, e)
			}
		}
		rec.AddConsole(keep)
	}
	rec.Seal()
	res.Record = rec

	// What the check's patterns read: what the precondition yielded and what
	// its drive bound.
	scope := map[string]Value{}
	for k, v := range su.Captures {
		scope[k] = v
	}
	for k, v := range plan.Frame.Vars {
		scope[k] = v
	}
	j := l.JudgeWith(chk, rec, scope)
	res.Matches = j.Matches
	// A condition that didn't happen is the root cause of a drive that then
	// failed waiting for it: say it first.
	var conds, rest []Problem
	for _, p := range j.Problems {
		if p.Phase == "condition" {
			conds = append(conds, p)
		} else {
			rest = append(rest, p)
		}
	}
	if !tr.OK {
		f := tr.Failure
		p := Problem{Phase: "drive", Element: tr.Signal}
		if f != nil {
			p.Element, p.Want, p.Saw = f.Signal+": "+f.Element, f.Want, f.Saw
			if p.Want == "" && p.Saw == "" {
				p.Want = f.Message
			}
		}
		return finish(append(conds, p)...)
	}
	return finish(append(conds, rest...)...)
}

// ---------------------------------------------------------------------------
// sampling the page

// sampler reads the watched queries again and again while the drive runs, on
// a connection of its own, so the record holds what the page showed between
// the driver's steps.
type sampler struct {
	done chan struct{}
	wg   sync.WaitGroup
}

func (c *Checker) startSampler(watches []Watch, rec *Record) *sampler {
	s := &sampler{done: make(chan struct{})}
	if c.Sampler == nil || len(watches) == 0 {
		return s
	}
	b := c.Sampler()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			for _, w := range watches {
				select {
				case <-s.done:
					return
				default:
				}
				t0 := time.Now()
				rows, err := readWatch(b, w)
				if err != nil {
					rec.noteReadErr(w, err)
					continue // the page may be mid-navigation: no sample
				}
				t1 := time.Now()
				rec.Sample(w.Key, t0.Add(t1.Sub(t0)/2), rows)
			}
		}
	}()
	return s
}

func (s *sampler) stop() {
	close(s.done)
	s.wg.Wait()
}

// quietFor is how long the network must have been silent, at the end of a
// drive, before the page is taken to have settled: an app answers a response
// with a request of its own (a write is followed by a reload of the list), and
// that request starts a few ms after the response arrives.
const quietFor = 250 * time.Millisecond

// settle samples the watched queries until the page has stopped changing and
// the app has stopped talking (dok §14): two rounds in a row agree, no request
// is still waiting for its answer, and the last network activity is at least
// quietFor old. Otherwise a drive that ends the moment a response is observed
// is recorded before the app has rendered it, or before the request that
// follows it has been answered. The time is bounded: a request that never
// answers (a network failure) ends the wait at the limit. The last round is
// the settled page.
func (c *Checker) settle(watches []Watch, rec *Record, net0 int) {
	if len(watches) == 0 {
		return
	}
	limit := c.Settle
	if limit == 0 {
		limit = DefaultWait
	}
	r := c.R
	deadline := r.Now().Add(limit)
	var prev [][]map[string]string
	var prevRead []bool
	for {
		cur := make([][]map[string]string, len(watches))
		read := make([]bool, len(watches))
		for i, w := range watches {
			rows, err := readWatch(r.B, w)
			if err != nil {
				rec.noteReadErr(w, err)
				continue
			}
			cur[i], read[i] = rows, true
			rec.Sample(w.Key, r.Now(), rows)
		}
		// Two rounds agree only when each read succeeded: a failed read leaves no
		// rows, the same as an observed absence or another failed read, and would
		// settle a page whose storage isn't readable yet (a navigation).
		same := prev != nil
		for i := range cur {
			if prev != nil && (!read[i] || !prevRead[i] || !rowsEqual(prev[i], cur[i])) {
				same = false
			}
		}
		if same && c.quiet(net0) || r.Now().After(deadline) {
			return
		}
		prev, prevRead = cur, read
		r.Sleep(r.Poll)
	}
}

// quiet says whether the app has stopped talking to the network since the
// drive began: no request the corpus names is waiting for an answer, and none
// was answered in the last quietFor. Requests the corpus doesn't name (assets,
// sockets) can't be part of a match, so they aren't waited for. A log that
// can't be read counts as quiet (the drive's own reads of it would have failed
// already).
func (c *Checker) quiet(net0 int) bool {
	es, err := c.R.B.Network()
	if err != nil {
		return true
	}
	now := c.R.Now()
	for _, e := range es {
		if e.Index < net0 || len(e.Matches) == 0 {
			continue
		}
		if e.Status == 0 {
			return false
		}
		if now.Sub(e.At()) < quietFor {
			return false
		}
	}
	return true
}

func rowsEqual(a, b []map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for k, v := range a[i] {
			if w, ok := b[i][k]; !ok || w != v {
				return false
			}
		}
	}
	return true
}

// EnvViewport is the size an environment runs at, nil when it names none.
func (l *Loaded) EnvViewport(env string) *Size {
	if e := l.r.envs[env]; e != nil {
		return e.Viewport
	}
	return nil
}

// HasEnv says whether an environment is declared.
func (l *Loaded) HasEnv(name string) bool { return l.r.envs[name] != nil }

// EnvNames lists the declared environments, sorted.
func (l *Loaded) EnvNames() []string {
	var out []string
	for n := range l.r.envs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
