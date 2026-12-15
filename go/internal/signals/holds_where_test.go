package signals

import (
	"strings"
	"testing"
)

// A precondition's `holds:` may carry a `where:`: dok §19, preconditions.

func oneRow(q string) []map[string]string {
	rows := seedList(q)
	if strings.HasPrefix(q, "TodoItem") {
		return rows[:1]
	}
	return rows
}

func TestHoldsWhereBindsTheMatchThatSatisfiesIt(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "holds-where", b)
	b.shows("fixture=seed", seedList)
	chk := l.CheckNamed("another-row")
	su := r.Setup("test-url", chk.Given, chk.Condition)
	if len(su.Problems) != 0 {
		t.Fatalf("problems: %+v", su.Problems)
	}
	// $first is the first row; the other is the one `$other != $first` leaves.
	if su.Captures["id"].S != "seed-2" || su.Captures["text"].S != "Water the ferns" {
		t.Errorf("captures = %+v", su.Captures)
	}
}

func TestHoldsWhereThatNothingSatisfiesIsPreconditionNotMet(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "holds-where", b)
	b.shows("fixture=seed", oneRow) // a single row: no other one
	chk := l.CheckNamed("another-row")
	su := r.Setup("test-url", chk.Given, chk.Condition)
	if len(su.Problems) != 1 || su.Problems[0].Phase != "precondition" || su.Problems[0].Element != "AnotherRow" {
		t.Fatalf("want one precondition problem: %+v", su.Problems)
	}
	has(t, su.Problems[0].Format(), "precondition not met: AnotherRow")
	has(t, su.Problems[0].Want+su.Problems[0].Saw, "$other != $first")
}

func TestHoldsWhereOnAListState(t *testing.T) {
	l := loadRun(t, "holds-where")
	chk := l.CheckNamed("several-rows")

	b := newPageBackend()
	_, r := runnerFor(t, "holds-where", b)
	b.shows("fixture=seed", seedList)
	if su := r.Setup("test-url", chk.Given, chk.Condition); len(su.Problems) != 0 {
		t.Fatalf("two rows: %+v", su.Problems)
	}

	b = newPageBackend()
	_, r = runnerFor(t, "holds-where", b)
	b.shows("fixture=seed", oneRow)
	su := r.Setup("test-url", chk.Given, chk.Condition)
	if len(su.Problems) != 1 {
		t.Fatalf("one row is not several: %+v", su.Problems)
	}
	has(t, su.Problems[0].Want+su.Problems[0].Saw, "count($ids) > 1")
}

func TestHoldsWhereIsLinted(t *testing.T) {
	base := `
signals:
  - name: Add
    match: {click: AddButton}
preconditions:
  - name: A
    holds:
`
	cases := []struct{ name, holds, code, has string }{
		{"unbound capture", "      - state: 'TodoItem[id=$a]'\n        where: $a != $nothing\n", "capture.unbound", "`$nothing`"},
		{"a bad where", "      - state: 'TodoItem[id=$a]'\n        where: $a = 1\n", "expr.parse", "write `==`"},
		{"a list read as a single value", "      - state: 'TodoItem[id=$a]'\n        where: count($a) > 1\n", "expr.type", "`$a` is a single"},
	}
	for _, c := range cases {
		rep := lintSrc(t, map[string]string{"x.yaml": base + c.holds})
		var found bool
		for _, d := range rep.Diagnostics {
			if d.Code == c.code && strings.Contains(d.Message+d.Hint, c.has) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: want %s %q in:\n%s", c.name, c.code, c.has, formatAll(rep))
		}
	}
	// A `where:` over what earlier states bound is fine.
	rep := lintSrc(t, map[string]string{"x.yaml": base + "      - state: 'TodoItem[id=$a]'\n      - state: 'TodoItem[id=$b]'\n        where: $b != $a\n"})
	if HasErrors(rep.Diagnostics) {
		t.Fatalf("%s", formatAll(rep))
	}
}
