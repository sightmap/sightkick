package signals

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// The natural-experiment report: every check of an app, judged over captured
// sessions where a person did the driving (dok §20). For each check it says how
// many instances it found across the captures, how many passed, failed or
// couldn't be judged (and why), which captures the `given:` bound to what, and
// for a failure the evidence. A check whose drive or condition never occurred
// has *no natural instance*, which is not a failure.

// Verdicts of one instance.
const (
	NatPass     = "pass"
	NatFail     = "fail"
	NatUnjudged = "can't judge"
)

// Statuses of a check over all the captures.
const (
	NatStatusPass     = "pass"
	NatStatusFail     = "fail"
	NatStatusUnjudged = "can't judge"
	NatStatusNone     = "no natural instance"
)

// NamedRecord is a record and the name of the capture it came from.
type NamedRecord struct {
	Name   string
	Record *Record
}

// NatInstance is one occurrence of a check's drive that counted (its given held
// where it started and its condition occurred), or one that would have counted
// but could not be judged.
type NatInstance struct {
	Capture string `json:"capture"`
	StartMs int64  `json:"start_ms"`
	EndMs   int64  `json:"end_ms"`
	// Binds are what the given and the drive bound: the row a precondition
	// captured, the id the drive's response returned.
	Binds   map[string]string `json:"binds,omitempty"`
	Verdict string            `json:"verdict"`
	// Why says what made an instance unjudged.
	Why string `json:"why,omitempty"`
	// Evidence is a failure's: what was wanted and what the capture showed.
	Evidence []Problem `json:"evidence,omitempty"`
}

// NatNote is a capture the check could say nothing about, with the reason.
type NatNote struct {
	Capture string `json:"capture"`
	// Kind: no-drive (its actions don't occur), excluded (they occur, but not
	// from the given or not under the condition), not-recognizable (the matcher
	// can't judge the check), unobserved (the capture didn't show what the check
	// needs).
	Kind  string `json:"kind"`
	Count int    `json:"count,omitempty"`
	Why   string `json:"why"`
}

// NatCheck is one check over all the captures.
type NatCheck struct {
	Name      string `json:"name"`
	Given     string `json:"given,omitempty"`
	Condition string `json:"condition,omitempty"`
	Status    string `json:"status"`
	Instances int    `json:"instances"`
	Passed    int    `json:"passed"`
	Failed    int    `json:"failed"`
	Unjudged  int    `json:"unjudged"`
	// Excluded counts occurrences of the drive that were not instances.
	Excluded int           `json:"excluded,omitempty"`
	Found    []NatInstance `json:"found,omitempty"`
	Notes    []NatNote     `json:"notes,omitempty"`
}

// NatReport is the whole of `signals check --capture ... --json`.
type NatReport struct {
	App      string   `json:"app"`
	Captures []string `json:"captures"`
	// Dense lists the captures that carry coverage; the others are judged on
	// sampled reads only (no edges, no held state).
	Dense  []string    `json:"dense,omitempty"`
	Checks []*NatCheck `json:"checks"`
	// Counts over the checks that drive something.
	WithInstance int `json:"with_instance"`
	Passing      int `json:"passing"`
	Failing      int `json:"failing"`
	CantJudge    int `json:"cant_judge"`
	NoInstance   int `json:"no_instance"`
	Total        int `json:"total"`
	// NoDrive counts checks that drive nothing (a computed-style check): they
	// are judged on a live page, and a capture has no instance of them.
	NoDrive int `json:"no_drive"`
}

// Failed says whether any check failed in any capture.
func (r *NatReport) Failed() bool { return r.Failing > 0 }

// NaturalExperiments judges every check over every record.
func (l *Loaded) NaturalExperiments(recs []NamedRecord, names ...string) (*NatReport, error) {
	var checks []*Check
	if len(names) == 0 {
		checks = l.Doc.Checks
	}
	for _, n := range names {
		c := l.CheckNamed(n)
		if c == nil {
			return nil, fmt.Errorf("no check %q", n)
		}
		checks = append(checks, c)
	}
	rep := &NatReport{}
	for _, nr := range recs {
		rep.Captures = append(rep.Captures, nr.Name)
		if nr.Record.Dense() {
			rep.Dense = append(rep.Dense, nr.Name)
		}
	}
	for _, c := range checks {
		if c.Drive == nil {
			rep.NoDrive++
			continue
		}
		nc := &NatCheck{Name: c.Name, Given: c.Given}
		for _, nr := range recs {
			rc := l.RecognizeCheck(nr.Record, c)
			nc.Condition = rc.Condition
			nc.add(nr.Name, rc)
		}
		nc.finish()
		rep.Checks = append(rep.Checks, nc)
		rep.Total++
		switch nc.Status {
		case NatStatusPass:
			rep.Passing++
		case NatStatusFail:
			rep.Failing++
		case NatStatusUnjudged:
			rep.CantJudge++
		default:
			rep.NoInstance++
		}
	}
	rep.WithInstance = rep.Passing + rep.Failing
	return rep, nil
}

// add folds one capture's recognition into the check.
func (nc *NatCheck) add(capture string, rc *RecCheck) {
	switch rc.Status {
	case RecRefused:
		nc.Notes = append(nc.Notes, NatNote{Capture: capture, Kind: "not-recognizable", Why: strings.Join(rc.Reasons, "; ")})
		return
	case RecUnobserved:
		// What the capture didn't show: instances that can't be judged.
		n := 0
		for _, sp := range rc.Spans {
			if sp.Verdict == "unjudged" {
				n++
				nc.Found = append(nc.Found, instanceOf(capture, sp, NatUnjudged))
			}
		}
		if n == 0 {
			n = 1
			nc.Found = append(nc.Found, NatInstance{Capture: capture, Verdict: NatUnjudged, Why: strings.Join(rc.Reasons, "; ")})
		}
		nc.Unjudged += n
		nc.Instances += n
		nc.countExcluded(capture, rc)
		return
	}
	for _, sp := range rc.Spans {
		switch {
		case sp.Verdict == "pass":
			nc.Passed++
			nc.Found = append(nc.Found, instanceOf(capture, sp, NatPass))
		case sp.Verdict == "fail":
			nc.Failed++
			nc.Found = append(nc.Found, instanceOf(capture, sp, NatFail))
		case sp.Verdict == "unjudged":
			nc.Unjudged++
			nc.Found = append(nc.Found, instanceOf(capture, sp, NatUnjudged))
		default:
			continue
		}
		nc.Instances++
	}
	nc.countExcluded(capture, rc)
	if rc.Status == RecNone && len(rc.Spans) == 0 {
		nc.Notes = append(nc.Notes, NatNote{Capture: capture, Kind: "no-drive", Why: rc.Why})
	}
}

// countExcluded notes the occurrences of the drive that were not instances,
// grouped by why.
func (nc *NatCheck) countExcluded(capture string, rc *RecCheck) {
	by := map[string]int{}
	var order []string
	for _, sp := range rc.Spans {
		if sp.Verdict != "uncounted" {
			continue
		}
		nc.Excluded++
		why := firstLine(sp.Why)
		if by[why] == 0 {
			order = append(order, why)
		}
		by[why]++
	}
	for _, why := range order {
		nc.Notes = append(nc.Notes, NatNote{Capture: capture, Kind: "excluded", Count: by[why], Why: why})
	}
	if rc.Status == RecNone && len(rc.Spans) == 0 && rc.Why != "" && !strings.Contains(rc.Why, "drive's actions") {
		// the plain (non-dense) path: its reason for finding no instance
		nc.Notes = append(nc.Notes, NatNote{Capture: capture, Kind: "excluded", Why: rc.Why})
	}
}

func instanceOf(capture string, sp RecSpan, verdict string) NatInstance {
	in := NatInstance{Capture: capture, StartMs: sp.StartMs, EndMs: sp.EndMs, Binds: sp.Binds, Verdict: verdict, Why: sp.Why}
	if verdict == NatFail {
		in.Evidence = sp.Problems
	}
	if verdict == NatUnjudged && in.Why == "" && len(sp.Problems) > 0 {
		in.Why = sp.Problems[0].Want
	}
	return in
}

// finish sets the check's status: a failure anywhere is a failure; otherwise a
// pass needs an instance that passed; otherwise it could not be judged if some
// instance was found but not judged; otherwise there was no natural instance.
func (nc *NatCheck) finish() {
	switch {
	case nc.Failed > 0:
		nc.Status = NatStatusFail
	case nc.Passed > 0:
		nc.Status = NatStatusPass
	case nc.Unjudged > 0:
		nc.Status = NatStatusUnjudged
	default:
		nc.Status = NatStatusNone
	}
	sort.SliceStable(nc.Found, func(i, j int) bool { return false })
}

// Render prints the report for a person.
func (r *NatReport) Render(w io.Writer) {
	p := func(f string, a ...any) { fmt.Fprintf(w, f, a...) }
	p("%d capture(s): %s\n", len(r.Captures), strings.Join(r.Captures, ", "))
	if len(r.Dense) < len(r.Captures) {
		p("  without coverage (judged on sampled reads only: no edges, no held state): %d\n", len(r.Captures)-len(r.Dense))
	}
	p("\n%d of %d checks have a natural instance: %d pass, %d fail; %d can't be judged; %d have none\n", r.WithInstance, r.Total, r.Passing, r.Failing, r.CantJudge, r.NoInstance)
	if r.NoDrive > 0 {
		p("(%d look checks drive nothing and are judged on a live page, not here)\n", r.NoDrive)
	}
	mark := map[string]string{NatStatusPass: "✓", NatStatusFail: "✗", NatStatusUnjudged: "?", NatStatusNone: "·"}
	for _, c := range r.Checks {
		head := c.Name
		if c.Given != "" {
			head += "  given " + c.Given
		}
		if c.Condition != "" {
			head += "  condition " + c.Condition
		}
		switch c.Status {
		case NatStatusNone:
			p("\n%s %s: %s\n", mark[c.Status], head, c.Status)
		default:
			p("\n%s %s: %s — %d instance(s): %d passed, %d failed, %d can't be judged\n", mark[c.Status], head, c.Status, c.Instances, c.Passed, c.Failed, c.Unjudged)
		}
		for _, in := range c.Found {
			var bs []string
			for _, k := range sortedMapKeys(in.Binds) {
				bs = append(bs, "$"+k+"="+short(in.Binds[k]))
			}
			p("    %-8s %-14s %.1fs–%.1fs  %s\n", in.Verdict, in.Capture, float64(in.StartMs)/1000, float64(in.EndMs)/1000, strings.Join(bs, " "))
			if in.Why != "" {
				p("      %s\n", in.Why)
			}
			for _, pr := range in.Evidence {
				p("      %s\n", strings.ReplaceAll(pr.Format(), "\n", "\n      "))
			}
		}
		for _, n := range c.Notes {
			count := ""
			if n.Count > 1 {
				count = fmt.Sprintf(" (×%d)", n.Count)
			}
			p("    %s: %s%s: %s\n", n.Capture, n.Kind, count, n.Why)
		}
	}
}

// short trims a bound value (a uuid) for the text report.
func short(s string) string {
	if len(s) > 14 {
		return s[:8] + "…"
	}
	return s
}
