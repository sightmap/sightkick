package signals

import (
	"net/url"
	"strings"
	"time"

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

// queryWant is a predicate on a query-string property with the value it was
// resolved to, kept together: two predicates on one property (`[term!=old][term=new]`)
// each compare with their own.
type queryWant struct {
	pred QPred
	val  string
}

// at checks the page is at a view, by its route and the properties its URL
// carries, binding what the URL holds. A state about the route alone is waited
// for as a glob of the path (the daemon's `expect --url`, with a route
// parameter the state names filled in). Anything that reads the URL's values (a
// query-string property, a capture to bind) is judged on the page's URL as a
// whole: the route and every predicate on the same sampled URL, with `after:`
// and `hold:` measured against that combined condition, and a capture bound
// from the sample that passed.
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
	var queryWants []queryWant     // predicates on query properties with a value
	var unbound []QPred
	for _, pr := range part.Preds {
		src, known := srcs[pr.Prop]
		var val string
		if pr.Val != nil && pr.Val.Capture != "" {
			x, bound := f.lookup(pr.Val.Capture)
			if !bound {
				unbound = append(unbound, pr)
				continue
			}
			val = x.S
		} else {
			x, err := substVal(pr.Val, f)
			if err != nil {
				return err
			}
			val = x
		}
		switch {
		case known && src.seg != "":
			segVals[src.seg] = val
		case known:
			queryWants = append(queryWants, queryWant{pr, val})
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
	if len(queryWants) == 0 && len(unbound) == 0 {
		res, err := r.B.Expect("", ExpectOpts{URL: glob, Timeout: w.Timeout, For: w.For, NotBefore: w.NotBefore})
		if err != nil {
			return err
		}
		if !res.OK {
			return &failure{want: "the route " + glob + r.timingNote(n), saw: res.Msg}
		}
		ts.Did = "route " + glob
		return nil
	}

	// sample reads the page and judges the whole URL condition on that one read.
	var page PageInfo
	var pu *url.URL
	sample := func() (miss string, err error) {
		if page, err = r.B.Page(); err != nil {
			return "", err
		}
		pu, _ = url.Parse(page.URL)
		if pu == nil {
			pu = &url.URL{}
		}
		have, ok := routeParamValues(route, pu.Path)
		if !ok {
			return "the route " + glob, nil
		}
		for seg, want := range segVals {
			if have[seg] != want {
				return "the route " + glob, nil
			}
		}
		for _, qw := range queryWants {
			got, _ := srcs[qw.pred.Prop].valueIn(route, pu)
			if !cmpPred(qw.pred.Op, got, true, qw.val, qw.pred.CI) {
				return qw.pred.Prop + "=" + quoteVal(got) + " (want " + qw.pred.Op + quoteVal(qw.val) + ")", nil
			}
		}
		return "", nil
	}
	fail := func(miss, how string) error {
		want := "the route " + glob
		if len(queryWants) > 0 {
			want = "the page's URL to carry " + describeQueryWants(part.Name, queryWants)
		}
		saw := "the page's URL was " + requestURI(page.URL)
		if !strings.HasPrefix(miss, "the route ") {
			saw += ": " + miss
		}
		return &failure{want: want + r.timingNote(n), saw: saw + how}
	}
	deadline := started.Add(w.Timeout)
	var heldSince time.Time
	for {
		miss, err := sample()
		if err != nil {
			return err
		}
		now := r.Now()
		switch {
		case w.For > 0:
			// The condition holds at once and keeps holding.
			if miss != "" {
				if heldSince.IsZero() {
					return fail(miss, "")
				}
				return fail(miss, " (it held for "+now.Sub(heldSince).Round(time.Millisecond).String()+")")
			}
			if heldSince.IsZero() {
				heldSince = now
			}
			if now.Sub(heldSince) >= w.For {
				return r.atBound(f, unbound, srcs, route, pu, glob, part.Name, queryWants, ts)
			}
		case miss == "":
			if w.NotBefore > 0 && now.Before(started.Add(w.NotBefore)) {
				return fail("", " (it held before "+n.After.Raw+")")
			}
			return r.atBound(f, unbound, srcs, route, pu, glob, part.Name, queryWants, ts)
		case !now.Before(deadline):
			return fail(miss, "")
		}
		r.Sleep(r.Poll)
	}
}

// atBound binds the unbound captures from the URL that passed, and reports it.
func (r *Runner) atBound(f *Frame, unbound []QPred, srcs map[string]propSource, route string, pu *url.URL, glob, view string, wants []queryWant, ts *TraceStep) error {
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
	if len(wants) > 0 {
		ts.Did += " " + describeQueryWants(view, wants)
	}
	return nil
}

func describeQueryWants(view string, wants []queryWant) string {
	var parts []string
	for _, qw := range wants {
		parts = append(parts, qw.pred.Prop+qw.pred.Op+quoteVal(qw.val))
	}
	return view + "[" + strings.Join(parts, "][") + "]"
}
