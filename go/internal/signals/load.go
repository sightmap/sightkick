package signals

import (
	"os"
	"path/filepath"

	sm "github.com/sightmap/sightmap/go/sightmap"

	"sightkick/internal/gen"
)

// Loaded is a .sightkick/ directory read, resolved against its corpus and
// analysed: what lint reports on and what the interpreter runs.
type Loaded struct {
	AppDir    string // the app directory (its name is the report's App)
	SkDir     string
	CorpusDir string
	Doc       *Doc
	// Corpus is nil when it could not be loaded (the diagnostics say why).
	Corpus *sm.Corpus

	r    *resolver
	sink *sink
}

// Diagnostics are what loading found, in report order.
func (l *Loaded) Diagnostics() []Diagnostic {
	sortDiagnostics(l.sink.list)
	return l.sink.list
}

// Load reads target (an app dir or a .sightkick dir): every .sightkick/*.yaml (and
// the file a `style-file:` key names),
// the corpus it names, the resolution of every name and the classification of
// every capture. A non-nil error is only for I/O failures that prevent any
// result; problems in the signals are diagnostics.
func Load(target string) (*Loaded, error) {
	app, err := gen.ResolveApp(target)
	if err != nil {
		return nil, err
	}
	skDir := app.SkDir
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

	// `style-file:` names the style layer when it lives outside .sightkick/ (the look
	// is an app concern, not a tool-layer one): read it as one more file of the layer.
	if d.StyleFile != "" {
		sf := filepath.Join(skDir, d.StyleFile)
		if data, rerr := os.ReadFile(sf); rerr != nil {
			s.errorf(d.StyleFilePos, "style.file-missing", "`style-file: %s` can't be read: %v", d.StyleFile, rerr)
		} else {
			parseFile(filepath.ToSlash(d.StyleFile), data, d, s)
		}
	}

	r := &resolver{d: d, s: s, sigs: map[string]*Signal{}, envs: map[string]*Environment{}, preconds: map[string]*Precondition{}, conds: map[string]*Condition{}}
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
	for _, pc := range d.Preconditions {
		if pc.Name == "" {
			continue
		}
		if prev, dup := r.preconds[pc.Name]; dup {
			s.errorf(pc.Pos, "decl.duplicate", "duplicate precondition name %q (first at %s:%d)", pc.Name, prev.Pos.File, prev.Pos.Line)
			continue
		}
		r.preconds[pc.Name] = pc
	}
	for _, c := range d.Conditions {
		if c.Name == "" {
			continue
		}
		if prev, dup := r.conds[c.Name]; dup {
			s.errorf(c.Pos, "decl.duplicate", "duplicate condition name %q (first at %s:%d)", c.Name, prev.Pos.File, prev.Pos.Line)
			continue
		}
		r.conds[c.Name] = c
	}
	for _, e := range d.Environments {
		r.envs[e.Name] = e
	}

	// The corpus.
	corpus := d.Corpus
	corpusDir := app.Corpus // the pointer's `sightmap:`, unless the layer names its own `corpus:`
	if corpus != "" || corpusDir == "" {
		if corpus == "" {
			corpus = gen.DefaultCorpus
		}
		corpusDir = gen.CorpusDirFor(skDir, corpus)
	}
	l := &Loaded{AppDir: app.Dir, SkDir: skDir, CorpusDir: corpusDir, Doc: d, r: r, sink: s}
	if _, serr := os.Stat(corpusDir); serr != nil {
		s.errorf(Pos{File: filepath.Base(skDir)}, "corpus.missing", "corpus directory not found: %s", corpusDir)
	} else if c, lerr := sm.Load(corpusDir); lerr != nil {
		s.errorf(Pos{File: filepath.Base(skDir)}, "corpus.load", "failed to load corpus %s: %v", corpusDir, lerr)
	} else {
		l.Corpus = c
		r.x = newIndex(c)
		r.corpusRoutes, r.corpusMethods = map[string]string{}, map[string]string{}
		for _, rd := range corpusRequests(c) {
			r.corpusRoutes[rd.Name], r.corpusMethods[rd.Name] = rd.Route, rd.Method
		}
	}

	// Names, then captures and cycles, then the checks that need both.
	r.infos, r.an = analyzeAll(d, r.sigs, s)
	r.signals()
	r.preconditions()
	r.conditions()
	r.environments()
	r.style()
	r.checks()
	r.outOfScope()
	return l, nil
}
