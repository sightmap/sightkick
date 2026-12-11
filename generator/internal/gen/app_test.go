package gen

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveAppDefaultLayout(t *testing.T) {
	app := t.TempDir()
	write(t, filepath.Join(app, ".sightkick", "signals.yaml"), "signals: []\n")
	a, err := ResolveApp(app)
	if err != nil {
		t.Fatal(err)
	}
	if a.Dir != app || a.SkDir != filepath.Join(app, ".sightkick") || a.Corpus != "" {
		t.Fatalf("unexpected %+v", a)
	}
	m := &Manifest{Corpus: DefaultCorpus}
	if got, want := a.CorpusDir(m), filepath.Join(app, ".sightkick", DefaultCorpus); got != want {
		t.Fatalf("corpus %s, want %s", got, want)
	}
}

func TestResolveAppPointer(t *testing.T) {
	app := t.TempDir()
	write(t, filepath.Join(app, "sightkick.yaml"), "sightkick: design/sightkick\nsightmap: design/sightmap\n")
	write(t, filepath.Join(app, "design", "sightkick", "signals.yaml"), "signals: []\n")
	write(t, filepath.Join(app, "design", "sightmap", "config.yaml"), "name: x\nversion: 1\n")
	a, err := ResolveApp(app)
	if err != nil {
		t.Fatal(err)
	}
	if a.Dir != app || a.SkDir != filepath.Join(app, "design", "sightkick") {
		t.Fatalf("unexpected %+v", a)
	}
	if got, want := a.CorpusDir(&Manifest{Corpus: DefaultCorpus}), filepath.Join(app, "design", "sightmap"); got != want {
		t.Fatalf("corpus %s, want %s", got, want)
	}
	// A layer's own `corpus:` still wins over the pointer.
	if got, want := a.CorpusDir(&Manifest{Corpus: "../other"}), filepath.Join(app, "design", "other"); got != want {
		t.Fatalf("corpus %s, want %s", got, want)
	}
	// Naming the layer directly works, and finds the app beside nothing special.
	if sk, err := ResolveSightkickDir(app); err != nil || sk != a.SkDir {
		t.Fatalf("ResolveSightkickDir = %s, %v", sk, err)
	}
}

func TestResolveAppPointerErrors(t *testing.T) {
	app := t.TempDir()
	if _, err := ResolveApp(app); err == nil {
		t.Fatal("an empty dir is not an app")
	}
	write(t, filepath.Join(app, "sightkick.yaml"), "sightmap: design/sightmap\n")
	if _, err := ResolveApp(app); err == nil {
		t.Fatal("a pointer without `sightkick:` is an error")
	}
	write(t, filepath.Join(app, "sightkick.yaml"), "sightkick: nowhere\n")
	if _, err := ResolveApp(app); err == nil {
		t.Fatal("a pointer to a missing directory is an error")
	}
}
