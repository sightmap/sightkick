package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loadRun loads testdata/run/<name>.yaml as the .sightkick/ layer of an app
// whose corpus is todo's.
func loadRun(t *testing.T, name string) *Loaded {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "run", name+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	// A fixture may bring its own `messages:` (testdata/run/NAME.messages.yaml): the frozen corpus has none.
	if msgs, err := os.ReadFile(filepath.Join("testdata", "run", name+".messages.yaml")); err == nil {
		if err := os.WriteFile(filepath.Join(app, ".sightmap", "messages.yaml"), msgs, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sk := filepath.Join(app, ".sightkick")
	if err := os.MkdirAll(sk, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sk, "signals.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := Load(app)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range l.Diagnostics() {
		if d.Severity == "error" {
			t.Fatalf("fixture %s: %s", name, d.Format())
		}
	}
	return l
}

// dump flattens steps to one line each, indented by nesting, for comparison.
func dump(steps []*Step) []string {
	var out []string
	var rec func(steps []*Step, depth int)
	rec = func(steps []*Step, depth int) {
		ind := strings.Repeat("  ", depth)
		for _, s := range steps {
			line := ind + string(s.Op)
			switch {
			case s.Op == OpEnter || s.Op == OpLeave:
				line += " " + s.CallName
			case s.Op == OpGroup:
				line += " " + string(s.Node.Kind)
			case s.Node != nil:
				line += " " + s.Node.Describe()
			}
			out = append(out, line)
			rec(s.Children, depth+1)
			for _, b := range s.Branches {
				out = append(out, ind+"  arm "+b.Name)
				rec(b.Steps, depth+2)
			}
		}
	}
	rec(steps, 0)
	return out
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func mustInvert(t *testing.T, l *Loaded, sig string, opts Options) *Plan {
	t.Helper()
	p, err := Invert(l, sig, opts)
	if err != nil {
		t.Fatalf("Invert %s: %v", sig, err)
	}
	return p
}

func invertErr(t *testing.T, l *Loaded, sig string, opts Options) string {
	t.Helper()
	_, err := Invert(l, sig, opts)
	if err == nil {
		t.Fatalf("Invert %s: want an error", sig)
	}
	return err.Error()
}

func has(t *testing.T, s, frag string) {
	t.Helper()
	if !strings.Contains(s, frag) {
		t.Errorf("%q does not contain %q", s, frag)
	}
}

// lintFiles lints files (name -> YAML) as the .sightkick/ layer of an app whose
// corpus is todo's, with coverage.
func lintFiles(t *testing.T, files map[string]string) *Report {
	t.Helper()
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	sk := filepath.Join(app, ".sightkick")
	if err := os.MkdirAll(sk, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(sk, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rep, err := LintWith(app, true)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}
