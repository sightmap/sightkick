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
