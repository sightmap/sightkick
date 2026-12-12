package gen

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// PointerFile is the file at an app's root that says where its design lives when it is not in
// the default `.sightkick/` and `.sightmap/` beside it:
//
//	sightkick: design/sightkick
//	sightmap: design/sightmap
//
// Both paths are relative to the file. `sightmap` is optional (the corpus defaults to the
// `.sightmap` beside the tool layer, as without a pointer); a layer's own `corpus:` key still wins.
const PointerFile = "sightkick.yaml"

// App is an app directory and where its design is: the tool layer (`.sightkick/*.yaml`), and the
// corpus when a pointer names one.
type App struct {
	Dir    string // the app directory: where the pointer is, or the parent of .sightkick/
	SkDir  string // the tool layer
	Corpus string // the pointer's corpus, absolute; empty means the layer's own default
}

// ResolveApp accepts an app directory, a directory holding a `sightkick.yaml` pointer, or a
// `.sightkick` directory itself.
func ResolveApp(target string) (*App, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("expected an app dir or a .sightkick dir, got a file: %s", target)
	}
	if filepath.Base(target) == ".sightkick" {
		return &App{Dir: filepath.Dir(target), SkDir: target}, nil
	}
	sk := filepath.Join(target, ".sightkick")
	if fi, serr := os.Stat(sk); serr == nil && fi.IsDir() {
		return &App{Dir: target, SkDir: sk}, nil
	}
	data, rerr := os.ReadFile(filepath.Join(target, PointerFile))
	if rerr != nil {
		return nil, fmt.Errorf("no .sightkick/ tool layer (or %s pointer) found in %s", PointerFile, target)
	}
	var p struct {
		Sightkick string `yaml:"sightkick"`
		Sightmap  string `yaml:"sightmap"`
	}
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("%s: %v", filepath.Join(target, PointerFile), err)
	}
	if p.Sightkick == "" {
		return nil, fmt.Errorf("%s names no `sightkick:` directory", filepath.Join(target, PointerFile))
	}
	app := &App{Dir: target, SkDir: filepath.Join(target, p.Sightkick)}
	if fi, serr := os.Stat(app.SkDir); serr != nil || !fi.IsDir() {
		return nil, fmt.Errorf("%s: `sightkick: %s` is not a directory", filepath.Join(target, PointerFile), p.Sightkick)
	}
	if p.Sightmap != "" {
		app.Corpus = filepath.Join(target, p.Sightmap)
	}
	return app, nil
}

// CorpusDir is the corpus a manifest (already defaulted by LoadManifest) names for this app: the
// layer's own `corpus:`, else the pointer's `sightmap:`, else the `.sightmap` beside the layer.
func (a *App) CorpusDir(m *Manifest) string {
	if a.Corpus != "" && m.Corpus == DefaultCorpus {
		return a.Corpus
	}
	return CorpusDirFor(a.SkDir, m.Corpus)
}
