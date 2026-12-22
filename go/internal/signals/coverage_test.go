package signals

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// coverageFixture lints testdata/coverage/<name>.yaml as the signals file of an
// app whose corpus is todo's, with coverage on.
func coverageFixture(t *testing.T, name string) *Report {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "coverage", name+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, ".sightkick", "signals.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := LintWith(app, true)
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(rep.Diagnostics) {
		t.Fatalf("fixture %s has errors:\n%s", name, formatAll(rep))
	}
	if rep.Coverage == nil {
		t.Fatal("no coverage report")
	}
	return rep
}

// open lists the open findings of the given kinds as "kind subject", sorted.
func open(rep *Report, kinds ...string) []string {
	var out []string
	for _, f := range rep.Coverage.Findings {
		for _, k := range kinds {
			if f.Kind == k {
				out = append(out, f.Kind+" "+f.Subject)
			}
		}
	}
	sort.Strings(out)
	return out
}

func sameList(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

var nonUnread = []string{CovUnchecked, CovUnpinned, CovNoFailure, CovUnordered, CovStaleScope}

// TestCoverageGaps: each kind of finding, once, on a design built to have it.
func TestCoverageGaps(t *testing.T) {
	rep := coverageFixture(t, "gaps")
	sameList(t, open(rep, nonUnread...), []string{
		"no-failure ClearCompleted", // AddTodo has a failure signal; the rest don't
		"no-failure DeleteTodo",
		"no-failure ListTodos",
		"no-failure UpdateTodo",
		"unchecked AddFails",
		"unchecked Orphan",
		"unordered TodoItem",
		"unpinned Add",
	})
	for _, f := range rep.Coverage.Findings {
		switch f.Kind {
		case CovUnpinned:
			if !strings.Contains(f.Detail, "key: Enter in NewTodoField") || f.Line == 0 {
				t.Errorf("unpinned names the Enter branch and where it is: %+v", f)
			}
		case CovUnordered:
			if !strings.Contains(f.Detail, "Filtered") {
				t.Errorf("unordered names the signal that reads the list: %+v", f)
			}
		}
	}
}

// TestCoverageClosed: the same design with a signal per gap a check reaches
// has none of those findings left, and a `one:` arm named by a check's `with:`
// is pinned.
func TestCoverageClosed(t *testing.T) {
	rep := coverageFixture(t, "pinned")
	sameList(t, open(rep, nonUnread...), []string{
		"no-failure ClearCompleted",
		"no-failure DeleteTodo",
		"no-failure ListTodos",
		"no-failure UpdateTodo",
		"unchecked AddFails", // the one gap left on purpose
	})
}

// TestCoverageBranchNeedsAnEffect: an Enter a check presses only to see that
// nothing happens doesn't pin the branch that says Enter submits.
func TestCoverageBranchNeedsAnEffect(t *testing.T) {
	rep := coverageFixture(t, "enter-without-effect")
	sameList(t, open(rep, CovUnpinned), []string{"unpinned Add"})
}

// TestCoverageOutOfScope: an `out-of-scope:` entry moves a finding to the
// excused list with its reason, a component entry covers its properties, and
// an entry that excuses nothing is reported.
func TestCoverageOutOfScope(t *testing.T) {
	rep := coverageFixture(t, "excused")
	sameList(t, open(rep, nonUnread...), []string{
		"stale-scope unchecked: Used",
		"stale-scope unread: FilterButton.label", // FilterButton is unread as a whole: excuse the component
	})
	got := map[string]string{}
	for _, f := range rep.Coverage.OutOfScope {
		got[f.Kind+" "+f.Subject] = f.Why
	}
	for k, why := range map[string]string{
		"unchecked Orphan":       "recognizer",
		"no-failure ListTodos":   "undecided",
		"no-failure AddTodo":     "undecided",
		"unread AddButton.label": "static copy",
		"unread TodoListBody":    "static copy",
	} {
		if !strings.Contains(got[k], why) {
			t.Errorf("%s: want it excused with a reason containing %q, got %q (all: %v)", k, why, got[k], got)
		}
	}
	for _, f := range rep.Coverage.Findings {
		if f.Kind == CovUnread && (f.Subject == "AddButton.label" || f.Subject == "TodoListBody") {
			t.Errorf("%s is excused but still open", f.Subject)
		}
	}
}

// TestCoverageNeedsAResolvingDesign: errors come first; coverage isn't guessed
// over a design that doesn't resolve.
func TestCoverageNeedsAResolvingDesign(t *testing.T) {
	app := t.TempDir()
	os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap")))
	os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755)
	os.WriteFile(filepath.Join(app, ".sightkick", "s.yaml"), []byte("signals:\n  - name: P\n    match: {click: AddButon}\n"), 0o644)
	rep, err := LintWith(app, true)
	if err != nil {
		t.Fatal(err)
	}
	if !HasErrors(rep.Diagnostics) || rep.Coverage != nil {
		t.Errorf("want errors and no coverage, got %d errors, coverage %v", rep.Counts["errors"], rep.Coverage)
	}
}

// TestCoverageOffByDefault: plain lint reports no coverage, so existing output
// and exit codes don't change.
func TestCoverageOffByDefault(t *testing.T) {
	rep, err := Lint(todoApp)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Coverage != nil {
		t.Error("coverage on without being asked")
	}
}

// TestTodoCoverageGolden: testdata/todo is todo's design before
// its rebuild fixes: no check drives DeleteTodo, nothing reads the list's order,
// and the failure outcomes of load, toggle, delete and clear are unsaid. The
// report must say so. Regenerate with UPDATE_GOLDEN=1 go test ./internal/signals/
func TestTodoCoverageGolden(t *testing.T) {
	rep, err := LintWith(todoApp, true)
	if err != nil {
		t.Fatal(err)
	}
	var buf strings.Builder
	rep.Coverage.render(&buf)
	golden := "testdata/todo.coverage.txt"
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(golden, []byte(buf.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != buf.String() {
		t.Errorf("coverage differs from %s (UPDATE_GOLDEN=1 to regenerate):\n%s", golden, buf.String())
	}
	sameList(t, open(rep, CovUnchecked, CovUnordered), []string{"unchecked DeleteTodo", "unchecked Tidy", "unordered TodoItem"})
}

// The list predicates that read order are the ones coverage counts as reading a
// list's order: first() does (the oldest-first check), set() and count() don't.
func TestOrderedCapsAreTheOrderReads(t *testing.T) {
	cases := []struct {
		where string
		want  bool
	}{
		{"first($xs) == 'a'", true},
		{"seq($xs, ['a'])", true},
		{"sorted_by($xs, 'asc')", true},
		{"set($xs, ['a'])", false},
		{"count($xs) > 1", false},
		{"disjoint($xs, $ys)", false},
	}
	for _, tc := range cases {
		p := &parser{sink: &sink{}}
		ex := p.expr(tc.where, Pos{})
		if ex == nil {
			t.Fatalf("%s: does not parse: %v", tc.where, p.sink.list)
		}
		got := map[string]bool{}
		orderedCaps(ex.Root, got)
		if got["xs"] != tc.want {
			t.Errorf("%s: order read of $xs = %v, want %v", tc.where, got["xs"], tc.want)
		}
	}
}
