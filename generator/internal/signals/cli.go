package signals

import (
	"fmt"
	"strings"
)

// ParseParams reads `--param k=v` flags. A value that is a JSON array of
// strings is a list parameter (`--param 'text=["a","b"]'`); a key given more
// than once is a list too; anything else is the string as written.
func ParseParams(args []string) (map[string]any, error) {
	out := map[string]any{}
	for _, a := range args {
		k, v, ok := strings.Cut(a, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("--param %q is not in k=v form", a)
		}
		var item any = v
		if strings.HasPrefix(v, "[") {
			xs, err := parseStringList(v)
			if err != nil {
				return nil, fmt.Errorf("--param %s: %v", k, err)
			}
			item = xs
		}
		prev, seen := out[k]
		switch {
		case !seen:
			out[k] = item
		default:
			var xs []string
			switch p := prev.(type) {
			case string:
				xs = []string{p}
			case []string:
				xs = p
			}
			switch it := item.(type) {
			case string:
				xs = append(xs, it)
			case []string:
				xs = append(xs, it...)
			}
			out[k] = xs
		}
	}
	return out, nil
}

// ParseScenario reads `--scenario NAME[:args]`. A scenario with one parameter
// takes its value after the first colon (`fail:/api/todos`, `latency:800`); one
// with several takes `k=v,k=v`. `clear:NAME` clears.
func (l *Loaded) ParseScenario(spec string) (ScenStep, error) {
	name, arg, hasArg := strings.Cut(spec, ":")
	if name == "clear" && hasArg {
		return ScenStep{Name: arg, Clear: true}, nil
	}
	sc := l.r.scens[name]
	if sc == nil {
		return ScenStep{}, fmt.Errorf("no scenario %q%s", name, hintSuffix(name, l.r.scenarioNames()))
	}
	st := ScenStep{Name: name}
	switch {
	case !hasArg:
	case len(sc.Params) == 1:
		st.Arg = parseVal(arg)
		st.Arg.Raw = arg
	default:
		st.Args = map[string]*Val{}
		for _, kv := range strings.Split(arg, ",") {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				return ScenStep{}, fmt.Errorf("--scenario %s: arguments are k=v,k=v (parameters: %s)", spec, strings.Join(sc.Params, ", "))
			}
			val := parseVal(v)
			val.Raw = v
			st.Args[k] = val
		}
	}
	return st, nil
}

// Reset puts the app in its first state: storage cleared and the page loaded
// from scratch, with no scenario armed, reset to the named fixture (dok §15).
// An empty name means the design's default fixture; a design that declares no
// fixtures is loaded as it is.
func (r *Runner) Reset(fixture string) error {
	r.defaults()
	if err := r.B.ClearStorage(); err != nil {
		return err
	}
	if r.Viewport != nil {
		if err := r.B.Resize(r.Viewport.W, r.Viewport.H); err != nil {
			return err
		}
	}
	if fixture == "" && len(r.L.Doc.Fixtures) > 0 {
		fixture = DefaultFixture
	}
	url := strings.TrimRight(r.Base, "/") + "/"
	if fixture != "" {
		url += FixtureQuery(fixture)
	}
	return r.B.Navigate(url)
}
