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
	// Phase is where: setup, drive, expect or without.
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
		if p.Unjudged || p.Phase == "setup" {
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

// RunsIn is the environment lint's verdict on a check in an environment (the one `signals lint`
// reports as `check.cannot-run`): whether the environment can cause what the drive performs and arm
// the scenarios it names.
func (l *Loaded) RunsIn(c *Check, env string) Verdict {
	e := l.r.envs[env]
	if e == nil {
		return no("no environment " + env)
	}
	if c.Drive == nil {
		return no("the check drives nothing")
	}
	v := newEnvEval(l.r, e).invert(c.Drive)
	arm := append(append([]ScenStep(nil), c.Arm...), c.Drive.Arm...)
	for _, st := range arm {
		if _, declared := l.r.scens[st.Name]; declared && !st.Clear && !contains(e.Scenarios, st.Name) {
			v.OK = false
			v.Reasons = append(v.Reasons, fmt.Sprintf("scenario %s not armable in %s", st.Name, e.Name))
		}
	}
	return v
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
func (l *Loaded) Judge(chk *Check, rec *Record) *Judgement {
	j := &Judgement{}
	if chk.Expect != nil {
		desc := describeExpect(chk.Expect)
		res := l.Recognize(rec, chk.Expect)
		switch {
		case len(res.Matches) > 0:
			j.Matches = len(res.Matches)
		case len(res.Unjudged) > 0:
			j.Problems = append(j.Problems, Problem{Phase: "expect", Element: desc, Want: strings.Join(res.Unjudged, "; "), Unjudged: true})
		default:
			j.Problems = append(j.Problems, Problem{Phase: "expect", Element: desc, Want: "a match of " + desc + " in what the drive did", Saw: res.Why})
		}
	}
	for _, w := range chk.Without {
		res := l.RecognizeSignal(rec, w.Name)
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
			j.Problems = append(j.Problems, Problem{Phase: "without", Element: w.Name, Want: "no match of " + w.Name + " during the drive", Saw: saw})
		case len(res.Unjudged) > 0:
			// Absence can't be shown by a trace that didn't observe what the
			// signal is about.
			j.Problems = append(j.Problems, Problem{Phase: "without", Element: w.Name, Want: strings.Join(res.Unjudged, "; "), Unjudged: true})
		}
	}
	return j
}

func describeExpect(n *Node) string {
	if n.Kind == KSignal {
		return n.Name
	}
	return n.Describe()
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
		roots = append(roots, &Node{Kind: KSignal, Name: w.Name})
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
	return chk.Env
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

// Run resets the app, drives the check, and judges what happened.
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

	// The environment lint's answer comes first: a check the environment can't perform is
	// skipped, whatever else it would have said.
	if c.On != "" {
		if v := l.RunsIn(chk, c.On); !v.OK {
			res.Status = StatusSkip
			res.Problems = []Problem{{Phase: "setup", Element: chk.Name, Want: "can't run in " + c.On + ": " + strings.Join(v.Reasons, "; ")}}
			res.Ms = r.Now().Sub(started).Milliseconds()
			return res
		}
	}

	// What can't be judged is said before anything is driven.
	if chk.Expect != nil {
		if why := l.CanJudge(chk.Expect); len(why) > 0 {
			return finish(Problem{Phase: "expect", Element: describeExpect(chk.Expect), Want: strings.Join(why, "; "), Unjudged: true})
		}
	}
	var unj []Problem
	for _, w := range chk.Without {
		if why := l.CanJudge(&Node{Kind: KSignal, Name: w.Name}); len(why) > 0 {
			unj = append(unj, Problem{Phase: "without", Element: w.Name, Want: strings.Join(why, "; "), Unjudged: true})
		}
	}
	if len(unj) > 0 {
		return finish(unj...)
	}

	// The drive: a scenario armed at the check, or on the drive's own head, is
	// armed before it starts.
	drive := *chk.Drive
	opts := Options{Env: c.envOf(chk)}
	opts.Scenarios = append(opts.Scenarios, chk.Arm...)
	opts.Scenarios = append(opts.Scenarios, drive.Arm...)
	drive.Arm = nil
	plan, err := InvertDrive(l, "check "+chk.Name, &drive, opts)
	if err != nil {
		return setup(err)
	}

	// The environment's viewport, if it names one, is the size it runs at.
	r.Viewport = l.EnvViewport(c.envOf(chk))
	// Each check starts from the fixture it names (the default `seed`).
	if err := r.Reset(chk.Fixture); err != nil {
		return setup(fmt.Errorf("reset the app: %v", err))
	}

	rec := NewRecord(r.Now())
	r.OnAct = func(e *Event) { rec.Add(e) }
	defer func() { r.OnAct = nil }()
	net0, con0 := r.cursorNow()
	watches := l.CheckWatches(chk)
	smp := c.startSampler(watches, rec)
	tr := r.Run(plan)
	res.Drive = tr
	smp.stop()
	if tr.OK {
		c.settle(watches, rec, net0)
	}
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

	if !tr.OK {
		f := tr.Failure
		p := Problem{Phase: "drive", Element: tr.Signal}
		if f != nil {
			p.Element, p.Want, p.Saw = f.Signal+": "+f.Element, f.Want, f.Saw
			if p.Want == "" && p.Saw == "" {
				p.Want = f.Message
			}
		}
		return finish(p)
	}
	j := l.Judge(chk, rec)
	res.Matches = j.Matches
	return finish(j.Problems...)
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
				rows, err := b.Get(w.Query, w.Props)
				if err != nil {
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
	for {
		cur := make([][]map[string]string, len(watches))
		for i, w := range watches {
			rows, err := r.B.Get(w.Query, w.Props)
			if err != nil {
				continue
			}
			cur[i] = rows
			rec.Sample(w.Key, r.Now(), rows)
		}
		same := prev != nil
		for i := range cur {
			if prev != nil && !rowsEqual(prev[i], cur[i]) {
				same = false
			}
		}
		if same && c.quiet(net0) || r.Now().After(deadline) {
			return
		}
		prev = cur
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

// SkipStyle is a style check run `--on` an environment: computed style is the page's, and an
// environment names no viewport of the style layer to judge it at unless it is a web one.
func (c *Checker) SkipStyle(sc *StyleCheck, env string) *CheckResult {
	return &CheckResult{Name: sc.Name, Status: StatusSkip, Problems: []Problem{{Phase: "setup", Element: sc.Name,
		Want: "can't run in " + env + ": style is read from the page's computed style at a viewport, and " + env + " drives " + c.R.L.EnvPlatform(env)}}}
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
