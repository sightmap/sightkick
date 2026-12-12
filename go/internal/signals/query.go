package signals

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	sm "github.com/sightmap/sightmap/go/sightmap"
)

// substVal replaces the captures in a value with what the frame holds. A
// value that is a capture must be a single value.
func substVal(v *Val, f *Frame) (string, error) {
	if v == nil {
		return "", nil
	}
	if v.Capture != "" {
		x, ok := f.lookup(v.Capture)
		if !ok {
			return "", fmt.Errorf("`$%s` has no value yet", v.Capture)
		}
		if x.List {
			return "", fmt.Errorf("`$%s` is a list", v.Capture)
		}
		return x.S, nil
	}
	var err error
	out := captureRe.ReplaceAllStringFunc(v.Raw, func(m string) string {
		x, ok := f.lookup(m[1:])
		if !ok || x.List {
			err = fmt.Errorf("`%s` has no single value yet", m)
			return m
		}
		return x.S
	})
	return out, err
}

// readBind is a capture on a state's last component that nothing bound yet:
// the run reads the property from the first match.
type readBind struct{ prop, capture string }

// quoteVal writes a value the way sightmap's query grammar reads it.
func quoteVal(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// buildQuery renders a component query for the CLI with every bound capture
// substituted. With reads allowed, a predicate whose capture is not yet bound
// is dropped from the query and returned as a read (taken from the page once
// the state holds); a predicate that asks for the empty string is returned as
// an empty-property check, because sightmap omits an empty value (the
// property is absent).
func buildQuery(q *Query, f *Frame, reads bool) (string, []readBind, []string, error) {
	var b strings.Builder
	var rb []readBind
	var empties []string
	for pi, part := range q.Parts {
		last := pi == len(q.Parts)-1
		if pi > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(part.Name)
		for _, pr := range part.Preds {
			val := ""
			if pr.Val != nil && pr.Val.Capture != "" {
				x, ok := f.lookup(pr.Val.Capture)
				switch {
				case ok && x.List:
					return "", nil, nil, fmt.Errorf("`$%s` is a list, not a value for [%s]", pr.Val.Capture, pr.Prop)
				case ok:
					val = x.S
				case reads && last && pr.Op == "=":
					rb = append(rb, readBind{pr.Prop, pr.Val.Capture})
					continue
				default:
					return "", nil, nil, fmt.Errorf("`$%s` has no value yet", pr.Val.Capture)
				}
			} else {
				v, err := substVal(pr.Val, f)
				if err != nil {
					return "", nil, nil, err
				}
				val = v
			}
			if val == "" && pr.Op == "=" && reads && last {
				empties = append(empties, pr.Prop)
				continue
			}
			ci := ""
			if pr.CI {
				ci = " i"
			}
			fmt.Fprintf(&b, "[%s%s%s%s]", pr.Prop, pr.Op, quoteVal(val), ci)
		}
	}
	if q.Index >= 0 {
		fmt.Fprintf(&b, "#%d", q.Index)
	}
	return b.String(), rb, empties, nil
}

// viewByName finds a view in the corpus.
func (r *Runner) viewByName(name string) *sm.ViewDef {
	if r.L.Corpus == nil {
		return nil
	}
	return r.L.Corpus.ViewByName(name)
}

// viewURL is where `navigate: VIEW` goes: the base URL plus the view's route
// with its `:name` segments and url.query properties filled from the query's
// predicates.
func (r *Runner) viewURL(q *Query, f *Frame) (string, error) {
	if q.Wild {
		return "", fmt.Errorf("`navigate: *` names no view to go to")
	}
	v := r.viewByName(q.Parts[0].Name)
	if v == nil {
		return "", fmt.Errorf("no view %q in the corpus", q.Parts[0].Name)
	}
	vals := map[string]string{}
	for _, pr := range q.Parts[0].Preds {
		x, err := substVal(pr.Val, f)
		if err != nil {
			return "", err
		}
		vals[pr.Prop] = x
	}
	path, cond, _ := strings.Cut(v.Route, "?")
	if strings.Contains(path, "*") {
		return "", fmt.Errorf("view %s's route %q has a wildcard: the driver can't tell where to go", v.Name, v.Route)
	}
	segs := strings.Split(path, "/")
	for i, seg := range segs {
		if m := routeParamRe.FindStringSubmatch(seg); m != nil {
			x, ok := vals[m[1]]
			if !ok {
				return "", fmt.Errorf("view %s needs a value for route parameter :%s", v.Name, m[1])
			}
			segs[i] = url.PathEscape(x)
			delete(vals, m[1])
		}
	}
	out := strings.Join(segs, "/")
	qv := url.Values{}
	for _, c := range strings.Split(cond, "&") {
		if k, val, ok := strings.Cut(c, "="); ok && !strings.HasPrefix(val, ":") {
			qv.Set(k, val)
		}
	}
	for _, p := range v.Properties {
		if p.Extract.From == sm.FromURLQuery {
			if x, ok := vals[p.Name]; ok {
				qv.Set(p.Extract.Path, x)
			}
		}
	}
	if len(qv) > 0 {
		out += "?" + qv.Encode()
	}
	return strings.TrimRight(r.Base, "/") + out, nil
}

// armValues renders a scenario step's arm template (`?latency={{ms}}`) as the
// query parameters it sets.
func (r *Runner) armValues(st ScenStep) (url.Values, error) {
	sc := r.L.r.scens[st.Name]
	if sc == nil {
		return nil, fmt.Errorf("no scenario %q", st.Name)
	}
	if sc.ArmWhen != "" && sc.ArmWhen != "load" {
		return nil, fmt.Errorf("scenario %s arms `when: %s`; the CLI driver arms at load only", sc.Name, sc.ArmWhen)
	}
	args := map[string]string{}
	if st.Arg != nil && len(sc.Params) == 1 {
		args[sc.Params[0]] = st.Arg.Raw
	}
	for k, v := range st.Args {
		args[k] = v.Raw
	}
	raw := templateRe.ReplaceAllStringFunc(sc.ArmURL, func(m string) string {
		name := templateRe.FindStringSubmatch(m)[1]
		return url.QueryEscape(args[name])
	})
	if !strings.HasPrefix(raw, "?") {
		return nil, fmt.Errorf("scenario %s arms with %q; the CLI driver takes a `?query` only", sc.Name, sc.ArmURL)
	}
	return url.ParseQuery(strings.TrimPrefix(raw, "?"))
}

// armKeys are the query parameters a scenario owns, whatever its arguments.
func (r *Runner) armKeys(sc *Scenario) []string {
	raw := strings.TrimPrefix(templateRe.ReplaceAllString(sc.ArmURL, ""), "?")
	var out []string
	for _, kv := range strings.Split(raw, "&") {
		if k, _, _ := strings.Cut(kv, "="); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// applyArmed rewrites a page URL's query so exactly the armed scenarios are in
// it: the keys every declared scenario owns are removed, then the armed ones
// set.
func (r *Runner) applyArmed(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	q := u.Query()
	for _, sc := range r.L.Doc.Scenarios {
		for _, k := range r.armKeys(sc) {
			q.Del(k)
		}
	}
	for _, st := range r.armed {
		vals, err := r.armValues(st)
		if err != nil {
			return "", err
		}
		for k, vs := range vals {
			q[k] = vs
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// describeScen renders an armed scenario for the trace.
func describeStep(st ScenStep) string {
	switch {
	case st.Clear:
		return "clear " + st.Name
	case st.Arg != nil:
		return st.Name + ":" + st.Arg.Raw
	case len(st.Args) > 0:
		var kv []string
		for k, v := range st.Args {
			kv = append(kv, k+"="+v.Raw)
		}
		return st.Name + ":" + strings.Join(kv, ",")
	}
	return st.Name
}

func itoa(n int) string { return strconv.Itoa(n) }

func sortStrings(xs []string) { sort.Strings(xs) }

// buildQueryNoReads is buildQuery for a query that must be fully bound.
func buildQueryNoReads(q *Query, f *Frame) (string, []readBind, []string, error) {
	return buildQuery(q, f, false)
}
