package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loadApp loads an app whose corpus is todo's, with the given .sightkick files.
func loadApp(t *testing.T, files map[string]string) *Loaded {
	t.Helper()
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	sk := filepath.Join(app, ".sightkick")
	if err := os.MkdirAll(sk, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(sk, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	l, err := Load(app)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func errorsOf(l *Loaded) []string {
	var out []string
	for _, d := range l.Diagnostics() {
		if d.Severity == "error" {
			out = append(out, d.Code+": "+d.Format())
		}
	}
	return out
}

// A computed predicate is parsed off the component it is written on, whatever the
// descendant chain and index around it.
func TestComputedPredicatesParse(t *testing.T) {
	for raw, want := range map[string][]string{
		`TodoApp[style:border-radius=8px]`:                       {"TodoApp:style:border-radius=8px"},
		`TodoApp[style:border-radius=8px][box:width>=480]`:       {"TodoApp:style:border-radius=8px", "TodoApp:box:width>=480"},
		`TodoItem[completed=true] TodoText[style:color=#94a3b8]`: {"TodoText:style:color=#94a3b8"},
		`TodoItem[style:border-bottom-width!=0px]#2`:             {"TodoItem:style:border-bottom-width!=0px"},
		`TodoItem[style:font-family="Inter, sans-serif"]`:        {"TodoItem:style:font-family=Inter, sans-serif"},
	} {
		q := parseLiteralQuery(raw, QComponent)
		if q == nil {
			t.Errorf("%s did not parse", raw)
			continue
		}
		var got []string
		for _, part := range q.Parts {
			for _, pr := range part.Preds {
				if isComputed(pr.Prop) {
					got = append(got, part.Name+":"+pr.Prop+pr.Op+pr.Val.Raw)
				}
			}
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s: got %v, want %v", raw, got, want)
		}
	}
	for _, raw := range []string{`TodoApp[style:color]`, `TodoApp[style:color=]`, `[style:color=red]`} {
		if parseLiteralQuery(raw, QComponent) != nil {
			t.Errorf("%s should not parse", raw)
		}
	}
}

// Colours, lengths and weights compare by meaning; orderings read lengths.
func TestComputedComparison(t *testing.T) {
	cases := []struct {
		prop, op, have, want string
		ok                   bool
	}{
		{"style:color", "=", "rgb(226, 232, 240)", "#e2e8f0", true},
		{"style:color", "=", "rgb(226, 232, 241)", "#e2e8f0", false},
		{"style:color", "=", "rgba(0, 0, 0, 0)", "transparent", true},
		{"style:background-color", "!=", "rgb(255, 255, 255)", "#fff", false},
		{"style:padding-top", "=", "24px", "24", true},
		{"style:padding-top", "=", "24px", "16px", false},
		{"style:font-weight", "=", "700", "bold", true},
		{"style:font-size", ">=", "20px", "20", true},
		{"style:font-size", "<=", "26px", "24", false},
		{"style:box-shadow", "!=", "none", "none", false},
		{"style:box-shadow", "!=", "rgba(0, 0, 0, 0.1) 0px 4px 6px -1px", "none", true},
		{"style:border-top-width", ">", "0px", "0", false},
		{"box:width", ">=", "520", "480", true},
		{"box:right", "<=", "631", "390", false},
		{"style:color", ">=", "red", "1", false}, // an ordering needs lengths on both sides
	}
	for _, c := range cases {
		if got := cmpComputed(c.prop, c.op, c.have, true, c.want); got != c.ok {
			t.Errorf("%s %s %q vs %q: got %v", c.prop, c.op, c.have, c.want, got)
		}
	}
	if cmpComputed("style:color", "=", "", false, "red") || !cmpComputed("style:color", "!=", "", false, "red") {
		t.Error("a property the page did not report is never equal")
	}
}

const lookEnvs = `
version: 1
environments:
  test-cli:
    viewport: {width: 1280, height: 800}
    causes: [click]
    observes: [state]
    establish: {OnPage: {url: '/'}}
  test-mobile:
    viewport: {width: 390, height: 844}
    causes: [click]
    observes: [state]
    establish: {OnPage: {url: '/'}}
`

const lookChecks = `
version: 1
preconditions:
  - name: OnPage
    holds: [{state: TodoApp}]
checks:
  - name: style/TodoApp@desktop
    env: test-cli
    given: OnPage
    expect:
      state: 'TodoApp[style:border-radius=8px][style:border-top-color=#e2e8f0][box:width>=480][box:width<=560]'
  - name: hairline
    env: test-cli
    given: OnPage
    expect:
      any:
        - state: 'TodoInput[style:border-bottom-width=1px]'
        - state: 'FilterBar[style:border-top-width=1px]'
`

// A check with a given and an expect and no drive is a look check: it lints clean, runs in a
// test environment, and is judged on the settled page by what the computed predicates say.
func TestLookCheckWithoutADrive(t *testing.T) {
	l := loadApp(t, map[string]string{"environments.yaml": lookEnvs, "checks.yaml": lookChecks})
	if errs := errorsOf(l); len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	if sz := l.EnvViewport("test-mobile"); sz == nil || sz.W != 390 || sz.H != 844 {
		t.Errorf("viewport = %+v", sz)
	}
	chk := l.CheckNamed("style/TodoApp@desktop")
	if v := l.RunsIn(chk, "test-cli"); !v.OK {
		t.Errorf("a look check runs in a test environment: %v", v.Reasons)
	}
	// What a sample reads is the wire name: style:NAME as written, a box field bare.
	ws := l.CheckWatches(chk)
	if len(ws) == 0 {
		t.Fatal("no watch for the check's expect")
	}
	for _, want := range []string{"style:border-radius", "style:border-top-color", "width"} {
		found := false
		for _, p := range ws[0].Props {
			found = found || p == want
		}
		if !found {
			t.Errorf("the sample must read %s, reads %v", want, ws[0].Props)
		}
	}
	good := row("style:border-radius", "8px", "style:border-top-color", "rgb(226, 232, 240)", "width", "520")
	bad := row("style:border-radius", "4px", "style:border-top-color", "rgb(226, 232, 240)", "width", "520")
	wide := row("style:border-radius", "8px", "style:border-top-color", "rgb(226, 232, 240)", "width", "700")
	if j := l.Judge(chk, rec(nil, ob("TodoApp", 10, good))); len(j.Problems) != 0 || j.Matches != 1 {
		t.Errorf("a card that has the look passes: %+v", j)
	}
	for name, r := range map[string]map[string]string{"radius": bad, "width": wide} {
		j := l.Judge(chk, rec(nil, ob("TodoApp", 10, r)))
		if len(j.Problems) != 1 || j.Problems[0].Unjudged {
			t.Errorf("%s: want one failure, got %+v", name, j.Problems)
			continue
		}
		has(t, j.Problems[0].Saw, "style:border-radius=")
	}
	// `any:` is the hairline's "bottom of the upper section or top of the lower one".
	h := l.CheckNamed("hairline")
	upper := rec(nil, ob("TodoInput", 10, row("style:border-bottom-width", "1px")), ob("FilterBar", 10, row("style:border-top-width", "0px")))
	lower := rec(nil, ob("TodoInput", 10, row("style:border-bottom-width", "0px")), ob("FilterBar", 10, row("style:border-top-width", "1px")))
	none := rec(nil, ob("TodoInput", 10, row("style:border-bottom-width", "0px")), ob("FilterBar", 10, row("style:border-top-width", "0px")))
	for name, r := range map[string]*Record{"upper": upper, "lower": lower} {
		if j := l.Judge(h, r); len(j.Problems) != 0 {
			t.Errorf("%s: the hairline on either side passes: %+v", name, j.Problems)
		}
	}
	if j := l.Judge(h, none); len(j.Problems) != 1 {
		t.Errorf("no hairline on either side fails: %+v", j.Problems)
	}
}

// A computed predicate with a made-up name, or a viewport that is not a size, is a lint error.
func TestComputedAndViewportErrors(t *testing.T) {
	l := loadApp(t, map[string]string{"checks.yaml": `
version: 1
checks:
  - name: a
    expect: {state: 'TodoApp[box:depth>=1]'}
  - name: b
    expect: {state: 'TodoApp[style:Bad Name=1]'}
`, "environments.yaml": `
version: 1
environments:
  phone: {viewport: mobile, causes: [click]}
  tiny: {viewport: {width: 0, height: 10}, causes: [click]}
`})
	errs := strings.Join(errorsOf(l), "\n")
	for _, want := range []string{"resolve.computed", "env.viewport", "shape.expected"} {
		if !strings.Contains(errs, want) {
			t.Errorf("missing %s in:\n%s", want, errs)
		}
	}
}

// The style layer is gone: its keys say what replaced them.
func TestStyleKeysAreRemoved(t *testing.T) {
	for _, key := range []string{"style-file: x.yaml", "tokens: {}", "viewports: {}", "style: {}", "rules: {}"} {
		l := loadApp(t, map[string]string{"signals.yaml": "version: 1\n" + key + "\n"})
		errs := strings.Join(errorsOf(l), "\n")
		if !strings.Contains(errs, "top.removed") || !strings.Contains(errs, "computed-style predicates") {
			t.Errorf("%s: %s", key, errs)
		}
	}
}

// A check that says neither drive nor expect is still a mistake.
func TestCheckNeedsADriveOrAnExpect(t *testing.T) {
	l := loadApp(t, map[string]string{"checks.yaml": "version: 1\nchecks:\n  - name: empty\n"})
	if !strings.Contains(strings.Join(errorsOf(l), "\n"), "check.drive-missing") {
		t.Error("a check with nothing to drive or judge is an error")
	}
}

// A look check is skipped, not failed, on a device: its tree has no CSS.
func TestLookCheckIsNotRunnableOnIOS(t *testing.T) {
	l := loadApp(t, map[string]string{"checks.yaml": lookChecks, "environments.yaml": lookEnvs + `
  test-ios:
    platform: ios
    causes: [click]
    observes: [state]
    establish: {OnPage: {launch: {}}}
`})
	if errs := errorsOf(l); len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	chk := l.CheckNamed("style/TodoApp@desktop")
	v := l.RunsIn(chk, "test-ios")
	if v.OK || !strings.Contains(strings.Join(v.Reasons, ";"), "computed style") {
		t.Errorf("a look check must not be runnable on ios: %+v", v)
	}
	if v := l.RunsIn(chk, "test-mobile"); !v.OK {
		t.Errorf("it runs on a web environment: %v", v.Reasons)
	}
}
