package signals

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sightmap/sightmap/go/compquery"
	"gopkg.in/yaml.v3"
)

// topKeys are the keys a .sightkick/*.yaml file may carry. The first group
// belongs to the older tool manifest (internal/gen), which shares the directory:
// they are read there and ignored here, except the `tools:` entries that export
// a signal (tools.go).
var (
	toolManifestKeys = []string{"version", "name", "tools", "journeys"}
	topKeys          = []string{"corpus", "signals", "preconditions", "conditions", "environments", "checks", "out-of-scope", "procedures"}
	// removedKeys are keys of earlier designs, reported with what replaced them.
	removedKeys = map[string]string{
		"style-file": styleRemoved, "tokens": styleRemoved, "viewports": styleRemoved, "style": styleRemoved, "rules": styleRemoved,
		"scenarios": "`scenarios:` are replaced by `conditions:` (a named, parameterized signal over events the user can't cause) and an environment's `condition:` bindings (dok §19)",
		"fixtures":  "`fixtures:` are gone: seed data is the app's. A check says `given:` a precondition (`preconditions:`) and each environment's `establish:` binding says how to reach it (dok §19)",
	}
)

const styleRemoved = "the style layer is gone: the look is the app's, and its build tooling compiles it into ordinary checks over computed-style predicates (`TodoApp[style:border-radius=8px]`), with the viewport on the environment (dok §16)"

// headKeys maps a node's head key to its kind.
var headKeys = func() map[string]Kind {
	m := map[string]Kind{"signal": KSignal, "state": KState}
	for _, k := range operatorKinds {
		m[string(k)] = k
	}
	for _, k := range eventKinds {
		m[string(k)] = k
	}
	return m
}()

var modifierKeys = []string{"as", "within", "after", "hold", "from", "where", "gate", "without", "value", "in", "with", "min", "max", "negate", "yields", "at"}

func nodeKeys() []string {
	var ks []string
	for _, k := range operatorKinds {
		ks = append(ks, string(k))
	}
	ks = append(ks, "signal", "state")
	for _, k := range eventKinds {
		ks = append(ks, string(k))
	}
	return append(ks, modifierKeys...)
}

var (
	captureRe   = regexp.MustCompile(`\$[A-Za-z_][A-Za-z0-9_]*`)
	wholeCapRe  = regexp.MustCompile(`^\$[A-Za-z_][A-Za-z0-9_]*$`)
	templateRe  = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
	identOnlyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// parseVal reads a value written in a pattern.
func parseVal(raw string) *Val {
	v := &Val{Raw: raw}
	if wholeCapRe.MatchString(raw) {
		v.Capture = raw[1:]
	} else {
		for _, m := range captureRe.FindAllString(raw, -1) {
			v.Interp = append(v.Interp, m[1:])
		}
	}
	for _, m := range templateRe.FindAllStringSubmatch(raw, -1) {
		v.Templates = append(v.Templates, m[1])
	}
	return v
}

// val reads a YAML value: a scalar becomes a Val, a list or mapping a
// structured one whose scalars' captures are recorded as uses.
func (p *parser) val(n *yaml.Node, path string) *Val {
	n = resolveAlias(n)
	if n == nil {
		return &Val{}
	}
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Tag == "!!null" {
			return &Val{}
		}
		return parseVal(n.Value)
	case yaml.SequenceNode, yaml.MappingNode:
		v := &Val{Structured: true}
		var walk func(x *yaml.Node)
		walk = func(x *yaml.Node) {
			x = resolveAlias(x)
			switch x.Kind {
			case yaml.ScalarNode:
				sub := parseVal(x.Value)
				if sub.Capture != "" {
					v.Interp = append(v.Interp, sub.Capture)
				}
				v.Interp = append(v.Interp, sub.Interp...)
				v.Templates = append(v.Templates, sub.Templates...)
			default:
				for _, c := range x.Content {
					walk(c)
				}
			}
		}
		walk(n)
		return v
	}
	p.sink.errorf(p.pos(n, path), "shape.expected", "expected a value")
	return &Val{}
}

// ---------------------------------------------------------------------------
// documents

// parseFile reads one .sightkick/*.yaml file into d.
func parseFile(file string, data []byte, d *Doc, s *sink) {
	p := &parser{file: file, sink: s}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		s.errorf(Pos{File: file}, "yaml.parse", "YAML parse failed: %v", err)
		return
	}
	if root.Kind == 0 || len(root.Content) == 0 {
		return // empty file
	}
	top := root.Content[0]
	allowed := append(append([]string(nil), toolManifestKeys...), topKeys...)
	m := p.mapping(top, "", "the file", allowed...)
	if m == nil {
		return
	}
	for _, k := range sortedMapKeys(removedKeys) {
		if m.has(k) {
			m.take(k)
			s.errorf(m.pos(k), "top.removed", "%s", removedKeys[k])
		}
	}
	if v, ok := m.take("tools"); ok {
		p.tools(v, d)
	}
	for _, k := range toolManifestKeys {
		m.take(k)
	}
	if v, ok := m.take("corpus"); ok {
		if c, ok := p.str(v, "corpus", "`corpus`"); ok {
			if d.Corpus != "" && d.Corpus != c {
				s.warnf(m.pos("corpus"), "top.corpus-conflict", "corpus %q conflicts with %q set earlier; keeping the first", c, d.Corpus)
			} else {
				d.Corpus = c
			}
		}
	}
	if v, ok := m.take("signals"); ok {
		for i, it := range p.seq(v, "signals", "`signals`") {
			if sg := p.signal(it, fmt.Sprintf("signals[%d]", i), i); sg != nil {
				d.Signals = append(d.Signals, sg)
			}
		}
	}
	if v, ok := m.take("preconditions"); ok {
		p.preconditions(v, d)
	}
	if v, ok := m.take("conditions"); ok {
		p.conditions(v, d)
	}
	if v, ok := m.take("environments"); ok {
		p.environments(v, d)
	}
	if v, ok := m.take("checks"); ok {
		for i, it := range p.seq(v, "checks", "`checks`") {
			if c := p.check(it, fmt.Sprintf("checks[%d]", i), i); c != nil {
				d.Checks = append(d.Checks, c)
			}
		}
	}
	if v, ok := m.take("out-of-scope"); ok {
		for i, it := range p.seq(v, "out-of-scope", "`out-of-scope`") {
			if sc := p.outOfScope(it, fmt.Sprintf("out-of-scope[%d]", i), i); sc != nil {
				d.OutOfScope = append(d.OutOfScope, sc)
			}
		}
	}
	p.in = ""
	if _, ok := m.take("procedures"); ok {
		s.warnf(m.pos("procedures"), "top.procedures-unread", "`procedures:` are not read yet; only signals, preconditions, conditions, environments and checks are")
	}
	m.finish()
}

// outOfScope reads one `out-of-scope:` entry:
//
//   - unread: [AddButton.label, FilterButton.label]
//     why: copy; the corpus describes it, no signal judges it
//
// The key names the finding it excuses, the value is one subject or a list of
// them, and `why` is required: an exclusion nobody can explain is a gap.
func (p *parser) outOfScope(n *yaml.Node, path string, idx int) *Scope {
	p.in = fmt.Sprintf("out-of-scope #%d", idx+1)
	m := p.mapping(n, path, "an out-of-scope entry", append(append([]string(nil), coverageKinds...), "why")...)
	if m == nil {
		return nil
	}
	sc := &Scope{Pos: p.pos(n, path)}
	var kinds []string
	for _, k := range m.order {
		if contains(coverageKinds, k) {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) != 1 {
		m.useKnown()
		m.finish()
		if len(kinds) == 0 {
			p.sink.errorf(sc.Pos, "scope.kind", "an out-of-scope entry names the finding it excuses: one of %s", strings.Join(coverageKinds, ", "))
		} else {
			p.sink.errorf(sc.Pos, "scope.kind", "an out-of-scope entry excuses one kind of finding, found %s", strings.Join(kinds, ", "))
		}
		return nil
	}
	sc.Kind = kinds[0]
	v, _ := m.take(sc.Kind)
	vp := join(path, sc.Kind)
	if rv := resolveAlias(v); rv != nil && rv.Kind == yaml.SequenceNode {
		sc.Subjects, _ = p.strList(rv, vp, "`"+sc.Kind+"`")
	} else if str, ok := p.str(v, vp, "`"+sc.Kind+"`"); ok {
		sc.Subjects = []string{str}
	}
	for i := range sc.Subjects {
		sc.Subjects[i] = strings.TrimSpace(sc.Subjects[i])
	}
	if w, ok := m.take("why"); ok {
		sc.Why, _ = p.str(w, join(path, "why"), "`why`")
	}
	if strings.TrimSpace(sc.Why) == "" {
		p.sink.errorf(sc.Pos, "scope.why", "`out-of-scope: %s` says why it is out of scope; `why:` can't be missing or empty", sc.Kind)
	}
	m.finish()
	return sc
}

// seq reads a list (an absent or null value is an empty list).
func (p *parser) seq(n *yaml.Node, path, what string) []*yaml.Node {
	n = resolveAlias(n)
	if isNull(n) {
		return nil
	}
	if n == nil || n.Kind != yaml.SequenceNode {
		p.sink.errorf(p.pos(n, path), "shape.expected", "%s must be a list, not %s", what, kindNameOrNone(n))
		return nil
	}
	return n.Content
}

// name reads a declaration's required `name`.
func (p *parser) name(m *mapping, kind string, idx int) string {
	v, ok := m.take("name")
	if !ok {
		p.sink.errorf(p.pos(m.n, m.path), "decl.name-missing", "%s is missing its required `name`", kind)
		return ""
	}
	name, ok := p.str(v, join(m.path, "name"), "`name`")
	if !ok || strings.TrimSpace(name) == "" {
		if ok {
			p.sink.errorf(p.pos(v, join(m.path, "name")), "decl.name-missing", "%s has an empty `name`", kind)
		}
		return ""
	}
	return name
}

func (p *parser) signal(n *yaml.Node, path string, idx int) *Signal {
	p.in = fmt.Sprintf("signal #%d", idx+1)
	m := p.mapping(n, path, "a signal", "name", "description", "match", "yields", "anchor", "matches")
	if m == nil {
		return nil
	}
	sg := &Signal{Pos: p.pos(n, path)}
	sg.Name = p.name(m, "a signal", idx)
	if sg.Name != "" {
		p.in = "signal " + sg.Name
		sg.Pos.In = p.in
	}
	if v, ok := m.take("description"); ok {
		sg.Description, _ = p.str(v, join(path, "description"), "`description`")
	}
	if v, ok := m.take("match"); ok {
		sg.Match = p.node(v, join(path, "match"))
	} else {
		p.sink.errorf(p.pos(n, path), "signal.match-missing", "signal has no `match:` pattern")
	}
	if v, ok := m.take("yields"); ok {
		sg.YieldsSet = true
		sg.Yields = p.yields(v, join(path, "yields"))
	}
	if v, ok := m.take("anchor"); ok {
		if s, ok := p.str(v, join(path, "anchor"), "`anchor`"); ok {
			if s != "session" {
				p.sink.hinted(p.pos(v, join(path, "anchor")), "signal.anchor", "the only anchor is `session`", "unknown anchor %q", s)
			}
			sg.Anchor = s
		}
	}
	if v, ok := m.take("matches"); ok {
		if s, ok := p.str(v, join(path, "matches"), "`matches`"); ok {
			if s != "all" && s != "next" {
				p.sink.hinted(p.pos(v, join(path, "matches")), "signal.matches", "use `all` or `next` (the default)", "unknown matches mode %q", s)
			}
			sg.Matches = s
		}
	}
	m.finish()
	return sg
}

func (p *parser) yields(n *yaml.Node, path string) []Yield {
	m := p.mapping(n, path, "`yields`")
	if m == nil {
		return nil
	}
	var out []Yield
	for _, key := range m.order {
		v, _ := m.take(key)
		y := Yield{Pos: m.pos(key), Name: key}
		val := p.val(v, join(path, key))
		switch {
		case val.Capture != "":
			y.Single = val.Capture
			y.Caps = []string{val.Capture}
		case !val.Structured && val.Raw == "branch":
			y.Branch = true
		default:
			y.Caps = val.Interp
		}
		out = append(out, y)
	}
	return out
}

func (p *parser) environments(n *yaml.Node, d *Doc) {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.MappingNode {
		p.sink.errorf(p.pos(n, "environments"), "shape.expected", "`environments` must be a mapping of name to definition, not %s", kindNameOrNone(n))
		return
	}
	m := p.mapping(n, "environments", "`environments`")
	for _, name := range m.order {
		v, _ := m.take(name)
		p.in = "environment " + name
		path := join("environments", name)
		em := p.mapping(v, path, "an environment", "description", "extends", "causes", "observes", "establish", "condition", "viewport", "platform", "offers")
		if em == nil {
			continue
		}
		e := &Environment{Pos: p.pos(m.keys[name], path), Name: name, own: map[string]bool{}}
		em.take("description")
		if xv, ok := em.take("extends"); ok {
			e.Extends, _ = p.str(xv, join(path, "extends"), "`extends`")
			e.ExtendsPos = p.pos(xv, join(path, "extends"))
			if e.Extends == "" && xv != nil && xv.Kind == yaml.ScalarNode && xv.Tag != "!!null" {
				// Written, but naming nothing: not the same as leaving it out.
				p.sink.errorf(e.ExtendsPos, "env.extends-empty", "`extends:` of environment %q names no environment: name its parent, or leave `extends:` out", name)
			}
		}
		list := func(key string, dst *[]string) {
			if lv, ok := em.take(key); ok {
				*dst, _ = p.strList(lv, join(path, key), "`"+key+"`")
				e.own[key] = true
			}
		}
		list("causes", &e.Causes)
		list("observes", &e.Observes)
		list("offers", &e.Offers)
		if em.has("scenarios") {
			em.take("scenarios")
			p.sink.errorf(em.pos("scenarios"), "top.removed", "an environment no longer lists `scenarios:`: it binds each `condition:` it can cause (dok §19)")
		}
		if bv, ok := em.take("establish"); ok {
			e.Establish, e.EstablishOrder = p.bindings(bv, join(path, "establish"), "establish")
		}
		if bv, ok := em.take("condition"); ok {
			e.Condition, e.ConditionOrder = p.bindings(bv, join(path, "condition"), "condition")
		}
		if vv, ok := em.take("viewport"); ok {
			e.Viewport = p.viewport(vv, join(path, "viewport"))
			e.own["viewport"] = true
		}
		if vv, ok := em.take("platform"); ok {
			e.Platform, _ = p.str(vv, join(path, "platform"), "`platform`")
			e.own["platform"] = true
		}
		em.finish()
		d.Environments = append(d.Environments, e)
	}
}

// viewport reads `viewport: {width: 1280, height: 800}`: the browser size an environment runs at.
func (p *parser) viewport(v *yaml.Node, path string) *Size {
	m := p.mapping(v, path, "a viewport", "width", "height")
	if m == nil {
		return nil
	}
	var sz Size
	for _, k := range []struct {
		key string
		dst *int
	}{{"width", &sz.W}, {"height", &sz.H}} {
		kv, ok := m.take(k.key)
		if !ok {
			p.sink.errorf(p.pos(v, path), "env.viewport", "a viewport needs `%s:` (pixels)", k.key)
			continue
		}
		if n, ok := p.integer(kv, join(path, k.key), "`"+k.key+"`"); ok {
			if n == 0 {
				p.sink.errorf(p.pos(kv, join(path, k.key)), "env.viewport", "`%s` must be a positive number of pixels", k.key)
			}
			*k.dst = n
		}
	}
	m.finish()
	if sz.W <= 0 || sz.H <= 0 {
		return nil
	}
	return &sz
}

func (p *parser) check(n *yaml.Node, path string, idx int) *Check {
	p.in = fmt.Sprintf("check #%d", idx+1)
	m := p.mapping(n, path, "a check", "name", "description", "env", "given", "condition", "drive", "expect", "without", "xfail")
	if m == nil {
		return nil
	}
	c := &Check{Pos: p.pos(n, path)}
	c.Name = p.name(m, "a check", idx)
	if c.Name != "" {
		p.in = "check " + c.Name
		c.Pos.In = p.in
	}
	m.take("description")
	if v, ok := m.take("xfail"); ok {
		c.XFail, _ = p.str(v, join(path, "xfail"), "`xfail`")
		if strings.TrimSpace(c.XFail) == "" {
			p.sink.errorf(p.pos(v, join(path, "xfail")), "check.xfail", "`xfail:` says why the check is expected to fail; it can't be empty")
		}
	}
	if v, ok := m.take("env"); ok {
		c.Env, _ = p.str(v, join(path, "env"), "`env`")
	}
	for _, k := range []string{"fixture", "scenario"} {
		if m.has(k) {
			m.take(k)
			what := "`fixture:` is gone: say `given:` a precondition, which each environment establishes (dok §19)"
			if k == "scenario" {
				what = "`scenario:` is gone: say `condition:` (a named condition with parameters), which each environment causes (dok §19)"
			}
			p.sink.errorf(m.pos(k), "check.removed", "%s", what)
		}
	}
	if v, ok := m.take("given"); ok {
		c.Given, _ = p.str(v, join(path, "given"), "`given`")
		c.GivenPos = p.pos(v, join(path, "given"))
	}
	if v, ok := m.take("condition"); ok {
		c.Condition = p.condUses(v, join(path, "condition"))
	}
	if v, ok := m.take("drive"); ok {
		c.Drive = p.node(v, join(path, "drive"))
	}
	if v, ok := m.take("expect"); ok {
		c.Expect = p.node(v, join(path, "expect"))
	}
	if v, ok := m.take("without"); ok {
		c.Without = p.checkWithout(v, join(path, "without"))
	}
	// A check with a `given:` and an `expect:` and nothing to drive judges the page as it is
	// in that state: how a look is checked. One that says neither is a mistake.
	if c.Drive == nil && !m.has("drive") && !m.has("expect") {
		p.sink.errorf(c.Pos, "check.drive-missing", "check has no `drive:` (and no `expect:` to judge the page by alone)")
	}
	m.finish()
	return c
}

// ---------------------------------------------------------------------------
// pattern nodes

func (p *parser) children(v *yaml.Node, path, head string) []*Node {
	v = resolveAlias(v)
	if v == nil || v.Kind != yaml.SequenceNode || len(v.Content) == 0 {
		p.sink.errorf(p.pos(v, path), "node.children", "`%s` takes a non-empty list of elements, not %s", head, kindNameOrNone(v))
		return nil
	}
	var out []*Node
	for i, it := range v.Content {
		if c := p.node(it, fmt.Sprintf("%s[%d]", path, i)); c != nil {
			out = append(out, c)
		}
	}
	return out
}

func (p *parser) boolean(v *yaml.Node, path, what string) (bool, bool) {
	s, ok := p.str(v, path, what)
	if !ok {
		return false, false
	}
	switch s {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	p.sink.errorf(p.pos(v, path), "shape.expected", "%s must be true or false, not %q", what, s)
	return false, false
}

func (p *parser) integer(v *yaml.Node, path, what string) (int, bool) {
	s, ok := p.str(v, path, what)
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(s)
	if err != nil || i < 0 {
		p.sink.errorf(p.pos(v, path), "shape.expected", "%s must be a whole number, not %q", what, s)
		return 0, false
	}
	return i, true
}

// node reads one pattern element. It returns nil when the element is so
// malformed that nothing useful can be said about it (the diagnostics say why).
func (p *parser) node(n *yaml.Node, path string) *Node {
	m := p.mapping(n, path, "a pattern element", nodeKeys()...)
	if m == nil {
		return nil
	}
	var heads []string
	for _, k := range m.order {
		if _, ok := headKeys[k]; ok {
			heads = append(heads, k)
		}
	}
	switch {
	case len(heads) == 0:
		m.useKnown()
		m.finish()
		p.sink.errorf(p.pos(n, path), "node.no-head", "element has no head: expected one of %s", strings.Join(headNames(), ", "))
		return nil
	case len(heads) > 1:
		m.useKnown()
		m.finish()
		p.sink.errorf(p.pos(n, path), "node.heads", "an element has one head, found %s", strings.Join(heads, ", "))
		return nil
	}
	kind := headKeys[heads[0]]
	nd := &Node{Pos: p.pos(n, path), Kind: kind}
	hv, _ := m.take(heads[0])
	hp := join(path, heads[0])

	switch kind {
	case KSeq, KNext, KEach, KOne, KAny:
		nd.Children = p.children(hv, hp, heads[0])
	case KOpt, KRep:
		if c := p.node(hv, hp); c != nil {
			nd.Children = []*Node{c}
		}
	case KSignal:
		nd.Name, _ = p.str(hv, hp, "`signal`")
		if v, ok := m.take("with"); ok {
			nd.With = p.with(v, join(path, "with"))
		}
	case KClick, KFocus, KBlur, KHover, KInput, KSubmit, KAppear, KVanish:
		nd.Query = p.queryFrom(hv, hp, QComponent)
	case KKey:
		nd.Name, _ = p.str(hv, hp, "`key`")
	case KNavigate:
		nd.Query = p.queryFrom(hv, hp, QView)
	case KRequest, KResponse:
		nd.Query = p.queryFrom(hv, hp, QRequest)
	case KMessage:
		nd.Query = p.queryFrom(hv, hp, QMessage)
	case KReload, KBack, KForward:
		if !isNull(resolveAlias(hv)) {
			p.sink.errorf(p.pos(hv, hp), "node.value", "`%s:` takes no value", heads[0])
		}
	case KEnd:
		if s, ok := p.str(hv, hp, "`end`"); ok && s != "session" {
			p.sink.hinted(p.pos(hv, hp), "node.value", "write `end: session`", "unknown end %q", s)
		}
	case KState:
		nd.State = p.state(hv, hp)
	}

	// kind-specific modifiers
	only := func(key string, want ...Kind) (*yaml.Node, bool) {
		v, ok := m.take(key)
		if !ok {
			return nil, false
		}
		for _, w := range want {
			if kind == w {
				return v, true
			}
		}
		p.sink.errorf(m.pos(key), "key.misplaced", "`%s:` does not apply to `%s:` (it belongs on %s)", key, heads[0], kindsList(want))
		return nil, false
	}
	if v, ok := only("value", KInput); ok {
		nd.Value = p.val(v, join(path, "value"))
	}
	if v, ok := only("at", KClick); ok {
		nd.At = p.point(v, join(path, "at"))
	}
	if v, ok := only("in", KKey); ok {
		nd.In = p.queryFrom(v, join(path, "in"), QComponent)
	}
	if m.has("yields") {
		v, _ := m.take("yields")
		if kind != KSignal {
			p.sink.errorf(m.pos("yields"), "key.misplaced", "`yields:` on an element names what a signal's result is called for the steps after it; it belongs on `signal:`, not `%s:`", heads[0])
		} else {
			// `yields: {id: $older}` is `with: {id: $older}` for a result: the
			// capture holds what the step produced.
			ym := p.mapping(v, join(path, "yields"), "`yields`")
			if ym != nil {
				for _, key := range ym.order {
					yv, _ := ym.take(key)
					nd.With = append(nd.With, Bind{Pos: ym.pos(key), Key: key, Val: p.val(yv, join(path, "yields", key)), Yield: true})
				}
			}
		}
	}
	if m.has("with") && kind != KSignal {
		m.take("with")
		p.sink.errorf(m.pos("with"), "key.misplaced", "`with:` binds a signal's yields; it belongs on `signal:`, not `%s:`", heads[0])
	}
	if v, ok := only("min", KRep); ok {
		if i, ok := p.integer(v, join(path, "min"), "`min`"); ok {
			nd.Min = &i
		}
	}
	if v, ok := only("max", KRep); ok {
		if i, ok := p.integer(v, join(path, "max"), "`max`"); ok {
			nd.Max = &i
		}
	}
	if nd.Min != nil && nd.Max != nil && *nd.Max < *nd.Min {
		p.sink.errorf(m.pos("max"), "rep.bounds", "`max: %d` is below `min: %d`", *nd.Max, *nd.Min)
	}
	if v, ok := only("negate", KState); ok && nd.State != nil {
		if b, ok := p.boolean(v, join(path, "negate"), "`negate`"); ok {
			nd.State.Negate = b
			if b && nd.State.Form == SList {
				p.sink.errorf(m.pos("negate"), "state.negate-list", "a list state can't be negated")
			}
		}
	}

	// common modifiers
	if v, ok := m.take("as"); ok {
		nd.As, _ = p.str(v, join(path, "as"), "`as`")
	}
	from := ""
	fromKey := false
	if v, ok := m.take("from"); ok {
		from, _ = p.str(v, join(path, "from"), "`from`")
		fromKey = true
	}
	for _, tk := range []string{"within", "after", "hold"} {
		v, ok := m.take(tk)
		if !ok {
			continue
		}
		t := p.timing(v, join(path, tk), tk, from)
		if t == nil {
			continue
		}
		switch tk {
		case "within":
			nd.Within = t
		case "after":
			nd.After = t
		case "hold":
			if kind != KState {
				p.sink.errorf(m.pos("hold"), "key.misplaced", "`hold:` says a state keeps holding; it does not apply to `%s:`", heads[0])
				continue
			}
			nd.Hold = t
		}
	}
	if fromKey && nd.Within == nil && nd.After == nil && nd.Hold == nil {
		p.sink.errorf(m.pos("from"), "timing.from", "`from:` has no `within:`, `after:` or `hold:` to measure")
	}
	if v, ok := m.take("where"); ok {
		if s, ok := p.str(v, join(path, "where"), "`where`"); ok {
			nd.Where = p.expr(s, p.pos(v, join(path, "where")))
		}
		p.refuseNegatedWhere(nd, m.pos("where"))
	}
	if v, ok := m.take("gate"); ok {
		if !causableKinds[kind] {
			p.sink.errorf(m.pos("gate"), "key.misplaced", "`gate:` is checked before a caused event; `%s:` is not one", heads[0])
		} else {
			nd.Gate = p.state(v, join(path, "gate"))
		}
	}
	if v, ok := m.take("without"); ok {
		wp := join(path, "without")
		v = resolveAlias(v)
		if v != nil && v.Kind == yaml.SequenceNode {
			for i, it := range v.Content {
				if c := p.node(it, fmt.Sprintf("%s[%d]", wp, i)); c != nil {
					nd.Without = append(nd.Without, c)
				}
			}
		} else if c := p.node(v, wp); c != nil {
			nd.Without = append(nd.Without, c)
		}
	}
	m.finish()
	return nd
}

func headNames() []string {
	var ns []string
	for _, k := range operatorKinds {
		ns = append(ns, string(k))
	}
	ns = append(ns, "signal", "state")
	for _, k := range eventKinds {
		ns = append(ns, string(k))
	}
	return ns
}

func kindsList(ks []Kind) string {
	var ss []string
	for _, k := range ks {
		ss = append(ss, "`"+string(k)+"`")
	}
	return strings.Join(ss, " or ")
}

// with reads `with: {k: v}`.
func (p *parser) with(n *yaml.Node, path string) []Bind {
	m := p.mapping(n, path, "`with`")
	if m == nil {
		return nil
	}
	var out []Bind
	for _, key := range m.order {
		v, _ := m.take(key)
		out = append(out, Bind{Pos: m.pos(key), Key: key, Val: p.val(v, join(path, key))})
	}
	return out
}

// timing reads a duration such as 3s, 800ms or 1.5s.
func (p *parser) timing(v *yaml.Node, path, which, from string) *Timing {
	s, ok := p.str(v, path, "`"+which+"`")
	if !ok {
		return nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(s))
	if err != nil || d < 0 {
		p.sink.hinted(p.pos(v, path), "timing.duration", "write a number with a unit: 800ms, 3s, 1m", "`%s: %s` is not a duration", which, s)
		return nil
	}
	return &Timing{Dur: d, Raw: s, From: from}
}

// ---------------------------------------------------------------------------
// states

func (p *parser) state(v *yaml.Node, path string) *State {
	v = resolveAlias(v)
	if v == nil {
		return nil
	}
	st := &State{Pos: p.pos(v, path)}
	if v.Kind == yaml.ScalarNode {
		if v.Tag == "!!null" {
			p.sink.errorf(st.Pos, "state.empty", "a state needs a component query")
			return nil
		}
		st.Form = SQuery
		st.Query = p.query(v.Value, QComponent, p.pos(v, path))
		if st.Query == nil {
			return nil
		}
		return st
	}
	m := p.mapping(v, path, "a state", "at", "storage", "history", "list", "path", "equals", "absent", "field", "as")
	if m == nil {
		return nil
	}
	var forms []string
	for _, k := range m.order {
		switch k {
		case "at", "storage", "history", "list":
			forms = append(forms, k)
		}
	}
	if len(forms) != 1 {
		m.useKnown()
		m.finish()
		if len(forms) == 0 {
			p.sink.errorf(st.Pos, "state.form", "a state mapping needs one of at, storage, history or list")
		} else {
			p.sink.errorf(st.Pos, "state.form", "a state is one form, found %s", strings.Join(forms, ", "))
		}
		return nil
	}
	fv, _ := m.take(forms[0])
	fp := join(path, forms[0])
	only := func(key string) (*yaml.Node, bool) {
		x, ok := m.take(key)
		if ok && key != forms[0] {
			switch {
			case forms[0] == "storage" && (key == "path" || key == "equals" || key == "absent"):
				return x, true
			case forms[0] == "list" && (key == "field" || key == "as"):
				return x, true
			}
			p.sink.errorf(m.pos(key), "key.misplaced", "`%s:` does not apply to a `%s` state", key, forms[0])
			return nil, false
		}
		return x, ok
	}
	switch forms[0] {
	case "at":
		st.Form = SAt
		if s, ok := p.str(fv, fp, "`at`"); ok {
			st.Query = p.query(s, QView, p.pos(fv, fp))
		}
	case "storage":
		st.Form = SStorage
		st.StorageKey, _ = p.str(fv, fp, "`storage`")
		if x, ok := only("path"); ok {
			st.Path, _ = p.str(x, join(path, "path"), "`path`")
		}
		if x, ok := only("equals"); ok {
			st.Equals = p.val(x, join(path, "equals"))
		}
		if x, ok := only("absent"); ok {
			st.Absent, _ = p.boolean(x, join(path, "absent"), "`absent`")
		}
		if st.Equals != nil && st.Absent {
			p.sink.errorf(st.Pos, "state.storage", "a storage state is `equals:` or `absent: true`, not both")
		}
	case "history":
		st.Form = SHistory
		if s, ok := p.str(fv, fp, "`history`"); ok {
			if s != "replaced" && s != "pushed" {
				p.sink.hinted(p.pos(fv, fp), "state.history", "use `replaced` or `pushed`", "unknown history state %q", s)
			}
			st.History = s
		}
	case "list":
		st.Form = SList
		if s, ok := p.str(fv, fp, "`list`"); ok {
			st.Query = p.query(s, QComponent, p.pos(fv, fp))
		}
		if x, ok := only("field"); ok {
			st.Field, _ = p.str(x, join(path, "field"), "`field`")
		} else {
			p.sink.errorf(st.Pos, "state.list", "a list state needs `field:`")
		}
		if x, ok := only("as"); ok {
			if s, ok := p.str(x, join(path, "as"), "`as`"); ok {
				if !wholeCapRe.MatchString(s) {
					p.sink.hinted(p.pos(x, join(path, "as")), "state.list", "write the capture as `$name`", "`as: %s` is not a capture", s)
				} else {
					st.As = s[1:]
				}
			}
		} else {
			p.sink.errorf(st.Pos, "state.list", "a list state needs `as: $name` to hold the values")
		}
	}
	m.finish()
	return st
}

// ---------------------------------------------------------------------------
// queries

// queryFrom reads a query from a YAML scalar.
func (p *parser) queryFrom(v *yaml.Node, path string, kind QueryKind) *Query {
	s, ok := p.str(v, path, "a query")
	if !ok {
		return nil
	}
	return p.query(s, kind, p.pos(v, path))
}

type cmpOp struct {
	idx int // ordinal of the predicate across the whole query
	op  string
}

// rewriteCmp is the workaround for two gaps in compquery's grammar, which
// knows only = ^= *=: a comparison operator (>= <= > < !=) in a predicate,
// which request and message queries need (`status>=500`), and a leading `*`
// for "any request". It rewrites each comparison to `=` and reports which
// predicate it was, then lets compquery parse the rest. Quotes are respected.
func rewriteCmp(s string) (string, []cmpOp) {
	var out strings.Builder
	var ops []cmpOp
	idx := -1
	depth := 0
	inQuote := false
	afterProp := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inQuote:
			out.WriteByte(c)
			if c == '\\' && i+1 < len(s) {
				i++
				out.WriteByte(s[i])
			} else if c == '"' {
				inQuote = false
			}
		case c == '"':
			inQuote = true
			out.WriteByte(c)
		case c == '[':
			depth++
			idx++
			afterProp = false
			out.WriteByte(c)
		case c == ']':
			depth--
			out.WriteByte(c)
		case depth > 0 && !afterProp && (c == '>' || c == '<' || c == '!'):
			op := string(c)
			if i+1 < len(s) && s[i+1] == '=' {
				op += "="
				i++
			} else if c == '!' {
				out.WriteByte(c) // leave it for compquery to reject
				continue
			}
			ops = append(ops, cmpOp{idx: idx, op: op})
			out.WriteByte('=')
			afterProp = true
		case depth > 0 && (c == '=' || ((c == '^' || c == '*') && i+1 < len(s) && s[i+1] == '=')):
			afterProp = true
			out.WriteByte(c)
		default:
			out.WriteByte(c)
		}
	}
	return out.String(), ops
}

// anySentinel stands in for a leading `*` while compquery parses the rest.
const anySentinel = "Any_"

// query parses a query string. Component queries go through compquery as they
// are. Request, message and view queries are one name (or `*`) with the same
// predicate syntax.
func (p *parser) query(raw string, kind QueryKind, pos Pos) *Query {
	raw = strings.TrimSpace(raw)
	q := &Query{Pos: pos, Raw: raw, Kind: kind, Index: -1}
	if raw == "" {
		p.sink.errorf(pos, "query.empty", "empty query")
		return nil
	}
	text := raw
	if strings.HasPrefix(text, "*") {
		if kind == QComponent {
			p.sink.errorf(pos, "query.parse", "a component query names a component; `*` is only for requests, messages and views")
			return nil
		}
		q.Wild = true
		if text == "*" {
			return q
		}
		if kind == QView {
			p.sink.errorf(pos, "query.parse", "`*` for a view takes no predicates")
			return nil
		}
		text = anySentinel + text[1:]
	}
	var ops []cmpOp
	var computed []computedPred
	if kind != QComponent {
		text, ops = rewriteCmp(text)
	} else {
		var err error
		if text, computed, err = extractComputed(text); err != nil {
			p.sink.errorf(pos, "query.parse", "bad query %q: %v", raw, err)
			return nil
		}
	}
	cq, err := compquery.ParseQuery(text)
	if err != nil {
		reason := err.Error()
		if _, after, ok := strings.Cut(reason, "\": "); ok {
			reason = after // compquery's message repeats the query
		}
		p.sink.errorf(pos, "query.parse", "bad query %q: %s", raw, reason)
		return nil
	}
	if kind != QComponent && (len(cq.Parts) != 1 || cq.Index >= 0) {
		p.sink.errorf(pos, "query.parse", "a %s query is one name with predicates, not a chain or an index: %q", kind, raw)
		return nil
	}
	q.Index = cq.Index
	for _, cp := range computed {
		if cp.part >= len(cq.Parts) {
			p.sink.errorf(pos, "query.parse", "bad query %q: a computed predicate must follow a component", raw)
			return nil
		}
	}
	flat := 0
	for _, part := range cq.Parts {
		qp := QPart{Name: part.Name}
		if q.Wild {
			qp.Name = "*"
		}
		for _, pr := range part.Preds {
			op := pr.Op
			for _, o := range ops {
				if o.idx == flat {
					op = o.op
				}
			}
			flat++
			qp.Preds = append(qp.Preds, QPred{Prop: pr.Prop, Op: op, CI: pr.CI, Val: parseVal(pr.Val)})
		}
		for _, cp := range computed {
			if cp.part == len(q.Parts) {
				qp.Preds = append(qp.Preds, QPred{Prop: cp.prop, Op: cp.op, Val: parseVal(cp.value)})
			}
		}
		q.Parts = append(q.Parts, qp)
	}
	return q
}

// point reads `at: {x: 0.05, y: 0.95}`: a place in an element's box as
// fractions of its width and height, from the top left.
func (p *parser) point(v *yaml.Node, path string) *Point {
	m := p.mapping(v, path, "`at`", "x", "y")
	if m == nil {
		return nil
	}
	var pt Point
	ok := true
	for _, k := range []struct {
		key string
		dst *float64
	}{{"x", &pt.X}, {"y", &pt.Y}} {
		kv, has := m.take(k.key)
		if !has {
			p.sink.errorf(p.pos(v, path), "node.at", "`at:` names both `x` and `y`, fractions of the element's box from its top left (0 to 1)")
			ok = false
			continue
		}
		s, sok := p.str(kv, join(path, k.key), "`"+k.key+"`")
		if !sok {
			ok = false
			continue
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || !(f >= 0 && f <= 1) { // written so NaN is rejected too
			p.sink.errorf(p.pos(kv, join(path, k.key)), "node.at", "`at: {%s: %s}` is not a fraction of the element's box from 0 to 1", k.key, s)
			ok = false
			continue
		}
		*k.dst = f
	}
	m.finish()
	if !ok {
		return nil
	}
	return &pt
}
