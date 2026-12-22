package signals

import (
	"strings"
	"testing"
)

// A precondition's `holds:` may carry a `where:`, like any state.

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

// A `where:` on an `at:` item is judged like one on a `state:` item.
func TestHoldsWhereOnAnAtStateIsJudged(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "holds-where", b)
	b.shows("fixture=seed", seedList)
	chk := l.CheckNamed("at-where")
	su := r.Setup("test-url", chk.Given, chk.Condition)
	if len(su.Problems) != 1 || su.Problems[0].Phase != "precondition" || su.Problems[0].Element != "AtListWhere" {
		t.Fatalf("want one precondition problem: %+v", su.Problems)
	}
	has(t, su.Problems[0].Want+su.Problems[0].Saw, "$first == nothing")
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

// A negated state holds when nothing matches and binds nothing, so there is no
// capture for a `where:` to judge. The parser refuses it wherever a state
// appears, so the driver, recognition and lint never read it differently.
func TestWhereOnANegatedStateIsRefused(t *testing.T) {
	cases := []struct{ name, src string }{
		{"holds", `version: 1
preconditions:
  - name: NoDialog
    holds:
      - state: 'Dialog[id=$id]'
        negate: true
        where: $id == b
`},
		{"a signal pattern", `version: 1
signals:
  - name: Closes
    match:
      seq:
        - click: AddButton
        - state: 'Dialog[id=$id]'
          negate: true
          where: $id == b
`},
		{"a drive", `version: 1
checks:
  - name: C
    drive:
      seq:
        - click: AddButton
        - state: 'Dialog[id=$id]'
          negate: true
          where: $id == b
`},
		{"an expect", `version: 1
checks:
  - name: C
    drive: {click: AddButton}
    expect:
      state: 'Dialog[id=$id]'
      negate: true
      where: $id == b
`},
	}
	for _, c := range cases {
		rep := lintSrc(t, map[string]string{"x.yaml": c.src})
		var found bool
		for _, d := range rep.Diagnostics {
			if d.Code == "state.negate-where" && d.Severity == "error" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: no state.negate-where error:\n%s", c.name, formatAll(rep))
		}
	}
	// The same state without `negate:` is fine.
	rep := lintSrc(t, map[string]string{"x.yaml": `version: 1
signals:
  - name: Closes
    match:
      seq:
        - click: AddButton
        - state: 'Dialog[id=$id]'
          where: $id == b
`})
	for _, d := range rep.Diagnostics {
		if d.Code == "state.negate-where" {
			t.Errorf("a state that holds was refused:\n%s", formatAll(rep))
		}
	}
}
