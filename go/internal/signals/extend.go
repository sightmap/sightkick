package signals

import (
	"sort"
	"strings"
)

// extendEnvironments resolves `extends:`: each environment that names a parent
// takes what the parent has (itself resolved first) and then what it says
// itself. After this every environment is whole, so lint, the runner and
// recognition never look at `extends:` again.
//
// The rule, per key:
//   - `establish:` and `condition:` are merged by binding name: the child
//     adds its own and a name it binds again replaces the parent's.
//   - `causes:`, `observes:`, `viewport:` and `platform:` are inherited unless
//     the child sets them, and then the child's replaces the parent's whole.
//
// A parent that isn't declared is an error, and so is a cycle; the
// environments involved are left as written.
func (r *resolver) extendEnvironments() {
	const (
		fresh = iota
		active
		done
	)
	state := map[*Environment]int{}
	resolved := map[*Environment]bool{}
	var path []string
	// visit resolves e and says whether its parent chain did resolve: only a
	// resolved parent is inherited from, so a cycle, or a chain that ends in a
	// parent that isn't declared, leaves its environments as written and not
	// half-merged (which fields would be copied would depend on the order the
	// environments were declared in).
	var visit func(e *Environment) bool
	visit = func(e *Environment) bool {
		if state[e] == done {
			return resolved[e]
		}
		state[e] = active
		path = append(path, e.Name)
		ok := false
		defer func() { path = path[:len(path)-1]; state[e], resolved[e] = done, ok }()
		if e.Extends == "" {
			ok = true
			return true
		}
		parent := r.envs[e.Extends]
		switch {
		case parent == nil:
			names := make([]string, 0, len(r.envs))
			for n := range r.envs {
				names = append(names, n)
			}
			sort.Strings(names)
			r.s.unknown(e.ExtendsPos, "env.extends-unknown", "environment", e.Extends, names, "in `extends:` of environment %q", e.Name)
		case state[parent] == active:
			i := len(path) - 1
			for path[i] != parent.Name {
				i--
			}
			cycle := append(append([]string(nil), path[i:]...), parent.Name)
			r.s.errorf(e.ExtendsPos, "env.extends-cycle", "environments extend each other in a circle: %s", strings.Join(cycle, " → "))
		default:
			if visit(parent) {
				e.inherit(parent)
				ok = true
			}
		}
		return ok
	}
	for _, e := range r.d.Environments {
		visit(e)
	}
}

// platform is what the environment drives: "web" unless it says otherwise.
func (e *Environment) platform() string {
	if e.Platform == "" {
		return PlatformWeb
	}
	return e.Platform
}

// inherit fills in what e left to its parent, which is already resolved.
func (e *Environment) inherit(p *Environment) {
	if !e.own["causes"] {
		e.Causes = append([]string(nil), p.Causes...)
	}
	if !e.own["observes"] {
		e.Observes = append([]string(nil), p.Observes...)
	}
	if !e.own["viewport"] {
		e.Viewport = p.Viewport
	}
	if !e.own["platform"] {
		e.Platform = p.Platform
	}
	if !e.own["offers"] {
		e.Offers = append([]string(nil), p.Offers...)
	}
	e.skipCheck = map[*Binding]bool{}
	e.Establish, e.EstablishOrder = mergeBindings(p.Establish, p.EstablishOrder, e.Establish, e.EstablishOrder, e, p)
	e.Condition, e.ConditionOrder = mergeBindings(p.Condition, p.ConditionOrder, e.Condition, e.ConditionOrder, e, p)
}

// mergeBindings is the parent's bindings with the child's laid over them: a
// name both bind keeps the parent's place in the order and the child's binding.
//
// A binding taken unchanged is not checked again for the child (skipCheck): the
// parent's check already said what is wrong with it, once. A procedure is
// (its `from:` chain runs in the child's bindings), and so is any binding when
// the child changes the platform it is read on.
func mergeBindings(parent map[string]*Binding, parentOrder []string, own map[string]*Binding, ownOrder []string, child, from *Environment) (map[string]*Binding, []string) {
	out := make(map[string]*Binding, len(parent)+len(own))
	order := make([]string, 0, len(parentOrder)+len(ownOrder))
	for _, n := range parentOrder {
		out[n] = parent[n]
		order = append(order, n)
		if _, replaced := own[n]; !replaced && child.platform() == from.platform() && parent[n].Kind != BProcedure {
			child.skipCheck[parent[n]] = true
		}
	}
	for _, n := range ownOrder {
		if _, ok := out[n]; !ok {
			order = append(order, n)
		}
		out[n] = own[n]
	}
	return out, order
}
