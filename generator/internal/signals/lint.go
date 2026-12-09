package signals

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Report is the result of linting a .sightkick/ directory.
type Report struct {
	App          string          `json:"app"`
	Diagnostics  []Diagnostic    `json:"diagnostics"`
	Environments []string        `json:"environments"`
	Signals      []SignalReport  `json:"signals"`
	Checks       []CheckReport   `json:"checks,omitempty"`
	Fixtures     []FixtureReport `json:"fixtures,omitempty"`
	// Coverage is set when lint ran with coverage on.
	Coverage *CoverageReport `json:"coverage,omitempty"`
	Counts   map[string]int  `json:"counts"`
}

// SignalReport is one signal's captures, yields and environment matrix.
type SignalReport struct {
	Name     string           `json:"name"`
	File     string           `json:"file,omitempty"`
	Line     int              `json:"line,omitempty"`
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

// FixtureReport is one fixture: what it holds and which checks are armed with
// it.
type FixtureReport struct {
	Name   string         `json:"name"`
	Holds  map[string]int `json:"holds"`
	Checks []string       `json:"checks"`
	ReadBy []string       `json:"readBy,omitempty"`
	File   string         `json:"file,omitempty"`
	Line   int            `json:"line,omitempty"`
}

// CheckReport is one check and whether its environment can run it. Fixture
// and Depends say which dataset the check assumes and whether what it judges
// reads that dataset's values (FixtureUse).
type CheckReport struct {
	Name    string     `json:"name"`
	Env     string     `json:"env"`
	Drive   string     `json:"drive,omitempty"`
	Expect  string     `json:"expect,omitempty"`
	Runs    bool       `json:"runs"`
	Fixture string     `json:"fixture,omitempty"`
	Depends Dependence `json:"depends,omitempty"`
	Reads   []string   `json:"reads,omitempty"`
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

	rep := &Report{App: appName(l.SkDir), Counts: map[string]int{}}
	for _, e := range d.Environments {
		rep.Environments = append(rep.Environments, e.Name)
	}
	for _, sg := range d.Signals {
		if r.sigs[sg.Name] != sg {
			continue
		}
		in := r.infos[sg.Name]
		sr := SignalReport{Name: sg.Name, File: sg.Pos.File, Line: sg.Pos.Line, Cycle: sg.Cyclic, Env: map[string]*Cell{}, Captures: []CaptureReport{}, Yields: []YieldReport{}, Uses: sg.Refs}
		if in != nil {
			for _, c := range in.caps {
				cr := CaptureReport{Name: c.Name, Kind: string(c.Kind), Source: c.Source, Yielded: c.Yielded, Derived: c.Derived}
				if c.Kind == CList {
					cr.Of = string(c.Of)
				}
				sr.Captures = append(sr.Captures, cr)
			}
			for _, y := range in.yields {
				yr := YieldReport{Name: y.Name, Kind: string(y.Kind), Explicit: y.Explicit}
				if y.Kind == CList {
					yr.Of = string(y.Of)
				}
				sr.Yields = append(sr.Yields, yr)
			}
		}
		for _, e := range d.Environments {
			sr.Env[e.Name] = newEnvEval(r, e).cell(sg.Name)
		}
		rep.Signals = append(rep.Signals, sr)
	}
	for _, c := range d.Checks {
		cr := CheckReport{Name: c.Name, Env: c.Env}
		if c.Drive != nil {
			u := r.fixtureUse(c)
			cr.Fixture, cr.Depends = u.Fixture, u.Depends
			cr.Reads = append(append([]string(nil), u.Judged...), u.Driven...)
		}
		if c.Drive != nil {
			cr.Drive = describeDrive(c.Drive)
		}
		if c.Expect != nil {
			cr.Expect = describeDrive(c.Expect)
		}
		// A drive naming an unknown signal or scenario already has its
		// diagnostic; saying it "can't run" as well would only echo it.
		if e, ok := r.envs[c.Env]; ok && c.Drive != nil && r.refsResolve(c.Drive, c.Arm) {
			v := newEnvEval(r, e).invert(c.Drive)
			for _, st := range c.Arm {
				if _, declared := r.scens[st.Name]; declared && !st.Clear && !contains(e.Scenarios, st.Name) {
					v.OK = false
					v.Reasons = append(v.Reasons, fmt.Sprintf("scenario %s not armable in %s", st.Name, e.Name))
				}
			}
			cr.Runs = v.OK
			if !v.OK {
				s.errorf(c.Pos, "check.cannot-run", "check can't run in %s: %s", e.Name, strings.Join(v.Reasons, "; "))
			}
		}
		rep.Checks = append(rep.Checks, cr)
	}

	// Style checks compiled from the style layer run in the environment that
	// names their viewport; they judge computed style, so they always "run" there.
	for _, sc := range l.StyleChecks() {
		rep.Checks = append(rep.Checks, CheckReport{Name: sc.Name, Env: sc.Env, Drive: "style @ " + sc.Viewport, Expect: sc.Describe(), Runs: true})
		rep.Counts["style-checks"]++
	}
	rep.Fixtures = fixtureReports(l)
	sortDiagnostics(s.list)
	rep.Diagnostics = s.list
	if rep.Diagnostics == nil {
		rep.Diagnostics = []Diagnostic{}
	}
	rep.Counts["signals"] = len(rep.Signals)
	rep.Counts["scenarios"] = len(d.Scenarios)
	rep.Counts["environments"] = len(d.Environments)
	rep.Counts["checks"] = len(d.Checks)
	rep.Counts["fixtures"] = len(d.Fixtures)
	if coverage && !HasErrors(rep.Diagnostics) {
		rep.Coverage = Coverage(l)
		rep.Counts["coverage"] = len(rep.Coverage.Findings)
		rep.Counts["out-of-scope"] = len(rep.Coverage.OutOfScope)
	}
	rep.Counts["errors"] = Count(rep.Diagnostics, "error")
	rep.Counts["warnings"] = Count(rep.Diagnostics, "warning")
	return rep, nil
}

func appName(skDir string) string {
	if abs, err := filepath.Abs(skDir); err == nil {
		return filepath.Base(filepath.Dir(abs))
	}
	return skDir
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

// refsResolve reports whether every signal and scenario a drive names exists.
func (r *resolver) refsResolve(n *Node, arm []ScenStep) bool {
	ok := true
	for _, st := range arm {
		if _, d := r.scens[st.Name]; !d {
			ok = false
		}
	}
	walkNodes(n, func(x *Node, _ bool) {
		if x.Kind == KSignal {
			if _, d := r.sigs[x.Name]; !d {
				ok = false
			}
		}
		for _, st := range append(append([]ScenStep(nil), x.Scen...), x.Arm...) {
			if _, d := r.scens[st.Name]; !d {
				ok = false
			}
		}
	})
	return ok
}
