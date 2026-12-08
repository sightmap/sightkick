package signals

import (
	"fmt"
	"sort"
	"strings"
)

// This file inverts a signal: it walks the resolved AST with a policy and
// derives the procedure the driver performs (dok §7). The result is a tree of
// Steps. Nothing here touches a browser, so the order of steps, the binding of
// parameters and the choice of branches are tested directly.
//
// What a step does at run time depends on captures the page and the network
// bind (reads and results). Those stay symbolic in the steps: the Frame each
// step points at is where the run binds them, and where the caller's
// parameters (and pinned reads) already are.

// Op is what a step does.
type Op string

const (
	OpAct     Op = "act"     // a caused event: click, input, key, navigate, reload, back, forward
	OpObserve Op = "observe" // an observed event: request, response, message, appear, vanish, navigate
	OpState   Op = "state"   // a zero-width assertion, or a read
	OpArm     Op = "arm"     // arm or clear a scenario
	OpGroup   Op = "group"   // a composite with a span: `without:`, a total `within:`, an unordered `each:`
	OpRace    Op = "race"    // a `one:` over observed branches: whichever matches first
	OpEnter   Op = "enter"   // start of a `signal:` reference: bind the part's parameters
	OpLeave   Op = "leave"   // end of one: unify the part's yields with the caller's captures
	OpCollect Op = "collect" // end of a `rep:`: captures become lists
)

// Policy picks among interchangeable choices. Only `first` exists: each: in
// written order, the first any: branch, the minimum rep:, opt: only when its
// parameters are bound.
const PolicyFirst = "first"

// Options say what to derive.
type Options struct {
	Env    string         // an environment declared in .sightkick (default test-cli)
	Params map[string]any // string, or []string for a list parameter
	// Scenarios are armed before driving (hoisted).
	Scenarios []ScenStep
	Policy    string
}

// Step is one element of the derived procedure.
type Step struct {
	Op     Op
	Path   string // where it is: Signal/seq[1]/response
	Sig    string // the signal whose pattern it belongs to
	Node   *Node  // nil for enter/leave/collect
	Frame  *Frame
	Caused bool
	// Pre marks a state read before the procedure has caused anything: a
	// precondition, which the driver waits for like a target's existence.
	Pre bool

	Children  []*Step  // group
	Unordered bool     // group: observed children may occur in any order
	Without   []*Node  // group: `without:` over the span
	Branches  []Branch // race
	Arm       []ScenStep

	Child    *Frame // enter, leave
	CallName string
	Binds    []Bind
	Iters    []*Frame // collect
}

// Branch is one arm of a race.
type Branch struct {
	Name  string
	Steps []*Step
}

// Plan is a derived procedure.
type Plan struct {
	Signal string
	Env    string
	Frame  *Frame
	Root   []*Step
	// Hoisted scenarios are armed before driving.
	Hoisted []ScenStep
	// LoadFirst is true when the procedure's first act is a navigation, which
	// applies hoisted scenarios by itself; otherwise the driver reloads.
	LoadFirst bool
	// Notes record what the policy chose or skipped.
	Notes []string

	l    *Loaded
	info *info
}

// Frame is the scope of one signal's captures: where its caller's parameters
// are, and where the run binds the rest. Inside a `rep:` each iteration has a
// frame of its own.
type Frame struct {
	Sig    string
	Outer  *Frame // the enclosing frame of the same signal (a rep iteration's parent)
	Iter   int    // iteration index, -1 outside a rep
	Params map[string]any
	Vars   map[string]Value
	// Branch is the arm of the signal's `one:` that was taken.
	Branch string

	info *info
}

func newFrame(sig string, in *info) *Frame {
	return &Frame{Sig: sig, Iter: -1, Params: map[string]any{}, Vars: map[string]Value{}, info: in}
}

// rawParam finds a supplied parameter in this frame or the ones around it.
func (f *Frame) rawParam(name string) (any, bool) {
	for g := f; g != nil; g = g.Outer {
		if v, ok := g.Params[name]; ok {
			return v, true
		}
	}
	return nil, false
}

// param returns the supplied value of a parameter. A list parameter read
// inside a rep iteration yields that iteration's element.
func (f *Frame) param(name string) (Value, bool) {
	v, ok := f.rawParam(name)
	if !ok {
		return Value{}, false
	}
	switch x := v.(type) {
	case string:
		return str(x), true
	case []string:
		if f.Iter >= 0 {
			if f.Iter < len(x) {
				return str(x[f.Iter]), true
			}
			return Value{}, false
		}
		return list(x), true
	}
	return str(fmt.Sprint(v)), true
}

// lookup returns a capture's value: bound by the run, else supplied.
func (f *Frame) lookup(name string) (Value, bool) {
	for g := f; g != nil; g = g.Outer {
		if v, ok := g.Vars[name]; ok {
			return v, true
		}
	}
	return f.param(name)
}

// Lookup is lookup for callers outside the package (tests, the trace).
func (f *Frame) Lookup(name string) (Value, bool) { return f.lookup(name) }

// bind records a capture's value in this frame.
func (f *Frame) bind(name string, v Value) { f.Vars[name] = v }

// planner holds what inversion tracks while it walks.
type planner struct {
	l     *Loaded
	opts  Options
	plan  *Plan
	bound map[*Frame]map[string]bool // captures that will be bound by this point of the walk
	// armed are the scenarios armed so far in walk order: hoisted first.
	armed map[string]bool
	seen  bool // a caused event has been planned
	// racing is true while planning the arms of a `one:` the app decides: a
	// fault there may or may not happen, so no scenario is needed for it.
	racing bool
}

type pstate struct{ caused bool }

func (st *pstate) clone() *pstate { c := *st; return &c }

// Invert derives the procedure that performs a signal in an environment.
func Invert(l *Loaded, signal string, opts Options) (*Plan, error) {
	sg := l.r.sigs[signal]
	if sg == nil {
		return nil, fmt.Errorf("no signal %q%s", signal, hintSuffix(signal, l.r.signalNames()))
	}
	return invertRoot(l, signal, sg.Match, l.r.infos[signal], opts)
}

// InvertDrive derives the procedure for a check's `drive:`: a signal, or a
// `seq:` of signals, with the values its `with:` binds. It has no captures of
// its own, so every value comes from a `with:`. The label names it in traces.
func InvertDrive(l *Loaded, label string, drive *Node, opts Options) (*Plan, error) {
	return invertRoot(l, label, drive, nil, opts)
}

func invertRoot(l *Loaded, signal string, root *Node, in *info, opts Options) (*Plan, error) {
	if opts.Env == "" {
		opts.Env = "test-cli"
	}
	if opts.Policy == "" {
		opts.Policy = PolicyFirst
	}
	if opts.Policy != PolicyFirst {
		return nil, fmt.Errorf("unknown policy %q (the only one is %q)", opts.Policy, PolicyFirst)
	}
	if HasErrors(l.Diagnostics()) {
		var msgs []string
		for _, d := range l.Diagnostics() {
			if d.Severity == "error" {
				msgs = append(msgs, d.Format())
			}
		}
		return nil, fmt.Errorf("the signals have errors (run `sightkick signals lint`):\n  %s", strings.Join(msgs, "\n  "))
	}
	r := l.r
	env := r.envs[opts.Env]
	if env == nil {
		var have []string
		for n := range r.envs {
			have = append(have, n)
		}
		sort.Strings(have)
		return nil, fmt.Errorf("no environment %q (declared: %s)", opts.Env, strings.Join(have, ", "))
	}
	if in != nil {
		if cell := newEnvEval(r, env).cell(signal); !cell.Invert.OK {
			return nil, fmt.Errorf("%s can't be performed in %s: %s", signal, env.Name, strings.Join(cell.Invert.Reasons, "; "))
		}
	} else if v := newEnvEval(r, env).invert(root); !v.OK {
		return nil, fmt.Errorf("%s can't be performed in %s: %s", signal, env.Name, strings.Join(v.Reasons, "; "))
	}
	pl := &planner{l: l, opts: opts, bound: map[*Frame]map[string]bool{}, armed: map[string]bool{}}
	top := newFrame(signal, in)
	pl.plan = &Plan{Signal: signal, Env: env.Name, Frame: top, l: l, info: in}

	for _, st := range opts.Scenarios {
		if err := pl.checkScenario(st, env); err != nil {
			return nil, err
		}
		pl.plan.Hoisted = append(pl.plan.Hoisted, st)
		if !st.Clear {
			pl.armed[st.Name] = true
		}
	}
	if err := pl.supply(top, in, opts.Params); err != nil {
		return nil, err
	}
	steps, err := pl.walk(root, top, signal, &pstate{})
	if err != nil {
		return nil, err
	}
	pl.plan.Root = steps
	if first := firstAct(steps); first != nil && first.Node.Kind == KNavigate {
		pl.plan.LoadFirst = true
	}
	return pl.plan, nil
}

func hintSuffix(name string, cands []string) string {
	if h := hintFor(name, cands); h != "" {
		return " (" + h + ")"
	}
	return ""
}

// checkScenario checks a hoisted scenario is declared, fully parameterised
// and armable in the environment.
func (pl *planner) checkScenario(st ScenStep, env *Environment) error {
	sc := pl.l.r.scens[st.Name]
	if sc == nil {
		return fmt.Errorf("no scenario %q%s", st.Name, hintSuffix(st.Name, pl.l.r.scenarioNames()))
	}
	if st.Clear {
		return nil
	}
	if !contains(env.Scenarios, st.Name) {
		return fmt.Errorf("scenario %s can't be armed in %s", st.Name, env.Name)
	}
	got := len(st.Args)
	if st.Arg != nil {
		got = 1
	}
	if got != len(sc.Params) {
		return fmt.Errorf("scenario %s takes %d parameter(s) (%s), given %d", st.Name, len(sc.Params), strings.Join(sc.Params, ", "), got)
	}
	return nil
}

// supply binds the caller's parameters into a frame, rejecting names that are
// not parameters or reads of the signal (a result can't be supplied).
func (pl *planner) supply(f *Frame, in *info, params map[string]any) error {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		kind, of, ok := pl.l.r.lookupAny(in, k)
		switch {
		case !ok:
			return fmt.Errorf("%s has no parameter %q%s", f.Sig, k, hintSuffix(k, allParams(in, pl.l.r.infos)))
		case kind == CParam, kind == CBranch, kind == CRead, kind == CList && (of == CParam || of == CRead):
		default:
			return fmt.Errorf("%s: %q is a %s, which the app decides: it can't be supplied", f.Sig, k, kind)
		}
		f.Params[k] = params[k]
		pl.mark(f, k)
	}
	return nil
}

func (pl *planner) mark(f *Frame, name string) {
	if pl.bound[f] == nil {
		pl.bound[f] = map[string]bool{}
	}
	pl.bound[f][name] = true
}

// known says whether a capture will have a value at this point.
func (pl *planner) known(f *Frame, name string) bool {
	for g := f; g != nil; g = g.Outer {
		if pl.bound[g][name] {
			return true
		}
	}
	_, ok := f.rawParam(name)
	return ok
}

func firstAct(steps []*Step) *Step {
	for _, s := range steps {
		switch s.Op {
		case OpAct:
			return s
		case OpGroup, OpEnter, OpLeave, OpCollect:
			if a := firstAct(s.Children); a != nil {
				return a
			}
		}
	}
	return nil
}

func label(n *Node) string {
	switch {
	case n.Kind.isComposite():
		return string(n.Kind)
	case n.Kind == KSignal:
		return n.Name
	}
	return n.Describe()
}

// walk inverts one element, appending its steps in order.
func (pl *planner) walk(n *Node, f *Frame, path string, st *pstate) ([]*Step, error) {
	if n == nil {
		return nil, nil
	}
	path = path + "/" + label(n)
	var out []*Step
	if len(n.Arm) > 0 {
		if err := pl.arm(n.Arm); err != nil {
			return nil, err
		}
		out = append(out, &Step{Op: OpArm, Path: path + "/scenario", Sig: f.Sig, Frame: f, Arm: n.Arm})
	}
	inner, err := pl.inner(n, f, path, st)
	if err != nil {
		return nil, err
	}
	group := len(n.Without) > 0 || n.Kind == KEach || (n.Kind.isComposite() && (n.Within != nil || n.After != nil))
	if group {
		out = append(out, &Step{Op: OpGroup, Path: path, Sig: f.Sig, Node: n, Frame: f, Children: inner, Unordered: n.Kind == KEach, Without: n.Without})
	} else {
		out = append(out, inner...)
	}
	return out, nil
}

// arm records scenario steps placed in the pattern.
func (pl *planner) arm(steps []ScenStep) error {
	env := pl.l.r.envs[pl.plan.Env]
	for _, st := range steps {
		if err := pl.checkScenario(st, env); err != nil {
			return err
		}
		if st.Clear {
			delete(pl.armed, st.Name)
		} else {
			pl.armed[st.Name] = true
		}
	}
	return nil
}

func (pl *planner) children(n *Node, f *Frame, path string, st *pstate) ([]*Step, error) {
	var out []*Step
	for i, c := range n.Children {
		steps, err := pl.walk(c, f, fmt.Sprintf("%s[%d]", path, i+1), st)
		if err != nil {
			return nil, err
		}
		out = append(out, steps...)
	}
	return out, nil
}

func (pl *planner) inner(n *Node, f *Frame, path string, st *pstate) ([]*Step, error) {
	switch n.Kind {
	case KSeq, KNext, KEach:
		// next: asks for nothing in between; the driver adds nothing between
		// steps but its own waits. each: is taken in written order.
		return pl.children(n, f, path, st)

	case KAny:
		// The branches are interchangeable: the policy takes the first.
		pl.plan.Notes = append(pl.plan.Notes, fmt.Sprintf("%s: took branch #1 of %d (policy %s)", path, len(n.Children), pl.opts.Policy))
		return pl.walk(n.Children[0], f, path+"#1", st)

	case KOne:
		return pl.one(n, f, path, st)

	case KOpt:
		child := first(n.Children)
		need := pl.paramsIn(child, f)
		var missing []string
		for _, p := range need {
			if !pl.known(f, p) {
				missing = append(missing, p)
			}
		}
		switch {
		case len(need) == 0 || len(missing) == len(need):
			pl.plan.Notes = append(pl.plan.Notes, fmt.Sprintf("%s: skipped (its parameters are not bound)", path))
			return nil, nil
		case len(missing) > 0:
			return nil, fmt.Errorf("%s: opt: needs all of its parameters or none; missing %s", path, strings.Join(missing, ", "))
		}
		return pl.walk(child, f, path, st)

	case KRep:
		return pl.rep(n, f, path, st)

	case KSignal:
		return pl.signalRef(n, f, path, st)

	case KScenario:
		if err := pl.arm(n.Scen); err != nil {
			return nil, err
		}
		return []*Step{{Op: OpArm, Path: path, Sig: f.Sig, Node: n, Frame: f, Arm: n.Scen}}, nil
	}
	return pl.leaf(n, f, path, st)
}

// branchKey is the parameter that names an arm: the signal's `branch` yield.
func (pl *planner) branchKey(f *Frame) string {
	if f.info != nil {
		for _, y := range f.info.yields {
			if y.Kind == CBranch {
				return y.Name
			}
		}
	}
	return "branch"
}

func armName(c *Node, i int) string {
	if c.As != "" {
		return c.As
	}
	return fmt.Sprintf("#%d", i+1)
}

// performs says whether a subtree contains an event the driver performs,
// given whether something was already caused before it (a navigation after a
// caused event is that event's consequence, only observed).
func (pl *planner) performs(n *Node, caused bool) bool {
	if n == nil {
		return false
	}
	switch {
	case n.Kind == KSignal:
		t := pl.l.r.infos[n.Name]
		return t != nil && t.causes
	case n.Kind.isComposite():
		any := false
		for _, c := range n.Children {
			if pl.performs(c, caused || any) {
				any = true
			}
		}
		return any
	}
	return causedNow(n.Kind, caused)
}

// one inverts a `one:`. Over caused branches the caller's enum parameter
// picks. Over observed branches the app decides, so the run waits for
// whichever matches first, unless the caller supplied the arm (a scenario
// causes it).
func (pl *planner) one(n *Node, f *Frame, path string, st *pstate) ([]*Step, error) {
	key := pl.branchKey(f)
	var names []string
	causedBranches := false
	for i, c := range n.Children {
		names = append(names, armName(c, i))
		if pl.performs(c, st.caused) {
			causedBranches = true
		}
	}
	chosen := -1
	if v, ok := f.param(key); ok {
		for i, nm := range names {
			if nm == v.S {
				chosen = i
			}
		}
		if chosen < 0 {
			return nil, fmt.Errorf("%s: %s=%q is not an arm of this one: (%s)", path, key, v.S, strings.Join(names, " | "))
		}
	} else if causedBranches {
		return nil, fmt.Errorf("%s: choose an arm: pass --param %s=%s", path, key, strings.Join(names, "|"))
	}
	if chosen >= 0 {
		f.Branch = names[chosen]
		pl.mark(f, key)
		pl.plan.Notes = append(pl.plan.Notes, fmt.Sprintf("%s: took arm %s (parameter %s)", path, names[chosen], key))
		return pl.walk(n.Children[chosen], f, path+"#"+names[chosen], st)
	}
	// A race. Each arm is planned as if it were the one taken.
	var brs []Branch
	start := st.clone()
	after := st.clone()
	was := pl.racing
	pl.racing = true
	defer func() { pl.racing = was }()
	for i, c := range n.Children {
		bs := start.clone()
		steps, err := pl.walk(c, f, path+"#"+names[i], bs)
		if err != nil {
			return nil, err
		}
		brs = append(brs, Branch{Name: names[i], Steps: steps})
		after.caused = after.caused || bs.caused
	}
	*st = *after
	return []*Step{{Op: OpRace, Path: path, Sig: f.Sig, Node: n, Frame: f, Branches: brs}}, nil
}

// paramsIn lists the parameters a subtree needs: caller-supplied captures on
// its caused elements, and a part's derived parameters.
func (pl *planner) paramsIn(n *Node, f *Frame) []string {
	var out []string
	in := f.info
	if in == nil || n == nil {
		return nil
	}
	param := func(name string) {
		if c, ok := in.byName[name]; ok && (c.Kind == CParam || (c.Kind == CList && c.Of == CParam)) {
			out = appendUnique(out, name)
		}
	}
	walkNodes(n, func(x *Node, without bool) {
		if without {
			return
		}
		for _, c := range capturesOfNode(x) {
			param(c)
		}
		if x.Kind == KSignal {
			for _, c := range in.caps {
				if c.Derived && strings.HasPrefix(c.Name, x.Name+".") {
					out = appendUnique(out, c.Name)
				}
			}
			for _, b := range x.With {
				if b.Val != nil && b.Val.Capture != "" {
					param(b.Val.Capture)
				}
			}
		}
	})
	return out
}

// capturesOfNode lists the `$name`s an element binds or compares, in its
// query, input value, key target and state.
func capturesOfNode(n *Node) []string {
	var out []string
	add := func(v *Val) {
		if v != nil && v.Capture != "" {
			out = appendUnique(out, v.Capture)
		}
	}
	q := func(x *Query) {
		if x == nil {
			return
		}
		for _, p := range x.Parts {
			for _, pr := range p.Preds {
				add(pr.Val)
			}
		}
	}
	q(n.Query)
	q(n.In)
	add(n.Value)
	if n.State != nil {
		q(n.State.Query)
		add(n.State.Equals)
		if n.State.As != "" {
			out = appendUnique(out, n.State.As)
		}
	}
	return out
}

// interpCaptures lists the `$name`s used inside longer strings of an element.
func interpCaptures(n *Node) []string {
	var out []string
	add := func(v *Val) {
		if v != nil {
			for _, u := range v.Interp {
				out = appendUnique(out, u)
			}
		}
	}
	q := func(x *Query) {
		if x == nil {
			return
		}
		for _, p := range x.Parts {
			for _, pr := range p.Preds {
				add(pr.Val)
			}
		}
	}
	q(n.Query)
	q(n.In)
	add(n.Value)
	if n.State != nil {
		q(n.State.Query)
		add(n.State.Equals)
	}
	return out
}

// rep iterates over the list parameter's length, or `min`.
func (pl *planner) rep(n *Node, f *Frame, path string, st *pstate) ([]*Step, error) {
	child := first(n.Children)
	min := 1
	if n.Min != nil {
		min = *n.Min
	}
	count := -1
	for _, p := range pl.repLists(child, f) {
		if v, ok := f.rawParam(p); ok {
			if xs, isList := v.([]string); isList {
				count = len(xs)
				break
			}
		}
	}
	if count < 0 {
		count = min
	}
	if count < min || (n.Max != nil && count > *n.Max) {
		bound := fmt.Sprintf("at least %d", min)
		if n.Max != nil {
			bound = fmt.Sprintf("%d to %d", min, *n.Max)
		}
		return nil, fmt.Errorf("%s: rep: needs %s iterations, the parameters give %d", path, bound, count)
	}
	var out []*Step
	var iters []*Frame
	for i := 0; i < count; i++ {
		it := &Frame{Sig: f.Sig, Outer: f, Iter: i, Params: map[string]any{}, Vars: map[string]Value{}, info: f.info}
		iters = append(iters, it)
		steps, err := pl.walk(child, it, fmt.Sprintf("%s(%d)", path, i+1), st)
		if err != nil {
			return nil, err
		}
		out = append(out, steps...)
	}
	// After the rep a capture is the list of its values.
	for _, it := range iters {
		for name := range pl.bound[it] {
			pl.mark(f, name)
		}
	}
	out = append(out, &Step{Op: OpCollect, Path: path, Sig: f.Sig, Frame: f, Iters: iters})
	return out, nil
}

// repLists names the list parameters a rep's body takes.
func (pl *planner) repLists(n *Node, f *Frame) []string {
	var out []string
	for _, p := range pl.paramsIn(n, f) {
		if v, ok := f.rawParam(p); ok {
			if _, isList := v.([]string); isList {
				out = append(out, p)
			}
		}
	}
	return out
}

// signalRef inverts `signal: NAME with: {...}`: the part runs in a frame of
// its own. Its parameters come from the caller's `Part.name` parameters and
// from `with:`; a pinned read becomes a filter on the state it is read from.
func (pl *planner) signalRef(n *Node, f *Frame, path string, st *pstate) ([]*Step, error) {
	sg := pl.l.r.sigs[n.Name]
	in := pl.l.r.infos[n.Name]
	if sg == nil || in == nil {
		return nil, fmt.Errorf("%s: no signal %q", path, n.Name)
	}
	child := newFrame(n.Name, in)
	prefix := n.Name + "."
	// Parameters the caller supplies for this part, by its name.
	var keys []string
	for g := f; g != nil; g = g.Outer {
		for k := range g.Params {
			if strings.HasPrefix(k, prefix) {
				keys = append(keys, k)
			}
		}
	}
	for _, k := range keys {
		if v, ok := f.rawParam(k); ok {
			if xs, isList := v.([]string); isList && f.Iter >= 0 {
				if f.Iter < len(xs) {
					v = xs[f.Iter]
				}
			}
			child.Params[strings.TrimPrefix(k, prefix)] = v
			pl.mark(child, strings.TrimPrefix(k, prefix))
		}
	}
	var binds []Bind
	for _, b := range n.With {
		kind, _, _ := pl.l.r.lookupAny(in, b.Key)
		isInput := kind == CParam || kind == CBranch || kind == CRead || kind == CList
		switch {
		case b.Val == nil:
		case b.Val.Capture == "":
			// A literal. For a parameter or a read it is a value or a pin; for a
			// result it is an expectation, checked when the part ends.
			if isInput {
				child.Params[b.Key] = b.Val.Raw
				pl.mark(child, b.Key)
			}
		default:
			if isInput && pl.known(f, b.Val.Capture) {
				pl.mark(child, b.Key)
			}
		}
		binds = append(binds, b)
	}
	enter := &Step{Op: OpEnter, Path: path, Sig: f.Sig, Node: n, Frame: f, Child: child, CallName: n.Name, Binds: binds}
	cst := &pstate{caused: st.caused}
	body, err := pl.walk(sg.Match, child, path, cst)
	if err != nil {
		return nil, err
	}
	if cst.caused {
		st.caused = true
	}
	leave := &Step{Op: OpLeave, Path: path, Sig: f.Sig, Node: n, Frame: f, Child: child, CallName: n.Name, Binds: binds}
	for _, b := range binds {
		if b.Val != nil && b.Val.Capture != "" {
			pl.mark(f, b.Val.Capture)
		}
	}
	enter.Children = body
	return []*Step{enter, leave}, nil
}

// leaf inverts an event or a state.
func (pl *planner) leaf(n *Node, f *Frame, path string, st *pstate) ([]*Step, error) {
	markAll := func() {
		for _, c := range capturesOfNode(n) {
			pl.mark(f, c)
		}
	}
	if n.Kind == KState {
		s := &Step{Op: OpState, Path: path, Sig: f.Sig, Node: n, Frame: f, Pre: !st.caused}
		if err := pl.useCaptures(n, f, path, false); err != nil {
			return nil, err
		}
		markAll()
		return []*Step{s}, nil
	}
	if causedNow(n.Kind, st.caused) {
		switch n.Kind {
		case KSubmit, KEnd:
			return nil, fmt.Errorf("%s: `%s:` can't be performed by the CLI driver (use click or key)", path, n.Kind)
		}
		if err := pl.useCaptures(n, f, path, true); err != nil {
			return nil, err
		}
		if n.Where != nil && pl.paramsOnly(n.Where, f) {
			// A condition on a caused event constrains the parameters.
			ok, err := EvalExpr(n.Where, EvalEnv{Cap: f.lookup})
			if err != nil {
				return nil, fmt.Errorf("%s: %v", path, err)
			}
			if !ok {
				return nil, fmt.Errorf("%s: the parameters violate `where: %s`", path, n.Where.Raw)
			}
		}
		st.caused = true
		pl.seen = true
		return []*Step{{Op: OpAct, Path: path, Sig: f.Sig, Node: n, Frame: f, Caused: true}}, nil
	}
	// observed
	if n.Kind == KResponse || n.Kind == KRequest {
		if status, fault := faultStatus(n.Query); fault && !pl.racing {
			if err := pl.needScenario(n, status, path); err != nil {
				return nil, err
			}
		}
	}
	if err := pl.useCaptures(n, f, path, false); err != nil {
		return nil, err
	}
	markAll()
	return []*Step{{Op: OpObserve, Path: path, Sig: f.Sig, Node: n, Frame: f}}, nil
}

// useCaptures checks what an element needs is there. A caused element needs
// every capture it names to have a value by now. An observed one may bind
// them; captures used inside longer strings must already be bound.
func (pl *planner) useCaptures(n *Node, f *Frame, path string, caused bool) error {
	if caused {
		for _, c := range capturesOfNode(n) {
			if !pl.known(f, c) {
				return fmt.Errorf("%s: missing parameter `%s`: pass --param %s=VALUE", path, c, c)
			}
		}
	}
	for _, c := range interpCaptures(n) {
		if !pl.known(f, c) {
			return fmt.Errorf("%s: `$%s` is used before anything binds it", path, c)
		}
	}
	return nil
}

// paramsOnly says whether every capture of an expression has a supplied value
// at plan time.
func (pl *planner) paramsOnly(ex *Expr, f *Frame) bool {
	for _, c := range ex.Caps {
		if _, ok := f.lookup(c); !ok {
			return false
		}
	}
	return true
}

// needScenario makes sure a fault the pattern expects has a scenario armed to
// cause it. A scenario that takes no parameters and is armable here is armed
// for the caller (hoisted); one that needs arguments is the caller's to name.
func (pl *planner) needScenario(n *Node, status, path string) error {
	covering := pl.l.r.covering(n)
	for _, sc := range covering {
		if pl.armed[sc] {
			return nil
		}
	}
	env := pl.l.r.envs[pl.plan.Env]
	for _, sc := range covering {
		if def := pl.l.r.scens[sc]; def != nil && len(def.Params) == 0 && contains(env.Scenarios, sc) {
			pl.armed[sc] = true
			pl.plan.Hoisted = append(pl.plan.Hoisted, ScenStep{Name: sc})
			pl.plan.Notes = append(pl.plan.Notes, fmt.Sprintf("%s: armed scenario %s to cause `%s` (hoisted)", path, sc, n.Describe()))
			return nil
		}
	}
	if len(covering) == 0 {
		return fmt.Errorf("%s: `%s` (status %s): no declared scenario can cause it", path, n.Describe(), status)
	}
	return fmt.Errorf("%s: `%s` (status %s) needs a scenario to cause it: pass --scenario %s", path, n.Describe(), status, strings.Join(covering, " or "))
}
