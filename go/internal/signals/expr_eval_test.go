package signals

import "testing"

func evalWhere(t *testing.T, where string, caps map[string]Value, fields map[string]string) bool {
	t.Helper()
	l := loadRun(t, "policy")
	_ = l
	p := &parser{sink: &sink{}}
	ex := p.expr(where, Pos{})
	if ex == nil {
		t.Fatalf("%s: does not parse: %v", where, p.sink.list)
	}
	env := EvalEnv{Cap: func(n string) (Value, bool) { v, ok := caps[n]; return v, ok }}
	if fields != nil {
		env.Field = func(n string) (string, bool) { v, ok := fields[n]; return v, ok }
	}
	ok, err := EvalExpr(ex, env)
	if err != nil {
		t.Fatalf("%s: %v", where, err)
	}
	return ok
}

func TestEvalExpr(t *testing.T) {
	s := func(v string) Value { return str(v) }
	l := func(v ...string) Value { return list(v) }
	cases := []struct {
		where  string
		caps   map[string]Value
		fields map[string]string
		want   bool
	}{
		{"trim($b) == ''", map[string]Value{"b": s("   ")}, nil, true},
		{"trim($b) == ''", map[string]Value{"b": s(" x ")}, nil, false},
		{"lower($a) == 'abc'", map[string]Value{"a": s("ABC")}, nil, true},
		{"len($a) > 2", map[string]Value{"a": s("abc")}, nil, true},
		{"$a != $b", map[string]Value{"a": s("x"), "b": s("y")}, nil, true},
		// numbers compare as numbers, anything else as strings
		{"$n > 9", map[string]Value{"n": s("10")}, nil, true},
		{"$n > 'a9'", map[string]Value{"n": s("a10")}, nil, false},
		{"level == error", nil, map[string]string{"level": "error"}, true},
		{"status >= 500", nil, map[string]string{"status": "503"}, true},
		{"not ($a == 'x') and $b == 'y'", map[string]Value{"a": s("z"), "b": s("y")}, nil, true},
		{"$a == 'x' or $b == 'y'", map[string]Value{"a": s("z"), "b": s("q")}, nil, false},
		// list predicates
		{"seq($xs, ['a','b'])", map[string]Value{"xs": l("a", "b")}, nil, true},
		{"seq($xs, ['a','b'])", map[string]Value{"xs": l("b", "a")}, nil, false},
		{"set($xs, ['false'])", map[string]Value{"xs": l("false", "false")}, nil, true},
		{"set($xs, ['false'])", map[string]Value{"xs": l("false", "true")}, nil, false},
		// set() of an empty list is vacuously true (dok §2); count() says it separately
		{"set($xs, ['false'])", map[string]Value{"xs": l()}, nil, true},
		{"count($xs) == 0", map[string]Value{"xs": l()}, nil, true},
		{"count($xs) == 2", map[string]Value{"xs": l("a", "b")}, nil, true},
		{"sorted_by($xs, 'asc')", map[string]Value{"xs": l("2", "10", "11")}, nil, true},
		{"sorted_by($xs, 'desc')", map[string]Value{"xs": l("2", "10")}, nil, false},
		{"before($xs, 'a', 'c')", map[string]Value{"xs": l("a", "b", "c")}, nil, true},
		{"before($xs, 'c', 'a')", map[string]Value{"xs": l("a", "b", "c")}, nil, false},
		{"same_relative_order($xs, $ys)", map[string]Value{"xs": l("a", "b", "c"), "ys": l("a", "c")}, nil, true},
		{"same_relative_order($xs, $ys)", map[string]Value{"xs": l("a", "b", "c"), "ys": l("c", "a")}, nil, false},
		// arithmetic: numbers, left to right; `-` before a digit is a sign only
		// where a value can start
		{"$after == $before + 1", map[string]Value{"before": s("3"), "after": s("4")}, nil, true},
		{"$after == $before + 1", map[string]Value{"before": s("3"), "after": s("5")}, nil, false},
		{"$a - $b + 1 == 2", map[string]Value{"a": s("5"), "b": s("4")}, nil, true},
		{"$n-1 == 2", map[string]Value{"n": s("3")}, nil, true},
		{"$n -1 == 2", map[string]Value{"n": s("3")}, nil, true},
		{"$n - -1 == 4", map[string]Value{"n": s("3")}, nil, true},
		{"-2 + 5 == 3", nil, nil, true},
		{"count($xs) - count($ys) == 1", map[string]Value{"xs": l("a", "b"), "ys": l("c")}, nil, true},
		{"$a + 0.5 == 2.5", map[string]Value{"a": s("2")}, nil, true},
		{"len($s) + 1 > 3", map[string]Value{"s": s("abc")}, nil, true},
		// total: what isn't a number makes the result not a number, which no
		// comparison holds for, `!=` included
		{"$a + 1 == 1", map[string]Value{"a": s("x")}, nil, false},
		{"$a + 1 != 1", map[string]Value{"a": s("x")}, nil, false},
		{"$a + 1 < 5", map[string]Value{"a": s("x")}, nil, false},
		{"$a + 1 >= 5", map[string]Value{"a": l("x")}, nil, false},
		{"$a - $b == 0", map[string]Value{"a": s("NaN"), "b": s("NaN")}, nil, false},
		// ... and neither does it hold as a condition, nor does its negation
		{"$on and $a + 1", map[string]Value{"on": s("true"), "a": s("x")}, nil, false},
		{"$on or $a + 1", map[string]Value{"on": s("false"), "a": s("x")}, nil, false},
		{"not ($a - 1)", map[string]Value{"a": s("x")}, nil, false},
		{"$on and $a + 1", map[string]Value{"on": s("true"), "a": s("3")}, nil, true},
		{"not ($a - 1)", map[string]Value{"a": s("1")}, nil, true},
		// a negative literal after a boolean operator is a sign, not a subtraction
		{"$on and -1 < $limit", map[string]Value{"on": s("true"), "limit": s("5")}, nil, true},
		{"$on or -1 < $limit", map[string]Value{"on": s("false"), "limit": s("5")}, nil, true},
		{"not -1 > $limit", map[string]Value{"limit": s("5")}, nil, true},
		{"$a == 'x' and -1 + $n == 2", map[string]Value{"a": s("x"), "n": s("3")}, nil, true},
		{"($a == 'x') and -2 < 0", map[string]Value{"a": s("x")}, nil, true},
		// contains: a substring of a string (case sensitive), a member of a list
		{"contains($s, 'ell')", map[string]Value{"s": s("hello")}, nil, true},
		{"contains($s, 'ELL')", map[string]Value{"s": s("hello")}, nil, false},
		{"contains(lower($s), 'ell')", map[string]Value{"s": s("HELLO")}, nil, true},
		{"contains($s, '')", map[string]Value{"s": s("")}, nil, true},
		{"contains($s, $t)", map[string]Value{"s": s("abc"), "t": s("abcd")}, nil, false},
		{"contains($xs, 'b')", map[string]Value{"xs": l("a", "b")}, nil, true},
		{"contains($xs, 'ab')", map[string]Value{"xs": l("a", "b")}, nil, false},
		{"contains($xs, $x)", map[string]Value{"xs": l(), "x": s("a")}, nil, false},
		{"not contains($xs, $x)", map[string]Value{"xs": l("a"), "x": s("b")}, nil, true},
		// first: the first member; "" for an empty list
		{"first($xs) == 'a'", map[string]Value{"xs": l("a", "b")}, nil, true},
		{"first($xs) == ''", map[string]Value{"xs": l()}, nil, true},
		{"first($xs) == $y", map[string]Value{"xs": l("7", "8"), "y": s("7")}, nil, true},
		// disjoint: no member in common; vacuous when either list is empty
		{"disjoint($xs, $ys)", map[string]Value{"xs": l("a", "b"), "ys": l("c")}, nil, true},
		{"disjoint($xs, $ys)", map[string]Value{"xs": l("a", "b"), "ys": l("b", "c")}, nil, false},
		{"disjoint($xs, $ys)", map[string]Value{"xs": l(), "ys": l("c")}, nil, true},
		{"disjoint($xs, $ys)", map[string]Value{"xs": l("a"), "ys": l()}, nil, true},
		{"disjoint($xs, ['x', 'y'])", map[string]Value{"xs": l("a", "y")}, nil, false},
		{"disjoint($xs, ['x', 'y'])", map[string]Value{"xs": l("a", "b")}, nil, true},
		// ChooseFilter's rule
		{"$filter == 'all' or ($filter == 'active' and set($flags, ['false'])) or ($filter == 'completed' and set($flags, ['true']))",
			map[string]Value{"filter": s("active"), "flags": l("false", "false")}, nil, true},
		{"$filter == 'all' or ($filter == 'active' and set($flags, ['false'])) or ($filter == 'completed' and set($flags, ['true']))",
			map[string]Value{"filter": s("completed"), "flags": l("true", "false")}, nil, false},
	}
	for _, c := range cases {
		if got := evalWhere(t, c.where, c.caps, c.fields); got != c.want {
			t.Errorf("%s with %v: got %v", c.where, c.caps, got)
		}
	}
}
