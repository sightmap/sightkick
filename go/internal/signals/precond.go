package signals

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Preconditions, conditions and bindings (dok §19).
//
// sightkick says what must hold before a check drives (a precondition: states
// in the signal grammar, which may capture values) and which uncontrollable
// event the drive runs under (a condition: a named, parameterized signal over
// events an environment may cause). The app says how to get there: an
// environment's `establish:` and `condition:` bindings. sightkick runs a
// binding and then verifies it did its job, so a hook that stopped working is
// an error ("precondition not met", "condition not met"), never a vacuous pass.

// Precondition is a named state a check starts from.
type Precondition struct {
	Pos         Pos
	Name        string
	Description string
	// Extends names another precondition whose states also hold.
	Extends    string
	ExtendsPos Pos
	// Holds are the states (zero-width), in order. They may capture.
	Holds []*Node
	// Yields are the captures a check may read, by the name it reads them with.
	Yields []Yield
}

// Condition is a named, parameterized signal over uncontrollable events.
type Condition struct {
	Pos         Pos
	Name        string
	Description string
	Params      []string
	// Observed is how the condition shows in a record, as written: a match
	// pattern whose strings may hold `{{param}}`. A use instantiates it.
	observed *yaml.Node
	file     string
}

// CondUse is a check's `condition: {name: {param: value}}`.
type CondUse struct {
	Pos  Pos
	Name string
	// Args are the values written for the parameters; Arg is the one value of
	// the shorthand `name: value`, for a condition with one parameter.
	Args map[string]*Val
	Arg  *Val

	// Filled by resolution.
	Values   map[string]string // parameter -> value
	Observed *Node             // the instantiated pattern
}

// Describe renders the use as written: `fail(request=AddTodo)`.
func (c *CondUse) Describe() string {
	var kv []string
	for _, k := range sortedValKeys(c.Args) {
		kv = append(kv, k+"="+c.Args[k].Raw)
	}
	if len(kv) == 0 && len(c.Values) > 0 {
		for _, k := range sortedMapKeys(c.Values) {
			kv = append(kv, k+"="+c.Values[k])
		}
	}
	return c.Name + "(" + strings.Join(kv, ", ") + ")"
}

// BindingKind is how an environment reaches a precondition or causes a
// condition.
type BindingKind string

const (
	BURL       BindingKind = "url"       // load a URL (an app hook)
	BHTTP      BindingKind = "http"      // call an endpoint (an app hook)
	BLaunch    BindingKind = "launch"    // device launch parameters (an app hook)
	BProcedure BindingKind = "procedure" // perform signals through the app's UI
	BDriver    BindingKind = "driver"    // request interception through sightmap
)

// Binding is one entry of an environment's `establish:` or `condition:`.
type Binding struct {
	Pos  Pos
	Kind BindingKind

	URL string

	Method, Path, Body string

	Launch      map[string]string
	LaunchOrder []string

	// Procedure: the precondition it starts from, and the signals it performs.
	From  string
	Steps []ProcStep
	// Shared is the `with:` beside `procedure:`: each entry applies to every
	// step whose signal has that parameter or read.
	Shared []Bind

	// Driver: which request, and what happens to it.
	Intercept, Status, Delay string
	Abort                    bool
	// Nth limits the rule to the nth matching request (1 is the first): the
	// ones before it go through untouched, and only that one is answered.
	Nth string

	// Yields are the values this establishing binding hands the check, by the
	// name of a yield of the precondition that no state of it shows: the app
	// knows them (`yields: {id: ITEM-77}`), the page doesn't.
	Yields     map[string]string
	YieldOrder []string
}

// ProcStep is one signal a procedure binding performs, with the values it is
// given.
type ProcStep struct {
	Pos  Pos
	Name string
	With []Bind
}

// ---------------------------------------------------------------------------
// reading

// preconditions reads `preconditions:`.
func (p *parser) preconditions(n *yaml.Node, d *Doc) {
	for i, it := range p.seq(n, "preconditions", "`preconditions`") {
		if pc := p.precondition(it, fmt.Sprintf("preconditions[%d]", i), i); pc != nil {
			d.Preconditions = append(d.Preconditions, pc)
		}
	}
}

func (p *parser) precondition(n *yaml.Node, path string, idx int) *Precondition {
	p.in = fmt.Sprintf("precondition #%d", idx+1)
	m := p.mapping(n, path, "a precondition", "name", "description", "extends", "holds", "yields")
	if m == nil {
		return nil
	}
	pc := &Precondition{Pos: p.pos(n, path)}
	pc.Name = p.name(m, "a precondition", idx)
	if pc.Name != "" {
		p.in = "precondition " + pc.Name
		pc.Pos.In = p.in
	}
	if v, ok := m.take("description"); ok {
		pc.Description, _ = p.str(v, join(path, "description"), "`description`")
	}
	if v, ok := m.take("extends"); ok {
		pc.Extends, _ = p.str(v, join(path, "extends"), "`extends`")
		pc.ExtendsPos = p.pos(v, join(path, "extends"))
	}
	if v, ok := m.take("holds"); ok {
		pc.Holds = p.holds(v, join(path, "holds"))
	}
	if v, ok := m.take("yields"); ok {
		pc.Yields = p.yields(v, join(path, "yields"))
	}
	if pc.Extends == "" && len(pc.Holds) == 0 && !m.has("holds") {
		p.sink.errorf(pc.Pos, "precondition.holds", "a precondition says what holds: it needs `holds:` (or `extends:`)")
	}
	m.finish()
	return pc
}

// holds reads a precondition's list of states. An item is a state in the signal
// grammar (`state: 'ListStatus[status=loading]'`, `at: TodoList`), optionally
// `negate: true`, and optionally a `where:` over the captures that state binds
// and the ones before it (`$team != $primary`, `count($teams) > 1`): the state
// holds when some match satisfies the captures and the `where:` together.
func (p *parser) holds(n *yaml.Node, path string) []*Node {
	var out []*Node
	for i, it := range p.seq(n, path, "`holds`") {
		ip := fmt.Sprintf("%s[%d]", path, i)
		m := p.mapping(it, ip, "a state that holds", "state", "at", "negate", "where")
		if m == nil {
			continue
		}
		nd := &Node{Pos: p.pos(it, ip), Kind: KState}
		switch {
		case m.has("state") && m.has("at"):
			m.useKnown()
			m.finish()
			p.sink.errorf(nd.Pos, "node.heads", "a state that holds is `state:` or `at:`, not both")
			continue
		case m.has("state"):
			v, _ := m.take("state")
			nd.State = p.state(v, join(ip, "state"))
		case m.has("at"):
			v, _ := m.take("at")
			if s, ok := p.str(v, join(ip, "at"), "`at`"); ok {
				nd.State = &State{Pos: p.pos(v, join(ip, "at")), Form: SAt, Query: p.query(s, QView, p.pos(v, join(ip, "at")))}
				if nd.State.Query == nil {
					nd.State = nil
				}
			}
		default:
			m.useKnown()
			m.finish()
			p.sink.errorf(nd.Pos, "node.no-head", "a state that holds is `state:` or `at:`")
			continue
		}
		if v, ok := m.take("negate"); ok && nd.State != nil {
			if b, ok := p.boolean(v, join(ip, "negate"), "`negate`"); ok {
				nd.State.Negate = b
				if b && nd.State.Form == SList {
					p.sink.errorf(m.pos("negate"), "state.negate-list", "a list state can't be negated")
				}
			}
		}
		if v, ok := m.take("where"); ok {
			if s, ok := p.str(v, join(ip, "where"), "`where`"); ok {
				nd.Where = p.expr(s, p.pos(v, join(ip, "where")))
			}
			p.refuseNegatedWhere(nd, m.pos("where"))
		}
		m.finish()
		if nd.State != nil {
			out = append(out, nd)
		}
	}
	return out
}

// refuseNegatedWhere refuses a `where:` on a negated state wherever a state
// appears (a pattern, a drive, an `expect:`, a precondition's `holds:`). A
// negated state holds when nothing matches and binds nothing, so there is no
// capture for a `where:` to judge.
func (p *parser) refuseNegatedWhere(nd *Node, at Pos) {
	if nd.State != nil && nd.State.Negate {
		p.sink.errorf(at, "state.negate-where", "a negated state holds when nothing matches, so a `where:` has nothing to read: put the `where:` on a state that holds")
	}
}

// conditions reads `conditions:`.
func (p *parser) conditions(n *yaml.Node, d *Doc) {
	for i, it := range p.seq(n, "conditions", "`conditions`") {
		path := fmt.Sprintf("conditions[%d]", i)
		p.in = fmt.Sprintf("condition #%d", i+1)
		m := p.mapping(it, path, "a condition", "name", "description", "params", "observed")
		if m == nil {
			continue
		}
		c := &Condition{Pos: p.pos(it, path), file: p.file}
		c.Name = p.name(m, "a condition", i)
		if c.Name != "" {
			p.in = "condition " + c.Name
			c.Pos.In = p.in
		}
		if v, ok := m.take("description"); ok {
			c.Description, _ = p.str(v, join(path, "description"), "`description`")
		}
		if v, ok := m.take("params"); ok {
			c.Params, _ = p.strList(v, join(path, "params"), "`params`")
			for _, pn := range c.Params {
				if !identOnlyRe.MatchString(pn) {
					p.sink.errorf(m.pos("params"), "condition.param", "parameter %q is not a plain name", pn)
				}
			}
		}
		if v, ok := m.take("observed"); ok {
			c.observed = v
		} else {
			p.sink.errorf(c.Pos, "condition.observed", "a condition says how it shows in a record: it needs `observed:`")
		}
		m.finish()
		d.Conditions = append(d.Conditions, c)
	}
	p.in = ""
}

// condUses reads a check's `condition:`: a mapping of condition name to its
// arguments (`{fail: {request: AddTodo}}`), or to one value when the condition
// has a single parameter (`{fail: AddTodo}`).
func (p *parser) condUses(n *yaml.Node, path string) []*CondUse {
	m := p.mapping(n, path, "`condition`")
	if m == nil {
		return nil
	}
	var out []*CondUse
	for _, name := range m.order {
		v, _ := m.take(name)
		v = resolveAlias(v)
		cu := &CondUse{Pos: m.pos(name), Name: name, Args: map[string]*Val{}}
		switch {
		case isNull(v):
		case v != nil && v.Kind == yaml.ScalarNode:
			cu.Arg = parseVal(v.Value)
		case v != nil && v.Kind == yaml.MappingNode:
			am := p.mapping(v, join(path, name), "the arguments of condition "+name)
			if am != nil {
				for _, k := range am.order {
					av, _ := am.take(k)
					cu.Args[k] = p.val(av, join(path, name, k))
				}
			}
		default:
			p.sink.errorf(cu.Pos, "shape.expected", "arguments of condition %q must be a value or a mapping of parameters", name)
		}
		out = append(out, cu)
	}
	return out
}

// bindings reads an environment's `establish:` or `condition:` mapping.
func (p *parser) bindings(n *yaml.Node, path string, what string) (map[string]*Binding, []string) {
	m := p.mapping(n, path, "`"+what+"`")
	if m == nil {
		return nil, nil
	}
	out := map[string]*Binding{}
	var order []string
	for _, name := range m.order {
		v, _ := m.take(name)
		if b := p.binding(v, join(path, name), m.pos(name)); b != nil {
			out[name] = b
			order = append(order, name)
		}
	}
	return out, order
}

func (p *parser) binding(n *yaml.Node, path string, pos Pos) *Binding {
	m := p.mapping(n, path, "a binding", "url", "http", "launch", "procedure", "driver", "from", "with", "yields")
	if m == nil {
		return nil
	}
	b := &Binding{Pos: pos}
	var kinds []string
	for _, k := range []string{"url", "http", "launch", "procedure", "driver"} {
		if m.has(k) {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) != 1 {
		m.useKnown()
		m.finish()
		if len(kinds) == 0 {
			p.sink.errorf(pos, "binding.kind", "a binding is one of url, http, launch, procedure or driver")
		} else {
			p.sink.errorf(pos, "binding.kind", "a binding is one kind, found %s", strings.Join(kinds, ", "))
		}
		return nil
	}
	b.Kind = BindingKind(kinds[0])
	v, _ := m.take(kinds[0])
	vp := join(path, kinds[0])
	switch b.Kind {
	case BURL:
		b.URL, _ = p.str(v, vp, "`url`")
	case BHTTP:
		hm := p.mapping(v, vp, "`http`", "method", "path", "body")
		if hm != nil {
			if x, ok := hm.take("method"); ok {
				b.Method, _ = p.str(x, join(vp, "method"), "`method`")
			}
			if x, ok := hm.take("path"); ok {
				b.Path, _ = p.str(x, join(vp, "path"), "`path`")
			} else {
				p.sink.errorf(pos, "binding.http", "an `http` binding needs a `path`")
			}
			if x, ok := hm.take("body"); ok {
				x = resolveAlias(x)
				if x != nil && x.Kind == yaml.ScalarNode {
					b.Body = x.Value
				} else if x != nil {
					raw, _ := yaml.Marshal(x)
					b.Body = strings.TrimSpace(string(raw))
				}
			}
			hm.finish()
			if b.Method == "" {
				b.Method = "POST"
			}
			b.Method = strings.ToUpper(b.Method)
		}
	case BLaunch:
		lm := p.mapping(v, vp, "`launch`")
		if lm != nil {
			b.Launch = map[string]string{}
			for _, k := range lm.order {
				x, _ := lm.take(k)
				if s, ok := p.str(x, join(vp, k), "a launch parameter"); ok {
					b.Launch[k] = s
					b.LaunchOrder = append(b.LaunchOrder, k)
				}
			}
		}
	case BProcedure:
		b.Steps = p.procSteps(v, vp)
		if x, ok := m.take("from"); ok {
			b.From, _ = p.str(x, join(path, "from"), "`from`")
		}
		if x, ok := m.take("with"); ok {
			b.Shared = p.with(x, join(path, "with"))
		}
	case BDriver:
		dm := p.mapping(v, vp, "`driver`", "intercept", "status", "delay", "abort", "nth")
		if dm != nil {
			if x, ok := dm.take("intercept"); ok {
				b.Intercept, _ = p.str(x, join(vp, "intercept"), "`intercept`")
			} else {
				p.sink.errorf(pos, "binding.driver", "a `driver` binding names the request it intercepts: `intercept: REQUEST`")
			}
			if x, ok := dm.take("status"); ok {
				b.Status, _ = p.str(x, join(vp, "status"), "`status`")
			}
			if x, ok := dm.take("delay"); ok {
				b.Delay, _ = p.str(x, join(vp, "delay"), "`delay`")
			}
			if x, ok := dm.take("nth"); ok {
				b.Nth, _ = p.str(x, join(vp, "nth"), "`nth`")
			}
			if x, ok := dm.take("abort"); ok {
				b.Abort, _ = p.boolean(x, join(vp, "abort"), "`abort`")
			}
			dm.finish()
			if b.Status == "" && b.Delay == "" && !b.Abort {
				p.sink.errorf(pos, "binding.driver", "a `driver` binding says what happens to the request: `status:`, `delay:` or `abort: true`")
			}
		}
	}
	if yv, ok := m.take("yields"); ok {
		if ym := p.mapping(yv, join(path, "yields"), "`yields`"); ym != nil {
			b.Yields = map[string]string{}
			for _, k := range ym.order {
				x, _ := ym.take(k)
				val := p.val(x, join(path, "yields", k))
				if val.Structured || val.Capture != "" || len(val.Interp) > 0 || len(val.Templates) > 0 {
					p.sink.errorf(ym.pos(k), "binding.yields", "`yields: %s` is a value the binding states, not a capture or a template: write the literal", k)
					continue
				}
				b.Yields[k] = val.Raw
				b.YieldOrder = append(b.YieldOrder, k)
			}
		}
	}
	if b.Kind != BProcedure {
		for _, k := range []string{"from", "with"} {
			if m.has(k) {
				m.take(k)
				p.sink.errorf(m.pos(k), "key.misplaced", "`%s:` belongs to a `procedure` binding, not `%s`", k, b.Kind)
			}
		}
	}
	m.finish()
	return b
}

// procSteps reads `procedure:`: a signal name, or a list of them, each either a
// name or `{signal: NAME, with: {...}}`.
func (p *parser) procSteps(n *yaml.Node, path string) []ProcStep {
	n = resolveAlias(n)
	var items []*yaml.Node
	if n != nil && n.Kind == yaml.SequenceNode {
		items = n.Content
	} else {
		items = []*yaml.Node{n}
	}
	var out []ProcStep
	for i, it := range items {
		ip := path
		if n != nil && n.Kind == yaml.SequenceNode {
			ip = fmt.Sprintf("%s[%d]", path, i)
		}
		it = resolveAlias(it)
		if it != nil && it.Kind == yaml.MappingNode {
			sm := p.mapping(it, ip, "a procedure step", "signal", "with")
			if sm == nil {
				continue
			}
			st := ProcStep{Pos: p.pos(it, ip)}
			if v, ok := sm.take("signal"); ok {
				st.Name, _ = p.str(v, join(ip, "signal"), "`signal`")
			} else {
				p.sink.errorf(st.Pos, "binding.procedure", "a procedure step names its signal: `signal: NAME`")
			}
			if v, ok := sm.take("with"); ok {
				st.With = p.with(v, join(ip, "with"))
			}
			sm.finish()
			out = append(out, st)
			continue
		}
		if s, ok := p.str(it, ip, "a procedure step"); ok {
			out = append(out, ProcStep{Pos: p.pos(it, ip), Name: s})
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// templates

// A binding's strings may hold `{{param}}` (a condition parameter's value),
// `{{path(param)}}` (the route of the corpus request the parameter names, up to
// a `:id` segment) and `{{method(param)}}` (its HTTP method).
var bindTplRe = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)

// tplCallRe is `path(param)` or `method(param)`: the route or the HTTP method of
// the corpus request a parameter names.
var tplCallRe = regexp.MustCompile(`^(path|method)\(\s*([A-Za-z_][A-Za-z0-9_]*)\s*\)$`)

// bindTemplates lists the parameters a string names, with whether through path().
func bindTemplates(s string) (names []string, bad []string) {
	for _, m := range bindTplRe.FindAllStringSubmatch(s, -1) {
		inner := m[1]
		switch {
		case identOnlyRe.MatchString(inner):
			names = append(names, inner)
		case tplCallRe.MatchString(inner):
			names = append(names, tplCallRe.FindStringSubmatch(inner)[2])
		default:
			bad = append(bad, inner)
		}
	}
	return
}

// bindStrings lists every string of a binding that may hold a template.
func (b *Binding) strings() []string {
	out := []string{b.URL, b.Path, b.Body, b.Intercept, b.Status, b.Delay, b.Nth}
	for _, k := range b.LaunchOrder {
		out = append(out, b.Launch[k])
	}
	return out
}

// substObserved copies a YAML pattern with every `{{param}}` in its strings
// replaced.
func substObserved(n *yaml.Node, repl func(name string) string) *yaml.Node {
	if n == nil {
		return nil
	}
	c := *n
	if n.Kind == yaml.ScalarNode {
		c.Value = bindTplRe.ReplaceAllStringFunc(n.Value, func(m string) string {
			return repl(strings.TrimSpace(bindTplRe.FindStringSubmatch(m)[1]))
		})
		return &c
	}
	if n.Kind == yaml.AliasNode {
		return substObserved(n.Alias, repl)
	}
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, ch := range n.Content {
		c.Content[i] = substObserved(ch, repl)
	}
	return &c
}

// checkWithout reads a check's `without:`: a list whose entries are signal
// names or inline patterns (any match element), or one of either.
func (p *parser) checkWithout(n *yaml.Node, path string) []*Node {
	n = resolveAlias(n)
	items := []*yaml.Node{n}
	if n != nil && n.Kind == yaml.SequenceNode {
		items = n.Content
	}
	var out []*Node
	for i, it := range items {
		ip := path
		if n != nil && n.Kind == yaml.SequenceNode {
			ip = fmt.Sprintf("%s[%d]", path, i)
		}
		it = resolveAlias(it)
		if it != nil && it.Kind == yaml.ScalarNode && it.Tag != "!!null" {
			out = append(out, &Node{Pos: p.pos(it, ip), Kind: KSignal, Name: it.Value})
			continue
		}
		if c := p.node(it, ip); c != nil {
			out = append(out, c)
		}
	}
	return out
}

func sortedValKeys(m map[string]*Val) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
