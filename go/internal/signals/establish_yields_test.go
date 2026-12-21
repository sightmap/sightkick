package signals

import (
	"strings"
	"testing"
)

// An `establish:` binding may carry `yields:`: values the app knows and no
// page state shows (dok §19, preconditions).

func TestBindingYieldsReachTheCheck(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "establish-yields", b)
	b.shows("fixture=seed", seedList)
	chk := l.CheckNamed("reads-the-supplied-value")
	su := r.Setup("test-url", chk.Given, chk.Condition)
	if len(su.Problems) != 0 {
		t.Fatalf("problems: %+v", su.Problems)
	}
	if su.Captures["former"].S != "WEB-77" {
		t.Errorf("the binding's value: %+v", su.Captures)
	}
	// A yield a state shows is still read from the page.
	if su.Captures["id"].S != "seed-1" {
		t.Errorf("the page's value: %+v", su.Captures)
	}
}

func TestSuppliedYieldMakesACheckUnrecognizable(t *testing.T) {
	l := loadRun(t, "establish-yields")
	reads := l.Runs(l.CheckNamed("reads-the-supplied-value"), "analytics")
	if reads.Mode != ModeNone || !strings.Contains(strings.Join(reads.Reasons(), " "), "`$former`") {
		t.Errorf("a check that reads it can't be found in a captured session: %+v", reads)
	}
	if got := l.Runs(l.CheckNamed("ignores-it"), "analytics"); got.Mode != ModeRecognize {
		t.Errorf("one that doesn't read it can: %+v", got)
	}
	if got := l.Runs(l.CheckNamed("reads-the-supplied-value"), "test-url"); !got.Test() {
		t.Errorf("and the test environment runs it: %+v", got)
	}
}

func TestBindingYieldsAreLinted(t *testing.T) {
	pre := `
signals:
  - name: Add
    match: {click: AddButton}
preconditions:
  - name: HasFormer
    holds: [{state: 'TodoItem[id=$id]'}]
    yields: {id: $id, former: $former}
environments:
  t:
    causes: [click]
    establish:
      HasFormer: %s
    condition:
      fail: %s
conditions:
  - name: fail
    params: [request]
    observed: {response: '{{request}}[status>=500]'}
`
	cases := []struct{ name, establish, cond, code, has string }{
		{"supplied", "{url: '/', yields: {former: WEB-77}}", "{url: '?fail=1'}", "", ""},
		{"not supplied", "{url: '/'}", "{url: '?fail=1'}", "binding.yields", `must supply it with ` + "`yields: {former: VALUE}`"},
		{"a typo", "{url: '/', yields: {former: a, formr: b}}", "{url: '?fail=1'}", "binding.yields", `did you mean "former"`},
		{"a page value", "{url: '/', yields: {former: a, id: b}}", "{url: '?fail=1'}", "binding.yields", "read from the page"},
		{"on a condition", "{url: '/', yields: {former: a}}", "{url: '?fail=1', yields: {x: y}}", "binding.yields", "condition fail is caused"},
		{"a capture", "{url: '/', yields: {former: $x}}", "{url: '?fail=1'}", "binding.yields", "write the literal"},
	}
	for _, c := range cases {
		rep := lintSrc(t, map[string]string{"x.yaml": "version: 1\n" + strings.Replace(strings.Replace(pre, "%s", c.establish, 1), "%s", c.cond, 1)})
		var found bool
		for _, d := range rep.Diagnostics {
			if c.code != "" && d.Code == c.code && strings.Contains(d.Message+d.Hint, c.has) {
				found = true
			}
			if c.code == "" && d.Severity == "error" {
				t.Errorf("%s: unexpected %s", c.name, d.Format())
			}
		}
		if c.code != "" && !found {
			t.Errorf("%s: want %s %q in:\n%s", c.name, c.code, c.has, formatAll(rep))
		}
	}
	// With no binding supplying it at all, the yield is unbound, as before.
	rep := lintSrc(t, map[string]string{"x.yaml": "version: 1\n" + strings.Replace(strings.Replace(pre, "%s", "{url: '/'}", 1), "%s", "{url: '?fail=1'}", 1)})
	var unbound bool
	for _, d := range rep.Diagnostics {
		if d.Code == "yield.unbound" {
			unbound = true
		}
	}
	if !unbound {
		t.Errorf("an unsupplied, unshown yield is unbound:\n%s", formatAll(rep))
	}
}

// What a procedure's source supplies is the source's, not the target's: the
// target reads `id` from the row it holds, and a yield it never declared isn't
// handed to the check at all.
func TestASourceBindingDoesNotOverwriteTheTargetsYields(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "establish-yields", b)
	b.shows("fixture=seed", func(q string) []map[string]string {
		if strings.HasPrefix(q, "AddButton") {
			return []map[string]string{{"disabled": "false"}}
		}
		return seedList(q)
	})
	chk := l.CheckNamed("reads-the-row-it-holds")
	su := r.Setup("test-url", chk.Given, chk.Condition)
	if len(su.Problems) != 0 {
		t.Fatalf("problems: %+v", su.Problems)
	}
	if got := su.Captures["id"].S; got != "seed-1" {
		t.Errorf("$id = %q: the page's row is the target's, not the source's FIXTURE-1", got)
	}
	if v, ok := su.Captures["former"]; ok {
		t.Errorf("HasRow declares no `former`, but the check was handed %q", v.S)
	}
}
