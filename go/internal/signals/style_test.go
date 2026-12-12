package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// loadStyle loads an app whose corpus is todo's, with the given
// .sightkick files.
func loadStyle(t *testing.T, files map[string]string) *Loaded {
	t.Helper()
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	sk := filepath.Join(app, ".sightkick")
	os.MkdirAll(sk, 0o755)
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

const styleEnvs = `
version: 1
environments:
  desk: {viewport: desktop, causes: [click], observes: [state]}
  phone: {viewport: mobile, causes: [click], observes: [state]}
`

const styleOK = `
version: 1
tokens:
  color: {border: "#e2e8f0"}
  space: {lg: 24px}
viewports:
  desktop: {width: 1280, height: 800, style: {TodoApp: {width: 480..560}}}
  mobile:  {width: 390,  height: 844, style: {TodoApp: {width: "<=$viewport.width"}}}
style:
  TodoApp: {border-top-color: $color.border, border-radius: ">=4"}
  TodoInput: {padding-left: $space.lg}
  "TodoItem[completed=true] TodoText": {text-decoration-line: line-through}
rules:
  hairlines: {between: [TodoInput, TodoListBody, FilterBar], width: 1px, color: $color.border}
`

// Constraints compile to one check per query per viewport, with tokens
// resolved, and a viewport's own constraints on top of the shared ones.
func TestStyleChecksCompile(t *testing.T) {
	l := loadStyle(t, map[string]string{"env.yaml": styleEnvs, "style.yaml": styleOK})
	for _, d := range l.Diagnostics() {
		t.Errorf("unexpected: %s", d.Format())
	}
	got := map[string]*StyleCheck{}
	for _, c := range l.StyleChecks() {
		got[c.Name] = c
	}
	for name, conds := range map[string]string{
		"style/TodoApp@desktop":                           "style:border-top-color=#e2e8f0 style:border-radius>=4 width>=480 width<=560",
		"style/TodoApp@mobile":                            "style:border-top-color=#e2e8f0 style:border-radius>=4 width<=390",
		"style/TodoInput@mobile":                          "style:padding-left=24px",
		"style/TodoItem[completed=true] TodoText@desktop": "style:text-decoration-line=line-through",
	} {
		c := got[name]
		if c == nil {
			t.Errorf("no check %s (have %d)", name, len(got))
			continue
		}
		if strings.Join(c.Conds, " ") != conds {
			t.Errorf("%s judges %q, want %q", name, strings.Join(c.Conds, " "), conds)
		}
	}
	if c := got["style/hairlines@mobile"]; c == nil || c.Rule == nil || c.Width != "1px" || c.Color != "#e2e8f0" {
		t.Errorf("the rule isn't compiled with its tokens: %+v", c)
	}
	if sz := l.EnvViewport("phone"); sz == nil || sz.W != 390 {
		t.Errorf("phone runs at %v", sz)
	}
}

func TestStyleDiagnostics(t *testing.T) {
	const vps = "viewports: {desktop: {width: 1, height: 1}, mobile: {width: 1, height: 1}}\n"
	cases := []struct{ name, style, code, has string }{
		{"unknown component", vps + "style: {TodoAp: {width: 1}}", "resolve.component", `did you mean "TodoApp"`},
		{"unknown token", vps + "tokens: {color: {border: \"#fff\"}}\nstyle: {TodoApp: {color: $color.bordr}}", "style.token", `did you mean "color.border"`},
		{"bad bound", vps + "style: {TodoApp: {width: \">=wide\"}}", "style.value", "not a number"},
		{"bad property", vps + "style: {TodoApp: {Border-Radius: 1px}}", "style.property", "CSS property name"},
		{"constraints without viewports", "style: {TodoApp: {width: 1}}", "style.viewport", "no `viewports:`"},
		{"viewport without size", "viewports: {desktop: {width: 1}, mobile: {width: 1, height: 1}}", "style.viewport", "no `height`"},
		{"unused viewport", "viewports: {desktop: {width: 1, height: 1}, mobile: {width: 1, height: 1}, tablet: {width: 1, height: 1}}", "style.environment", `no environment runs viewport "tablet"`},
		{"short rule", vps + "rules: {r: {between: [TodoApp], width: 1px, color: red}}", "style.rule", "at least two"},
		{"unknown fixture", vps + "style: {TodoApp: {fixture: nope, width: 1}}", "fixture.unknown", "nope"},
	}
	for _, c := range cases {
		l := loadStyle(t, map[string]string{"env.yaml": styleEnvs, "style.yaml": "version: 1\n" + c.style})
		found := false
		for _, d := range l.Diagnostics() {
			if d.Code == c.code && strings.Contains(d.Message+d.Hint, c.has) {
				found = true
			}
		}
		if !found {
			var all []string
			for _, d := range l.Diagnostics() {
				all = append(all, d.Format())
			}
			t.Errorf("%s: want [%s] with %q, got %v", c.name, c.code, c.has, all)
		}
	}
	// An environment naming a viewport nobody declared.
	l := loadStyle(t, map[string]string{"env.yaml": styleEnvs})
	ok := false
	for _, d := range l.Diagnostics() {
		ok = ok || d.Code == "resolve.viewport"
	}
	if !ok {
		t.Error("an environment's undeclared viewport isn't reported")
	}
}

// A design with no style layer behaves as before: no style checks, no findings.
func TestNoStyleLayer(t *testing.T) {
	l := loadStyle(t, map[string]string{"signals.yaml": "version: 1\n"})
	if len(l.StyleChecks()) != 0 || l.EnvViewport("test-cli") != nil {
		t.Error("a design without a style layer has style checks")
	}
}

type styleBackend struct {
	*fakeBackend
	resized []Size
}

func (s *styleBackend) Resize(w, h int) error { s.resized = append(s.resized, Size{w, h}); return nil }

// RunStyle resizes, resets, and reports what didn't hold as a style problem
// built from the CLI's want/saw lines.
func TestRunStyle(t *testing.T) {
	l := loadStyle(t, map[string]string{"env.yaml": styleEnvs, "style.yaml": styleOK})
	f := &styleBackend{fakeBackend: &fakeBackend{}}
	f.expect = func(q string, o ExpectOpts) ExpectResult {
		for _, p := range o.Props {
			if p == "style:border-radius>=4" {
				return ExpectResult{Msg: "sightmap browser: expect: timed out after 3000ms\n  want TodoApp style:border-radius>=\"4\"; saw style:border-radius \"0px\""}
			}
		}
		return ExpectResult{OK: true}
	}
	run := &Runner{L: l, B: f, Base: "http://app", Wait: time.Second}
	chk := &Checker{R: run}
	res := chk.RunStyle(l.StyleNamed("style/TodoApp@mobile"))
	if res.Status != StatusFail || len(res.Problems) != 1 || res.Problems[0].Phase != "style" || !strings.Contains(res.Problems[0].Saw, `"0px"`) {
		t.Fatalf("got %s %+v", res.Status, res.Problems)
	}
	if len(f.resized) != 1 || f.resized[0] != (Size{390, 844}) {
		t.Errorf("resized %v", f.resized)
	}
	if res := chk.RunStyle(l.StyleNamed("style/TodoInput@desktop")); res.Status != StatusPass {
		t.Errorf("a holding constraint is %s %+v", res.Status, res.Problems)
	}
}

// A hairline rule passes when each pair is divided by the bottom border of the
// first or the top border of the second, and names both sides when neither is.
func TestHairlineRule(t *testing.T) {
	l := loadStyle(t, map[string]string{"env.yaml": styleEnvs, "style.yaml": styleOK})
	for _, c := range []struct {
		name  string
		holds func(q, prop string) bool
		want  string
	}{
		{"bottom", func(q, p string) bool { return strings.Contains(p, "bottom") }, StatusPass},
		{"top", func(q, p string) bool { return strings.Contains(p, "top") }, StatusPass},
		{"neither", func(q, p string) bool { return false }, StatusFail},
	} {
		f := &styleBackend{fakeBackend: &fakeBackend{}}
		f.expect = func(q string, o ExpectOpts) ExpectResult {
			if c.holds(q, o.Props[0]) {
				return ExpectResult{OK: true}
			}
			return ExpectResult{Msg: "want " + q + " " + o.Props[0] + "; saw style \"none\""}
		}
		res := (&Checker{R: &Runner{L: l, B: f, Base: "http://app"}}).RunStyle(l.StyleNamed("style/hairlines@desktop"))
		if res.Status != c.want {
			t.Errorf("%s: %s %+v", c.name, res.Status, res.Problems)
		}
		if c.want == StatusFail && (len(res.Problems) != 2 || !strings.Contains(res.Problems[0].Want, "between them")) {
			t.Errorf("%s: problems %+v", c.name, res.Problems)
		}
	}
}

// `style-file:` reads the style layer from outside .sightkick/ (the look is an
// app concern), relative to the .sightkick/ directory; a missing file is an error.
func TestStyleFileOutsideTheLayer(t *testing.T) {
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	sk := filepath.Join(app, ".sightkick")
	os.MkdirAll(sk, 0o755)
	os.MkdirAll(filepath.Join(app, "design"), 0o755)
	os.WriteFile(filepath.Join(sk, "env.yaml"), []byte(styleEnvs+"style-file: ../design/style.yaml\n"), 0o644)
	os.WriteFile(filepath.Join(app, "design", "style.yaml"), []byte(styleOK), 0o644)
	l, err := Load(app)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range l.Diagnostics() {
		t.Errorf("unexpected: %s", d.Format())
	}
	if n := len(l.StyleChecks()); n == 0 {
		t.Error("the style file outside .sightkick/ produced no style checks")
	}

	os.Remove(filepath.Join(app, "design", "style.yaml"))
	l, err = Load(app)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range l.Diagnostics() {
		if d.Code == "style.file-missing" {
			found = true
		}
	}
	if !found {
		t.Error("a missing style-file is not reported")
	}
}
