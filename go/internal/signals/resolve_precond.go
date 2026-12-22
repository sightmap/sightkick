package signals

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

func (r *resolver) preconditionNames() []string {
	var out []string
	for n := range r.preconds {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func (r *resolver) conditionNames() []string {
	var out []string
	for n := range r.conds {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------------------
// preconditions

// pcChain is a precondition's `extends:` chain, root first, ending with the
// precondition itself. A name that isn't declared, or a cycle, ends the chain
// early (resolution reports it).
func (r *resolver) pcChain(name string) []*Precondition {
	var chain []*Precondition
	seen := map[string]bool{}
	for n := name; n != "" && !seen[n]; {
		seen[n] = true
		pc := r.preconds[n]
		if pc == nil {
			break
		}
		chain = append([]*Precondition{pc}, chain...)
		n = pc.Extends
	}
	return chain
}

// Holds is every state that must hold for a precondition: what it extends
// first, then its own, in order.
func (r *resolver) Holds(name string) []*Node {
	var out []*Node
	for _, pc := range r.pcChain(name) {
		out = append(out, pc.Holds...)
	}
	return out
}

// pcYields is what a check that is given the precondition may read: the
// yields of the whole chain, a nearer one winning. Name -> the capture it reads.
func (r *resolver) pcYields(name string) map[string]string {
	out := map[string]string{}
	for _, pc := range r.pcChain(name) {
		for _, y := range pc.Yields {
			if y.Single != "" {
				out[y.Name] = y.Single
			}
		}
	}
	return out
}

func sortedStrKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// preconditions resolves every precondition: `extends:`, the names in `holds:`,
// and the captures its states bind and its `yields:` read.
func (r *resolver) preconditions() {
	// extends: declared, and no cycle.
	reported := map[string]bool{}
	for _, pc := range r.d.Preconditions {
		if pc.Extends == "" {
			continue
		}
		if _, ok := r.preconds[pc.Extends]; !ok {
			r.s.unknown(pc.ExtendsPos, "resolve.precondition", "precondition", pc.Extends, r.preconditionNames(), "in `extends:` of %s", pc.Name)
			continue
		}
		seen := []string{pc.Name}
		for n := pc.Extends; ; {
			if n == pc.Name {
				key := append([]string(nil), seen...)
				sort.Strings(key)
				if k := strings.Join(key, ","); !reported[k] {
					reported[k] = true
					r.s.hinted(pc.ExtendsPos, "precondition.cycle", "a precondition extends one that doesn't extend it back", "precondition `extends:` cycle: %s", strings.Join(append(seen, pc.Name), " → "))
				}
				break
			}
			if contains(seen, n) {
				break
			}
			seen = append(seen, n)
			next := r.preconds[n]
			if next == nil || next.Extends == "" {
				break
			}
			n = next.Extends
		}
	}
	// names and captures, parents first so a child sees what its parent binds.
	bound := map[string][]string{}
	var visit func(pc *Precondition, depth int) []string
	visit = func(pc *Precondition, depth int) []string {
		if names, ok := bound[pc.Name]; ok {
			return names
		}
		if depth > len(r.preconds) {
			return nil
		}
		var inherited []string
		if parent := r.preconds[pc.Extends]; parent != nil && pc.Extends != pc.Name {
			bound[pc.Name] = nil // a cycle ends here
			inherited = visit(parent, depth+1)
		}
		for _, h := range pc.Holds {
			r.state(h.State)
		}
		names := append([]string(nil), inherited...)
		if r.an != nil && len(pc.Holds) > 0 {
			in := r.an.analyzeNode("precondition "+pc.Name, &Node{Pos: pc.Pos, Kind: KSeq, Children: pc.Holds}, inherited)
			for _, c := range in.caps {
				names = appendUnique(names, c.Name)
			}
		}
		for _, y := range pc.Yields {
			switch {
			case y.Single == "":
				r.s.hinted(y.Pos, "precondition.yield", "write `name: $capture`", "precondition %s yields %q, which is not a single capture", pc.Name, y.Name)
			case !contains(names, y.Single) && !r.suppliedBy(pc.Name, y.Name):
				r.s.hinted(y.Pos, "yield.unbound", "bind it with a state, or have each environment's `establish:` binding of "+pc.Name+" say `yields: {"+y.Name+": VALUE}`", "yield %q of precondition %s reads `$%s`, which its states never bind and no binding supplies", y.Name, pc.Name, y.Single)
			}
		}
		bound[pc.Name] = names
		return names
	}
	r.pcBound = bound
	for _, pc := range r.d.Preconditions {
		if pc.Name != "" && r.preconds[pc.Name] == pc {
			visit(pc, 0)
		}
	}
}

// suppliedBy says whether some environment's `establish:` binding for the
// precondition, or for one that extends it, gives the yield a value.
func (r *resolver) suppliedBy(name, yield string) bool {
	for _, e := range r.d.Environments {
		for n, b := range e.Establish {
			if _, ok := b.Yields[yield]; ok && slices.ContainsFunc(r.pcChain(n), func(pc *Precondition) bool { return pc.Name == name }) {
				return true
			}
		}
	}
	return false
}

// Supplied is the yields of a precondition that no state of it shows: the
// values an environment's binding must hand the check. Sorted by name.
func (r *resolver) Supplied(name string) []string {
	var out []string
	for y, capName := range r.pcYields(name) {
		if !contains(r.pcBound[name], capName) {
			out = append(out, y)
		}
	}
	sort.Strings(out)
	return out
}

// suppliedRead says why a check can't be recognized in a captured session when
// it reads a value that an environment's binding of its `given:` supplies and
// no page state shows: a captured session has no such value.
func (r *resolver) suppliedRead(c *Check) []string {
	if c.Given == "" {
		return nil
	}
	read := checkCaptures(c)
	var why []string
	for _, y := range r.Supplied(c.Given) {
		if read[y] {
			why = append(why, fmt.Sprintf("it reads `$%s`, which an environment's binding of %s supplies and no page shows: a captured session has no such value", y, c.Given))
		}
	}
	return why
}

// ---------------------------------------------------------------------------
// conditions

// condTemplates checks the templates of a condition's `observed:`.
func (r *resolver) conditions() {
	for _, c := range r.d.Conditions {
		if c.observed == nil {
			continue
		}
		var walk func(n *yaml.Node)
		walk = func(n *yaml.Node) {
			n = resolveAlias(n)
			if n == nil {
				return
			}
			if n.Kind == yaml.ScalarNode {
				names, bad := bindTemplates(n.Value)
				for _, b := range bad {
					r.s.errorf(c.Pos, "condition.template", "`{{%s}}` in `observed:` is not a parameter: write `{{name}}`", b)
				}
				for _, nm := range names {
					if !contains(c.Params, nm) {
						r.s.unknown(c.Pos, "condition.template", "parameter", nm, c.Params, "in `{{%s}}` of `observed:`: the condition declares no such parameter", nm)
					}
				}
				for _, m := range bindTplRe.FindAllStringSubmatch(n.Value, -1) {
					if tplCallRe.MatchString(strings.TrimSpace(m[1])) {
						r.s.errorf(c.Pos, "condition.template", "`%s` is for bindings (it gives an app hook the route or method it needs); `observed:` names the request itself", m[0])
					}
				}
				return
			}
			for _, ch := range n.Content {
				walk(ch)
			}
		}
		walk(c.observed)
		seen := map[string]bool{}
		for _, pn := range c.Params {
			if seen[pn] {
				r.s.errorf(c.Pos, "condition.param", "parameter %q is declared twice", pn)
			}
			seen[pn] = true
		}
	}
}

// parseObserved reads a condition's `observed:` once its parameters are
// substituted. Problems come back as diagnostics, for the caller to place.
func (r *resolver) parseObserved(c *Condition, repl func(name string) string) (*Node, []Diagnostic) {
	tmp := &sink{}
	p := &parser{file: c.file, in: c.Pos.In, sink: tmp}
	n := p.node(substObserved(c.observed, repl), "observed")
	if n != nil && r.x != nil {
		sub := &resolver{d: r.d, x: r.x, sigs: r.sigs, envs: r.envs, infos: r.infos, s: tmp, preconds: r.preconds, conds: r.conds, an: r.an}
		sub.node(n)
	}
	if n != nil {
		walkNodes(n, func(x *Node, _ bool) {
			if x.Kind != KSignal && !x.Kind.isComposite() && x.Kind != KState && causedNow(x.Kind, causeNone) && x.Kind != KNavigate {
				tmp.errorf(x.Pos, "condition.observed", "`observed:` is what a record shows when the condition holds, not something the driver does: `%s:` is a caused event", x.Kind)
			}
		})
	}
	return n, tmp.list
}

// looseObserved is a condition's observed pattern with every parameter replaced
// by a wildcard (a name position) or a placeholder (a value), for asking which
// events a condition could produce without knowing its arguments.
func (r *resolver) looseObserved(c *Condition) *Node {
	if c.observed == nil {
		return nil
	}
	if r.loose == nil {
		r.loose = map[string]*Node{}
	}
	if n, ok := r.loose[c.Name]; ok {
		return n
	}
	var n *Node
	if r.x != nil {
		tmp := &sink{}
		p := &parser{file: c.file, in: c.Pos.In, sink: tmp}
		n = p.node(substLoose(c.observed), "observed")
		if len(tmp.list) > 0 {
			n = nil
		}
	}
	r.loose[c.Name] = n
	return n
}

func substLoose(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	c := *n
	switch n.Kind {
	case yaml.ScalarNode:
		c.Value = n.Value
		if loc := bindTplRe.FindStringIndex(n.Value); loc != nil {
			out := bindTplRe.ReplaceAllStringFunc(n.Value, func(m string) string { return "1" })
			if loc[0] == 0 {
				out = bindTplRe.ReplaceAllString(n.Value[:loc[1]], "*") + bindTplRe.ReplaceAllString(n.Value[loc[1]:], "1")
			}
			c.Value = out
		}
		return &c
	case yaml.AliasNode:
		return substLoose(n.Alias)
	}
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, ch := range n.Content {
		c.Content[i] = substLoose(ch)
	}
	return &c
}

// condUse resolves a check's `condition:` entry (see resolveUse).
func (r *resolver) condUse(c *Check, cu *CondUse) {
	if r.conds[cu.Name] == nil {
		r.s.unknown(cu.Pos, "resolve.condition", "condition", cu.Name, r.conditionNames(), "in check %s (declare it under `conditions:`)", c.Name)
		return
	}
	_ = r.resolveUseTo(cu, r.s)
}

// resolveUse resolves a use made outside a check (`signals run --condition`).
func (r *resolver) resolveUse(cu *CondUse) error {
	tmp := &sink{}
	if err := r.resolveUseTo(cu, tmp); err != nil {
		return err
	}
	for _, d := range tmp.list {
		if d.Severity == "error" {
			return fmt.Errorf("%s", d.Message)
		}
	}
	return nil
}

// resolveUseTo checks every parameter has a value, and instantiates the
// condition's `observed:` with them. Problems go to the sink; the error says
// the use is unusable.
func (r *resolver) resolveUseTo(cu *CondUse, s *sink) error {
	cd := r.conds[cu.Name]
	values := map[string]string{}
	bad := false
	val := func(k string, v *Val) {
		if v.Capture != "" || len(v.Interp) > 0 || v.Structured {
			s.errorf(cu.Pos, "condition.args", "condition %q takes values, not captures: `%s: %s`", cu.Name, k, v.Raw)
			bad = true
			return
		}
		values[k] = v.Raw
	}
	if cu.Arg != nil {
		if len(cd.Params) != 1 {
			s.errorf(cu.Pos, "condition.args", "condition %q takes %d parameter(s) (%s); a single value fits exactly one", cu.Name, len(cd.Params), strings.Join(cd.Params, ", "))
			return fmt.Errorf("bad arguments")
		}
		val(cd.Params[0], cu.Arg)
	}
	for _, k := range sortedValKeys(cu.Args) {
		if !contains(cd.Params, k) {
			s.unknown(cu.Pos, "condition.args", "parameter", k, cd.Params, "of condition %q", cu.Name)
			bad = true
			continue
		}
		val(k, cu.Args[k])
	}
	for _, pn := range cd.Params {
		if _, ok := values[pn]; !ok {
			s.errorf(cu.Pos, "condition.args", "condition %q needs parameter %q", cu.Name, pn)
			bad = true
		}
	}
	if bad {
		return fmt.Errorf("bad arguments")
	}
	cu.Values = values
	n, ds := r.parseObserved(cd, func(name string) string { return values[name] })
	for _, d := range ds {
		s.add(d.Severity, cu.Pos, d.Code, d.Hint, "condition %s: %s", cu.Describe(), d.Message)
	}
	cu.Observed = n
	// A parameter a binding turns into a route (`path(request)`) names a
	// request: say so now, not when a hook is built from nothing.
	for _, env := range r.d.Environments {
		b := env.Condition[cu.Name]
		if b == nil {
			continue
		}
		for _, str := range b.strings() {
			for _, m := range bindTplRe.FindAllStringSubmatch(str, -1) {
				if pm := tplCallRe.FindStringSubmatch(strings.TrimSpace(m[1])); pm != nil && r.x != nil {
					if _, ok := r.x.reqs[values[pm[2]]]; !ok && values[pm[2]] != "" {
						s.unknown(cu.Pos, "resolve.request", "request", values[pm[2]], names(r.x.reqs), "as `%s` of condition %s: environment %s turns it into a route with %s()", pm[2], cu.Name, env.Name, pm[1])
					}
				}
			}
		}
	}
	return nil
}

// routePrefix is the literal part of a request's route: what a hook can match
// on. `/api/todos/:id` is `/api/todos/`, `/api/todos` is itself.
func routePrefix(route string) string {
	path, _, _ := strings.Cut(route, "?")
	if i := strings.Index(path, "/:"); i >= 0 {
		return path[:i+1]
	}
	return path
}

// ---------------------------------------------------------------------------
// bindings

// bindings checks one environment's `establish:` and `condition:` entries.
func (r *resolver) bindings(e *Environment) {
	for _, name := range e.EstablishOrder {
		b := e.Establish[name]
		if e.skipCheck[b] {
			continue
		}
		if _, ok := r.preconds[name]; !ok {
			r.s.unknown(b.Pos, "binding.unknown", "precondition", name, r.preconditionNames(), "in environment %q `establish:` (declare it under `preconditions:`)", e.Name)
			continue
		}
		r.binding(e, b, name, nil, false)
		// What no state of the precondition shows, the binding of this
		// environment (or one it is established from) must say.
		if links, why := r.chain(e, name); why == "" {
			provided := map[string]bool{}
			for _, lk := range links {
				for y := range lk.Binding.Yields {
					provided[y] = true
				}
			}
			for _, y := range r.Supplied(name) {
				if !provided[y] {
					r.s.errorf(b.Pos, "binding.yields", "precondition %s yields %q, which none of its states shows: the binding in environment %q must supply it with `yields: {%s: VALUE}`", name, y, e.Name, y)
				}
			}
		}
	}
	for _, name := range e.ConditionOrder {
		b := e.Condition[name]
		if e.skipCheck[b] {
			continue
		}
		cd, ok := r.conds[name]
		if !ok {
			r.s.unknown(b.Pos, "binding.unknown", "condition", name, r.conditionNames(), "in environment %q `condition:` (declare it under `conditions:`)", e.Name)
			continue
		}
		r.binding(e, b, name, cd.Params, true)
	}
}

func (r *resolver) binding(e *Environment, b *Binding, name string, params []string, isCond bool) {
	what := "precondition"
	if isCond {
		what = "condition"
	}
	if len(b.Yields) > 0 {
		r.bindingYields(b, name, isCond)
	}
	for _, s := range b.strings() {
		names, bad := bindTemplates(s)
		for _, x := range bad {
			r.s.errorf(b.Pos, "binding.template", "`{{%s}}` in the binding of %s %s is not a parameter or `path(parameter)`", x, what, name)
		}
		for _, nm := range names {
			if !isCond {
				r.s.errorf(b.Pos, "binding.template", "an `establish:` binding takes no parameters: `{{%s}}` in %s", nm, name)
			} else if !contains(params, nm) {
				r.s.unknown(b.Pos, "binding.template", "parameter", nm, params, "in `{{%s}}` of the binding of condition %s", nm, name)
			}
		}
	}
	ios := e.Platform == PlatformIOS
	switch b.Kind {
	case BURL:
		switch {
		case ios:
			r.s.errorf(b.Pos, "binding.url", "environment %q drives a device, which has no URL: bind %s %s with `launch:`", e.Name, what, name)
		case isCond && !strings.HasPrefix(b.URL, "?"):
			r.s.hinted(b.Pos, "binding.url", "write the query the hook reads, for example `?fail=...`", "the `url:` of condition %s is a query added to the page's URL: it starts with `?`, not %q", name, b.URL)
		case !isCond && !strings.HasPrefix(b.URL, "/"):
			r.s.hinted(b.Pos, "binding.url", "write a path and query, for example `/?seed=empty`", "the `url:` of precondition %s is a path on the app: it starts with `/`, not %q", name, b.URL)
		}
	case BLaunch:
		if !ios {
			r.s.errorf(b.Pos, "binding.launch", "`launch:` sets a device's launch parameters; environment %q drives the web: bind %s %s with `url:`", e.Name, what, name)
		}
	case BHTTP:
		if !strings.HasPrefix(b.Path, "/") {
			r.s.errorf(b.Pos, "binding.http", "the `path` of an `http:` binding starts with `/`, not %q", b.Path)
		}
		switch b.Method {
		case "GET", "POST", "PUT", "PATCH", "DELETE":
		default:
			r.s.unknown(b.Pos, "binding.http", "method", b.Method, []string{"GET", "POST", "PUT", "PATCH", "DELETE"}, "in the `http:` binding of %s", name)
		}
	case BProcedure:
		if isCond {
			r.s.errorf(b.Pos, "binding.kind", "a condition is caused, not performed: `procedure:` reaches a precondition (use `url:`, `http:`, `launch:` or `driver:`)")
			return
		}
		if b.From == "" {
			r.s.errorf(b.Pos, "binding.procedure", "a `procedure:` binding says which precondition it starts from: `from: NAME`")
		} else if _, ok := r.preconds[b.From]; !ok {
			r.s.unknown(b.Pos, "resolve.precondition", "precondition", b.From, r.preconditionNames(), "in `from:` of the binding of %s", name)
		} else if b.From == name {
			r.s.errorf(b.Pos, "binding.cycle", "precondition %s is established from itself", name)
		}
		used := map[string]bool{}
		for _, st := range b.Steps {
			if _, ok := r.sigs[st.Name]; !ok {
				if st.Name != "" {
					r.s.unknown(st.Pos, "resolve.signal", "signal", st.Name, r.signalNames(), "in the `procedure:` of %s", name)
				}
				continue
			}
			in := r.infos[st.Name]
			if in == nil {
				continue
			}
			for _, w := range st.With {
				if _, _, ok := r.lookupAny(in, w.Key); !ok {
					r.s.unknown(w.Pos, "binding.with", "parameter", w.Key, allParams(in, r.infos), "of signal %q in the `procedure:` of %s", st.Name, name)
					continue
				}
				r.paramOnly(w.Pos, st.Name, w.Key, in)
			}
			for _, w := range b.Shared {
				if _, _, ok := r.lookupAny(in, w.Key); ok {
					used[w.Key] = true
					r.paramOnly(w.Pos, st.Name, w.Key, in)
				}
			}
		}
		for _, w := range b.Shared {
			if !used[w.Key] && len(b.Steps) > 0 {
				r.s.errorf(w.Pos, "binding.with", "`with: %s` of the `procedure:` for %s applies to none of its signals", w.Key, name)
			}
		}
		if len(b.Steps) == 0 {
			r.s.errorf(b.Pos, "binding.procedure", "a `procedure:` binding performs at least one signal")
		}
	case BDriver:
		if !isCond {
			r.s.errorf(b.Pos, "binding.kind", "a driver intercepts requests, which causes a condition; it can't establish precondition %s", name)
			return
		}
		tpl := len(bindTplRe.FindAllString(b.Intercept, -1)) > 0
		if r.x != nil && !tpl {
			if _, ok := r.x.reqs[b.Intercept]; !ok && b.Intercept != "" {
				r.s.unknown(b.Pos, "resolve.request", "request", b.Intercept, names(r.x.reqs), "in the `driver:` binding of %s", name)
			}
		}
		for _, f := range []struct{ k, v string }{{"status", b.Status}, {"delay", b.Delay}, {"nth", b.Nth}} {
			if f.v == "" || len(bindTplRe.FindAllString(f.v, -1)) > 0 {
				continue
			}
			n, err := strconv.Atoi(f.v)
			if err == nil && n >= 0 && (f.k != "nth" || n >= 1) {
				continue
			}
			hint := ""
			if f.k == "nth" {
				hint = " (`nth` counts from 1)"
			}
			r.s.errorf(b.Pos, "binding.driver", "`%s: %s` of the driver binding of %s is not a whole number%s", f.k, f.v, name, hint)
		}
	}
	if r.bindingCycle(e, name) {
		r.s.errorf(b.Pos, "binding.cycle", "precondition %s is established from itself through `from:`", name)
	}
}

// bindingCycle says whether the `from:` chain of an environment's binding for
// a precondition comes back to it.
func (r *resolver) bindingCycle(e *Environment, name string) bool {
	seen := map[string]bool{}
	for n := name; ; {
		b := e.Establish[n]
		if b == nil || b.Kind != BProcedure || b.From == "" {
			return false
		}
		n = b.From
		if n == name {
			return n != b.From || b.From != name || true
		}
		if seen[n] {
			return false
		}
		seen[n] = true
	}
}

// chain is how an environment establishes a precondition: the app hook that
// loads the page (a url, http or launch binding) and then the procedures that
// carry it to the precondition, in order. why says what is missing.
type link struct {
	Name    string
	Binding *Binding
}

func (r *resolver) chain(e *Environment, name string) (links []link, why string) {
	seen := map[string]bool{}
	for n := name; ; {
		b := e.Establish[n]
		if b == nil {
			return nil, fmt.Sprintf("no binding for precondition %s in %s", n, e.Name)
		}
		if seen[n] {
			return nil, fmt.Sprintf("precondition %s is established from itself", n)
		}
		seen[n] = true
		links = append([]link{{n, b}}, links...)
		if b.Kind != BProcedure {
			if b.Kind == BDriver {
				return nil, fmt.Sprintf("a driver binding can't establish %s", n)
			}
			return links, ""
		}
		if b.From == "" {
			return nil, fmt.Sprintf("the procedure for %s names no `from:`", n)
		}
		n = b.From
	}
}

// procWith is the `with:` a procedure step runs with: its own entries, and the
// binding's shared ones that its signal has.
func (r *resolver) procWith(b *Binding, st ProcStep) []Bind {
	var out []Bind
	if in := r.infos[st.Name]; in != nil {
		for _, w := range b.Shared {
			if _, _, ok := r.lookupAny(in, w.Key); ok {
				out = append(out, w)
			}
		}
	}
	return append(out, st.With...)
}

// bindingYields checks the `yields:` of a binding: it belongs to an
// establishing binding, and names a yield of the precondition that no state of
// it shows (what a state shows is read from the page, so a binding that also
// stated it could only disagree).
func (r *resolver) bindingYields(b *Binding, name string, isCond bool) {
	if isCond {
		r.s.errorf(b.Pos, "binding.yields", "`yields:` hands a check a value from an `establish:` binding; condition %s is caused, not established", name)
		return
	}
	yields := r.pcYields(name)
	for _, y := range b.YieldOrder {
		capName, ok := yields[y]
		switch {
		case !ok:
			r.s.unknown(b.Pos, "binding.yields", "yield", y, sortedStrKeys(yields), "in the `yields:` of the binding of precondition %s (it declares none of that name)", name)
		case contains(r.pcBound[name], capName):
			r.s.errorf(b.Pos, "binding.yields", "yield %q of precondition %s is read from the page (its states bind `$%s`): a binding supplies only what no state shows", y, name, capName)
		}
	}
}
