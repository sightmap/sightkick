package signals

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	sm "github.com/sightmap/sightmap/go/sightmap"
)

// index is the corpus as signals see it: which names exist, and which
// properties each can be asked about.
type index struct {
	comps map[string]map[string]bool
	views map[string]map[string]bool
	reqs  map[string]map[string]bool
	msgs  map[string]map[string]bool

	// urlViews are the properties of each view the page's URL holds (see
	// viewPropSources): the ones `at:` can judge, a subset of views.
	urlViews map[string]map[string]bool

	// anyReq / anyMsg are the properties some request or message declares:
	// what a wildcard (`*[active_count=$left]`) may ask about.
	anyReq map[string]bool
	anyMsg map[string]bool

	subj map[string]bool // see subjects
}

// routeParamRe is sightmap's rule for a `:name` route segment (SEP-0008). The
// library's own routeParams is unexported, so the rule is restated here.
var routeParamRe = regexp.MustCompile(`^:([a-z][a-z0-9_]*)$`)

func routeParams(route string) []string {
	path, _, _ := strings.Cut(route, "?")
	var out []string
	for _, seg := range strings.Split(path, "/") {
		if m := routeParamRe.FindStringSubmatch(seg); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

func add(m map[string]map[string]bool, name string, props ...string) {
	if m[name] == nil {
		m[name] = map[string]bool{}
	}
	for _, p := range props {
		m[name][p] = true
	}
}

func newIndex(c *sm.Corpus) *index {
	x := &index{
		comps: map[string]map[string]bool{}, views: map[string]map[string]bool{},
		urlViews: map[string]map[string]bool{},
		reqs:     map[string]map[string]bool{}, msgs: map[string]map[string]bool{},
		anyReq: map[string]bool{}, anyMsg: map[string]bool{},
	}
	addComp := func(d sm.ComponentDef) {
		add(x.comps, d.Name)
		for _, p := range d.Properties {
			add(x.comps, d.Name, p.Name)
		}
	}
	for _, d := range c.GlobalComponents {
		addComp(d)
	}
	for _, d := range c.Definitions {
		addComp(d)
	}
	addReq := func(r sm.RequestDef) {
		add(x.reqs, r.Name, routeParams(r.Route)...)
		for _, p := range routeParams(r.Route) {
			x.anyReq[p] = true
		}
		for _, p := range r.Properties {
			add(x.reqs, r.Name, p.Name)
			x.anyReq[p.Name] = true
		}
	}
	for _, r := range c.Requests {
		addReq(r)
	}
	for _, v := range c.Views {
		add(x.views, v.Name, routeParams(v.Route)...)
		for _, p := range v.Properties {
			add(x.views, v.Name, p.Name)
		}
		add(x.urlViews, v.Name)
		for p := range viewPropSources(&v) {
			add(x.urlViews, v.Name, p)
		}
		for _, d := range v.Components {
			addComp(d)
		}
		for _, r := range v.Requests {
			addReq(r)
		}
	}
	for _, m := range c.Messages {
		add(x.msgs, m.Name)
		for _, p := range m.Properties {
			add(x.msgs, m.Name, p.Name)
			x.anyMsg[p.Name] = true
		}
	}
	return x
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func names(m map[string]map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// requestFields are what any request can be asked about without declaring it:
// sightmap's reserved identity fields, plus the URL path, which a wildcard
// request uses to say which endpoint a fault hits (`*[path*=/api/x]`).
// sightmap has no reserved `path`; see the report's sightmap gaps.
var requestFields = append(slices.Clone(sm.ReservedRequestPropertyNames), "path")

// messageFields are what any console message can be asked about.
var messageFields = []string{"level", "text"}

// subjects are the names an `unread:` entry may use: every component, request,
// view and message, and each of their properties as `Name.property`.
func (x *index) subjects() map[string]bool {
	if x.subj != nil {
		return x.subj
	}
	x.subj = map[string]bool{}
	for _, m := range []map[string]map[string]bool{x.comps, x.reqs, x.views, x.msgs} {
		for name, props := range m {
			x.subj[name] = true
			for p := range props {
				x.subj[name+"."+p] = true
			}
		}
	}
	return x.subj
}
