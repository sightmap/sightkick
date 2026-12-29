package signals

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// A tool is a signal an agent can call: the app's API, defined once beside the
// signals it exports and offered by every environment that says `offers: tools`
// (or only the one its `env:` names). The definition decides what the caller
// supplies: the signal's parameters always, and only the reads it lists, each
// saying whether the page may choose it when the caller doesn't (`required:`).
//
//	tools:
//	  - name: set_issue_property
//	    signal: SetProperty
//	    description: Set a property of the open issue through its picker.
//	    offered: OnIssuePage
//	    params:
//	      property: {description: Which property to set}
//	      label: {required: true, description: The option as shown, e.g. Urgent}
//
// An entry without `signal:` belongs to the older hand-written tool layer
// (internal/gen), which shares the key until it is removed; it is ignored here.
type Tool struct {
	Pos         Pos
	Name        string
	Signal      string
	SignalPos   Pos
	Description string
	// Env is the one environment that offers the tool, when it is not every
	// environment that offers tools.
	Env    string
	EnvPos Pos
	// Offered names the precondition while which the tool is registered.
	Offered    string
	OfferedPos Pos
	// Requires names a precondition the page must show when the tool is
	// called: judged first, and a call made without it does nothing and says so.
	Requires    string
	RequiresPos Pos
	// Params are the entries under `params:`, in order, keyed by the
	// signal's capture they describe.
	Params []*ToolParam
}

// ToolParam describes one of the signal's captures as a tool parameter.
type ToolParam struct {
	Pos         Pos
	Capture     string // the signal's capture
	As          string // the parameter's name, when it differs
	Description string
	// Required is set when the entry says `required:`; nil when it doesn't.
	Required *bool
}

// Name is what the caller sees.
func (tp *ToolParam) Name() string {
	if tp.As != "" {
		return tp.As
	}
	return tp.Capture
}

// OffersTools is the environment's `offers:` value that makes it offer tools.
const OffersTools = "tools"

var offerKinds = []string{OffersTools}

// toolNameRe is what a WebMCP or MCP client accepts as a tool or parameter name.
var toolNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// tools reads a `tools:` list, keeping the entries that export a signal.
func (p *parser) tools(n *yaml.Node, d *Doc) {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.SequenceNode {
		return // the older layer's shapes are internal/gen's to judge
	}
	for i, it := range n.Content {
		it = resolveAlias(it)
		if it == nil || it.Kind != yaml.MappingNode || !hasKey(it, "signal") {
			continue
		}
		if t := p.tool(it, fmt.Sprintf("tools[%d]", i), i); t != nil {
			d.Tools = append(d.Tools, t)
		}
	}
}

func hasKey(m *yaml.Node, key string) bool {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return true
		}
	}
	return false
}

func (p *parser) tool(n *yaml.Node, path string, idx int) *Tool {
	p.in = fmt.Sprintf("tool #%d", idx+1)
	m := p.mapping(n, path, "a tool", "name", "signal", "description", "env", "offered", "requires", "params")
	if m == nil {
		return nil
	}
	t := &Tool{Pos: p.pos(n, path)}
	t.Name = p.name(m, "a tool", idx)
	if t.Name != "" {
		p.in = "tool " + t.Name
		t.Pos.In = p.in
	}
	if v, ok := m.take("signal"); ok {
		t.Signal, _ = p.str(v, join(path, "signal"), "`signal`")
		t.SignalPos = p.pos(v, join(path, "signal"))
	}
	if v, ok := m.take("description"); ok {
		t.Description, _ = p.str(v, join(path, "description"), "`description`")
	}
	if strings.TrimSpace(t.Description) == "" {
		p.sink.errorf(t.Pos, "tool.description", "a tool needs a `description:`: it is what an agent reads to decide whether to call it")
	}
	if v, ok := m.take("env"); ok {
		t.Env, _ = p.str(v, join(path, "env"), "`env`")
		t.EnvPos = p.pos(v, join(path, "env"))
	}
	if v, ok := m.take("offered"); ok {
		t.Offered, _ = p.str(v, join(path, "offered"), "`offered`")
		t.OfferedPos = p.pos(v, join(path, "offered"))
	}
	if v, ok := m.take("requires"); ok {
		t.Requires, _ = p.str(v, join(path, "requires"), "`requires`")
		t.RequiresPos = p.pos(v, join(path, "requires"))
	}
	if v, ok := m.take("params"); ok {
		t.Params = p.toolParams(v, join(path, "params"))
	}
	m.finish()
	return t
}

// toolParams reads `params:`, a mapping from the signal's capture to how the
// tool exposes it.
func (p *parser) toolParams(n *yaml.Node, path string) []*ToolParam {
	pm := p.mapping(n, path, "`params`")
	if pm == nil {
		return nil
	}
	var out []*ToolParam
	for _, name := range pm.order {
		v, _ := pm.take(name)
		ip := join(path, name)
		tp := &ToolParam{Pos: pm.pos(name), Capture: name}
		if isNull(v) {
			out = append(out, tp)
			continue
		}
		em := p.mapping(v, ip, "a tool parameter", "description", "required", "as")
		if em == nil {
			continue
		}
		if dv, ok := em.take("description"); ok {
			tp.Description, _ = p.str(dv, join(ip, "description"), "`description`")
		}
		if rv, ok := em.take("required"); ok {
			if b, ok := p.boolean(rv, join(ip, "required"), "`required`"); ok {
				tp.Required = &b
			}
		}
		if av, ok := em.take("as"); ok {
			tp.As, _ = p.str(av, join(ip, "as"), "`as`")
		}
		em.finish()
		out = append(out, tp)
	}
	pm.finish()
	return out
}

// ---------------------------------------------------------------------------
// resolution

// offersTools reports whether an environment offers tools.
func (e *Environment) offersTools() bool { return contains(e.Offers, OffersTools) }

// toolEnvs is the environments that offer t, in declaration order.
func (r *resolver) toolEnvs(t *Tool) []*Environment {
	var out []*Environment
	for _, e := range r.d.Environments {
		if !e.offersTools() {
			continue
		}
		if t.Env != "" && t.Env != e.Name {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (r *resolver) tools() {
	if len(r.d.Tools) == 0 {
		return
	}
	offering := 0
	for _, e := range r.d.Environments {
		if e.offersTools() {
			offering++
		}
	}
	if offering == 0 {
		r.s.warnf(r.d.Tools[0].Pos, "tool.no-environment", "tools are defined, but no environment offers them: say `offers: [tools]` on the environment that registers them (e.g. `webmcp`)")
	}
	seen := map[string]*Tool{}
	for _, t := range r.d.Tools {
		if t.Name != "" {
			if prev, dup := seen[t.Name]; dup {
				r.s.errorf(t.Pos, "decl.duplicate", "duplicate tool name %q (first at %s:%d)", t.Name, prev.Pos.File, prev.Pos.Line)
			} else {
				seen[t.Name] = t
			}
			if !toolNameRe.MatchString(t.Name) {
				r.s.errorf(t.Pos, "tool.name", "tool name %q isn't one an agent's client accepts: use 1-64 letters, digits, `_`, `.` or `-`", t.Name)
			}
		}
		if t.Env != "" {
			e, ok := r.envs[t.Env]
			switch {
			case !ok:
				r.s.unknown(t.EnvPos, "resolve.environment", "environment", t.Env, r.offeringEnvNames(), "(declare it under `environments:`, with `offers: [tools]`)")
			case !e.offersTools():
				r.s.errorf(t.EnvPos, "tool.env-offers", "tool %s names environment %q, which doesn't offer tools: add `offers: [tools]` to it", t.Name, t.Env)
			}
		}
		if t.Offered != "" {
			if _, ok := r.preconds[t.Offered]; !ok {
				r.s.unknown(t.OfferedPos, "resolve.precondition", "precondition", t.Offered, r.preconditionNames(), "in the tool's `offered:` (declare it under `preconditions:`)")
			} else if !r.routeAnchored(t.Offered) {
				r.s.warnf(t.OfferedPos, "tool.offered-not-route", "tool %s is offered while %s holds, which no `at:` ties to a route: an agent may not notice the tool appear or go. Gate on a route-anchored precondition, and check the rest when the tool is called", t.Name, t.Offered)
			}
		}
		if t.Requires != "" {
			if _, ok := r.preconds[t.Requires]; !ok {
				r.s.unknown(t.RequiresPos, "resolve.precondition", "precondition", t.Requires, r.preconditionNames(), "in the tool's `requires:` (declare it under `preconditions:`)")
			}
		}
		if t.Signal == "" {
			r.s.errorf(t.Pos, "tool.signal", "tool %s names no signal", t.Name)
			continue
		}
		sg, ok := r.sigs[t.Signal]
		if !ok {
			r.s.unknown(t.SignalPos, "resolve.signal", "signal", t.Signal, r.signalNames(), "")
			continue
		}
		r.toolParams(t, r.infos[sg.Name])
		reads := r.readsOnly(sg.Name)
		for _, e := range r.toolEnvs(t) {
			if reads && contains(e.Observes, "state") {
				continue // a tool that reads the page: it needs only to see it
			}
			if c := newEnvEval(r, e).cell(sg.Name); !c.Invert.OK {
				r.s.errorf(t.SignalPos, "tool.cannot-perform", "tool %s can't be performed in %s, which offers it: %s", t.Name, e.Name, strings.Join(c.Invert.Reasons, "; "))
			}
		}
	}
}

// readsOnly says whether a signal is states alone, through the signals it
// calls: a tool exporting it reads the page and causes nothing.
func (r *resolver) readsOnly(name string) bool {
	seen := map[string]bool{}
	var only func(name string) bool
	only = func(name string) bool {
		if seen[name] {
			return true
		}
		seen[name] = true
		sg := r.sigs[name]
		if sg == nil || sg.Match == nil {
			return false
		}
		ok := true
		walkNodes(sg.Match, func(n *Node, inWithout bool) {
			switch {
			case inWithout:
			case n.Kind == KSignal:
				ok = ok && only(n.Name)
			case n.Kind == KState, n.Kind.isComposite():
			default:
				ok = false
			}
		})
		return ok
	}
	return only(name)
}

func (r *resolver) offeringEnvNames() []string {
	var out []string
	for _, e := range r.d.Environments {
		out = append(out, e.Name)
	}
	return out
}

// routeAnchored reports whether a precondition, or one it extends, holds a
// view by `at:`: a state that changes only with the URL, so an agent notices.
func (r *resolver) routeAnchored(name string) bool {
	for _, n := range r.Holds(name) {
		if n.State != nil && n.State.Form == SAt && !n.State.Negate {
			return true
		}
	}
	return false
}

// toolParams checks each `params:` entry against the signal's captures: a
// parameter is always the caller's, a read only when listed and saying whether
// the page may choose it, and nothing the app decides can be supplied.
func (r *resolver) toolParams(t *Tool, in *info) {
	if in == nil {
		return
	}
	var exposable []string
	for _, c := range in.caps {
		if !c.Derived && (c.Kind == CParam || c.Kind == CRead) {
			exposable = append(exposable, c.Name)
		}
	}
	names := map[string]bool{}
	for _, tp := range t.Params {
		c := in.byName[tp.Capture]
		switch {
		case c == nil || c.Derived:
			r.s.unknown(tp.Pos, "tool.param-unknown", "capture", tp.Capture, exposable, "of signal %s", t.Signal)
			continue
		case c.Kind == CList:
			r.s.errorf(tp.Pos, "tool.param-kind", "`%s` of signal %s is a list, which a caller can't supply: a tool exposes single parameters and reads", tp.Capture, t.Signal)
			continue
		case c.Kind == CResult:
			r.s.errorf(tp.Pos, "tool.param-kind", "`%s` of signal %s is a result: the app decides it, so the tool returns it rather than taking it", tp.Capture, t.Signal)
			continue
		case c.Kind != CParam && c.Kind != CRead:
			r.s.errorf(tp.Pos, "tool.param-kind", "`%s` of signal %s is a %s, which a tool can't expose", tp.Capture, t.Signal, c.Kind)
			continue
		case c.Kind == CParam && tp.Required != nil && !*tp.Required:
			r.s.errorf(tp.Pos, "tool.param-optional", "`%s` is a parameter of signal %s, so the caller must always supply it: drop `required: false`", tp.Capture, t.Signal)
		case c.Kind == CRead && tp.Required == nil:
			r.s.hinted(tp.Pos, "tool.read-required", "say `required: true` when the caller must choose it, or `required: false` when the page's own first choice is acceptable", "`%s` is a read of signal %s: the page picks it unless the caller does, so the tool must say whether leaving it out is acceptable", tp.Capture, t.Signal)
		}
		if tp.As != "" && !toolNameRe.MatchString(tp.As) {
			r.s.errorf(tp.Pos, "tool.param-name", "parameter name %q isn't one an agent's client accepts: use 1-64 letters, digits, `_`, `.` or `-`", tp.As)
		}
		if names[tp.Name()] {
			r.s.errorf(tp.Pos, "tool.param-name", "tool %s has two parameters named %q", t.Name, tp.Name())
		}
		names[tp.Name()] = true
	}
	// An unlisted parameter is still the caller's, under its own name.
	for _, c := range in.caps {
		if c.Kind == CParam && !c.Derived && !listed(t, c.Name) && names[c.Name] {
			r.s.errorf(t.Pos, "tool.param-name", "tool %s has two parameters named %q: the signal's own parameter and a renamed one", t.Name, c.Name)
		}
	}
}

func listed(t *Tool, capture string) bool {
	for _, tp := range t.Params {
		if tp.Capture == capture {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// report

// ToolReport is one tool as an agent will see it.
type ToolReport struct {
	Name        string            `json:"name"`
	Signal      string            `json:"signal"`
	Description string            `json:"description"`
	Envs        []string          `json:"envs"`
	Offered     string            `json:"offered,omitempty"`
	Params      []ToolParamReport `json:"params"`
	File        string            `json:"file,omitempty"`
	Line        int               `json:"line,omitempty"`
}

// ToolParamReport is one parameter: the capture it fills, whether it is the
// signal's parameter or a read, and whether the caller must supply it.
type ToolParamReport struct {
	Name        string `json:"name"`
	Capture     string `json:"capture"`
	Role        string `json:"role"`
	Required    bool   `json:"required"`
	Description string `json:"description,omitempty"`
}

// toolReports lists every tool with its parameters: the signal's parameters
// (described or not) in capture order, then the listed reads.
func (r *resolver) toolReports() []ToolReport {
	var out []ToolReport
	for _, t := range r.d.Tools {
		tr := ToolReport{Name: t.Name, Signal: t.Signal, Description: t.Description, Offered: t.Offered, Params: []ToolParamReport{}, Envs: []string{}, File: t.Pos.File, Line: t.Pos.Line}
		for _, e := range r.toolEnvs(t) {
			tr.Envs = append(tr.Envs, e.Name)
		}
		var in *info
		if sg := r.sigs[t.Signal]; sg != nil {
			in = r.infos[sg.Name]
		}
		if in != nil {
			byCap := map[string]*ToolParam{}
			for _, tp := range t.Params {
				byCap[tp.Capture] = tp
			}
			for _, role := range []CaptureKind{CParam, CRead} {
				for _, c := range in.caps {
					if c.Kind != role || c.Derived {
						continue
					}
					tp := byCap[c.Name]
					if role == CRead && tp == nil {
						continue // the page's to choose
					}
					pr := ToolParamReport{Name: c.Name, Capture: c.Name, Role: string(role), Required: role == CParam}
					if tp != nil {
						pr.Name, pr.Description = tp.Name(), tp.Description
						if role == CRead && tp.Required != nil {
							pr.Required = *tp.Required
						}
					}
					tr.Params = append(tr.Params, pr)
				}
			}
		}
		out = append(out, tr)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// signature renders a tool as a call: `set_issue_property(property, label?)`.
func (t ToolReport) signature() string {
	var ps []string
	for _, p := range t.Params {
		n := p.Name
		if !p.Required {
			n += "?"
		}
		ps = append(ps, n)
	}
	return fmt.Sprintf("%s(%s) → %s", t.Name, strings.Join(ps, ", "), t.Signal)
}
