package signals

import (
	"net/url"
	"strconv"
	"strings"

	sm "github.com/sightmap/sightmap/go/sightmap"
)

// This file matches observed network and console records against the
// `response:`, `request:` and `message:` elements of a pattern.

// routeParamValues matches a route pattern (`/api/todos/:id`) against a URL
// path and returns the values its `:name` segments bound. The match rule is
// sightmap's (SEP-0008); the daemon does not report these values, so the
// driver reads them itself.
func routeParamValues(route, path string) (map[string]string, bool) {
	route, _, _ = strings.Cut(route, "?")
	r := strings.Split(strings.Trim(route, "/"), "/")
	p := strings.Split(strings.Trim(path, "/"), "/")
	out := map[string]string{}
	for i, seg := range r {
		if seg == "**" {
			return out, true
		}
		if i >= len(p) {
			return nil, false
		}
		if m := routeParamRe.FindStringSubmatch(seg); m != nil {
			v, err := url.PathUnescape(p[i])
			if err != nil {
				v = p[i]
			}
			out[m[1]] = v
			continue
		}
		if seg != "*" && seg != p[i] {
			return nil, false
		}
	}
	return out, len(p) == len(r)
}

// requestDef finds a request definition by name: global first, then view-scoped.
func requestDef(c *sm.Corpus, name string) *sm.RequestDef {
	if c == nil {
		return nil
	}
	for i := range c.Requests {
		if c.Requests[i].Name == name {
			return &c.Requests[i]
		}
	}
	for _, v := range c.Views {
		for i := range v.Requests {
			if v.Requests[i].Name == name {
				return &v.Requests[i]
			}
		}
	}
	return nil
}

// urlProps are the properties a request carries in its URL: `:name` route
// bindings (unless a `url.path` property renames one) and the `url.query` and
// `url.path` properties the definition declares.
func urlProps(c *sm.Corpus, name, rawURL string) map[string]string {
	def := requestDef(c, name)
	if def == nil {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	segs, _ := routeParamValues(def.Route, u.Path)
	renamed := map[string]bool{}
	for _, p := range def.Properties {
		switch p.Extract.From {
		case sm.FromURLPath:
			if v, ok := segs[p.Extract.Path]; ok {
				out[p.Name] = v
				renamed[p.Extract.Path] = true
			}
		case sm.FromURLQuery:
			if v := u.Query().Get(p.Extract.Path); v != "" {
				out[p.Name] = v
			}
		}
	}
	for k, v := range segs {
		if !renamed[k] {
			out[k] = v
		}
	}
	return out
}

// viewProps are the properties a view reads from the URL the page is at (see
// viewPropSources): its route's `:name` bindings, unless a `url.path` property
// renames one, and the `url.query` properties it declares, "" when the URL has
// no such key. The driver reads them by the same rule (Runner.at).
func (l *Loaded) viewProps(view, rawURL string) map[string]string {
	if l.Corpus == nil {
		return nil
	}
	def := l.Corpus.ViewByName(view)
	if def == nil {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	route, _, _ := strings.Cut(def.Route, "?")
	out := map[string]string{}
	for name, src := range viewPropSources(def) {
		if v, ok := src.valueIn(route, u); ok {
			out[name] = v
		}
	}
	return out
}

// netFields are what a request or response can be asked about: the daemon's
// extracted properties, the URL's, and the record's own identity.
func netFields(c *sm.Corpus, e NetEntry) map[string]string {
	out := map[string]string{
		"status":   strconv.Itoa(e.Status),
		"method":   e.Method,
		"duration": strconv.FormatInt(e.DurationMs, 10),
		"path":     e.Path(),
	}
	for _, nm := range e.Matches {
		for k, v := range urlProps(c, nm, e.URL) {
			out[k] = v
		}
	}
	for _, p := range e.Props {
		out[p.Name] = p.Value
	}
	return out
}

func consoleFields(e ConsoleEntry) map[string]string {
	out := map[string]string{"level": e.Level, "text": e.Text}
	for _, p := range e.Props {
		out[p.Name] = p.Value
	}
	return out
}

// cmpPred applies one predicate operator. `=` `^=` `*=` read strings;
// the orderings read numbers when both sides are numbers, and strings
// otherwise. A property the record lacks satisfies only `!=`, and not even that
// when the operand is empty: sightmap omits a property whose value is empty, so
// `[note!=""]` asks for a note that is there.
func cmpPred(op string, have string, ok bool, want string, ci bool) bool {
	if !ok {
		return op == "!=" && want != ""
	}
	a, b := have, want
	if ci {
		a, b = strings.ToLower(a), strings.ToLower(b)
	}
	switch op {
	case "=":
		return a == b
	case "^=":
		return strings.HasPrefix(a, b)
	case "*=":
		return strings.Contains(a, b)
	case "!=", ">=", "<=", ">", "<":
		return compareScalars(op, a, b)
	}
	return false
}

// predField is the value a record's fields hold for a predicate's property: a
// computed property under the name it is read by.
func predField(pr QPred, fields map[string]string) (string, bool) {
	if isComputed(pr.Prop) {
		v, ok := fields[wireProp(pr.Prop)]
		return v, ok
	}
	v, ok := fields[pr.Prop]
	return v, ok
}

// predHolds applies one predicate to a record's fields, with the value it is
// compared with.
func predHolds(pr QPred, fields map[string]string, want string) bool {
	have, present := predField(pr, fields)
	if isComputed(pr.Prop) {
		return cmpComputed(pr.Prop, pr.Op, have, present, want)
	}
	return cmpPred(pr.Op, have, present, want, pr.CI)
}

// recordMatch tests a record's fields against the first part of a query
// (requests, messages and views are one name with predicates). A predicate
// that is a capture compares with the capture's value when it has one, and
// binds it otherwise; the new bindings come back for the caller to commit
// once the whole element, `where:` included, matches.
func recordMatch(q *Query, fields map[string]string, f *Frame) (binds map[string]string, ok bool, err error) {
	binds = map[string]string{}
	if len(q.Parts) == 0 {
		return binds, true, nil
	}
	for _, pr := range q.Parts[0].Preds {
		want := ""
		switch {
		case pr.Val != nil && pr.Val.Capture != "":
			if v, bound := f.lookup(pr.Val.Capture); bound {
				want = v.S
			} else if prev, seen := binds[pr.Val.Capture]; seen {
				want = prev
			} else if pr.Op == "=" {
				have, present := predField(pr, fields)
				if !present {
					return nil, false, nil
				}
				binds[pr.Val.Capture] = have
				continue
			} else {
				return nil, false, nil
			}
		default:
			w, err := substVal(pr.Val, f)
			if err != nil {
				return nil, false, err
			}
			want = w
		}
		if !predHolds(pr, fields, want) {
			return nil, false, nil
		}
	}
	return binds, true, nil
}
