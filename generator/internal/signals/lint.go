package signals

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sm "github.com/sightmap/sightmap/go/sightmap"

	"sightkick/generator/internal/gen"
)

// Report is the result of linting a .sightkick/ directory.
type Report struct {
	App          string         `json:"app"`
	Diagnostics  []Diagnostic   `json:"diagnostics"`
	Environments []string       `json:"environments"`
	Signals      []SignalReport `json:"signals"`
	Checks       []CheckReport  `json:"checks,omitempty"`
	Counts       map[string]int `json:"counts"`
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

// CheckReport is one check and whether its environment can run it.
type CheckReport struct {
	Name   string `json:"name"`
	Env    string `json:"env"`
	Drive  string `json:"drive,omitempty"`
	Expect string `json:"expect,omitempty"`
	Runs   bool   `json:"runs"`
}

// Lint reads target (an app dir or a .sightkick dir), parses every
// .sightkick/*.yaml, resolves the names against the sightmap corpus, and
// reports. Unlike build, it needs no `tools:`. A non-nil error is only for I/O
// failures that prevent any report.
func Lint(target string) (*Report, error) {
	skDir, err := gen.ResolveSightkickDir(target)
	if err != nil {
		return nil, err
	}
	files, err := gen.ManifestFiles(skDir)
	if err != nil {
		return nil, err
	}
	s := &sink{}
	d := &Doc{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		rel, rerr := filepath.Rel(skDir, f)
		if rerr != nil {
			rel = f
		}
		parseFile(filepath.ToSlash(rel), data, d, s)
	}

	r := &resolver{d: d, s: s, sigs: map[string]*Signal{}, scens: map[string]*Scenario{}, envs: map[string]*Environment{}}
	for _, sg := range d.Signals {
		if sg.Name == "" {
			continue
		}
		if prev, dup := r.sigs[sg.Name]; dup {
			s.errorf(sg.Pos, "decl.duplicate", "duplicate signal name %q (first at %s:%d)", sg.Name, prev.Pos.File, prev.Pos.Line)
			continue
		}
		r.sigs[sg.Name] = sg
	}
	for _, sc := range d.Scenarios {
		if sc.Name == "" {
			continue
		}
		if _, dup := r.scens[sc.Name]; dup {
			s.errorf(sc.Pos, "decl.duplicate", "duplicate scenario name %q", sc.Name)
			continue
		}
		r.scens[sc.Name] = sc
	}
	for _, e := range d.Environments {
		r.envs[e.Name] = e
	}

	// The corpus.
	corpus := d.Corpus
	if corpus == "" {
		corpus = gen.DefaultCorpus
	}
	corpusDir := gen.CorpusDirFor(skDir, corpus)
	if _, serr := os.Stat(corpusDir); serr != nil {
		s.errorf(Pos{File: filepath.Base(skDir)}, "corpus.missing", "corpus directory not found: %s", corpusDir)
	} else if c, lerr := sm.Load(corpusDir); lerr != nil {
		s.errorf(Pos{File: filepath.Base(skDir)}, "corpus.load", "failed to load corpus %s: %v", corpusDir, lerr)
	} else {
		r.x = newIndex(c)
	}

	// Names, then captures and cycles, then the checks that need both.
	r.infos = analyzeAll(d, r.sigs, s)
	r.signals()
	r.scenarios()
	r.environments()
	r.checks()

	rep := &Report{App: appName(skDir), Counts: map[string]int{}}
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

	sortDiagnostics(s.list)
	rep.Diagnostics = s.list
	if rep.Diagnostics == nil {
		rep.Diagnostics = []Diagnostic{}
	}
	rep.Counts["signals"] = len(rep.Signals)
	rep.Counts["scenarios"] = len(d.Scenarios)
	rep.Counts["environments"] = len(d.Environments)
	rep.Counts["checks"] = len(d.Checks)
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
