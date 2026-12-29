package signals

import (
	"fmt"
	"sort"
	"strings"
	"time"

	sm "github.com/sightmap/sightmap/go/sightmap"

	"sightkick/internal/gen"
)

// This file compiles the design's tools: into IR tools the runtime runs in the
// page. A tool's signal is inverted for the first environment that offers it,
// with every parameter left symbolic, and the procedure is flattened into IR
// steps over named variables (gen.Procedure). Corpus names become locators and
// extractors here, so the runtime never sees a sightmap construct.
//
// What the in-page runtime can't run yet is refused with a diagnostic naming
// the element: `where:`, `without:`, `rep:`, a `one:` and the navigations.

// CompileTools compiles every tool in the design. It needs the corpus; with
// errors in the signals it compiles nothing.
func CompileTools(l *Loaded) ([]gen.Tool, []Diagnostic) {
	s := &sink{}
	if len(l.Doc.Tools) == 0 {
		return nil, nil
	}
	if l.Corpus == nil || HasErrors(l.Diagnostics()) {
		s.errorf(l.Doc.Tools[0].Pos, "tool.compile", "the signals have errors (run `sightkick signals lint`): no tools compiled")
		return nil, s.list
	}
	var out []gen.Tool
	for _, t := range l.Doc.Tools {
		if tool, ok := compileTool(l, t, s); ok {
			out = append(out, tool)
		}
	}
	sortDiagnostics(s.list)
	return out, s.list
}

// placeholder is what a symbolic parameter is planned with: the planner needs
// a value, and none of the shapes it takes depends on which.
func placeholder(name string) string { return "\x00" + name }

type toolCompiler struct {
	l      *Loaded
	t      *Tool
	s      *sink
	res    *gen.Resolver
	frames map[*Frame]int
	spans  int
	failed bool
	// lastDef is the target component of the query compiled last.
	lastDef sm.ComponentDef
}

func compileTool(l *Loaded, t *Tool, s *sink) (gen.Tool, bool) {
	r := l.r
	envs := r.toolEnvs(t)
	if len(envs) == 0 {
		s.errorf(t.Pos, "tool.compile", "tool %s: no environment offers it, so there is nothing to compile it for", t.Name)
		return gen.Tool{}, false
	}
	in := r.infos[t.Signal]
	sg := r.sigs[t.Signal]
	if in == nil || sg == nil {
		return gen.Tool{}, false
	}
	params := map[string]any{}
	for _, c := range in.caps {
		if c.Derived {
			continue
		}
		switch {
		case c.Kind == CParam:
			params[c.Name] = placeholder(c.Name)
		case c.Kind == CList && c.Of == CParam, c.Kind == CBranch:
			s.errorf(t.SignalPos, "tool.compile-unsupported", "tool %s: signal %s takes `%s`, a %s, which in-page tools don't take yet", t.Name, t.Signal, c.Name, describeKind(c))
			return gen.Tool{}, false
		}
	}
	// A tool that only reads the page is planned as states to read.
	plan, err := Invert(l, t.Signal, Options{Env: envs[0].Name, Params: params, Verify: r.readsOnly(t.Signal)})
	if err != nil {
		s.errorf(t.SignalPos, "tool.compile", "tool %s: %v", t.Name, err)
		return gen.Tool{}, false
	}

	tc := &toolCompiler{l: l, t: t, s: s, frames: map[*Frame]int{plan.Frame: 0}}
	view := ""
	if t.Offered != "" {
		view = r.atView(r.Holds(t.Offered))
	} else {
		view = leadingAt(plan.Root)
	}
	tc.res = gen.NewResolver(l.Corpus, view)
	steps := tc.steps(plan.Root)
	var requires *gen.Requires
	if t.Requires != "" {
		requires = &gen.Requires{Name: t.Requires, Steps: tc.holds(t.Requires)}
	}
	already := tc.already(plan.Root, plan.Frame)
	for _, d := range tc.res.Diagnostics() {
		if d.Severity == "error" {
			tc.failed = true
			s.errorf(t.Pos, d.Code, "tool %s: %s", t.Name, d.Message)
		} else {
			s.warnf(t.Pos, d.Code, "tool %s: %s", t.Name, d.Message)
		}
	}
	if tc.failed {
		return gen.Tool{}, false
	}

	out := gen.Tool{
		Name:        t.Name,
		Description: strings.TrimSpace(t.Description),
		Mode:        "live",
		InputSchema: gen.InputSchema{Type: "object", Properties: map[string]gen.SchemaProp{}},
		Steps:       []gen.Step{},
		Procedure:   &gen.Procedure{Signal: t.Signal, Params: []gen.ProcVar{}, Returns: []gen.ProcVar{}, Steps: steps, Requires: requires, Already: already},
	}
	if view != "" {
		if route, ok := tc.res.ViewRoute(view); ok {
			out.Offered = &gen.EnsureView{View: view, Route: route}
		}
	}
	for _, p := range r.toolReports() {
		if p.Name != t.Name {
			continue
		}
		for _, tp := range p.Params {
			v := gen.ProcVar{Name: tp.Name, Var: varName(0, tp.Capture), Role: tp.Role, Required: tp.Required}
			out.Procedure.Params = append(out.Procedure.Params, v)
			out.InputSchema.Properties[tp.Name] = gen.SchemaProp{Type: "string", Description: tp.Description}
			if tp.Required {
				out.InputSchema.Required = append(out.InputSchema.Required, tp.Name)
			}
		}
		break
	}
	out.Procedure.Returns = tc.returns(sg, in, out.Procedure.Params)
	return out, true
}

// holds compiles a precondition's states (what it extends first) into steps,
// in a frame of their own: what they capture is theirs.
func (tc *toolCompiler) holds(name string) []gen.PStep {
	f := tc.frame(&Frame{Sig: name})
	var out []gen.PStep
	for _, n := range tc.l.r.Holds(name) {
		s := &Step{Op: OpState, Path: "requires: " + name, Node: n}
		ps := tc.state(n, n.State, f, s)
		ps.Where = tc.expr(n.Where, f, nil, s)
		out = append(out, ps)
	}
	return out
}

// already is the tool's end state over its arguments, when it has one: every
// state the signal waits for after its last act, at its own level, when at
// least one of them reads an argument and none reads what the run binds. When
// they all hold before the call there is nothing to do (a negated one: the
// thing is already gone). States that read no argument (a mode, a closed
// picker) are judged too, but alone they say nothing about this call's effect;
// an end state that reads what the app decides (a new comment's id) can't be
// judged beforehand. A signal that yields results makes something new each
// time (an issue, a project), so what it ends with can hold already without
// the call having been made.
func (tc *toolCompiler) already(root []*Step, top *Frame) []gen.PStep {
	for _, y := range top.info.yields {
		if y.Kind == CResult || y.Kind == CList && y.Of == CResult {
			return nil
		}
	}
	args := map[string]bool{}
	for _, c := range top.info.caps {
		if c.Kind == CParam && !c.Derived {
			args[c.Name] = true
		}
	}
	for _, tp := range tc.t.Params {
		if tp.Required != nil && *tp.Required {
			args[tp.Capture] = true
		}
	}
	last := -1
	for i, s := range root {
		if s.Op == OpAct || firstAct([]*Step{s}) != nil || s.Op == OpEnter && firstAct(s.Children) != nil {
			last = i
		}
	}
	if last < 0 {
		return nil
	}
	f := tc.frame(top)
	var out []gen.PStep
	seen := map[string]bool{}
	readsArg := false
	for _, s := range root[last+1:] {
		if s.Op != OpState {
			continue
		}
		st := s.Node.State
		if st == nil || st.Form == SList || st.Form == SStorage || st.Form == SHistory || s.Node.Where != nil {
			return nil
		}
		caps := append(capturesOfNode(s.Node), interpCaptures(s.Node)...)
		for _, c := range caps {
			if !args[c] {
				return nil // it reads what the run binds: no telling beforehand
			}
		}
		if len(caps) > 0 {
			readsArg = true
		}
		key := fmt.Sprintf("%t %s", st.Negate, s.Node.Describe())
		if seen[key] {
			continue
		}
		seen[key] = true
		ps := tc.state(s.Node, st, f, s)
		ps.WithinMs, ps.HoldMs, ps.AfterMs = 0, 0, 0
		out = append(out, ps)
	}
	if !readsArg {
		return nil
	}
	return out
}

func describeKind(c *Capture) string {
	if c.Kind == CList {
		return "list of " + string(c.Of) + "s"
	}
	return string(c.Kind)
}

// returns is every value the result reports: the arguments (under the names
// the caller used), the reads the page chose, and the results the signal
// yields.
func (tc *toolCompiler) returns(sg *Signal, in *info, params []gen.ProcVar) []gen.ProcVar {
	out := append([]gen.ProcVar{}, params...)
	have := map[string]bool{}
	for _, p := range params {
		have[p.Var] = true
	}
	for _, c := range in.caps {
		if (c.Kind == CRead || c.Kind == CList && c.Of == CRead) && !c.Derived && !have[varName(0, c.Name)] {
			out = append(out, gen.ProcVar{Name: c.Name, Var: varName(0, c.Name), Role: "read"})
			have[varName(0, c.Name)] = true
		}
	}
	for _, y := range in.yields {
		if y.Kind != CResult {
			continue
		}
		capture := y.Name
		for _, sy := range sg.Yields {
			if sy.Name == y.Name && sy.Single != "" {
				capture = sy.Single
			}
		}
		if v := varName(0, capture); !have[v] {
			out = append(out, gen.ProcVar{Name: y.Name, Var: v, Role: "result"})
			have[v] = true
		}
	}
	return out
}

func varName(frame int, capture string) string { return fmt.Sprintf("%d.%s", frame, capture) }

// atView is the view the first `at:` of some holds names.
func (r *resolver) atView(holds []*Node) string {
	for _, n := range holds {
		if n.State != nil && n.State.Form == SAt && !n.State.Negate && n.State.Query != nil && len(n.State.Query.Parts) > 0 {
			return n.State.Query.Parts[0].Name
		}
	}
	return ""
}

// leadingAt is the view a procedure waits to be at before it causes anything:
// where the tool can start.
func leadingAt(steps []*Step) string {
	for _, s := range steps {
		switch s.Op {
		case OpAct:
			return ""
		case OpState:
			if st := s.Node.State; st != nil && st.Form == SAt && !st.Negate && st.Query != nil && len(st.Query.Parts) > 0 {
				return st.Query.Parts[0].Name
			}
		case OpEnter:
			if v := leadingAt(s.Children); v != "" {
				return v
			}
			if firstAct(s.Children) != nil {
				return ""
			}
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// steps

func (tc *toolCompiler) refuse(s *Step, what string) {
	tc.failed = true
	pos := tc.t.Pos
	if s != nil && s.Node != nil {
		pos = s.Node.Pos
	}
	tc.s.errorf(pos, "tool.compile-unsupported", "tool %s: %s (in %s), which in-page tools don't run yet", tc.t.Name, what, s.Path)
}

func (tc *toolCompiler) frame(f *Frame) int {
	if id, ok := tc.frames[f]; ok {
		return id
	}
	id := len(tc.frames)
	tc.frames[f] = id
	return id
}

func (tc *toolCompiler) steps(in []*Step) []gen.PStep {
	var out []gen.PStep
	for _, s := range in {
		out = append(out, tc.step(s)...)
	}
	return out
}

func (tc *toolCompiler) step(s *Step) []gen.PStep {
	switch s.Op {
	case OpEnter:
		return tc.enter(s)
	case OpLeave:
		return []gen.PStep{tc.leave(s)}
	case OpGroup:
		switch {
		case s.Unordered:
			tc.refuse(s, "`each:`")
		case s.Node.Within != nil || s.Node.After != nil:
			tc.refuse(s, "a total `within:` on a composite")
		default:
			return tc.without(s)
		}
		return nil
	case OpRace:
		tc.refuse(s, "a `one:` over observed branches")
		return nil
	case OpCollect:
		tc.refuse(s, "`rep:`")
		return nil
	}
	n := s.Node
	if n.Where != nil && s.Op == OpAct {
		// The planner already judged it against the parameters.
		if !tc.l.r.paramsOnlyExpr(n.Where, s.Frame) {
			tc.refuse(s, "`where: "+n.Where.Raw+"` on a caused event")
			return nil
		}
	}
	if n.After != nil && n.After.From != "" || n.Within != nil && n.Within.From != "" {
		tc.refuse(s, "a timing `from:` an anchor")
		return nil
	}
	f := tc.frame(s.Frame)
	ps := gen.PStep{Label: n.Describe(), WithinMs: ms(n.Within), AfterMs: ms(n.After), HoldMs: ms(n.Hold)}
	var out []gen.PStep
	switch s.Op {
	case OpAct:
		if n.Gate != nil {
			g := tc.state(&Node{Kind: KState, State: n.Gate, Pos: n.Pos}, n.Gate, f, s)
			g.Label = "gate: " + n.Gate.Describe()
			out = append(out, g)
		}
		ps.Op = "act"
		ps.Kind = string(n.Kind)
		switch n.Kind {
		case KClick, KHover, KFocus, KBlur, KSubmit:
			if n.At != nil {
				tc.refuse(s, "a click at a point")
				return nil
			}
			ps.Query = tc.query(n.Query, f, s)
		case KInput:
			ps.Query = tc.query(n.Query, f, s)
			ps.Value = tc.template(n.Value, f)
		case KKey:
			ps.Key = n.Name
			if n.In != nil {
				ps.In = tc.query(n.In, f, s)
			}
		default:
			tc.refuse(s, fmt.Sprintf("`%s:` (a tool can't outlive its page, and WebMCP can't carry a call across a load)", n.Kind))
			return nil
		}
	case OpState:
		ps = tc.state(n, n.State, f, s)
		ps.Where = tc.expr(n.Where, f, nil, s)
	case OpObserve:
		ps.Op = "observe"
		ps.Kind = string(n.Kind)
		switch n.Kind {
		case KRequest, KResponse:
			var fields map[string]gen.Extractor
			ps.Request, ps.Preds, fields = tc.request(n.Query, f, s)
			if n.Where != nil {
				ps.Where = tc.expr(n.Where, f, fields, s)
				ps.Fields = usedFields(n.Where.Root, fields)
			}
		case KAppear:
			ps.Query = tc.query(n.Query, f, s)
			ps.Where = tc.expr(n.Where, f, nil, s)
		case KVanish:
			if n.Where != nil {
				tc.refuse(s, "`where:` on a `vanish:`")
				return nil
			}
			ps.Query = tc.query(n.Query, f, s)
		case KNavigate:
			if n.Where != nil {
				tc.refuse(s, "`where:` on a `navigate:`")
				return nil
			}
			if n.Query == nil || n.Query.Wild || len(n.Query.Parts) != 1 {
				tc.refuse(s, "a `navigate:` that names no one view")
				return nil
			}
			ps.View = n.Query.Parts[0].Name
			ps.Route = tc.route(ps.View, s)
			ps.Preds = tc.viewPreds(ps.View, n.Query.Parts[0].Preds, f, s)
		default:
			tc.refuse(s, fmt.Sprintf("observing `%s:`", n.Kind))
			return nil
		}
	}
	return append(out, ps)
}

// without compiles a span that must contain no matching exchange: a mark,
// the span's steps, then one check per pattern.
func (tc *toolCompiler) without(s *Step) []gen.PStep {
	id := fmt.Sprintf("s%d", tc.spans)
	tc.spans++
	out := []gen.PStep{{Op: "span", Span: id, Label: "span of " + s.Node.Describe()}}
	out = append(out, tc.steps(s.Children)...)
	f := tc.frame(s.Frame)
	for _, w := range s.Without {
		if w.Kind != KRequest && w.Kind != KResponse {
			tc.refuse(s, fmt.Sprintf("`without: {%s: ...}` (only requests and responses are judged in the page)", w.Kind))
			return nil
		}
		ps := gen.PStep{Op: "without", Span: id, Kind: string(w.Kind), Label: "without: " + w.Describe()}
		var fields map[string]gen.Extractor
		ps.Request, ps.Preds, fields = tc.request(w.Query, f, s)
		if w.Where != nil {
			ps.Where = tc.expr(w.Where, f, fields, s)
			ps.Fields = usedFields(w.Where.Root, fields)
		}
		out = append(out, ps)
	}
	return out
}

func ms(t *Timing) int {
	if t == nil {
		return 0
	}
	return int((t.Dur + time.Millisecond - 1) / time.Millisecond)
}

func (tc *toolCompiler) state(n *Node, st *State, f int, s *Step) gen.PStep {
	ps := gen.PStep{Op: "state", Label: n.Describe(), Negate: st.Negate, WithinMs: ms(n.Within), AfterMs: ms(n.After), HoldMs: ms(n.Hold)}
	switch st.Form {
	case SQuery:
		ps.Query = tc.query(st.Query, f, s)
	case SAt:
		if st.Query == nil || len(st.Query.Parts) != 1 {
			tc.refuse(s, "an `at:` that names no one view")
			return ps
		}
		ps.Op = "at"
		ps.View = st.Query.Parts[0].Name
		ps.Route = tc.route(ps.View, s)
		ps.Preds = tc.viewPreds(ps.View, st.Query.Parts[0].Preds, f, s)
	case SList:
		if st.Query == nil || len(st.Query.Parts) == 0 {
			tc.refuse(s, "a list state with no query")
			return ps
		}
		ps.Op = "list"
		ps.Query = tc.query(st.Query, f, s)
		ps.Var = varName(f, st.As)
		if ps.Query == nil {
			return ps
		}
		if ex, ok := tc.res.Property(tc.lastDef, st.Field, tc.t.Name); ok {
			ps.Extractor = &ex
		}
	default:
		tc.refuse(s, fmt.Sprintf("a %s state", st.Form))
	}
	return ps
}

func (tc *toolCompiler) route(view string, s *Step) string {
	r, ok := tc.res.ViewRoute(view)
	if !ok {
		tc.refuse(s, fmt.Sprintf("view %s, which has no route in the corpus", view))
	}
	return r
}

// viewPreds compiles an `at:`'s predicates over the view's URL properties: a
// route parameter or a query-string key.
func (tc *toolCompiler) viewPreds(view string, preds []QPred, f int, s *Step) []gen.PPred {
	if len(preds) == 0 {
		return nil
	}
	var vd *sm.ViewDef
	for i := range tc.l.Corpus.Views {
		if tc.l.Corpus.Views[i].Name == view {
			vd = &tc.l.Corpus.Views[i]
		}
	}
	if vd == nil {
		return nil
	}
	srcs := viewPropSources(vd)
	var out []gen.PPred
	for _, pr := range preds {
		src, ok := srcs[pr.Prop]
		if !ok {
			tc.refuse(s, fmt.Sprintf("view property %s.%s, which isn't read from the URL", view, pr.Prop))
			return nil
		}
		ex := gen.Extractor{Kind: "route", Path: src.seg}
		if src.query != "" {
			ex = gen.Extractor{Kind: "query", Path: src.query}
		}
		out = append(out, tc.pred(pr.Prop, ex, pr, f))
	}
	return out
}

// template renders a value with its captures as `{{frame.name}}`.
func (tc *toolCompiler) template(v *Val, f int) string {
	if v == nil {
		return ""
	}
	if v.Capture != "" {
		return "{{" + varName(f, v.Capture) + "}}"
	}
	return captureRe.ReplaceAllStringFunc(v.Raw, func(m string) string { return "{{" + varName(f, m[1:]) + "}}" })
}

func (tc *toolCompiler) pred(prop string, ex gen.Extractor, pr QPred, f int) gen.PPred {
	p := gen.PPred{Property: prop, Extractor: ex, Op: pr.Op, CI: pr.CI}
	if pr.Val != nil && pr.Val.Capture != "" {
		p.Var = varName(f, pr.Val.Capture)
	} else {
		p.Value = tc.template(pr.Val, f)
	}
	return p
}

func (tc *toolCompiler) query(q *Query, f int, s *Step) *gen.PQuery {
	if q == nil {
		return nil
	}
	if q.Kind != QComponent || q.Wild {
		tc.refuse(s, "a query that isn't a component query")
		return nil
	}
	out := &gen.PQuery{}
	var prev *sm.ComponentDef
	for _, part := range q.Parts {
		def, ok := tc.res.Component(prev, part.Name, tc.t.Name)
		if !ok {
			return nil
		}
		d := def
		prev = &d
		tc.lastDef = def
		pp := gen.PPart{Name: def.Name, Locators: def.Selectors}
		for _, pr := range part.Preds {
			ex, ok := tc.res.Property(def, pr.Prop, tc.t.Name)
			if !ok {
				continue
			}
			pp.Preds = append(pp.Preds, tc.pred(pr.Prop, ex, pr, f))
		}
		out.Parts = append(out.Parts, pp)
	}
	if q.Index >= 0 {
		idx := q.Index
		out.Index = &idx
	}
	return out
}

// expr compiles a `where:` with its captures as variables. A bare word that
// names a field of the matched exchange reads it there (fields).
func (tc *toolCompiler) expr(ex *Expr, f int, fields map[string]gen.Extractor, s *Step) *gen.PExpr {
	if ex == nil || ex.Root == nil {
		return nil
	}
	var conv func(x *ExprNode) *gen.PExpr
	conv = func(x *ExprNode) *gen.PExpr {
		out := &gen.PExpr{Kind: string(x.Kind), Text: x.Text, Num: x.Num}
		switch x.Kind {
		case XCap:
			out.Kind, out.Text = "var", varName(f, x.Text)
		case XWord:
			if fields == nil {
				break
			}
			if _, ok := fields[x.Text]; !ok && (x.Text == "method" || x.Text == "duration" || x.Text == "path") {
				tc.refuse(s, "`"+x.Text+"` of an exchange in a `where:`")
			}
		}
		for _, a := range x.Args {
			out.Args = append(out.Args, conv(a))
		}
		return out
	}
	return conv(ex.Root)
}

// usedFields keeps the fields an expression's bare words read.
func usedFields(x *ExprNode, fields map[string]gen.Extractor) map[string]gen.Extractor {
	out := map[string]gen.Extractor{}
	var walk func(*ExprNode)
	walk = func(x *ExprNode) {
		if x.Kind == XWord {
			if e, ok := fields[x.Text]; ok {
				out[x.Text] = e
			}
		}
		for _, a := range x.Args {
			walk(a)
		}
	}
	walk(x)
	if len(out) == 0 {
		return nil
	}
	return out
}

// paramsOnlyExpr says whether an expression reads only the signal's
// parameters, which the planner judges before anything runs.
func (r *resolver) paramsOnlyExpr(ex *Expr, f *Frame) bool {
	for _, c := range ex.Caps {
		kind, _, ok := r.lookupAny(f.info, c)
		if !ok || kind != CParam {
			return false
		}
	}
	return true
}

// requestFields is every field a request's `where:` can read: its status, its
// route's parameters and its declared properties.
func requestFieldsOf(def *sm.RequestDef) map[string]gen.Extractor {
	out := map[string]gen.Extractor{"status": {Kind: "status"}}
	for _, p := range routeParams(def.Route) {
		out[p] = gen.Extractor{Kind: "route", Path: p}
	}
	for _, p := range def.Properties {
		switch p.Extract.From {
		case sm.FromURLPath:
			out[p.Name] = gen.Extractor{Kind: "route", Path: p.Extract.Path, Pattern: p.Extract.Pattern}
		case sm.FromURLQuery:
			out[p.Name] = gen.Extractor{Kind: "query", Path: p.Extract.Path, Pattern: p.Extract.Pattern}
		case "req.body", "rsp.body":
			out[p.Name] = gen.Extractor{Kind: "json", From: p.Extract.From, Path: p.Extract.Path, Pattern: p.Extract.Pattern}
		case "req.headers", "rsp.headers":
			out[p.Name] = gen.Extractor{Kind: "header", From: p.Extract.From, Path: p.Extract.Path, Pattern: p.Extract.Pattern}
		}
	}
	return out
}

// request compiles a request or response query: the corpus request it names
// and its predicates over the exchange, with the fields a `where:` can read.
func (tc *toolCompiler) request(q *Query, f int, s *Step) (*gen.PRequest, []gen.PPred, map[string]gen.Extractor) {
	if q == nil || q.Wild || len(q.Parts) != 1 {
		tc.refuse(s, "a request query that names no one request")
		return nil, nil, nil
	}
	name := q.Parts[0].Name
	var def *sm.RequestDef
	for _, rd := range corpusRequests(tc.l.Corpus) {
		if rd.Name == name {
			d := rd
			def = &d
		}
	}
	if def == nil {
		tc.refuse(s, "request "+name+", which the corpus doesn't declare")
		return nil, nil, nil
	}
	req := &gen.PRequest{Name: def.Name, Method: def.Method, Route: def.Route}
	fields := requestFieldsOf(def)
	var preds []gen.PPred
	for _, pr := range q.Parts[0].Preds {
		ex, ok := fields[pr.Prop]
		if !ok {
			tc.refuse(s, fmt.Sprintf("request property %s.%s (only `status`, the route's parameters and the request's declared properties are read in the page)", name, pr.Prop))
			return nil, nil, nil
		}
		preds = append(preds, tc.pred(pr.Prop, ex, pr, f))
	}
	return req, preds, fields
}

// enter starts a call: the part's parameters and pinned reads come from the
// caller's captures (when bound at run time) and from literals in `with:`.
func (tc *toolCompiler) enter(s *Step) []gen.PStep {
	caller, child := tc.frame(s.Frame), tc.frame(s.Child)
	ps := gen.PStep{Op: "enter", Label: "signal: " + s.CallName}
	lits := map[string]bool{}
	for _, b := range s.Binds {
		if b.Val == nil {
			continue
		}
		if !tc.isInput(s.Child, b.Key) {
			continue
		}
		if b.Val.Capture != "" {
			ps.Binds = append(ps.Binds, gen.PBind{To: varName(child, b.Key), From: varName(caller, b.Val.Capture)})
		} else {
			ps.Binds = append(ps.Binds, gen.PBind{To: varName(child, b.Key), Value: tc.template(b.Val, caller)})
			lits[b.Key] = true
		}
	}
	// Parameters the planner put in the child's frame some other way (a
	// caller's `Part.name`) that no bind above sets.
	keys := make([]string, 0, len(s.Child.Params))
	for k := range s.Child.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if lits[k] {
			continue
		}
		if v, ok := s.Child.Params[k].(string); ok && !strings.HasPrefix(v, "\x00") && !boundBy(ps.Binds, varName(child, k)) {
			ps.Binds = append(ps.Binds, gen.PBind{To: varName(child, k), Value: v})
		}
	}
	out := []gen.PStep{ps}
	return append(out, tc.steps(s.Children)...)
}

func boundBy(bs []gen.PBind, to string) bool {
	for _, b := range bs {
		if b.To == to {
			return true
		}
	}
	return false
}

func (tc *toolCompiler) isInput(child *Frame, key string) bool {
	kind, of, ok := tc.l.r.lookupAny(child.info, key)
	return ok && (kind == CParam || kind == CBranch || kind == CRead || kind == CList && (of == CParam || of == CRead))
}

// leave ends a call: what the part bound is unified with the caller's
// captures its `with:` and `yields:` name.
func (tc *toolCompiler) leave(s *Step) gen.PStep {
	caller, child := tc.frame(s.Frame), tc.frame(s.Child)
	ps := gen.PStep{Op: "leave", Label: "end of signal: " + s.CallName}
	for _, b := range s.Binds {
		if b.Val != nil && b.Val.Capture != "" {
			ps.Binds = append(ps.Binds, gen.PBind{To: varName(caller, b.Val.Capture), From: varName(child, b.Key)})
		}
	}
	return ps
}
