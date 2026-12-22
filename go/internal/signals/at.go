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

// propWant is a predicate on a view property that is judged on a sampled URL
// (a query-string property, or a route segment under anything but a plain
// `=`), with the value it was resolved to, kept together: two predicates on one
// property (`[term!=old][term=new]`) each compare with their own.
type propWant struct {
	pred QPred
	val  string
}

// at checks the page is at a view, by its route and the properties its URL
// carries, binding what the URL holds. A state about the route alone (an
// equality on a route parameter included) is waited for as a glob of the path
// (the daemon's `expect --url`, with the parameter the state names filled in).
// Anything else that reads the URL's values (a query-string property, another
// operator on a route parameter, a capture to bind) is judged on the page's URL
// as a whole: the route and every predicate on the same sampled URL, with
// `after:` and `hold:` measured against that combined condition, and a capture
// bound from the sample that passed.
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
	var wants []propWant           // the other predicates, with the value each must compare with
	var unbound []QPred
	for _, pr := range part.Preds {
		// resolve refuses an `at:` on a property the URL doesn't hold at load;
		// a state that got here anyway must not pass without judging it.
		src, known := srcs[pr.Prop]
		if !known {
			return failf("view %q property %q isn't read from the URL, so at: can't judge it", part.Name, pr.Prop)
		}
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
		// A plain equality on a route segment is part of the path glob (the first
		// one: a later predicate on the same segment is judged on the sample).
		if _, taken := segVals[src.seg]; src.seg != "" && pr.Op == "=" && !pr.CI && !taken {
			segVals[src.seg] = val
		} else {
			wants = append(wants, propWant{pr, val})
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
	if len(wants) == 0 && len(unbound) == 0 {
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

	// sample reads the page and judges the whole URL condition on that one read:
	// ok when it holds, else miss names the predicate that failed ("" when the
	// route itself did).
	var page PageInfo
	var pu *url.URL
	sample := func() (ok bool, miss string, err error) {
		if page, err = r.B.Page(); err != nil {
			return false, "", err
		}
		pu, _ = url.Parse(page.URL)
		if pu == nil {
			pu = &url.URL{}
		}
		have, routeOK := routeParamValues(route, pu.Path)
		if !routeOK {
			return false, "", nil
		}
		for seg, want := range segVals {
			if have[seg] != want {
				return false, "", nil
			}
		}
		for _, pw := range wants {
			got, _ := srcs[pw.pred.Prop].valueIn(route, pu)
			if !cmpPred(pw.pred.Op, got, true, pw.val, pw.pred.CI) {
				return false, pw.pred.Prop + "=" + quoteVal(got) + " (want " + pw.pred.Op + quoteVal(pw.val) + ")", nil
			}
		}
		return true, "", nil
	}
	fail := func(miss, how string) error {
		want := "the route " + glob
		if len(wants) > 0 {
			want = "the page's URL to carry " + describeWants(part.Name, wants)
		}
		saw := "the page's URL was " + requestURI(page.URL)
		if miss != "" {
			saw += ": " + miss
		}
		return &failure{want: want + r.timingNote(n), saw: saw + how}
	}
	// bound binds the unbound captures from the URL that passed, and reports it.
	bound := func() error {
		for _, pr := range unbound {
			val, _ := srcs[pr.Prop].valueIn(route, pu)
			if err := r.bindVal(f, pr.Val.Capture, str(val)); err != nil {
				return err
			}
		}
		ts.Did = "route " + glob
		if len(wants) > 0 {
			ts.Did += " " + describeWants(part.Name, wants)
		}
		return nil
	}
	deadline := started.Add(w.Timeout)
	var heldSince time.Time
	for {
		ok, miss, err := sample()
		if err != nil {
			return err
		}
		now := r.Now()
		switch {
		case w.For > 0:
			// The condition holds at once and keeps holding.
			if !ok {
				if heldSince.IsZero() {
					return fail(miss, "")
				}
				return fail(miss, " (it held for "+now.Sub(heldSince).Round(time.Millisecond).String()+")")
			}
			if heldSince.IsZero() {
				heldSince = now
			}
			if now.Sub(heldSince) >= w.For {
				return bound()
			}
		case ok:
			if w.NotBefore > 0 && now.Before(started.Add(w.NotBefore)) {
				return fail("", " (it held before "+n.After.Raw+")")
			}
			return bound()
		case !now.Before(deadline):
			return fail(miss, "")
		}
		r.Sleep(r.Poll)
	}
}

func describeWants(view string, wants []propWant) string {
	var parts []string
	for _, pw := range wants {
		parts = append(parts, pw.pred.Prop+pw.pred.Op+quoteVal(pw.val))
	}
	return view + "[" + strings.Join(parts, "][") + "]"
}
