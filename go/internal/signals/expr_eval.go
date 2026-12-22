package signals

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// EvalEnv is what a `where:` expression reads: captures and, when the element
// the `where:` sits on is an event, that event's fields.
type EvalEnv struct {
	// Cap returns a capture's value.
	Cap func(name string) (Value, bool)
	// Field returns a field of the element (`level`, `status`); nil for none.
	Field func(name string) (string, bool)
}

// Value is a capture's value: a string, or a list of strings (a `rep:` capture
// or a list state).
type Value struct {
	S    string
	L    []string
	List bool
}

func str(s string) Value    { return Value{S: s} }
func list(l []string) Value { return Value{L: l, List: true} }
func (v Value) Any() any {
	if v.List {
		if v.L == nil {
			return []string{}
		}
		return v.L
	}
	return v.S
}

// EvalExpr evaluates a `where:` expression. The language is total, so the only
// errors are unbound captures and type misuse that lint also reports.
func EvalExpr(ex *Expr, env EvalEnv) (bool, error) {
	v, err := evalNode(ex.Root, env)
	if err != nil {
		return false, fmt.Errorf("`where: %s`: %w", ex.Raw, err)
	}
	if v.kind != 'b' {
		return false, fmt.Errorf("`where: %s` is not a condition", ex.Raw)
	}
	return v.b, nil
}

type ev struct {
	kind byte // s n b l
	s    string
	n    float64
	b    bool
	l    []string
}

func (v ev) text() string {
	switch v.kind {
	case 'n':
		return strconv.FormatFloat(v.n, 'f', -1, 64)
	case 'b':
		return strconv.FormatBool(v.b)
	}
	return v.s
}

func evalNode(x *ExprNode, env EvalEnv) (ev, error) {
	switch x.Kind {
	case XStr:
		return ev{kind: 's', s: x.Text}, nil
	case XNum:
		return ev{kind: 'n', n: x.Num}, nil
	case XCap:
		v, ok := env.Cap(x.Text)
		if !ok {
			return ev{}, fmt.Errorf("`$%s` is not bound", x.Text)
		}
		if v.List {
			return ev{kind: 'l', l: v.L}, nil
		}
		return ev{kind: 's', s: v.S}, nil
	case XWord:
		if env.Field != nil {
			if s, ok := env.Field(x.Text); ok {
				return ev{kind: 's', s: s}, nil
			}
		}
		return ev{kind: 's', s: x.Text}, nil
	case XList:
		var out []string
		for _, a := range x.Args {
			v, err := evalNode(a, env)
			if err != nil {
				return ev{}, err
			}
			out = append(out, v.text())
		}
		return ev{kind: 'l', l: out}, nil
	case XNot:
		v, err := evalNode(x.Args[0], env)
		if err != nil {
			return ev{}, err
		}
		if notANumber(v) {
			return ev{kind: 'b'}, nil // nor does its negation
		}
		return ev{kind: 'b', b: !truthy(v)}, nil
	case XBin:
		return evalBin(x, env)
	case XCall:
		return evalCall(x, env)
	}
	return ev{}, fmt.Errorf("unknown expression %q", x.Kind)
}

func truthy(v ev) bool {
	switch v.kind {
	case 'b':
		return v.b
	case 'n':
		return v.n != 0 && !math.IsNaN(v.n) // not a number holds for nothing
	}
	return v.s != "" && v.s != "false"
}

func evalBin(x *ExprNode, env EvalEnv) (ev, error) {
	l, err := evalNode(x.Args[0], env)
	if err != nil {
		return ev{}, err
	}
	// and/or short-circuit; nothing in the language has effects, so this only
	// spares evaluating a branch whose captures may be unbound.
	switch x.Text {
	case "and":
		if !truthy(l) {
			return ev{kind: 'b'}, nil
		}
		r, err := evalNode(x.Args[1], env)
		return ev{kind: 'b', b: truthy(r)}, err
	case "or":
		if truthy(l) {
			return ev{kind: 'b', b: true}, nil
		}
		r, err := evalNode(x.Args[1], env)
		return ev{kind: 'b', b: truthy(r)}, err
	}
	r, err := evalNode(x.Args[1], env)
	if err != nil {
		return ev{}, err
	}
	if x.Text == "+" || x.Text == "-" {
		a, b := numOf(l), numOf(r)
		if x.Text == "-" {
			b = -b
		}
		return ev{kind: 'n', n: a + b}, nil
	}
	if notANumber(l) || notANumber(r) {
		return ev{kind: 'b'}, nil
	}
	if l.kind == 'l' || r.kind == 'l' {
		if x.Text != "==" && x.Text != "!=" {
			return ev{}, fmt.Errorf("a list can't be ordered with %s", x.Text)
		}
		eq := l.kind == r.kind && slices.Equal(l.l, r.l)
		return ev{kind: 'b', b: eq == (x.Text == "==")}, nil
	}
	return ev{kind: 'b', b: compareScalars(x.Text, l.text(), r.text())}, nil
}

// numOf reads a value as a number for arithmetic. Anything that isn't one (a
// word, a list, an infinity) is NaN, which keeps `+` and `-` total: the sum is
// then not a number, and no comparison holds for it (notANumber).
func numOf(v ev) float64 {
	switch v.kind {
	case 'n':
		return v.n
	case 's':
		if f, ok := finiteNumber(v.s); ok {
			return f
		}
	}
	return math.NaN()
}

// finiteNumber reads a string as a number for arithmetic: one ParseFloat
// accepts that is neither an infinity nor NaN. Lint and evaluation both ask it,
// so a literal that can't be a number at run time is refused at lint.
func finiteNumber(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f, err == nil && !math.IsInf(f, 0) && !math.IsNaN(f)
}

// notANumber says whether v is the result of arithmetic that wasn't one. A
// comparison with it is false, `!=` included: a value nobody could compute
// neither equals nor differs from anything.
func notANumber(v ev) bool { return v.kind == 'n' && math.IsNaN(v.n) }

// compareScalars compares as numbers when both sides are numbers, and as
// strings otherwise (dok §3).
func compareScalars(op, a, b string) bool {
	c := 0
	fa, ea := strconv.ParseFloat(a, 64)
	fb, eb := strconv.ParseFloat(b, 64)
	if ea == nil && eb == nil {
		switch {
		case fa < fb:
			c = -1
		case fa > fb:
			c = 1
		}
	} else {
		c = strings.Compare(a, b)
	}
	switch op {
	case "==":
		return c == 0
	case "!=":
		return c != 0
	case "<":
		return c < 0
	case "<=":
		return c <= 0
	case ">":
		return c > 0
	case ">=":
		return c >= 0
	}
	return false
}

func evalCall(x *ExprNode, env EvalEnv) (ev, error) {
	args := make([]ev, len(x.Args))
	for i, a := range x.Args {
		v, err := evalNode(a, env)
		if err != nil {
			return ev{}, err
		}
		args[i] = v
	}
	needList := func(i int) ([]string, error) {
		if args[i].kind != 'l' {
			return nil, fmt.Errorf("%s() argument %d must be a list", x.Text, i+1)
		}
		return args[i].l, nil
	}
	boolean := func(b bool) (ev, error) { return ev{kind: 'b', b: b}, nil }
	switch x.Text {
	case "trim":
		return ev{kind: 's', s: strings.TrimSpace(args[0].text())}, nil
	case "lower":
		return ev{kind: 's', s: strings.ToLower(args[0].text())}, nil
	case "len":
		return ev{kind: 'n', n: float64(len([]rune(args[0].text())))}, nil
	case "contains":
		// A list contains a member; a string contains a substring (case
		// sensitive; every string contains the empty one).
		if args[0].kind == 'l' {
			return boolean(slices.Contains(args[0].l, args[1].text()))
		}
		return boolean(strings.Contains(args[0].text(), args[1].text()))
	case "first":
		// The first member, or the empty string for an empty list.
		xs, err := needList(0)
		if err != nil || len(xs) == 0 {
			return ev{kind: 's'}, err
		}
		return ev{kind: 's', s: xs[0]}, nil
	case "disjoint":
		// No member in common: vacuously true when either list is empty.
		xs, err := needList(0)
		if err != nil {
			return ev{}, err
		}
		ys, err := needList(1)
		if err != nil {
			return ev{}, err
		}
		return boolean(!slices.ContainsFunc(xs, func(x string) bool { return slices.Contains(ys, x) }))
	case "count":
		xs, err := needList(0)
		return ev{kind: 'n', n: float64(len(xs))}, err
	case "seq":
		xs, err := needList(0)
		if err != nil {
			return ev{}, err
		}
		want, err := needList(1)
		if err != nil {
			return ev{}, err
		}
		return boolean(slices.Equal(xs, want))
	case "set":
		// Every member of the list is in the set: vacuously true when the list
		// is empty (dok §2).
		xs, err := needList(0)
		if err != nil {
			return ev{}, err
		}
		want, err := needList(1)
		if err != nil {
			return ev{}, err
		}
		for _, v := range xs {
			if !slices.Contains(want, v) {
				return boolean(false)
			}
		}
		return boolean(true)
	case "sorted_by":
		// The key says the direction: `asc` (the default) or `desc`. Numbers
		// order as numbers.
		xs, err := needList(0)
		if err != nil {
			return ev{}, err
		}
		desc := args[1].text() == "desc"
		return boolean(sort.SliceIsSorted(xs, func(i, j int) bool {
			if desc {
				return compareScalars(">", xs[i], xs[j])
			}
			return compareScalars("<", xs[i], xs[j])
		}))
	case "before":
		xs, err := needList(0)
		if err != nil {
			return ev{}, err
		}
		i, j := slices.Index(xs, args[1].text()), slices.Index(xs, args[2].text())
		return boolean(i >= 0 && j >= 0 && i < j)
	case "same_relative_order":
		xs, err := needList(0)
		if err != nil {
			return ev{}, err
		}
		ys, err := needList(1)
		if err != nil {
			return ev{}, err
		}
		in := func(src, other []string) []string {
			var out []string
			for _, v := range src {
				if slices.Contains(other, v) {
					out = append(out, v)
				}
			}
			return out
		}
		return boolean(slices.Equal(in(xs, ys), in(ys, xs)))
	}
	return ev{}, fmt.Errorf("unknown function %q", x.Text)
}
