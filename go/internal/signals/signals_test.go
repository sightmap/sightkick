package signals

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const todoApp = "testdata/todo"

// lintFixture lints a single negative-fixture YAML file as the whole
// .sightkick/ layer of an app whose corpus is todo's.
func lintFixture(t *testing.T, name string) *Report {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "negative", name))
	if err != nil {
		t.Fatal(err)
	}
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	sk := filepath.Join(app, ".sightkick")
	if err := os.MkdirAll(sk, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sk, "signals.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Lint(app)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func codes(rep *Report) []string {
	var out []string
	for _, d := range rep.Diagnostics {
		out = append(out, d.Code)
	}
	return out
}

// TestTodoGolden lints todo's signals against its corpus and compares
// the report with the committed golden. Regenerate with
// UPDATE_GOLDEN=1 go test ./internal/signals/
func TestTodoGolden(t *testing.T) {
	rep, err := Lint(todoApp)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	rep.Render(&buf)
	golden := "testdata/todo.lint.txt"
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(golden, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != buf.String() {
		t.Errorf("report differs from %s (UPDATE_GOLDEN=1 to regenerate):\n%s", golden, buf.String())
	}
}

// negatives lists, per fixture, the exact diagnostics it must produce (code,
// and a fragment of the message or hint), in report order. A fixture that
// produces more or fewer fails, so no diagnostic appears or disappears
// unnoticed.
var negatives = map[string][]struct{ code, has string }{
	"unknown-component.yaml":        {{"resolve.component", `did you mean "AddButton"`}},
	"unknown-property.yaml":         {{"resolve.property", `did you mean "disabled"`}},
	"unknown-request-property.yaml": {{"resolve.request-property", `did you mean "text"`}},
	"unknown-request.yaml":          {{"resolve.request", `did you mean "AddTodo"`}},
	"unknown-view.yaml":             {{"resolve.view", `did you mean "TodoList"`}},
	"unknown-signal.yaml": {
		{"resolve.signal", `did you mean "PressAdd"`},
		{"resolve.signal", `did you mean "PressAdd"`},
		{"resolve.signal", `did you mean "Twice"`},
		{"resolve.signal", "available: PressAdd, Twice"},
	},
	"cycle.yaml": {
		{"signal.cycle", "A → B → A"},
		{"signal.cycle", "Loop → Loop"},
	},
	"unknown-key.yaml": {
		{"key.unknown", `did you mean "signals"`},
		{"key.unknown", `did you mean "description"`},
		{"key.unknown", `did you mean "within"`},
	},
	"bad-query.yaml": {
		{"query.parse", "expected operator"},
		{"query.parse", "only for requests"},
		{"query.empty", "empty query"},
	},
	"with-non-param.yaml": {
		{"check.with-not-param", `"id" of signal "Add", which is a result`},
		{"check.with-unknown", `did you mean "text"`},
	},
	"undeclared-environment.yaml": {{"resolve.environment", `did you mean "test-cli"`}},
	"bad-where.yaml": {
		{"expr.function", "available: before"},
		{"expr.parse", "write `==`"},
		{"expr.arity", "len() takes 1"},
		{"expr.type", "`$d` is a single param"},
		{"capture.unbound", "`$nothing`"},
	},
	"bad-arithmetic.yaml": {
		{"expr.type", "`+` reads numbers, but `$xs` is a list"},
		{"expr.type", `reads numbers, but "x" is not one`},
		{"expr.type", "first() reads a list, but `$b` is a single param"},
		{"expr.type", `reads numbers, but "Inf" is not one`},
		{"expr.type", "contains() looks for one value, but `$xs` is a list"},
		{"expr.type", "disjoint() reads a list: argument 1 must be a list capture"},
	},
	"bad-scope.yaml": {
		{"scope.kind", "names the finding it excuses"},
		{"scope.why", "`out-of-scope: unchecked` says why"},
		{"scope.kind", "one kind of finding"},
		{"resolve.signal", `did you mean "Press"`},
		{"resolve.request", `did you mean "AddTodo"`},
		{"resolve.component", `did you mean "TodoItem"`},
		{"resolve.subject", `did you mean "AddButton.label"`},
		{"decl.duplicate", "unchecked: Press"},
	},
	"bad-tools.yaml": {
		{"tool.read-required", "`id` is a read of signal Toggle"},
		{"tool.param-kind", "`now` of signal Toggle is a result"},
		{"tool.param-unknown", "available: id, was"},
		{"decl.duplicate", `duplicate tool name "toggle_todo"`},
		{"resolve.signal", `did you mean "Toggle"`},
		{"tool.description", "needs a `description:`"},
		{"tool.name", `"add todo"`},
		{"tool.env-offers", "doesn't offer tools"},
		{"tool.param-optional", "drop `required: false`"},
	},
	"malformed-shapes.yaml": {
		{"node.no-head", "expected one of"},
		{"node.heads", "click, key"},
		{"shape.expected", "must be a mapping, not a list"},
		{"key.misplaced", "`hold:`"},
		{"key.misplaced", "`value:`"},
		{"timing.duration", "within: soon"},
		{"rep.bounds", "below `min: 3`"},
		{"decl.name-missing", "missing its required `name`"},
	},
}

func TestNegativeFixtures(t *testing.T) {
	files, _ := filepath.Glob("testdata/negative/*.yaml")
	if len(files) != len(negatives) {
		t.Fatalf("%d fixtures on disk, %d in the table", len(files), len(negatives))
	}
	for name, want := range negatives {
		t.Run(strings.TrimSuffix(name, ".yaml"), func(t *testing.T) {
			rep := lintFixture(t, name)
			if len(rep.Diagnostics) != len(want) {
				t.Fatalf("want %d diagnostics, got %d:\n%s", len(want), len(rep.Diagnostics), formatAll(rep))
			}
			for i, w := range want {
				d := rep.Diagnostics[i]
				if d.Severity != "error" || d.Code != w.code || !strings.Contains(d.Message+"\n"+d.Hint, w.has) {
					t.Errorf("diagnostic %d: want error %s containing %q, got:\n%s", i, w.code, w.has, d.Format())
				}
				if d.File == "" || d.Line == 0 || d.In == "" && d.Code != "key.unknown" {
					t.Errorf("diagnostic %d has no location: %+v", i, d.Pos)
				}
			}
			if !HasErrors(rep.Diagnostics) {
				t.Error("lint reports no errors")
			}
		})
	}
}

func formatAll(rep *Report) string {
	var b strings.Builder
	for _, d := range rep.Diagnostics {
		b.WriteString(d.Format() + "\n")
	}
	return b.String()
}

// TestNoToolsNeeded: a directory with signals and no `tools:` lints fine, and
// the tool manifest's keys beside them are ignored here, not rejected.
func TestNoToolsNeeded(t *testing.T) {
	rep, err := Lint(todoApp)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Signals) == 0 {
		t.Fatal("no signals read")
	}
	app := t.TempDir()
	os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap")))
	os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755)
	os.WriteFile(filepath.Join(app, ".sightkick", "a.yaml"), []byte("version: 1\nname: x\ntools:\n  - name: t\n    steps: []\njourneys: []\n"), 0o644)
	os.WriteFile(filepath.Join(app, ".sightkick", "b.yaml"), []byte("signals:\n  - name: P\n    match: {click: AddButton}\n"), 0o644)
	rep, err = Lint(app)
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(rep.Diagnostics) || len(rep.Signals) != 1 {
		t.Fatalf("signals beside tools: %s", formatAll(rep))
	}
}

// TestNeverPanics feeds hostile shapes through the parser.
func TestNeverPanics(t *testing.T) {
	for _, src := range []string{
		"signals: 3", "signals: [3]", "signals: [[]]", "signals:\n  - name: [a]\n    match: 1",
		"signals:\n  - name: A\n    match: {seq: 1}", "signals:\n  - name: A\n    match: {seq: []}",
		"signals:\n  - name: A\n    match: {state: {list: X}}", "signals:\n  - name: A\n    match: {state: 1}",
		"signals:\n  - name: A\n    match: {signal: [x]}", "signals:\n  - name: A\n    match: {opt: {opt: {opt: {click: A}}}}",
		"environments: [1]", "environments: {a: 3}", "checks: {a: 1}", "checks: [{drive: 1}]",
		"preconditions: [{name: s, holds: 3}]", "conditions: [{name: c, params: 3}]", "environments: {a: {establish: 3}}", "environments: {a: {condition: {x: {driver: 3}}}}", "- a\n- b", "&a [*a]", "signals:\n  - name: A\n    match: {click: A, where: '((('}",
		"signals:\n  - name: A\n    match: {click: A, where: \"'x\"}", "signals:\n  - name: A\n    match: {click: A, where: '$'}",
		"signals:\n  - name: A\n    match: {click: A, without: 3}",
		"signals:\n  - name: A\n    match: {navigate: '*[x=1]'}", "signals:\n  - name: A\n    match: {response: '*[status>=]'}",
		"signals:\n  - name: A\n    match: {response: 'X[status>=5'}", "signals:\n  - name: A\n    match: {key: Enter, in: 'A B#'}",
	} {
		app := t.TempDir()
		os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap")))
		os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755)
		os.WriteFile(filepath.Join(app, ".sightkick", "s.yaml"), []byte(src), 0o644)
		if _, err := Lint(app); err != nil {
			t.Errorf("%q: %v", src, err)
		}
	}
}

func TestSuggest(t *testing.T) {
	cands := []string{"AddButton", "AddTodo", "TodoItem"}
	for in, want := range map[string]string{"AddButon": "AddButton", "TodoItm": "TodoItem", "Zebra": "", "AddButton": ""} {
		if got := suggest(in, cands); got != want {
			t.Errorf("suggest(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestDump prints every negative fixture's diagnostics, for reading.
func TestDump(t *testing.T) {
	if os.Getenv("DUMP") == "" {
		t.Skip()
	}
	files, _ := filepath.Glob("testdata/negative/*.yaml")
	sort.Strings(files)
	for _, f := range files {
		rep := lintFixture(t, filepath.Base(f))
		var b strings.Builder
		for _, d := range rep.Diagnostics {
			b.WriteString(d.Format() + "\n")
		}
		t.Logf("== %s\n%s", f, b.String())
	}
}
