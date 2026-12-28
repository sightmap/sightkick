package gen

import (
	sm "github.com/sightmap/sightmap/go/sightmap"
)

// Resolver resolves corpus names into the IR's DOM-addressing pieces for a
// compiler outside this package (the signals package's tools: compiler): a
// component's locators, a property's extractor and a view's route, scoped to
// one view the way a tool's ensure_view scopes the tool layer.
type Resolver struct {
	cc    *compiler
	comps map[string]sm.ComponentDef
	all   []sm.ComponentDef
	names []string
}

// NewResolver scopes to the named view, or to the whole corpus when view is
// empty or unknown.
func NewResolver(c *sm.Corpus, view string) *Resolver {
	cc := &compiler{c: c}
	var vd *sm.ViewDef
	for i := range c.Views {
		if c.Views[i].Name == view {
			vd = &c.Views[i]
		}
	}
	comps, names := cc.effectiveComponents(vd)
	return &Resolver{cc: cc, comps: comps, all: cc.allComponents(vd), names: names}
}

// Diagnostics are what resolving found.
func (r *Resolver) Diagnostics() []Diagnostic { return r.cc.diags }

// Component resolves a query part: name inside prev's subtree when prev is
// set (falling back, with a warning, to a scope-wide match the way tool
// queries do), else in the scope.
func (r *Resolver) Component(prev *sm.ComponentDef, name, where string) (sm.ComponentDef, bool) {
	if prev != nil {
		if def, ok := descendantOf(name, *prev, r.all); ok {
			return def, true
		}
		if def, ok := r.comps[name]; ok {
			r.cc.warnf("compile.query-descendant", where,
				"%q is not a descendant of %q in the corpus; using a scope-wide match (confirm the DOM nests it there at runtime)", name, prev.Name)
			return def, true
		}
	} else if def, ok := r.comps[name]; ok {
		return def, true
	}
	r.cc.errf("compile.query-ref", where, "unknown component %q. Available: %s", name, CandidateList(r.names))
	return sm.ComponentDef{}, false
}

// Property resolves a declared property of def to its extractor.
func (r *Resolver) Property(def sm.ComponentDef, prop, where string) (Extractor, bool) {
	return r.cc.resolveProperty(prop, def, r.all, where)
}

// ViewRoute is a view's route.
func (r *Resolver) ViewRoute(view string) (string, bool) {
	for i := range r.cc.c.Views {
		if r.cc.c.Views[i].Name == view {
			return r.cc.c.Views[i].Route, true
		}
	}
	return "", false
}
