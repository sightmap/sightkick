package signals

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// The style layer (dok §16): look as data, keyed by corpus names. A style file (`.sightkick/style.yaml`, or
// wherever the layer's `style-file:` key points)
// declares tokens once, the viewports the app is judged at, and constraints on
// components' computed style that refer to the tokens. Each constraint group
// becomes a check that reads the page through `sightmap browser expect --prop
// style:...`, so it runs and reports like any other check. Composition (where
// things sit) is not here: this is what a builder can be told as a rule, not a
// layout.

// Token is a named value, defined once.
type Token struct {
	Pos   Pos
	Name  string // group.name
	Value string
}

// Viewport is a size the app is judged at, and constraints that hold only there.
type Viewport struct {
	Pos           Pos
	Name          string
	Width, Height int
	Entries       []*StyleEntry
}

// StyleProp is one constraint on one CSS property: `border-radius: $radius.lg`.
type StyleProp struct {
	Pos  Pos
	Name string // a CSS property, or a box field (width, left, ...)
	Raw  string // the value as written: a token, a literal, a range, an operator
}

// StyleEntry is the constraints on whatever a corpus query matches.
type StyleEntry struct {
	Pos   Pos
	Query *Query
	Props []*StyleProp
	// Fixture is the dataset the constraints are judged on: a status line that
	// only exists on an empty list is judged on `empty`. Empty means the default.
	Fixture string
}

// StyleRule is a rule over several components: a hairline between each
// adjacent pair of sections.
type StyleRule struct {
	Pos     Pos
	Name    string
	Between []*Query
	Color   string
	Width   string
}

// StyleDoc is everything read from the style layer.
type StyleDoc struct {
	Tokens      map[string]*Token
	TokenOrder  []string
	Viewports   []*Viewport
	Entries     []*StyleEntry // at every viewport
	Rules       []*StyleRule
	FixtureName string
}

// StyleWait bounds how long a constraint is waited for: computed style is
// settled once the page has rendered, so a constraint that doesn't hold fails
// inside a check's time.
const StyleWait = 3 * time.Second

// Size is a viewport's pixels.
type Size struct{ W, H int }

// ---------------------------------------------------------------------------
// parsing

func (d *Doc) style() *StyleDoc {
	if d.Style == nil {
		d.Style = &StyleDoc{Tokens: map[string]*Token{}}
	}
	return d.Style
}

func (p *parser) tokens(n *yaml.Node, d *Doc) {
	sd := d.style()
	p.in = "tokens"
	m := p.mapping(n, "tokens", "`tokens`")
	if m == nil {
		return
	}
	for _, g := range m.order {
		gv, _ := m.take(g)
		gp := join("tokens", g)
		gm := p.mapping(gv, gp, "token group "+g)
		if gm == nil {
			continue
		}
		for _, name := range gm.order {
			v, _ := gm.take(name)
			s, ok := p.str(v, join(gp, name), "a token value (quote a colour: \"#e2e8f0\")")
			if !ok {
				continue
			}
			key := g + "." + name
			sd.Tokens[key] = &Token{Pos: p.pos(gm.keys[name], join(gp, name)), Name: key, Value: s}
			sd.TokenOrder = append(sd.TokenOrder, key)
		}
		gm.finish()
	}
	m.finish()
	p.in = ""
}

func (p *parser) viewports(n *yaml.Node, d *Doc) {
	sd := d.style()
	p.in = "viewports"
	m := p.mapping(n, "viewports", "`viewports`")
	if m == nil {
		return
	}
	for _, name := range m.order {
		v, _ := m.take(name)
		path := join("viewports", name)
		vm := p.mapping(v, path, "a viewport", "description", "width", "height", "style")
		if vm == nil {
			continue
		}
		vp := &Viewport{Pos: p.pos(m.keys[name], path), Name: name}
		vm.take("description")
		dim := func(key string, dst *int) {
			dv, ok := vm.take(key)
			if !ok {
				p.sink.errorf(vp.Pos, "style.viewport", "viewport %q has no `%s`", name, key)
				return
			}
			s, ok := p.str(dv, join(path, key), "`"+key+"`")
			if !ok {
				return
			}
			n, err := strconv.Atoi(s)
			if err != nil || n <= 0 {
				p.sink.errorf(p.pos(dv, join(path, key)), "style.viewport", "viewport %q: `%s` must be a positive number of pixels, not %q", name, key, s)
				return
			}
			*dst = n
		}
		dim("width", &vp.Width)
		dim("height", &vp.Height)
		if sv, ok := vm.take("style"); ok {
			vp.Entries = p.styleEntries(sv, join(path, "style"))
		}
		vm.finish()
		sd.Viewports = append(sd.Viewports, vp)
	}
	m.finish()
	p.in = ""
}

// styleEntries reads `QUERY: {property: value, ...}`.
func (p *parser) styleEntries(n *yaml.Node, path string) []*StyleEntry {
	m := p.mapping(n, path, "`style`")
	if m == nil {
		return nil
	}
	var out []*StyleEntry
	for _, qs := range m.order {
		v, _ := m.take(qs)
		ep := join(path, qs)
		pos := p.pos(m.keys[qs], ep)
		q := p.query(qs, QComponent, pos)
		pm := p.mapping(v, ep, "the constraints on "+qs)
		if pm == nil || q == nil {
			continue
		}
		e := &StyleEntry{Pos: pos, Query: q}
		for _, prop := range pm.order {
			pv, _ := pm.take(prop)
			if prop == "fixture" {
				e.Fixture, _ = p.str(pv, join(ep, prop), "`fixture`")
				continue
			}
			s, ok := p.str(pv, join(ep, prop), "a constraint value")
			if !ok {
				continue
			}
			e.Props = append(e.Props, &StyleProp{Pos: p.pos(pm.keys[prop], join(ep, prop)), Name: prop, Raw: strings.TrimSpace(s)})
		}
		pm.finish()
		out = append(out, e)
	}
	m.finish()
	return out
}

func (p *parser) styleTop(n *yaml.Node, d *Doc) {
	sd := d.style()
	p.in = "style"
	sd.Entries = append(sd.Entries, p.styleEntries(n, "style")...)
	p.in = ""
}

func (p *parser) rules(n *yaml.Node, d *Doc) {
	sd := d.style()
	p.in = "rules"
	m := p.mapping(n, "rules", "`rules`")
	if m == nil {
		return
	}
	for _, name := range m.order {
		v, _ := m.take(name)
		path := join("rules", name)
		rm := p.mapping(v, path, "a rule", "description", "between", "color", "width")
		if rm == nil {
			continue
		}
		r := &StyleRule{Pos: p.pos(m.keys[name], path), Name: name}
		rm.take("description")
		if bv, ok := rm.take("between"); ok {
			bp := join(path, "between")
			for i, it := range p.seq(bv, bp, "`between`") {
				ip := fmt.Sprintf("%s[%d]", bp, i)
				if s, ok := p.str(it, ip, "a section"); ok {
					if q := p.query(s, QComponent, p.pos(it, ip)); q != nil {
						r.Between = append(r.Between, q)
					}
				}
			}
		} else {
			p.sink.errorf(r.Pos, "style.rule", "rule %q has no `between:` list of sections", name)
		}
		for _, k := range []struct {
			key string
			dst *string
		}{{"color", &r.Color}, {"width", &r.Width}} {
			if kv, ok := rm.take(k.key); ok {
				*k.dst, _ = p.str(kv, join(path, k.key), "`"+k.key+"`")
			} else {
				p.sink.errorf(r.Pos, "style.rule", "rule %q has no `%s:`", name, k.key)
			}
		}
		rm.finish()
		sd.Rules = append(sd.Rules, r)
	}
	m.finish()
	p.in = ""
}

// ---------------------------------------------------------------------------
// values

var tokenRefRe = regexp.MustCompile(`\$([A-Za-z][A-Za-z0-9_-]*)\.([A-Za-z][A-Za-z0-9_-]*)`)

// resolveValue replaces `$group.name` with the token's value, and `$viewport.width`
// or `.height` with the viewport's. A reference that doesn't resolve is passed
// to bad.
func (sd *StyleDoc) resolveValue(raw string, vp *Viewport, bad func(ref string)) string {
	return tokenRefRe.ReplaceAllStringFunc(raw, func(m string) string {
		ref := m[1:]
		if strings.HasPrefix(ref, "viewport.") {
			switch ref {
			case "viewport.width":
				return strconv.Itoa(vp.Width)
			case "viewport.height":
				return strconv.Itoa(vp.Height)
			}
			bad(ref)
			return m
		}
		if t, ok := sd.Tokens[ref]; ok {
			return t.Value
		}
		bad(ref)
		return m
	})
}

func (sd *StyleDoc) tokenNames() []string {
	out := append([]string(nil), sd.TokenOrder...)
	return append(out, "viewport.width", "viewport.height")
}

// boxFields are properties of the element's box that `expect --prop` reads
// without a style: prefix.
var boxFields = map[string]bool{"width": true, "height": true, "left": true, "right": true, "top": true, "bottom": true}

var cssNameRe = regexp.MustCompile(`^(--)?[a-z][a-z0-9-]*$`)

func numeric(s string) (string, bool) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "px"))
	if _, err := strconv.ParseFloat(s, 64); err != nil {
		return "", false
	}
	return s, true
}

// styleConds turns one constraint into `browser expect --prop` conditions.
// Forms: a value (equal, as the page computes it: colours and lengths compare by
// meaning), `!=V` (differs), `>=N`, `<=N`, `>N`, `<N` (a bound, px stripped),
// `A..B` (between, inclusive) and `V~T` (V within T).
func styleConds(name, raw string) ([]string, error) {
	prop := name
	if !boxFields[name] {
		prop = "style:" + name
	}
	num := func(what, s string) (string, error) {
		n, ok := numeric(s)
		if !ok {
			return "", fmt.Errorf("%s: %q is not a number (a bound or a range takes numbers, in px)", what, s)
		}
		return n, nil
	}
	switch {
	case strings.Contains(raw, ".."):
		lo, hi, _ := strings.Cut(raw, "..")
		a, err := num("a range", lo)
		if err != nil {
			return nil, err
		}
		b, err := num("a range", hi)
		if err != nil {
			return nil, err
		}
		return []string{prop + ">=" + a, prop + "<=" + b}, nil
	}
	for _, op := range []string{">=", "<=", "!=", ">", "<"} {
		if rest, ok := strings.CutPrefix(raw, op); ok {
			rest = strings.TrimSpace(rest)
			if op == "!=" {
				if rest == "" {
					return nil, fmt.Errorf("`!=` needs a value")
				}
				return []string{prop + "!=" + rest}, nil
			}
			n, err := num("`"+op+"`", rest)
			if err != nil {
				return nil, err
			}
			return []string{prop + op + n}, nil
		}
	}
	if v, t, ok := strings.Cut(raw, "~"); ok {
		a, err := num("`~`", v)
		if err != nil {
			return nil, err
		}
		b, err := num("`~`", t)
		if err != nil {
			return nil, err
		}
		return []string{prop + "=" + a + "~" + b}, nil
	}
	if raw == "" {
		return nil, fmt.Errorf("an empty value")
	}
	return []string{prop + "=" + raw}, nil
}

// ---------------------------------------------------------------------------
// resolving

// viewportOf finds a declared viewport.
func (sd *StyleDoc) viewportOf(name string) *Viewport {
	if sd == nil {
		return nil
	}
	for _, v := range sd.Viewports {
		if v.Name == name {
			return v
		}
	}
	return nil
}

func (sd *StyleDoc) viewportNames() []string {
	var out []string
	for _, v := range sd.Viewports {
		out = append(out, v.Name)
	}
	sort.Strings(out)
	return out
}

// style checks the style layer against the corpus and the environments.
func (r *resolver) style() {
	sd := r.d.Style
	for _, e := range r.d.Environments {
		if e.Viewport == "" {
			continue
		}
		if sd.viewportOf(e.Viewport) == nil {
			var have []string
			if sd != nil {
				have = sd.viewportNames()
			}
			r.s.unknown(e.Pos, "resolve.viewport", "viewport", e.Viewport, have, "in environment %s (declare it under `viewports:` in style.yaml)", e.Name)
		}
	}
	if sd == nil {
		return
	}
	if len(sd.Viewports) == 0 && (len(sd.Entries) > 0 || len(sd.Rules) > 0) {
		r.s.errorf(Pos{File: "style.yaml"}, "style.viewport", "the style layer declares constraints but no `viewports:` to judge them at")
		return
	}
	for _, vp := range sd.Viewports {
		if r.envForViewport(vp.Name) == nil {
			r.s.hinted(vp.Pos, "style.environment", "give an environment `viewport: "+vp.Name+"`", "no environment runs viewport %q, so its style checks have nowhere to run", vp.Name)
		}
	}
	checkQuery := func(q *Query) {
		r.query(q)
	}
	checkValue := func(pos Pos, raw string, vps []*Viewport) {
		for _, vp := range vps {
			seen := map[string]bool{}
			v := sd.resolveValue(raw, vp, func(ref string) {
				if seen[ref] {
					return
				}
				seen[ref] = true
				r.s.unknown(pos, "style.token", "token", ref, sd.tokenNames(), "in %q", raw)
			})
			_ = v
		}
	}
	entries := func(es []*StyleEntry, vps []*Viewport) {
		for _, e := range es {
			checkQuery(e.Query)
			if e.Fixture != "" {
				if _, ok := r.fixes[e.Fixture]; !ok {
					r.s.unknown(e.Pos, "fixture.unknown", "fixture", e.Fixture, r.fixtureNames(), "in the style of %s (declare it under `fixtures:`)", e.Query.Raw)
				}
			}
			for _, pr := range e.Props {
				if !boxFields[pr.Name] && !cssNameRe.MatchString(pr.Name) {
					r.s.errorf(pr.Pos, "style.property", "%q is not a CSS property name (kebab-case, like border-radius)", pr.Name)
					continue
				}
				checkValue(pr.Pos, pr.Raw, vps)
				if len(vps) == 0 {
					continue
				}
				if _, err := styleConds(pr.Name, sd.resolveValue(pr.Raw, vps[0], func(string) {})); err != nil {
					r.s.errorf(pr.Pos, "style.value", "%s of %s: %v", pr.Name, e.Query.Raw, err)
				}
			}
		}
	}
	entries(sd.Entries, sd.Viewports)
	for _, vp := range sd.Viewports {
		entries(vp.Entries, []*Viewport{vp})
	}
	for _, rule := range sd.Rules {
		if len(rule.Between) < 2 && len(rule.Between) > 0 {
			r.s.errorf(rule.Pos, "style.rule", "rule %q: `between:` names the sections in order and needs at least two", rule.Name)
		}
		for _, q := range rule.Between {
			checkQuery(q)
		}
		checkValue(rule.Pos, rule.Color, sd.Viewports)
		checkValue(rule.Pos, rule.Width, sd.Viewports)
	}
}

// envForViewport is the first environment that runs the viewport.
func (r *resolver) envForViewport(name string) *Environment {
	for _, e := range r.d.Environments {
		if e.Viewport == name {
			return e
		}
	}
	return nil
}

// EnvViewport is the size an environment runs at, nil when it names none.
func (l *Loaded) EnvViewport(env string) *Size {
	e := l.r.envs[env]
	if e == nil || e.Viewport == "" {
		return nil
	}
	if vp := l.Doc.Style.viewportOf(e.Viewport); vp != nil && vp.Width > 0 && vp.Height > 0 {
		return &Size{vp.Width, vp.Height}
	}
	return nil
}

// ---------------------------------------------------------------------------
// checks

// StyleCheck is one group of constraints judged at one viewport: the style of
// one query, or one rule. It reports as a check.
type StyleCheck struct {
	Name     string
	Env      string
	Viewport string
	Size     Size
	Fixture  string
	// Query and Conds: `expect QUERY --prop COND...`.
	Query string
	Conds []string
	// Rule is set for a hairline rule.
	Rule *StyleRule
	// color and width of a rule, with tokens resolved.
	Color, Width string
}

// StyleChecks compiles the style layer: for each viewport, one check per query
// (the constraints at every viewport, with the viewport's own on top; where both
// set a property, the viewport's wins) and one per rule.
func (l *Loaded) StyleChecks() []*StyleCheck {
	sd := l.Doc.Style
	if sd == nil || HasErrors(l.Diagnostics()) {
		return nil
	}
	var out []*StyleCheck
	for _, vp := range sd.Viewports {
		env := l.r.envForViewport(vp.Name)
		if env == nil {
			continue
		}
		bad := func(string) {}
		type group struct {
			q       string
			fixture string
			props   []string
			vals    map[string]string
		}
		var order []string
		groups := map[string]*group{}
		add := func(es []*StyleEntry) {
			for _, e := range es {
				key := e.Query.Raw + "\x00" + e.Fixture
				g := groups[key]
				if g == nil {
					g = &group{q: e.Query.Raw, fixture: e.Fixture, vals: map[string]string{}}
					groups[key] = g
					order = append(order, key)
				}
				for _, pr := range e.Props {
					if _, seen := g.vals[pr.Name]; !seen {
						g.props = append(g.props, pr.Name)
					}
					g.vals[pr.Name] = sd.resolveValue(pr.Raw, vp, bad)
				}
			}
		}
		add(sd.Entries)
		add(vp.Entries)
		for _, key := range order {
			g := groups[key]
			var conds []string
			for _, name := range g.props {
				cs, _ := styleConds(name, g.vals[name])
				conds = append(conds, cs...)
			}
			name := "style/" + g.q
			if g.fixture != "" {
				name += " on " + g.fixture
			}
			out = append(out, &StyleCheck{Name: name + "@" + vp.Name, Env: env.Name, Viewport: vp.Name,
				Size: Size{vp.Width, vp.Height}, Fixture: g.fixture, Query: g.q, Conds: conds})
		}
		for _, rule := range sd.Rules {
			out = append(out, &StyleCheck{Name: "style/" + rule.Name + "@" + vp.Name, Env: env.Name, Viewport: vp.Name,
				Size: Size{vp.Width, vp.Height}, Rule: rule,
				Color: sd.resolveValue(rule.Color, vp, bad), Width: sd.resolveValue(rule.Width, vp, bad)})
		}
	}
	return out
}

// StyleNamed finds a style check by name.
func (l *Loaded) StyleNamed(name string) *StyleCheck {
	for _, c := range l.StyleChecks() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Constraints counts what a check judges, for the lint table.
func (c *StyleCheck) Constraints() int {
	if c.Rule != nil {
		return len(c.Rule.Between) - 1
	}
	return len(c.Conds)
}

// Describe is the check's one-line summary in lint's table.
func (c *StyleCheck) Describe() string {
	if c.Rule != nil {
		return fmt.Sprintf("%d hairline(s) between %s", c.Constraints(), strings.Join(queryNames(c.Rule.Between), ", "))
	}
	return strings.Join(c.Conds, " ")
}

func queryNames(qs []*Query) []string {
	var out []string
	for _, q := range qs {
		out = append(out, q.Raw)
	}
	return out
}

// ---------------------------------------------------------------------------
// running

// RunStyle resizes to the check's viewport, resets the app to the check's
// fixture, and asks the page whether the constraints hold.
func (c *Checker) RunStyle(sc *StyleCheck) *CheckResult {
	r := c.R
	r.defaults()
	started := r.Now()
	res := &CheckResult{Name: sc.Name}
	finish := func(problems ...Problem) *CheckResult {
		res.Problems = append(res.Problems, problems...)
		res.Ms = r.Now().Sub(started).Milliseconds()
		res.Status = checkStatus(res.Problems, "")
		return res
	}
	r.Viewport = &sc.Size
	if err := r.Reset(sc.Fixture); err != nil {
		return finish(Problem{Phase: "setup", Element: sc.Name, Want: "reset the app: " + err.Error()})
	}
	if sc.Rule != nil {
		return finish(c.judgeRule(sc)...)
	}
	return finish(c.judgeQuery(sc.Query, sc.Conds, StyleWait)...)
}

// judgeQuery asks `expect QUERY --prop COND...`; what didn't hold comes back as
// problems, one per condition, from the CLI's own want/saw lines.
func (c *Checker) judgeQuery(q string, conds []string, wait time.Duration) []Problem {
	res, err := c.R.B.Expect(q, ExpectOpts{Props: conds, Timeout: wait})
	if err != nil {
		return []Problem{{Phase: "setup", Element: q, Want: err.Error()}}
	}
	if res.OK {
		return nil
	}
	var ps []Problem
	for _, line := range strings.Split(res.Msg, "\n") {
		line = strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(line, "want ")
		if !ok {
			continue
		}
		want, saw, _ := strings.Cut(rest, "; saw ")
		want = strings.TrimSpace(strings.TrimPrefix(want, q))
		ps = append(ps, Problem{Phase: "style", Element: q, Want: want, Saw: saw})
	}
	if len(ps) == 0 {
		ps = append(ps, Problem{Phase: "style", Element: q, Want: strings.Join(conds, " "), Saw: res.Msg})
	}
	return ps
}

// judgeRule checks a hairline between each adjacent pair of sections: the divider
// is a border of the width and colour on the bottom of the first or the top of
// the second (which of the two a build uses is composition, not the rule).
func (c *Checker) judgeRule(sc *StyleCheck) []Problem {
	rule := sc.Rule
	var ps []Problem
	for i := 0; i+1 < len(rule.Between); i++ {
		a, b := rule.Between[i].Raw, rule.Between[i+1].Raw
		below := []string{"style:border-bottom-width=" + sc.Width, "style:border-bottom-style=solid", "style:border-bottom-color=" + sc.Color}
		above := []string{"style:border-top-width=" + sc.Width, "style:border-top-style=solid", "style:border-top-color=" + sc.Color}
		pa := c.judgeQuery(a, below, StyleWait)
		if len(pa) == 0 {
			continue
		}
		pb := c.judgeQuery(b, above, StyleWait)
		if len(pb) == 0 {
			continue
		}
		saw := func(label string, ps []Problem) string {
			var s []string
			for _, p := range ps {
				s = append(s, p.Saw)
			}
			return label + ": " + strings.Join(s, ", ")
		}
		ps = append(ps, Problem{Phase: "style", Element: a + " | " + b,
			Want: fmt.Sprintf("a %s %s line between them (the bottom border of %s, or the top border of %s)", sc.Width, sc.Color, a, b),
			Saw:  saw(a+" bottom", pa) + "; " + saw(b+" top", pb)})
	}
	return ps
}
