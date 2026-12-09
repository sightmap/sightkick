package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loadFixtures loads testdata/fixtures/<name>.yaml as the .sightkick/ layer of
// an app whose corpus is todo-next's.
func loadFixtures(t *testing.T, name string) *Loaded {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "fixtures", name+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoNext, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755)
	if err := os.WriteFile(filepath.Join(app, ".sightkick", "signals.yaml"), data, 0o644); err != nil {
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

// A reference is replaced by the fixture's value before anything runs: the
// driver looks for the row by the fixture's text.
func TestFixtureRefsResolveIntoTheDrive(t *testing.T) {
	l := loadFixtures(t, "ok")
	chk := l.CheckNamed("toggle-a-named-row")
	plan, err := InvertDrive(l, "check", chk.Drive, Options{Env: chk.Env})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeBackend{}
	var b strings.Builder
	newRunner(l, f).Run(plan).Render(&b)
	got := b.String()
	if !strings.Contains(got, `Buy oat milk`) || strings.Contains(got, "$fixture") {
		t.Errorf("the driver doesn't read the fixture's text:\n%s", got)
	}
}

// A `where:` reads fixture values too.
func TestFixtureInWhere(t *testing.T) {
	l := loadFixtures(t, "ok")
	sg := l.r.sigs["SeedOrder"]
	ok, err := EvalExpr(sg.Match.Where, EvalEnv{Cap: func(n string) (Value, bool) {
		if n == "ids" {
			return list([]string{"seed-1", "seed-2", "seed-3"}), true
		}
		return Value{}, false
	}})
	if err != nil || !ok {
		t.Fatalf("in order: %v %v", ok, err)
	}
	ok, _ = EvalExpr(sg.Match.Where, EvalEnv{Cap: func(string) (Value, bool) { return list([]string{"seed-2", "seed-1"}), true }})
	if ok {
		t.Error("out of order passes")
	}
}

// Which fixture a check is armed with, and how it depends on it.
func TestFixtureDependence(t *testing.T) {
	l := loadFixtures(t, "ok")
	want := map[string][2]string{
		"toggle-a-named-row":  {"seed", "setup"},      // acts on a named row; judges relations
		"seed-order":          {"seed", "values"},     // judges a fixture value
		"empty-shows-nothing": {"empty", "setup"},     // another starting state; reads no value
		"errors-are-quiet":    {"seed", "relational"}, // nothing about the data
	}
	for _, c := range l.Doc.Checks {
		u := l.FixtureUse(c)
		if w := want[c.Name]; u.Fixture != w[0] || string(u.Depends) != w[1] {
			t.Errorf("%s: fixture %q depends %q, want %v", c.Name, u.Fixture, u.Depends, w)
		}
	}
}

// A design with no fixtures arms none and reports no dependence.
func TestNoFixturesNoDependence(t *testing.T) {
	rep, err := Lint(todoNext)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Fixtures) != 0 {
		t.Error("fixtures reported for a design without any")
	}
	for _, c := range rep.Checks {
		if c.Fixture != "" || c.Depends != "" {
			t.Errorf("%s: %q %q", c.Name, c.Fixture, c.Depends)
		}
	}
}

// A fixture no check is armed with is `unused`; an out-of-scope entry excuses it.
func TestUnusedFixture(t *testing.T) {
	app := t.TempDir()
	data, _ := os.ReadFile(filepath.Join("testdata", "fixtures", "ok.yaml"))
	os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoNext, ".sightmap")))
	os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755)
	file := filepath.Join(app, ".sightkick", "signals.yaml")
	os.WriteFile(file, data, 0o644)
	rep, err := LintWith(app, true)
	if err != nil {
		t.Fatal(err)
	}
	sameList(t, open(rep, CovUnused), []string{"unused spare"})

	os.WriteFile(file, append(data, []byte("\nout-of-scope:\n  - unused: spare\n    why: a spare dataset kept for the next check\n")...), 0o644)
	rep, err = LintWith(app, true)
	if err != nil {
		t.Fatal(err)
	}
	sameList(t, open(rep, CovUnused, CovStaleScope), nil)
	if len(rep.Coverage.OutOfScope) == 0 {
		t.Error("the excused fixture isn't listed as out of scope")
	}
}

// Reset arms the fixture the way a scenario is armed: a query read at load.
func TestResetLoadsTheFixture(t *testing.T) {
	l := loadFixtures(t, "ok")
	for fixture, want := range map[string]string{
		"":      "load http://app/?fixture=seed", // the default
		"empty": "load http://app/?fixture=empty",
	} {
		f := &fakeBackend{}
		if err := newRunner(l, f).Reset(fixture); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(f.Drain(), "|"); got != want {
			t.Errorf("Reset(%q) = %q, want %q", fixture, got, want)
		}
	}
	// A design without fixtures loads the page as it is.
	f := &fakeBackend{}
	if err := newRunner(loadRun(t, "check"), f).Reset(""); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.Drain(), "|"); got != "load http://app/" {
		t.Errorf("no fixtures: %q", got)
	}
}

// A design that declares fixtures but no `seed` has no default for a check that names none.
func TestDefaultFixtureMustExist(t *testing.T) {
	app := t.TempDir()
	os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoNext, ".sightmap")))
	os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755)
	src := "fixtures:\n  empty:\n    TodoItem: []\nenvironments:\n  test-cli:\n    causes: [click]\n    observes: [state]\n" +
		"signals:\n  - name: P\n    match: {click: AddButton}\nchecks:\n  - name: c\n    env: test-cli\n    drive: {signal: P}\n"
	os.WriteFile(filepath.Join(app, ".sightkick", "signals.yaml"), []byte(src), 0o644)
	rep, err := Lint(app)
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(rep); len(got) != 1 || got[0] != "fixture.default" {
		t.Errorf("want one fixture.default, got %v:\n%s", got, formatAll(rep))
	}
}
