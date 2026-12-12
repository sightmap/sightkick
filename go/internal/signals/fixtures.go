package signals

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Fixtures (dok §15): the named datasets a check assumes. A fixture is the
// app's starting state, declared once in .sightkick/fixtures.yaml as lists of
// entities, and named by the checks that assume it. Signals and checks read
// its values as `$fixture.NAME.INDEX.FIELD` rather than writing them out.
//
// A fixture is not a scenario. A scenario is a condition laid over a run (a
// fault, a delay) that a signal may arm and clear at any point; a fixture is
// the data the run starts from, chosen once per check, before anything else.
// They share how they are armed: a query parameter read at load.

const (
	// DefaultFixture is what a check that names none is armed with.
	DefaultFixture = "seed"
	// FixtureParam is the query parameter an app reads to reset itself to a
	// named fixture (`/?fixture=empty`). The app resets before it renders and
	// removes the parameter from the URL, so a later reload doesn't reset it
	// again.
	FixtureParam = "fixture"
)

// Fixture is one named dataset.
type Fixture struct {
	Pos         Pos
	Name        string
	Description string
	// Entities are the kinds of thing it holds, in written order. Each is named
	// by a corpus component or request, and its fields are that name's
	// properties.
	Entities []*FixtureEntity
}

// FixtureEntity is a list of rows of one kind.
type FixtureEntity struct {
	Pos  Pos
	Name string
	Rows []*FixtureRow
}

// FixtureRow is one entity. Values are strings, as everywhere in signals:
// booleans are "true" and "false".
type FixtureRow struct {
	Pos    Pos
	Fields map[string]string
}

func (f *Fixture) entity(name string) *FixtureEntity {
	for _, e := range f.Entities {
		if e.Name == name {
			return e
		}
	}
	return nil
}

// FixtureRef is a `$fixture.NAME.N.FIELD` written in a value or a `where:`
// (`$fixture.seed.1.text`: the text of the second row of `seed`). A fixture
// that holds more than one kind of entity names it: `$fixture.NAME.ENTITY.N.FIELD`.
// N is 0-based, like a query's `#N`. The index is a dotted segment, not
// `[N]`, because `[` and `]` are YAML indicators and would need quoting inside
// the flow mappings (`with: {text: ...}`) signals are written in.
type FixtureRef struct {
	Raw    string
	Name   string
	Entity string
	Index  int
	Field  string
	// Err is set when the text is not of that form.
	Err string
	// Value is what the reference reads, once Load has resolved it.
	Value    string
	Resolved bool
}

var (
	// fixtureRe finds anything that starts like a reference, so a malformed one
	// is reported as such and not as an unbound capture.
	fixtureRe = regexp.MustCompile(`\$fixture(?:\.[A-Za-z0-9_-]+)+`)
	// fixtureForm is the form it must have.
	fixtureForm = regexp.MustCompile(`^\$fixture\.([A-Za-z0-9_-]+)(?:\.([A-Za-z_-][A-Za-z0-9_-]*))?\.([0-9]+)\.([A-Za-z0-9_-]+)$`)
)

func parseFixtureRef(raw string) *FixtureRef {
	ref := &FixtureRef{Raw: raw}
	m := fixtureForm.FindStringSubmatch(raw)
	if m == nil {
		ref.Err = "write it as $fixture.NAME.INDEX.FIELD, for example $fixture.seed.1.text"
		return ref
	}
	ref.Name, ref.Entity, ref.Field = m[1], m[2], m[4]
	ref.Index, _ = strconv.Atoi(m[3])
	return ref
}

// ---------------------------------------------------------------------------
// reading fixtures.yaml

// fixtures reads the `fixtures:` mapping:
//
//	fixtures:
//	  seed:
//	    description: four todos, one done
//	    TodoItem:
//	      - {id: seed-1, text: Buy oat milk, completed: false}
func (p *parser) fixtures(n *yaml.Node, d *Doc) {
	m := p.mapping(n, "fixtures", "`fixtures`")
	if m == nil {
		return
	}
	for _, name := range m.order {
		v, _ := m.take(name)
		p.in = "fixture " + name
		path := join("fixtures", name)
		fm := p.mapping(v, path, "a fixture")
		if fm == nil {
			continue
		}
		fx := &Fixture{Pos: p.pos(m.keys[name], path), Name: name}
		for _, key := range fm.order {
			ev, _ := fm.take(key)
			ep := join(path, key)
			if key == "description" {
				fx.Description, _ = p.str(ev, ep, "`description`")
				continue
			}
			ent := &FixtureEntity{Pos: p.pos(fm.keys[key], ep), Name: key}
			for i, it := range p.seq(ev, ep, "`"+key+"`") {
				rp := fmt.Sprintf("%s[%d]", ep, i)
				rm := p.mapping(it, rp, "a fixture row")
				if rm == nil {
					continue
				}
				row := &FixtureRow{Pos: p.pos(it, rp), Fields: map[string]string{}}
				for _, f := range rm.order {
					fv, _ := rm.take(f)
					if s, ok := p.str(fv, join(rp, f), "`"+f+"`"); ok {
						row.Fields[f] = s
					}
				}
				ent.Rows = append(ent.Rows, row)
			}
			fx.Entities = append(fx.Entities, ent)
		}
		fm.finish()
		d.Fixtures = append(d.Fixtures, fx)
	}
	p.in = ""
	m.finish()
}

// ---------------------------------------------------------------------------
// resolving

func (r *resolver) fixtureNames() []string {
	var out []string
	for n := range r.fixes {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// fixtureDecls checks what each fixture holds against the corpus: an entity
// is a component or a request, and a row's fields are its properties, so the
// vocabulary stays the corpus's.
func (r *resolver) fixtureDecls() {
	for _, fx := range r.d.Fixtures {
		if fx.Name == "" {
			continue
		}
		if prev, dup := r.fixes[fx.Name]; dup {
			r.s.errorf(fx.Pos, "decl.duplicate", "duplicate fixture name %q (first at %s:%d)", fx.Name, prev.Pos.File, prev.Pos.Line)
			continue
		}
		r.fixes[fx.Name] = fx
	}
	if r.x == nil {
		return
	}
	var entityNames []string
	for n := range r.x.comps {
		entityNames = append(entityNames, n)
	}
	for n := range r.x.reqs {
		entityNames = append(entityNames, n)
	}
	sort.Strings(entityNames)
	for _, fx := range r.d.Fixtures {
		for _, ent := range fx.Entities {
			props, ok := r.x.comps[ent.Name]
			if !ok {
				props, ok = r.x.reqs[ent.Name]
			}
			if !ok {
				r.s.unknown(ent.Pos, "fixture.entity", "component or request", ent.Name, entityNames, "as an entity of fixture %q (an entity is named by a corpus component or request)", fx.Name)
				continue
			}
			for _, row := range ent.Rows {
				for _, f := range fixKeys(row.Fields) {
					if !props[f] {
						r.s.unknown(row.Pos, "fixture.field", "property", f, keys(props), "on %q in fixture %q", ent.Name, fx.Name)
					}
				}
			}
		}
	}
}

func fixKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// resolveRef finds the value a reference reads, or says why it reads nothing.
func (r *resolver) resolveRef(ref *FixtureRef, pos Pos) {
	if ref.Resolved {
		return
	}
	if ref.Err != "" {
		r.s.hinted(pos, "fixture.ref", ref.Err, "bad fixture reference `%s`", ref.Raw)
		return
	}
	fx, ok := r.fixes[ref.Name]
	if !ok {
		r.s.unknown(pos, "fixture.unknown", "fixture", ref.Name, r.fixtureNames(), "in `%s` (declare it under `fixtures:`)", ref.Raw)
		return
	}
	var ent *FixtureEntity
	switch {
	case ref.Entity != "":
		if ent = fx.entity(ref.Entity); ent == nil {
			var have []string
			for _, e := range fx.Entities {
				have = append(have, e.Name)
			}
			r.s.unknown(pos, "fixture.entity", "entity", ref.Entity, have, "in `%s`: fixture %q doesn't hold it", ref.Raw, fx.Name)
			return
		}
	case len(fx.Entities) == 1:
		ent = fx.Entities[0]
	default:
		var have []string
		for _, e := range fx.Entities {
			have = append(have, e.Name)
		}
		r.s.hinted(pos, "fixture.entity", "name the entity: $fixture."+ref.Name+".ENTITY.INDEX.FIELD; fixture "+fmt.Sprintf("%q holds: %s", fx.Name, strings.Join(have, ", ")),
			"`%s` leaves out the entity, but fixture %q doesn't hold exactly one kind", ref.Raw, fx.Name)
		return
	}
	if ref.Index >= len(ent.Rows) {
		r.s.hinted(pos, "fixture.index", "indexes count from 0", "`%s`: fixture %q holds %d %s row(s); there is no row %d", ref.Raw, fx.Name, len(ent.Rows), ent.Name, ref.Index)
		return
	}
	row := ent.Rows[ref.Index]
	v, ok := row.Fields[ref.Field]
	if !ok {
		r.s.unknown(pos, "fixture.field", "field", ref.Field, fixKeys(row.Fields), "in `%s`: row %d of fixture %q has no such field", ref.Raw, ref.Index, fx.Name)
		return
	}
	ref.Value, ref.Resolved = v, true
}

// valAt is a value with where it was written.
type valAt struct {
	pos Pos
	v   *Val
}

// eachVal visits every value written on a node (not its children).
func eachVal(n *Node, fn func(pos Pos, v *Val)) {
	query := func(pos Pos, q *Query) {
		if q == nil {
			return
		}
		for _, part := range q.Parts {
			for _, pr := range part.Preds {
				if pr.Val != nil {
					fn(pos, pr.Val)
				}
			}
		}
	}
	state := func(s *State) {
		if s == nil {
			return
		}
		query(s.Pos, s.Query)
		if s.Equals != nil {
			fn(s.Pos, s.Equals)
		}
	}
	query(n.Pos, n.Query)
	query(n.Pos, n.In)
	state(n.State)
	state(n.Gate)
	if n.Value != nil {
		fn(n.Pos, n.Value)
	}
	for _, b := range n.With {
		if b.Val != nil {
			fn(b.Pos, b.Val)
		}
	}
	for _, steps := range [][]ScenStep{n.Scen, n.Arm} {
		scenVals(steps, fn)
	}
}

func scenVals(steps []ScenStep, fn func(pos Pos, v *Val)) {
	for _, st := range steps {
		if st.Arg != nil {
			fn(st.Pos, st.Arg)
		}
		for _, k := range sortedValKeys(st.Args) {
			fn(st.Pos, st.Args[k])
		}
	}
}

func sortedValKeys(m map[string]*Val) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// eachRef visits every fixture reference written under root, in the values
// of its elements and in their `where:`.
func eachRef(root *Node, fn func(pos Pos, ref *FixtureRef, v *Val)) {
	walkNodes(root, func(n *Node, _ bool) {
		eachVal(n, func(pos Pos, v *Val) {
			for _, ref := range v.Fixtures {
				fn(pos, ref, v)
			}
		})
		if n.Where != nil {
			for _, ref := range n.Where.Fixtures {
				fn(n.Where.Pos, ref, nil)
			}
		}
	})
}

// fixtureRefs resolves every reference in the design and writes each value's
// result into the value, so that a plan, a run or a recognition sees the
// literal.
func (r *resolver) fixtureRefs() {
	visit := func(root *Node) {
		eachRef(root, func(pos Pos, ref *FixtureRef, v *Val) {
			r.resolveRef(ref, pos)
			switch {
			case v == nil:
			case v.Structured:
				r.s.errorf(pos, "fixture.structured", "`%s` is inside a list or mapping value, which can't hold a fixture value; write the value out or bind a scalar", ref.Raw)
			case ref.Resolved:
				v.Raw = strings.ReplaceAll(v.Raw, ref.Raw, ref.Value)
			}
		})
	}
	for _, sg := range r.d.Signals {
		visit(sg.Match)
	}
	for _, sc := range r.d.Scenarios {
		for _, e := range sc.Effects {
			visit(e)
		}
	}
	for _, c := range r.d.Checks {
		visit(c.Drive)
		visit(c.Expect)
		scenVals(c.Arm, func(pos Pos, v *Val) {
			for _, ref := range v.Fixtures {
				r.resolveRef(ref, pos)
				if ref.Resolved && !v.Structured {
					v.Raw = strings.ReplaceAll(v.Raw, ref.Raw, ref.Value)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// what a check assumes

// checkFixture is the fixture a check is armed with: the one it names, else
// the default. It is empty when the design declares no fixtures at all.
func (r *resolver) checkFixture(c *Check) string {
	if c.Fixture != "" {
		return c.Fixture
	}
	if len(r.d.Fixtures) == 0 {
		return ""
	}
	return DefaultFixture
}

// CheckFixture is the fixture a check is armed with (see checkFixture).
func (l *Loaded) CheckFixture(c *Check) string { return l.r.checkFixture(c) }

// reachSignals is every signal a pattern names, directly or through other
// signals.
func (r *resolver) reachSignals(roots ...*Node) []*Signal {
	seen := map[string]bool{}
	var out []*Signal
	var visit func(n *Node)
	visit = func(n *Node) {
		walkNodes(n, func(x *Node, _ bool) {
			if x.Kind != KSignal || seen[x.Name] {
				return
			}
			sg := r.sigs[x.Name]
			if sg == nil {
				return
			}
			seen[x.Name] = true
			out = append(out, sg)
			visit(sg.Match)
		})
	}
	for _, n := range roots {
		visit(n)
	}
	return out
}

// refsUnder lists the distinct references written in roots and in every signal
// they reach, as `NAME.INDEX.FIELD` text.
func (r *resolver) refsUnder(roots ...*Node) []*FixtureRef {
	seen := map[string]bool{}
	var out []*FixtureRef
	add := func(_ Pos, ref *FixtureRef, _ *Val) {
		if !seen[ref.Raw] {
			seen[ref.Raw] = true
			out = append(out, ref)
		}
	}
	for _, n := range roots {
		eachRef(n, add)
	}
	for _, sg := range r.reachSignals(roots...) {
		eachRef(sg.Match, add)
	}
	return out
}

// Dependence says how a check relates to its fixture (dok §15). It is what
// separates the checks a real captured session can judge from those it can't.
type Dependence string

const (
	// DepValues: what the check judges (`expect:`, `without:`) reads a
	// fixture's values. On real data there are no such values, so the check
	// can't be judged there.
	DepValues Dependence = "values"
	// DepSetup: the fixture only sets the scene: the drive acts on a named row,
	// or the check is armed with a fixture other than the default so the app
	// starts in a situation (an empty list). What the check judges relates the
	// run's own values to each other, so a real session in which the drive's
	// pattern is recognized can be judged.
	DepSetup Dependence = "setup"
	// DepRelational: no fixture value is read anywhere and the default fixture
	// is enough.
	DepRelational Dependence = "relational"
)

// FixtureUse is what a check assumes about its fixture.
type FixtureUse struct {
	Fixture string     `json:"fixture,omitempty"`
	Depends Dependence `json:"depends,omitempty"`
	// Reads are the fixture values the check reads, as `NAME.INDEX.FIELD`:
	// Judged are those its judgement reads, Driven those its drive does.
	Judged []string `json:"judged,omitempty"`
	Driven []string `json:"driven,omitempty"`
}

func refTexts(refs []*FixtureRef) []string {
	var out []string
	for _, ref := range refs {
		out = append(out, strings.TrimPrefix(ref.Raw, "$fixture."))
	}
	sort.Strings(out)
	return out
}

func (r *resolver) fixtureUse(c *Check) FixtureUse {
	u := FixtureUse{Fixture: r.checkFixture(c)}
	if u.Fixture == "" {
		return u
	}
	judgedRoots := []*Node{c.Expect}
	for _, w := range c.Without {
		judgedRoots = append(judgedRoots, &Node{Kind: KSignal, Name: w.Name})
	}
	judged := r.refsUnder(judgedRoots...)
	driven := r.refsUnder(c.Drive)
	scenVals(c.Arm, func(_ Pos, v *Val) { driven = append(driven, v.Fixtures...) })
	u.Judged, u.Driven = refTexts(judged), refTexts(driven)
	switch {
	case len(judged) > 0:
		u.Depends = DepValues
	case len(driven) > 0 || u.Fixture != DefaultFixture:
		u.Depends = DepSetup
	default:
		u.Depends = DepRelational
	}
	return u
}

// FixtureUse says which fixture a check is armed with and how it depends on
// it.
func (l *Loaded) FixtureUse(c *Check) FixtureUse { return l.r.fixtureUse(c) }

// checkFixtures validates the fixture a check names and that everything it
// reads comes from that fixture: a check armed with `empty` that reads
// `$fixture.seed.0.text` would be driving a row that isn't there.
func (r *resolver) checkFixtures(c *Check) {
	switch {
	case c.Fixture != "":
		if _, ok := r.fixes[c.Fixture]; !ok {
			r.s.unknown(c.FixturePos, "fixture.unknown", "fixture", c.Fixture, r.fixtureNames(), "in the check's `fixture:` (declare it under `fixtures:`)")
			return
		}
	case len(r.d.Fixtures) > 0:
		if _, ok := r.fixes[DefaultFixture]; !ok {
			r.s.hinted(c.Pos, "fixture.default", "name the fixture the check assumes with `fixture:`", "the design declares fixtures but none named %q, which a check that names none is armed with", DefaultFixture)
			return
		}
	default:
		return
	}
	armed := r.checkFixture(c)
	var roots []*Node
	for _, n := range []*Node{c.Drive, c.Expect} {
		if n != nil {
			roots = append(roots, n)
		}
	}
	for _, w := range c.Without {
		roots = append(roots, &Node{Kind: KSignal, Name: w.Name})
	}
	for _, ref := range r.refsUnder(roots...) {
		_, known := r.fixes[ref.Name]
		if ref.Err == "" && known && ref.Name != armed {
			r.s.hinted(c.Pos, "fixture.mismatch", fmt.Sprintf("arm the check with `fixture: %s`, or read %q's values", ref.Name, armed),
				"check is armed with fixture %q but reads `%s` from fixture %q", armed, ref.Raw, ref.Name)
		}
	}
}

// ---------------------------------------------------------------------------
// arming

// FixtureQuery is the query a harness loads to reset the app to a fixture.
func FixtureQuery(name string) string {
	return "?" + FixtureParam + "=" + url.QueryEscape(name)
}

// armedWith lists the checks armed with each fixture, by name.
func (r *resolver) armedWith() map[string][]string {
	out := map[string][]string{}
	for _, c := range r.d.Checks {
		if f := r.checkFixture(c); f != "" {
			out[f] = append(out[f], c.Name)
		}
	}
	return out
}

func fixtureReports(l *Loaded) []FixtureReport {
	var out []FixtureReport
	armed := l.r.armedWith()
	reads := map[string]map[string]bool{}
	for _, c := range l.Doc.Checks {
		u := l.r.fixtureUse(c)
		if len(u.Judged)+len(u.Driven) > 0 {
			if reads[u.Fixture] == nil {
				reads[u.Fixture] = map[string]bool{}
			}
			reads[u.Fixture][c.Name] = true
		}
	}
	for _, fx := range l.Doc.Fixtures {
		fr := FixtureReport{Name: fx.Name, Holds: map[string]int{}, Checks: armed[fx.Name], File: fx.Pos.File, Line: fx.Pos.Line}
		for _, e := range fx.Entities {
			fr.Holds[e.Name] = len(e.Rows)
		}
		for c := range reads[fx.Name] {
			fr.ReadBy = append(fr.ReadBy, c)
		}
		sort.Strings(fr.ReadBy)
		out = append(out, fr)
	}
	return out
}

// unused is the coverage finding for a fixture no check is armed with.
func (c *coverage) unused() []Finding {
	armed := c.r.armedWith()
	var out []Finding
	for _, fx := range c.d.Fixtures {
		if len(armed[fx.Name]) == 0 {
			out = append(out, Finding{Kind: CovUnused, Subject: fx.Name, Pos: fx.Pos,
				Detail: "no check is armed with this fixture, so nothing depends on its data; remove it or add a check that does"})
		}
	}
	return out
}
