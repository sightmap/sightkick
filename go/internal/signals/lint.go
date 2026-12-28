package signals

import (
	"path/filepath"
	"strings"
)

// Report is the result of linting a .sightkick/ directory.
type Report struct {
	App           string               `json:"app"`
	Diagnostics   []Diagnostic         `json:"diagnostics"`
	Environments  []string             `json:"environments"`
	Signals       []SignalReport       `json:"signals"`
	Checks        []CheckReport        `json:"checks,omitempty"`
	Preconditions []PreconditionReport `json:"preconditions,omitempty"`
	Conditions    []ConditionReport    `json:"conditions,omitempty"`
	Tools         []ToolReport         `json:"tools,omitempty"`
	// Coverage is set when lint ran with coverage on.
	Coverage *CoverageReport `json:"coverage,omitempty"`
	Counts   map[string]int  `json:"counts"`
}

// SignalReport is one signal's captures, yields and environment matrix.
// Params, Reads and Results are the signature a caller sees (a list is written
// `name[]`): what the caller supplies and what the procedure reads off the page
// before acting (captures by role), and what it returns that the app decides
// (its yields whose captures are observed, under the names a caller binds them).
type SignalReport struct {
	Name     string           `json:"name"`
	File     string           `json:"file,omitempty"`
	Line     int              `json:"line,omitempty"`
	Params   []string         `json:"params"`
	Reads    []string         `json:"reads"`
	Results  []string         `json:"results"`
	Captures []CaptureReport  `json:"captures"`
	Yields   []YieldReport    `json:"yields"`
	Uses     []string         `json:"uses,omitempty"`
	Cycle    bool             `json:"cycle,omitempty"`
	Env      map[string]*Cell `json:"env"`
}

// CaptureReport is one capture and what it becomes.
type CaptureReport struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Of      string `json:"of,omitempty"`
	Source  string `json:"source"`
	Yielded bool   `json:"yielded"`
	Derived bool   `json:"derived,omitempty"`
}

// YieldReport is one output.
type YieldReport struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Of       string `json:"of,omitempty"`
	Explicit bool   `json:"explicit,omitempty"`
}

// CheckReport is one check, with how each environment can run it (`runs`: the
// mode, as the table prints it) and why not.
type CheckReport struct {
	Name      string            `json:"name"`
	Env       string            `json:"env"`
	Given     string            `json:"given,omitempty"`
	Condition string            `json:"condition,omitempty"`
	Drive     string            `json:"drive,omitempty"`
	Expect    string            `json:"expect,omitempty"`
	Runs      map[string]string `json:"runs"`
	// Why says, per environment, what keeps the check from running there.
	Why map[string][]string `json:"why,omitempty"`
}

// PreconditionReport is one precondition and who uses it.
type PreconditionReport struct {
	Name    string   `json:"name"`
	Extends string   `json:"extends,omitempty"`
	Yields  []string `json:"yields,omitempty"`
	Checks  []string `json:"checks,omitempty"`
	File    string   `json:"file,omitempty"`
	Line    int      `json:"line,omitempty"`
}

// ConditionReport is one condition and who uses it.
type ConditionReport struct {
	Name   string   `json:"name"`
	Params []string `json:"params,omitempty"`
	Checks []string `json:"checks,omitempty"`
	File   string   `json:"file,omitempty"`
	Line   int      `json:"line,omitempty"`
}

// Lint reads target (an app dir or a .sightkick dir), parses every
// .sightkick/*.yaml, resolves the names against the sightmap corpus, and
// reports. Unlike build, it needs no `tools:`. A non-nil error is only for I/O
// failures that prevent any report.
func Lint(target string) (*Report, error) { return LintWith(target, false) }

// LintWith is Lint, and with coverage also asks what the design leaves unsaid
// (coverage.go). Coverage reads a design that resolves, so it is skipped while
// there are errors: fix those first.
func LintWith(target string, coverage bool) (*Report, error) {
	l, err := Load(target)
	if err != nil {
		return nil, err
	}
	d, r, s := l.Doc, l.r, l.sink

	rep := &Report{App: appName(l.AppDir), Counts: map[string]int{}}
	for _, e := range d.Environments {
		rep.Environments = append(rep.Environments, e.Name)
	}
	for _, sg := range d.Signals {
		if r.sigs[sg.Name] != sg {
			continue
		}
		in := r.infos[sg.Name]
		sr := SignalReport{Name: sg.Name, File: sg.Pos.File, Line: sg.Pos.Line, Cycle: sg.Cyclic, Env: map[string]*Cell{}, Params: []string{}, Reads: []string{}, Results: []string{}, Captures: []CaptureReport{}, Yields: []YieldReport{}, Uses: sg.Refs}
		if in != nil {
			for _, c := range in.caps {
				cr := CaptureReport{Name: c.Name, Kind: string(c.Kind), Source: c.Source, Yielded: c.Yielded, Derived: c.Derived}
				if c.Kind == CList {
					cr.Of = string(c.Of)
				}
				sr.Captures = append(sr.Captures, cr)
				role, name := c.Kind, c.Name
				if c.Kind == CList {
					role, name = c.Of, c.Name+"[]"
				}
				switch role {
				case CParam:
					sr.Params = append(sr.Params, name)
				case CRead:
					sr.Reads = append(sr.Reads, name)
				}
			}
			for _, y := range in.yields {
				yr := YieldReport{Name: y.Name, Kind: string(y.Kind), Explicit: y.Explicit}
				if y.Kind == CList {
					yr.Of = string(y.Of)
				}
				sr.Yields = append(sr.Yields, yr)
				// What a procedure returns is its yields, under the names a
				// caller binds them by, and the ones the app decides are the
				// observed ones (a list of them is `name[]`).
				switch {
				case y.Kind == CResult:
					sr.Results = append(sr.Results, y.Name)
				case y.Kind == CList && y.Of == CResult:
					sr.Results = append(sr.Results, y.Name+"[]")
				}
			}
		}
		for _, e := range d.Environments {
			sr.Env[e.Name] = newEnvEval(r, e).cell(sg.Name)
		}
		rep.Signals = append(rep.Signals, sr)
	}
	for _, c := range d.Checks {
		cr := CheckReport{Name: c.Name, Env: c.Env, Given: c.Given, Runs: map[string]string{}}
		var conds []string
		for _, cu := range c.Condition {
			conds = append(conds, cu.Describe())
		}
		cr.Condition = strings.Join(conds, ", ")
		if c.Drive != nil {
			cr.Drive = describeDrive(c.Drive)
		}
		if c.Expect != nil {
			cr.Expect = describeExpect(c.Expect)
		}
		// A check naming something that doesn't exist already has its
		// diagnostic; "can't run" as well would only echo it.
		if (c.Drive != nil || c.Expect != nil) && r.refsResolve(c) {
			for _, e := range d.Environments {
				run := r.runnability(c, e)
				cr.Runs[e.Name] = run.Mode
				if run.Mode == ModeNone {
					if cr.Why == nil {
						cr.Why = map[string][]string{}
					}
					cr.Why[e.Name] = run.Reasons()
				}
			}
			if e, ok := r.envs[c.Env]; ok && cr.Runs[e.Name] == ModeNone {
				s.errorf(c.Pos, "check.cannot-run", "check can't run in %s: %s", e.Name, strings.Join(cr.Why[e.Name], "; "))
			}
		}
		rep.Checks = append(rep.Checks, cr)
	}

	rep.Preconditions, rep.Conditions = usageReports(l)
	rep.Tools = r.toolReports()
	sortDiagnostics(s.list)
	rep.Diagnostics = s.list
	if rep.Diagnostics == nil {
		rep.Diagnostics = []Diagnostic{}
	}
	rep.Counts["signals"] = len(rep.Signals)
	rep.Counts["preconditions"] = len(d.Preconditions)
	rep.Counts["conditions"] = len(d.Conditions)
	rep.Counts["environments"] = len(d.Environments)
	rep.Counts["checks"] = len(d.Checks)
	rep.Counts["tools"] = len(d.Tools)
	if coverage && !HasErrors(rep.Diagnostics) {
		rep.Coverage = Coverage(l)
		rep.Counts["coverage"] = len(rep.Coverage.Findings)
		rep.Counts["out-of-scope"] = len(rep.Coverage.OutOfScope)
	}
	rep.Counts["errors"] = Count(rep.Diagnostics, "error")
	rep.Counts["warnings"] = Count(rep.Diagnostics, "warning")
	return rep, nil
}

func appName(appDir string) string {
	if abs, err := filepath.Abs(appDir); err == nil {
		return filepath.Base(abs)
	}
	return appDir
}

// describeDrive renders the signals a drive or expect names, for the report.
func describeDrive(n *Node) string {
	var parts []string
	walkNodes(n, func(x *Node, _ bool) {
		if x.Kind == KSignal {
			parts = append(parts, x.Name)
		}
	})
	return strings.Join(parts, ", ")
}

// refsResolve reports whether every name a check uses exists.
func (r *resolver) refsResolve(c *Check) bool {
	ok := true
	if c.Given != "" && r.preconds[c.Given] == nil {
		ok = false
	}
	for _, cu := range c.Condition {
		if r.conds[cu.Name] == nil || cu.Values == nil {
			ok = false
		}
	}
	check := func(n *Node) {
		walkNodes(n, func(x *Node, _ bool) {
			if x.Kind == KSignal {
				if _, d := r.sigs[x.Name]; !d {
					ok = false
				}
			}
		})
	}
	check(c.Drive)
	check(c.Expect)
	for _, w := range c.Without {
		check(w)
	}
	return ok
}

// usageReports lists every precondition and condition with the checks that use
// it, directly or (a precondition) through `extends:`.
func usageReports(l *Loaded) ([]PreconditionReport, []ConditionReport) {
	r := l.r
	var pcs []PreconditionReport
	for _, pc := range l.Doc.Preconditions {
		if r.preconds[pc.Name] != pc {
			continue
		}
		pr := PreconditionReport{Name: pc.Name, Extends: pc.Extends, File: pc.Pos.File, Line: pc.Pos.Line}
		for _, y := range pc.Yields {
			pr.Yields = append(pr.Yields, y.Name)
		}
		for _, c := range l.Doc.Checks {
			for _, ch := range r.pcChain(c.Given) {
				if ch == pc {
					pr.Checks = append(pr.Checks, c.Name)
					break
				}
			}
		}
		pcs = append(pcs, pr)
	}
	var cds []ConditionReport
	for _, cd := range l.Doc.Conditions {
		if r.conds[cd.Name] != cd {
			continue
		}
		cr := ConditionReport{Name: cd.Name, Params: cd.Params, File: cd.Pos.File, Line: cd.Pos.Line}
		for _, c := range l.Doc.Checks {
			for _, cu := range c.Condition {
				if cu.Name == cd.Name {
					cr.Checks = append(cr.Checks, c.Name)
					break
				}
			}
		}
		cds = append(cds, cr)
	}
	return pcs, cds
}
