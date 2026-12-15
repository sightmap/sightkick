package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `driver: {intercept: R, status: 500, nth: 2}` faults only the 2nd matching
// request: sightmap's `intercept add --skip 1 --times 1` (dok §19, bindings).

func TestDriverNthSkipsTheEarlierRequests(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "intercept-nth", b)
	chk := l.CheckNamed("second-add-fails")
	su := r.Setup("test-generic", chk.Given, chk.Condition)
	if len(su.Problems) != 0 {
		t.Fatalf("problems: %+v", su.Problems)
	}
	if len(b.rules) != 1 || b.rules[0] != (InterceptRule{Request: "AddTodo", Status: 500, Nth: 2}) {
		t.Fatalf("rules = %+v", b.rules)
	}
}

func TestCLIBackendInterceptsOnlyTheNth(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sightmap")
	log := filepath.Join(dir, "calls")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho \"$@\" >> "+log+"\necho icpt-1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	b := &CLIBackend{Bin: bin, CorpusDir: dir, Dir: dir}
	for _, r := range []InterceptRule{{Request: "AddTodo", Status: 500, Nth: 2}, {Request: "AddTodo", Status: 500}} {
		if _, err := b.Intercept(r); err != nil {
			t.Fatal(err)
		}
	}
	calls, _ := os.ReadFile(log)
	lines := strings.Split(strings.TrimSpace(string(calls)), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "browser intercept add AddTodo --status 500 --skip 1 --times 1 ") {
		t.Errorf("the 2nd request is one skipped and one faulted: %q", lines)
	}
	if strings.Contains(lines[1], "--skip") || strings.Contains(lines[1], "--times") {
		t.Errorf("without nth every request is faulted: %q", lines[1])
	}
}

func TestDriverNthIsLinted(t *testing.T) {
	src := func(nth string) map[string]string {
		return map[string]string{"x.yaml": `
version: 1
signals:
  - name: Add
    match: {click: AddButton}
conditions:
  - name: fail
    params: [request]
    observed: {response: '{{request}}[status>=500]'}
environments:
  t:
    causes: [click]
    condition:
      fail: {driver: {intercept: '{{request}}', status: 500, nth: ` + nth + `}}
`}
	}
	for _, ok := range []string{"1", "2", "'{{request}}'"} {
		if rep := lintSrc(t, src(ok)); HasErrors(rep.Diagnostics) {
			t.Errorf("nth: %s: %s", ok, formatAll(rep))
		}
	}
	for _, bad := range []string{"0", "second", "-1"} {
		rep := lintSrc(t, src(bad))
		var found bool
		for _, d := range rep.Diagnostics {
			if d.Code == "binding.driver" && strings.Contains(d.Message, "`nth` counts from 1") {
				found = true
			}
		}
		if !found {
			t.Errorf("nth: %s should be an error:\n%s", bad, formatAll(rep))
		}
	}
}
