package signals

import (
	"net/url"
	"strings"

	sm "github.com/sightmap/sightmap/go/sightmap"
)

// A view's properties are read off the URL the page is at: a `:name` segment of
// its route (unless a `url.path` property renames it) and the `url.query`
// properties it declares (SEP-0008). `{at: 'Search[term=$term]'}` is about
// those, in the driver (Runner.at) and in recognition (Loaded.viewProps), and
// both ask viewPropSources, so they can't disagree about where a value comes from.

// propSource is where a view property's value is in the URL: a route segment's
// name, or a query-string key.
type propSource struct {
	seg   string
	query string
}

// viewPropSources maps each property of a view to where the URL holds it.
func viewPropSources(v *sm.ViewDef) map[string]propSource {
	out := map[string]propSource{}
	renamed := map[string]bool{}
	for _, p := range v.Properties {
		switch p.Extract.From {
		case sm.FromURLPath:
			out[p.Name] = propSource{seg: p.Extract.Path}
			renamed[p.Extract.Path] = true
		case sm.FromURLQuery:
			out[p.Name] = propSource{query: p.Extract.Path}
		}
	}
	for _, name := range routeParams(v.Route) {
		if !renamed[name] {
			out[name] = propSource{seg: name}
		}
	}
	return out
}

// valueIn reads a property off a URL path and query. A query property the URL
// doesn't carry is "": a declared property is always there to be read, empty.
func (s propSource) valueIn(route string, u *url.URL) (string, bool) {
	if s.query != "" {
		return u.Query().Get(s.query), true
	}
	segs, ok := routeParamValues(route, u.Path)
	v, has := segs[s.seg]
	return v, ok && has
}

// at checks the page is at a view, by its route and the properties its URL
// carries, binding what the URL holds. The route is waited for as a glob of the
// path (the daemon's `expect --url`), with a route parameter the state names
// filled in; a query-string property the state names is then waited for in the
// page's URL, because the daemon's URL match is of the path alone.
func (r *Runner) at(n *Node, st *State, f *Frame, w Wait, ts *TraceStep) error {
	part := st.Query.Parts[0]
	v := r.viewByName(part.Name)
	if v == nil {
		return failf("no view %q in the corpus", part.Name)
	}
	started := r.Now()
	srcs := viewPropSources(v)
	route, _, _ := strings.Cut(v.Route, "?")
	segVals := map[string]string{} // route segment name -> value it must have
	var queryWants []QPred         // predicates on query properties with a value
	queryVals := map[string]string{}
	var unbound []QPred
	for _, pr := range part.Preds {
		src, known := srcs[pr.Prop]
		if pr.Val != nil && pr.Val.Capture != "" {
			x, bound := f.lookup(pr.Val.Capture)
			if !bound {
				unbound = append(unbound, pr)
				continue
			}
			if known && src.seg != "" {
				segVals[src.seg] = x.S
			} else if known {
				queryWants = append(queryWants, pr)
				queryVals[pr.Prop] = x.S
			}
			continue
		}
		x, err := substVal(pr.Val, f)
		if err != nil {
			return err
		}
		if known && src.seg != "" {
			segVals[src.seg] = x
		} else if known {
			queryWants = append(queryWants, pr)
			queryVals[pr.Prop] = x
		}
	}
	segs := strings.Split(route, "/")
	for i, seg := range segs {
		if m := routeParamRe.FindStringSubmatch(seg); m != nil {
			if x, ok := segVals[m[1]]; ok {
				segs[i] = x
			} else {
				segs[i] = "*"
			}
		}
	}
	glob := strings.Join(segs, "/")
	res, err := r.B.Expect("", ExpectOpts{URL: glob, Timeout: w.Timeout, For: w.For, NotBefore: w.NotBefore})
	if err != nil {
		return err
	}
	if !res.OK {
		return &failure{want: "the route " + glob + r.timingNote(n), saw: res.Msg}
	}
	var page PageInfo
	var pu *url.URL
	read := func() error {
		var err error
		if page, err = r.B.Page(); err != nil {
			return err
		}
		pu, _ = url.Parse(page.URL)
		if pu == nil {
			pu = &url.URL{}
		}
		return nil
	}
	if err := read(); err != nil {
		return err
	}
	// The query-string values the state names, waited for as long as the state's
	// own wait allows, counting what the route's wait already took.
	deadline := started.Add(w.Timeout)
	for {
		var miss string
		for _, pr := range queryWants {
			have, _ := srcs[pr.Prop].valueIn(route, pu)
			if !cmpPred(pr.Op, have, true, queryVals[pr.Prop], pr.CI) {
				miss = pr.Prop + "=" + quoteVal(have) + " (want " + pr.Op + quoteVal(queryVals[pr.Prop]) + ")"
				break
			}
		}
		if miss == "" {
			break
		}
		if !r.Now().Before(deadline) {
			return &failure{want: "the page's URL to carry " + describeQueryWants(part.Name, queryWants, queryVals) + r.timingNote(n), saw: "the page's URL was " + requestURI(page.URL) + ": " + miss}
		}
		r.Sleep(r.Poll)
		if err := read(); err != nil {
			return err
		}
	}
	for _, pr := range unbound {
		src, ok := srcs[pr.Prop]
		if !ok {
			continue
		}
		val, _ := src.valueIn(route, pu)
		if err := r.bindVal(f, pr.Val.Capture, str(val)); err != nil {
			return err
		}
	}
	ts.Did = "route " + glob
	if len(queryWants) > 0 {
		ts.Did += " " + describeQueryWants(part.Name, queryWants, queryVals)
	}
	return nil
}

func describeQueryWants(view string, wants []QPred, vals map[string]string) string {
	var parts []string
	for _, pr := range wants {
		parts = append(parts, pr.Prop+pr.Op+quoteVal(vals[pr.Prop]))
	}
	return view + "[" + strings.Join(parts, "][") + "]"
}
