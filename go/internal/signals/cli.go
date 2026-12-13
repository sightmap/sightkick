package signals

import (
	"fmt"
	"net/url"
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

// ParseCondition reads `--condition NAME[:k=v,...]` for `signals run`. A
// condition with one parameter takes its value after the colon
// (`fail:AddTodo`); one with several takes `k=v,k=v`.
func (l *Loaded) ParseCondition(spec string) (*CondUse, error) {
	name, arg, hasArg := strings.Cut(spec, ":")
	cd := l.r.conds[name]
	if cd == nil {
		return nil, fmt.Errorf("no condition %q%s", name, hintSuffix(name, l.r.conditionNames()))
	}
	cu := &CondUse{Name: name, Args: map[string]*Val{}}
	switch {
	case !hasArg:
	case len(cd.Params) == 1 && !strings.Contains(arg, "="):
		cu.Args[cd.Params[0]] = &Val{Raw: arg}
	default:
		for _, kv := range strings.Split(arg, ",") {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				return nil, fmt.Errorf("--condition %s: arguments are k=v,k=v (parameters: %s)", spec, strings.Join(cd.Params, ", "))
			}
			cu.Args[k] = &Val{Raw: v}
		}
	}
	if err := l.r.resolveUse(cu); err != nil {
		return nil, err
	}
	return cu, nil
}

// FixtureParam is the query parameter the style layer's `fixture:` key loads
// (`/?fixture=empty`): the app's own seed hook. sightkick doesn't know what it
// means; the style layer names a value and the page is loaded with it.
const FixtureParam = "fixture"

// FixtureQuery is the query that loads the app with the named seed.
func FixtureQuery(name string) string {
	return "?" + FixtureParam + "=" + url.QueryEscape(name)
}

// Reset puts the app in its first state: storage cleared and the page loaded
// from scratch, with nothing caused. seed, when set, is added to the load as the
// app's `?fixture=` hook (the style layer's `fixture:` key); a check's data
// comes from its precondition's binding instead (Setup).
func (r *Runner) Reset(seed string) error {
	r.defaults()
	if err := r.B.ClearStorage(); err != nil {
		return err
	}
	if r.Viewport != nil {
		if err := r.B.Resize(r.Viewport.W, r.Viewport.H); err != nil {
			return err
		}
	}
	r.Carry = nil
	target := strings.TrimRight(r.Base, "/") + "/"
	if seed != "" {
		target += FixtureQuery(seed)
	}
	return r.B.Navigate(target)
}

// HasPrecondition says whether a precondition is declared.
func (l *Loaded) HasPrecondition(name string) bool { return l.r.preconds[name] != nil }

// PreconditionNames lists the declared preconditions, sorted.
func (l *Loaded) PreconditionNames() []string { return l.r.preconditionNames() }

// HintFor is a did-you-mean suffix for name among candidates, or "".
func (l *Loaded) HintFor(name string, candidates []string) string {
	return hintSuffix(name, candidates)
}
