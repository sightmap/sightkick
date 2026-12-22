package signals

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Setting up a check (dok §19): the environment's binding gets the app into
// the check's precondition and causes its conditions, and sightkick then
// verifies the precondition held. A binding is opaque; the verification is what
// makes a hook that stopped working an error and not a vacuous pass.

// SetupResult is what setting a check up produced.
type SetupResult struct {
	// Captures are what the precondition yields, by the name a check reads
	// them with.
	Captures map[string]Value
	// Carry is the query the conditions put on the page's URL.
	Carry url.Values
	// Problems are the reasons the check can't be driven; each is the check's
	// error, never its failure.
	Problems []Problem
	// Notes say what each binding did.
	Notes []string
	// rules is true when driver rules were installed (Teardown removes them).
	rules bool
}

// DefaultEnv is the environment a check runs in when it names none.
const DefaultEnv = "test-cli"

// EnvOf is the environment a check runs in: its own `env:`, else the default.
func (l *Loaded) EnvOf(c *Check) string {
	if c.Env != "" {
		return c.Env
	}
	return DefaultEnv
}

// Teardown removes what Setup added outside the page (driver rules), so one
// check's fault doesn't leak into the next.
func (r *Runner) Teardown(s *SetupResult) {
	if s == nil || !s.rules {
		return
	}
	if ic, ok := r.B.(Interceptor); ok {
		_ = ic.InterceptClear()
	}
	s.rules = false
}

func (r *Runner) setupProblem(element, want, saw string) Problem {
	return Problem{Phase: "setup", Element: element, Want: want, Saw: saw}
}

// Setup resets the app, establishes the precondition `given` ("" for none) with
// the environment's binding, causes each condition, and verifies the
// precondition. It never drives the check. The page is left where the drive
// starts.
func (r *Runner) Setup(envName, given string, conds []*CondUse) *SetupResult {
	r.defaults()
	res := &SetupResult{Captures: map[string]Value{}, Carry: url.Values{}}
	l := r.L
	env := l.r.envs[envName]
	if env == nil {
		res.Problems = append(res.Problems, r.setupProblem("environment "+envName, "an environment declared under `environments:`", ""))
		return res
	}
	fail := func(p Problem) *SetupResult { res.Problems = append(res.Problems, p); return res }

	if err := r.B.ClearStorage(); err != nil {
		return fail(r.setupProblem("reset the app", "clear storage", err.Error()))
	}
	if r.Viewport != nil {
		if err := r.B.Resize(r.Viewport.W, r.Viewport.H); err != nil {
			return fail(r.setupProblem("reset the app", "resize the viewport", err.Error()))
		}
	}

	// The chain of bindings that reaches the precondition: an app hook, then
	// procedures. It runs on a healthy app: a fault must not break the very
	// load that establishes the state.
	var links []link
	if given != "" {
		var why string
		if links, why = l.r.chain(env, given); why != "" {
			return fail(r.setupProblem("precondition "+given, "a binding in "+env.Name, why))
		}
	}
	for _, cu := range conds {
		if env.Condition[cu.Name] == nil {
			return fail(r.setupProblem("condition "+cu.Describe(), fmt.Sprintf("a binding for condition %s in %s", cu.Name, env.Name), "environment has none: lint's runnability table says so"))
		}
	}
	r.Carry = nil
	if err := r.loadPage(env, links, res); err != nil {
		return fail(r.setupProblem("precondition "+given, "establish it with the binding of "+env.Name, err.Error()))
	}
	for _, lk := range links[min(1, len(links)):] {
		if p := r.runProcedure(env, lk, res); p != nil {
			return fail(*p)
		}
	}
	// Verify what the bindings were meant to achieve.
	if given != "" {
		if p := r.verifyHolds(env, given, res); p != nil {
			return fail(*p)
		}
		// What no state shows, the binding says (nearer links win). Only the
		// given precondition's own such yields: a procedure's source binding can
		// carry yields of its own, which are neither the target's nor allowed to
		// replace what the target's states just read off the page.
		for _, y := range l.r.Supplied(given) {
			for _, lk := range links {
				if v, ok := lk.Binding.Yields[y]; ok {
					res.Captures[y] = str(v)
					res.Notes = append(res.Notes, fmt.Sprintf("%s supplies %s", lk.Name, y))
				}
			}
		}
	}

	// Then cause the conditions. A hook the app reads at load (`url:`, `launch:`)
	// is carried by the drive's own load, or by a reload the runner makes before
	// it starts; an endpoint or the driver acts now.
	for _, cu := range conds {
		b := env.Condition[cu.Name]
		switch b.Kind {
		case BURL, BLaunch:
			q, err := r.conditionQuery(b, cu)
			if err != nil {
				return fail(r.setupProblem("condition "+cu.Describe(), "bind the condition", err.Error()))
			}
			for k, vs := range q {
				res.Carry[k] = vs
			}
			res.Notes = append(res.Notes, fmt.Sprintf("condition %s: %s %s", cu.Describe(), b.Kind, q.Encode()))
		case BHTTP:
			f, ok := r.B.(Fetcher)
			if !ok {
				return fail(r.setupProblem("condition "+cu.Describe(), "call the endpoint", "an `http:` binding needs a web session: "+env.Name+" can't make the call"))
			}
			method, path, body, err := r.httpCall(b, cu)
			if err != nil {
				return fail(r.setupProblem("condition "+cu.Describe(), "bind the condition", err.Error()))
			}
			st, err := f.Fetch(method, path, body)
			if err != nil || st >= 400 {
				saw := fmt.Sprint("status ", st)
				if err != nil {
					saw = err.Error()
				}
				return fail(r.setupProblem("condition "+cu.Describe(), method+" "+path+" to answer 2xx", saw))
			}
			res.Notes = append(res.Notes, fmt.Sprintf("condition %s: %s %s → %d", cu.Describe(), method, path, st))
		case BDriver:
			ic, ok := r.B.(Interceptor)
			if !ok {
				return fail(r.setupProblem("condition "+cu.Describe(), "intercept the request", ErrNoIntercept.Error()+" (this session can't intercept)"))
			}
			rule, err := r.interceptRule(b, cu)
			if err != nil {
				return fail(r.setupProblem("condition "+cu.Describe(), "bind the condition", err.Error()))
			}
			id, err := ic.Intercept(rule)
			if err != nil {
				return fail(r.setupProblem("condition "+cu.Describe(), "intercept "+rule.Request, err.Error()))
			}
			res.rules = true
			res.Notes = append(res.Notes, fmt.Sprintf("condition %s: intercept %s (%s)", cu.Describe(), rule.Request, id))
		default:
			return fail(r.setupProblem("condition "+cu.Describe(), "bind the condition", fmt.Sprintf("a %s binding can't cause a condition", b.Kind)))
		}
	}
	// On a device a reload is a relaunch, which starts a new server instance: the
	// launch parameters that established the state go with it.
	if env.Platform == PlatformIOS && len(res.Carry) > 0 && len(links) > 0 && links[0].Binding.Kind == BLaunch {
		for _, k := range links[0].Binding.LaunchOrder {
			if v, err := r.expand(links[0].Binding.Launch[k], nil, false); err == nil && res.Carry.Get(k) == "" {
				res.Carry.Set(k, v)
			}
		}
	}
	r.Carry = res.Carry
	return res
}

// expand fills a binding's template: `{{param}}`, `{{path(param)}}` and
// `{{method(param)}}` from the condition's values and the corpus. In a URL the
// substituted values are query-escaped.
func (r *Runner) expand(s string, cu *CondUse, escape bool) (string, error) {
	var err error
	out := bindTplRe.ReplaceAllStringFunc(s, func(m string) string {
		inner := strings.TrimSpace(bindTplRe.FindStringSubmatch(m)[1])
		val := ""
		switch {
		case identOnlyRe.MatchString(inner):
			if cu == nil {
				err = fmt.Errorf("`%s` has no condition to read it from", m)
				return m
			}
			v, ok := cu.Values[inner]
			if !ok {
				err = fmt.Errorf("`%s`: condition %s has no parameter %q", m, cu.Name, inner)
				return m
			}
			val = v
		case tplCallRe.MatchString(inner):
			cm := tplCallRe.FindStringSubmatch(inner)
			if cu == nil {
				err = fmt.Errorf("`%s` has no condition to read it from", m)
				return m
			}
			req := cu.Values[cm[2]]
			route, ok := r.L.r.corpusRoutes[req]
			if !ok {
				err = fmt.Errorf("`%s`: %q is not a request in the corpus", m, req)
				return m
			}
			if cm[1] == "path" {
				val = routePrefix(route)
			} else {
				val = r.L.r.corpusMethods[req]
			}
		default:
			err = fmt.Errorf("`%s` is not a parameter, path(parameter) or method(parameter)", m)
			return m
		}
		if escape {
			return url.QueryEscape(val)
		}
		return val
	})
	return out, err
}

// conditionQuery is the query a `url:` or `launch:` condition binding adds to
// the page load.
func (r *Runner) conditionQuery(b *Binding, cu *CondUse) (url.Values, error) {
	if b.Kind == BLaunch {
		q := url.Values{}
		for _, k := range b.LaunchOrder {
			v, err := r.expand(b.Launch[k], cu, false)
			if err != nil {
				return nil, err
			}
			q.Set(k, v)
		}
		return q, nil
	}
	raw, err := r.expand(b.URL, cu, true)
	if err != nil {
		return nil, err
	}
	return url.ParseQuery(strings.TrimPrefix(raw, "?"))
}

func (r *Runner) httpCall(b *Binding, cu *CondUse) (method, path, body string, err error) {
	if path, err = r.expand(b.Path, cu, false); err != nil {
		return
	}
	if body, err = r.expand(b.Body, cu, false); err != nil {
		return
	}
	return b.Method, path, body, nil
}

func (r *Runner) interceptRule(b *Binding, cu *CondUse) (InterceptRule, error) {
	req, err := r.expand(b.Intercept, cu, false)
	if err != nil {
		return InterceptRule{}, err
	}
	rule := InterceptRule{Request: req, Abort: b.Abort}
	for _, f := range []struct {
		raw string
		dst *int
		k   string
	}{{b.Status, &rule.Status, "status"}, {b.Delay, &rule.DelayMs, "delay"}, {b.Nth, &rule.Nth, "nth"}} {
		if f.raw == "" {
			continue
		}
		v, err := r.expand(f.raw, cu, false)
		if err != nil {
			return rule, err
		}
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return rule, fmt.Errorf("`%s: %s` is not a whole number", f.k, v)
		}
		// A templated nth is only known here, so lint could not check it. 0
		// and below would silently fault every request instead of one.
		if f.k == "nth" && n < 1 {
			return rule, fmt.Errorf("`nth: %s` counts from 1", v)
		}
		*f.dst = n
	}
	return rule, nil
}

// loadPage loads the page the first binding of the chain describes, carrying
// the conditions' query, and calls an `http:` endpoint when that is the hook.
func (r *Runner) loadPage(env *Environment, links []link, res *SetupResult) error {
	base := strings.TrimRight(r.Base, "/")
	q := url.Values{}
	path := "/"
	var first *Binding
	if len(links) > 0 {
		first = links[0].Binding
	}
	switch {
	case first == nil:
	case first.Kind == BURL:
		raw, err := r.expand(first.URL, nil, true)
		if err != nil {
			return err
		}
		p, rawq, _ := strings.Cut(raw, "?")
		path = p
		pq, err := url.ParseQuery(rawq)
		if err != nil {
			return err
		}
		q = pq
	case first.Kind == BLaunch:
		for _, k := range first.LaunchOrder {
			v, err := r.expand(first.Launch[k], nil, false)
			if err != nil {
				return err
			}
			q.Set(k, v)
		}
	}
	target := base + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	if err := r.B.Navigate(target); err != nil {
		return err
	}
	res.Notes = append(res.Notes, "loaded "+target)
	if first != nil && first.Kind == BHTTP {
		f, ok := r.B.(Fetcher)
		if !ok {
			return fmt.Errorf("an `http:` binding needs a web session: %s can't make the call", env.Name)
		}
		body, err := r.expand(first.Body, nil, false)
		if err != nil {
			return err
		}
		pth, err := r.expand(first.Path, nil, false)
		if err != nil {
			return err
		}
		st, err := f.Fetch(first.Method, pth, body)
		if err != nil {
			return err
		}
		if st >= 400 {
			return fmt.Errorf("%s %s answered %d", first.Method, pth, st)
		}
		res.Notes = append(res.Notes, fmt.Sprintf("%s %s → %d", first.Method, pth, st))
		// The page shows what the app held when it loaded: load it again.
		if err := r.B.Navigate(target); err != nil {
			return err
		}
	}
	return nil
}

// runProcedure performs a `procedure:` binding's signals through the app's UI.
func (r *Runner) runProcedure(env *Environment, lk link, res *SetupResult) *Problem {
	b := lk.Binding
	var kids []*Node
	for _, st := range b.Steps {
		kids = append(kids, &Node{Pos: st.Pos, Kind: KSignal, Name: st.Name, With: r.L.r.procWith(b, st)})
	}
	root := &Node{Pos: b.Pos, Kind: KSeq, Children: kids}
	plan, err := InvertDrive(r.L, "establish "+lk.Name, root, Options{Env: env.Name})
	if err != nil {
		p := r.setupProblem("precondition "+lk.Name, "perform "+describeProc(b), err.Error())
		return &p
	}
	tr := r.Run(plan)
	if !tr.OK {
		p := r.setupProblem("precondition "+lk.Name, "perform "+describeProc(b), failureText(tr))
		return &p
	}
	res.Notes = append(res.Notes, "performed "+describeProc(b))
	return nil
}

func describeProc(b *Binding) string {
	var ns []string
	for _, s := range b.Steps {
		ns = append(ns, s.Name)
	}
	return strings.Join(ns, ", ")
}

func failureText(tr *Trace) string {
	f := tr.Failure
	if f == nil {
		return "failed"
	}
	s := f.Signal + ": " + f.Element
	if f.Want != "" {
		s += ": want " + f.Want
	}
	if f.Saw != "" {
		s += "; saw " + f.Saw
	}
	if f.Want == "" && f.Saw == "" {
		s += ": " + f.Message
	}
	return s
}

// verifyHolds checks every state the precondition holds, in order, and takes
// what it yields. The first state that doesn't hold is named.
func (r *Runner) verifyHolds(env *Environment, given string, res *SetupResult) *Problem {
	holds := r.L.r.Holds(given)
	if len(holds) == 0 {
		return nil
	}
	root := &Node{Kind: KSeq, Children: holds}
	plan, err := InvertDrive(r.L, "precondition "+given, root, Options{Env: env.Name, Verify: true})
	if err != nil {
		p := Problem{Phase: "precondition", Element: given, Want: "verify what it holds", Saw: err.Error()}
		return &p
	}
	tr := r.Run(plan)
	if !tr.OK {
		f := tr.Failure
		p := Problem{Phase: "precondition", Element: given}
		if f != nil {
			p.Want, p.Saw = f.Want, f.Saw
			if p.Want == "" {
				p.Want = f.Element
			}
			if p.Saw == "" {
				p.Saw = f.Message
			}
		}
		return &p
	}
	for name, capName := range r.L.r.pcYields(given) {
		if v, ok := plan.Frame.lookup(capName); ok {
			res.Captures[name] = v
		}
	}
	res.Notes = append(res.Notes, "precondition "+given+" holds")
	return nil
}
