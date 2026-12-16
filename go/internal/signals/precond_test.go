package signals

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Preconditions, conditions, bindings and the runnability table (dok §19), on
// testdata/run/precond.yaml. Nothing here needs a browser: the backends are
// scripted.

// ---------------------------------------------------------------------------
// a backend whose page shows what a script says

// pageBackend is a fakeBackend whose rows depend on the URL it last loaded, like
// an app whose hook picks the data. The test scripts what each URL shows.
type pageBackend struct {
	*fakeBackend
	url   string
	pages map[string]func(q string) []map[string]string
	// fetches and rules record what bindings asked for.
	fetches []string
	rules   []InterceptRule
	// asked lists the queries `expect` was asked, in order.
	asked []string
	// noIntercept makes `intercept` an unknown subcommand, as an old sightmap does.
	noIntercept bool
	cleared     int
}

func newPageBackend() *pageBackend {
	f := &fakeBackend{}
	return &pageBackend{fakeBackend: f, pages: map[string]func(string) []map[string]string{}}
}

func (b *pageBackend) Navigate(u string) error {
	b.url = u
	return b.fakeBackend.Navigate(u)
}
func (b *pageBackend) Load(u string) error {
	b.url = u
	return b.fakeBackend.Load(u)
}

func (b *pageBackend) Page() (PageInfo, error) { return PageInfo{URL: b.url}, nil }

func (b *pageBackend) Fetch(method, path, body string) (int, error) {
	b.fetches = append(b.fetches, method+" "+path+" "+body)
	return 200, nil
}

func (b *pageBackend) Intercept(r InterceptRule) (string, error) {
	if b.noIntercept {
		return "", ErrNoIntercept
	}
	b.rules = append(b.rules, r)
	return fmt.Sprintf("icpt-%d", len(b.rules)), nil
}
func (b *pageBackend) InterceptClear() error { b.cleared++; return nil }

// shows scripts the rows a query matches once the page URL contains substr.
func (b *pageBackend) shows(substr string, rows func(q string) []map[string]string) {
	b.pages[substr] = rows
}

func (b *pageBackend) lookup(q string) []map[string]string {
	best := ""
	for sub := range b.pages {
		if strings.Contains(b.url, sub) && len(sub) >= len(best) {
			best = sub
		}
	}
	if best == "" {
		return nil
	}
	return b.pages[best](q)
}

// seedList is what todo's page shows on the seed: the list loaded, four rows.
func seedList(q string) []map[string]string {
	switch {
	case strings.HasPrefix(q, "ListStatus"):
		return nil
	case strings.HasPrefix(q, "FilterBar"):
		return []map[string]string{{}}
	case strings.HasPrefix(q, "TodoItem"):
		return []map[string]string{
			{"id": "seed-1", "text": "Buy oat milk", "completed": "false"},
			{"id": "seed-2", "text": "Water the ferns", "completed": "true"},
		}
	}
	return nil
}

// rowMatchesQuery says whether a scripted row satisfies the `[prop="value"]`
// predicates written in a query.
func rowMatchesQuery(q string, row map[string]string) bool {
	parsed := parseLiteralQuery(q, QComponent)
	if parsed == nil || len(parsed.Parts) == 0 {
		return true
	}
	for _, pr := range parsed.Parts[len(parsed.Parts)-1].Preds {
		have, ok := row[pr.Prop]
		if !cmpPred(pr.Op, have, ok, pr.Val.Raw, pr.CI) {
			return false
		}
	}
	return true
}

func (b *pageBackend) wire() {
	b.fakeBackend.rows = func(q string, props []string) []map[string]string { return b.lookup(q) }
	// expect: judge a query with --prop conditions against the scripted rows.
	b.fakeBackend.expect = func(q string, o ExpectOpts) ExpectResult {
		b.asked = append(b.asked, q)
		if q == "" {
			return ExpectResult{OK: true} // `at:`
		}
		rows := b.lookup(strings.SplitN(q, "[", 2)[0])
		// The scripted rows know their properties: keep the ones the query's
		// predicates ([status="loading"]) accept.
		var kept []map[string]string
		for _, row := range rows {
			if rowMatchesQuery(q, row) {
				kept = append(kept, row)
			}
		}
		rows = kept
		if o.Gone {
			if len(rows) == 0 {
				return ExpectResult{OK: true}
			}
			return ExpectResult{Msg: "still present"}
		}
		if len(rows) == 0 {
			return ExpectResult{Msg: "no sightmap components matched " + q}
		}
		return ExpectResult{OK: true}
	}
}

func runnerFor(t *testing.T, name string, b *pageBackend) (*Loaded, *Runner) {
	t.Helper()
	l := loadRun(t, name)
	b.wire()
	return l, newRunnerOn(l, b, b.fakeBackend)
}

// ---------------------------------------------------------------------------
// reading and resolving

func TestPreconditionsResolve(t *testing.T) {
	l := loadRun(t, "precond")
	if len(l.Doc.Preconditions) != 4 || len(l.Doc.Conditions) != 2 {
		t.Fatalf("%d preconditions, %d conditions", len(l.Doc.Preconditions), len(l.Doc.Conditions))
	}
	// extends: what holds is the parent's states first, then the child's.
	holds := l.r.Holds("HasOpenTodo")
	if len(holds) != 4 || holds[0].State.Form != SAt || holds[3].State.Query.Raw != "TodoItem[completed=false][id=$id][text=$text]" {
		t.Errorf("holds = %d states, first %v", len(holds), holds[0].State)
	}
	if y := l.r.pcYields("HasOpenTodo"); y["id"] != "id" || y["text"] != "text" {
		t.Errorf("yields = %v", y)
	}
	// A check's `given:` puts the captures in scope for its drive and expect.
	chk := l.CheckNamed("row-stays")
	if chk == nil || chk.Given != "HasOpenTodo" {
		t.Fatalf("%+v", chk)
	}
}

func TestConditionSubstitutionKeepsRanges(t *testing.T) {
	l := loadRun(t, "precond")
	chk := l.CheckNamed("add-fails")
	if len(chk.Condition) != 1 {
		t.Fatalf("%+v", chk.Condition)
	}
	obs := chk.Condition[0].Observed
	if obs == nil || obs.Kind != KResponse || obs.Query.Raw != "AddTodo[status>=500]" {
		t.Fatalf("observed = %+v", obs)
	}
	if p := obs.Query.Parts[0].Preds[0]; p.Op != ">=" || p.Val.Raw != "500" {
		t.Errorf("the range was lost: %+v", p)
	}
	// Two parameters: the request and the number.
	slow := l.CheckNamed("slow-list").Condition[0]
	if slow.Observed.Query.Raw != "ListTodos[duration>=2000]" {
		t.Errorf("latency observed = %q", slow.Observed.Query.Raw)
	}
}

func lintSrc(t *testing.T, files map[string]string) *Report {
	t.Helper()
	return lintFiles(t, files)
}

func TestPreconditionDiagnostics(t *testing.T) {
	base := `
signals:
  - name: Add
    match: {click: AddButton}
`
	cases := []struct{ name, src, code, has string }{
		{"unknown extends", base + "preconditions:\n  - name: A\n    extends: OnLst\n    holds: [{state: FilterBar}]\n  - name: OnList\n    holds: [{state: FilterBar}]\n", "resolve.precondition", `did you mean "OnList"`},
		{"extends cycle", base + "preconditions:\n  - name: A\n    extends: B\n    holds: [{state: FilterBar}]\n  - name: B\n    extends: A\n    holds: [{state: FilterBar}]\n", "precondition.cycle", "A → B → A"},
		{"unknown component in holds", base + "preconditions:\n  - name: A\n    holds: [{state: FilterBr}]\n", "resolve.component", `did you mean "FilterBar"`},
		{"yield of an unbound capture", base + "preconditions:\n  - name: A\n    holds: [{state: FilterBar}]\n    yields: {id: $id}\n", "yield.unbound", "never bind"},
		{"holds a view that doesn't exist", base + "preconditions:\n  - name: A\n    holds: [{at: TodoLst}]\n", "resolve.view", `did you mean "TodoList"`},
		{"no holds", base + "preconditions:\n  - name: A\n", "precondition.holds", "needs `holds:`"},
		{"duplicate", base + "preconditions:\n  - name: A\n    holds: [{state: FilterBar}]\n  - name: A\n    holds: [{state: FilterBar}]\n", "decl.duplicate", "duplicate precondition"},
		{"given unknown", base + "preconditions:\n  - name: OnList\n    holds: [{state: FilterBar}]\nchecks:\n  - name: c\n    given: OnLst\n    drive: {signal: Add}\n", "resolve.precondition", `did you mean "OnList"`},
		{"condition unknown", base + "conditions:\n  - name: fail\n    params: [request]\n    observed: {response: '{{request}}[status>=500]'}\nchecks:\n  - name: c\n    condition: {fial: {request: AddTodo}}\n    drive: {signal: Add}\n", "resolve.condition", `did you mean "fail"`},
		{"condition missing argument", base + "conditions:\n  - name: fail\n    params: [request]\n    observed: {response: '{{request}}[status>=500]'}\nchecks:\n  - name: c\n    condition: {fail: {}}\n    drive: {signal: Add}\n", "condition.args", `needs parameter "request"`},
		{"condition unknown request", base + "conditions:\n  - name: fail\n    params: [request]\n    observed: {response: '{{request}}[status>=500]'}\nchecks:\n  - name: c\n    condition: {fail: {request: AddTod}}\n    drive: {signal: Add}\n", "resolve.request", `did you mean "AddTodo"`},
		{"condition template", base + "conditions:\n  - name: fail\n    params: [request]\n    observed: {response: '{{reqest}}[status>=500]'}\n", "condition.template", `did you mean "request"`},
		{"condition without observed", base + "conditions:\n  - name: fail\n    params: [request]\n", "condition.observed", "needs `observed:`"},
		{"binding for unknown precondition", base + "preconditions:\n  - name: OnList\n    holds: [{state: FilterBar}]\nenvironments:\n  t:\n    causes: [click]\n    establish:\n      OnLst: {url: '/'}\n", "binding.unknown", `did you mean "OnList"`},
		{"binding for unknown condition", base + "conditions:\n  - name: fail\n    params: [request]\n    observed: {response: '{{request}}[status>=500]'}\nenvironments:\n  t:\n    causes: [click]\n    condition:\n      fial: {url: '?x=1'}\n", "binding.unknown", `did you mean "fail"`},
		{"binding template names no parameter", base + "conditions:\n  - name: fail\n    params: [request]\n    observed: {response: '{{request}}[status>=500]'}\nenvironments:\n  t:\n    causes: [click]\n    condition:\n      fail: {url: '?fail={{pth(request)}}'}\n", "binding.template", "not a parameter or `path(parameter)`"},
		{"binding two kinds", base + "preconditions:\n  - name: OnList\n    holds: [{state: FilterBar}]\nenvironments:\n  t:\n    causes: [click]\n    establish:\n      OnList: {url: '/', launch: {a: b}}\n", "binding.kind", "one kind"},
		{"launch on the web", base + "preconditions:\n  - name: OnList\n    holds: [{state: FilterBar}]\nenvironments:\n  t:\n    causes: [click]\n    establish:\n      OnList: {launch: {a: b}}\n", "binding.launch", "drives the web"},
		{"url on a device", base + "preconditions:\n  - name: OnList\n    holds: [{state: FilterBar}]\nenvironments:\n  t:\n    platform: ios\n    causes: [click]\n    establish:\n      OnList: {url: '/'}\n", "binding.url", "has no URL"},
		{"driver can't establish", base + "preconditions:\n  - name: OnList\n    holds: [{state: FilterBar}]\nenvironments:\n  t:\n    causes: [click]\n    establish:\n      OnList: {driver: {intercept: AddTodo, status: 500}}\n", "binding.kind", "can't establish"},
		{"procedure causing a condition", base + "conditions:\n  - name: fail\n    params: [request]\n    observed: {response: '{{request}}[status>=500]'}\nenvironments:\n  t:\n    causes: [click]\n    condition:\n      fail: {procedure: Add, from: X}\n", "binding.kind", "a condition is caused"},
		{"driver unknown request", base + "conditions:\n  - name: fail\n    params: [request]\n    observed: {response: '{{request}}[status>=500]'}\nenvironments:\n  t:\n    causes: [click]\n    condition:\n      fail: {driver: {intercept: AddTod, status: 500}}\n", "resolve.request", `did you mean "AddTodo"`},
		{"procedure unknown signal", base + "preconditions:\n  - name: A\n    holds: [{state: FilterBar}]\n  - name: B\n    holds: [{state: FilterBar}]\nenvironments:\n  t:\n    causes: [click]\n    establish:\n      B: {procedure: Ad, from: A}\n", "resolve.signal", `did you mean "Add"`},
		{"procedure without from", base + "preconditions:\n  - name: A\n    holds: [{state: FilterBar}]\nenvironments:\n  t:\n    causes: [click]\n    establish:\n      A: {procedure: Add}\n", "binding.procedure", "`from: NAME`"},
		{"removed scenarios", base + "scenarios:\n  - name: s\n", "top.removed", "replaced by `conditions:`"},
		{"removed fixtures", base + "fixtures:\n  seed: {}\n", "top.removed", "seed data is the app's"},
		{"removed fixture on a check", base + "checks:\n  - name: c\n    fixture: seed\n    drive: {signal: Add}\n", "check.removed", "say `given:`"},
		{"removed scenario on a check", base + "checks:\n  - name: c\n    scenario: {fail: x}\n    drive: {signal: Add}\n", "check.removed", "say `condition:`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rep := lintSrc(t, map[string]string{"x.yaml": "version: 1\n" + c.src})
			found := false
			for _, d := range rep.Diagnostics {
				if d.Code == c.code && strings.Contains(d.Message+"\n"+d.Hint, c.has) {
					found = true
				}
			}
			if !found {
				t.Errorf("want %s containing %q, got:\n%s", c.code, c.has, formatAll(rep))
			}
		})
	}
}

// ---------------------------------------------------------------------------
// inline expect and without

func TestInlineExpectAndWithoutParse(t *testing.T) {
	l := loadRun(t, "precond")
	chk := l.CheckNamed("row-stays")
	if chk.Expect == nil || chk.Expect.Kind != KState {
		t.Fatalf("expect = %+v", chk.Expect)
	}
	rep := lintSrc(t, map[string]string{"x.yaml": `
version: 1
signals:
  - name: Add
    match: {click: AddButton}
checks:
  - name: inline
    drive: {signal: Add}
    expect:
      seq:
        - response: 'AddTodo[status=201]'
        - state: 'ItemCount[count=$n]'
          within: 1s
    without:
      - signal: Add
      - {message: '*', where: level == exception}
      - {request: 'ListTodos[status>=500]'}
`})
	if HasErrors(rep.Diagnostics) {
		t.Fatalf("%s", formatAll(rep))
	}
}

// An inline expect is judged by the one evaluation path signals use.
func TestInlineExpectIsJudgedLikeASignal(t *testing.T) {
	l := loadRun(t, "precond")
	chk := &Check{Name: "inline", Expect: l.CheckNamed("empty-says-so").Expect}
	good := rec(addTrace(t), ob("ItemCount", 200, row("count", "1")), ob("ItemCount", 400, row("count", "1")))
	if j := l.Judge(chk, good); len(j.Problems) != 0 || j.Matches != 1 {
		t.Fatalf("%+v", j)
	}
	bad := rec(addTrace(t), ob("ItemCount", 200, row("count", "2")), ob("ItemCount", 400, row("count", "2")))
	j := l.Judge(chk, bad)
	if len(j.Problems) != 1 || j.Problems[0].Phase != "expect" || j.Problems[0].Unjudged {
		t.Fatalf("%+v", j.Problems)
	}
	// A capture the given: yielded is in scope for the pattern.
	scoped := &Check{Name: "scoped", Expect: l.CheckNamed("row-stays").Expect}
	rows := rec(addTrace(t), ob("TodoItem", 200, row("id", "seed-1", "text", "x", "completed", "false")), ob("TodoItem", 400, row("id", "seed-1", "text", "x", "completed", "false")))
	if j := l.JudgeWith(scoped, rows, map[string]Value{"id": str("seed-1")}); len(j.Problems) != 0 {
		t.Errorf("the row the precondition captured is there: %+v", j.Problems)
	}
	if j := l.JudgeWith(scoped, rows, map[string]Value{"id": str("seed-9")}); len(j.Problems) != 1 {
		t.Errorf("another row is not: %+v", j.Problems)
	}
	// An inline `without:` pattern fires.
	w := &Check{Name: "w", Without: []*Node{{Kind: KResponse, Query: parseLiteralQuery("AddTodo[status=201]", QRequest)}}}
	if j := l.Judge(w, rec(addTrace(t))); len(j.Problems) != 1 || j.Problems[0].Phase != "without" {
		t.Errorf("an AddTodo 201 happened: %+v", j.Problems)
	}
}

// ---------------------------------------------------------------------------
// setting a check up: verify the precondition

func TestPreconditionVerifiedAndCaptured(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "precond", b)
	b.shows("fixture=seed", seedList)
	chk := l.CheckNamed("row-stays")
	su := r.Setup("test-url", chk.Given, chk.Condition)
	if len(su.Problems) != 0 {
		t.Fatalf("problems: %+v", su.Problems)
	}
	if su.Captures["id"].S != "seed-1" || su.Captures["text"].S != "Buy oat milk" {
		t.Errorf("captures = %+v", su.Captures)
	}
	// The binding ran first: the page was loaded with the app's hook.
	if b.url != "http://app/?fixture=seed" {
		t.Errorf("url = %q", b.url)
	}
}

func TestPreconditionNotMetIsAnErrorNamingTheState(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "precond", b)
	// The hook silently did nothing: the page shows no rows.
	b.shows("fixture=seed", func(q string) []map[string]string {
		if strings.HasPrefix(q, "FilterBar") {
			return []map[string]string{{}}
		}
		return nil
	})
	chk := l.CheckNamed("row-stays")
	su := r.Setup("test-url", chk.Given, chk.Condition)
	if len(su.Problems) != 1 {
		t.Fatalf("want one problem: %+v", su.Problems)
	}
	p := su.Problems[0]
	if p.Phase != "precondition" || p.Element != "HasOpenTodo" {
		t.Errorf("%+v", p)
	}
	has(t, p.Format(), "precondition not met: HasOpenTodo")
	has(t, p.Want+p.Saw, "TodoItem")
	// An error, not a fail: the check never passes.
	if st := checkStatus(su.Problems, ""); st != StatusError {
		t.Errorf("status = %s", st)
	}
	if st := checkStatus(su.Problems, "known bug"); st != StatusError {
		t.Errorf("an xfail check with an unmet precondition is still an error: %s", st)
	}
}

func TestPreconditionNegatedStateFails(t *testing.T) {
	b := newPageBackend()
	_, r := runnerFor(t, "precond", b)
	// The list is still loading: OnList says it must not be.
	b.shows("fixture=seed", func(q string) []map[string]string {
		switch {
		case strings.HasPrefix(q, "ListStatus"):
			return []map[string]string{{"status": "loading"}}
		case strings.HasPrefix(q, "FilterBar"):
			return []map[string]string{{}}
		}
		return nil
	})
	b.fakeBackend.expect = func(q string, o ExpectOpts) ExpectResult {
		if o.Gone && strings.HasPrefix(q, "ListStatus") {
			return ExpectResult{Msg: "still showing ListStatus[status=loading]"}
		}
		return ExpectResult{OK: true}
	}
	su := r.Setup("test-url", "OnList", nil)
	if len(su.Problems) != 1 || su.Problems[0].Phase != "precondition" {
		t.Fatalf("%+v", su.Problems)
	}
	has(t, su.Problems[0].Want+su.Problems[0].Saw, "ListStatus")
}

func TestExtendsRunsTheParentsStatesFirst(t *testing.T) {
	b := newPageBackend()
	_, r := runnerFor(t, "precond", b)
	b.shows("fixture=empty", func(q string) []map[string]string {
		switch {
		case strings.HasPrefix(q, "ListStatus"):
			return []map[string]string{{"status": "empty"}}
		case strings.HasPrefix(q, "FilterBar"):
			return []map[string]string{{}}
		}
		return nil
	})
	su := r.Setup("test-url", "EmptyList", nil)
	if len(su.Problems) != 0 {
		t.Fatalf("%+v", su.Problems)
	}
	// FilterBar (OnList's) was asked about before ListStatus[status=empty] (EmptyList's).
	joined := strings.Join(b.asked, " ")
	if !strings.Contains(joined, "FilterBar") || strings.Index(joined, "FilterBar") > strings.LastIndex(joined, "ListStatus[status=") {
		t.Errorf("the parent's states come first: %s", joined)
	}
}

// ---------------------------------------------------------------------------
// conditions: caused by the binding, verified in the drive's record

func TestConditionBindingsBuildTheHook(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "precond", b)
	b.shows("fixture=seed", seedList)
	chk := l.CheckNamed("add-fails")
	su := r.Setup("test-url", chk.Given, chk.Condition)
	if len(su.Problems) != 0 {
		t.Fatalf("%+v", su.Problems)
	}
	// The precondition is established and verified on a healthy app: the load
	// carries the app's hook only. The condition's query is what the drive's
	// load (or the reload before it) carries; path(request) is the corpus route.
	if b.url != "http://app/?fixture=seed" {
		t.Errorf("the establishing load carries the precondition's hook only: %s", b.url)
	}
	if r.Carry.Get("fail") != "/api/todos" || su.Carry.Get("fail") != "/api/todos" {
		t.Errorf("carry = %v", r.Carry)
	}
	// A route with a `:id` segment is its literal prefix.
	cu, err := l.ParseCondition("fail:UpdateTodo")
	if err != nil {
		t.Fatal(err)
	}
	q, err := r.conditionQuery(l.r.envs["test-url"].Condition["fail"], cu)
	if err != nil || q.Get("fail") != "/api/todos/" {
		t.Errorf("fail for UpdateTodo = %v %v", q, err)
	}
}

func TestConditionVerifiedInTheRecord(t *testing.T) {
	l := loadRun(t, "precond")
	chk := l.CheckNamed("add-fails")
	// The 500 happened: the condition is met.
	met := rec(append(addTrace(t), resp(150, "AddTodo", "POST /api/todos → 500", row("status", "500"))))
	if j := l.Judge(chk, met); len(j.Problems) != 0 {
		t.Fatalf("%+v", j.Problems)
	}
	// The hook did nothing: the add succeeded, so the drive never met the fault.
	unmet := rec(addTrace(t))
	j := l.Judge(chk, unmet)
	if len(j.Problems) != 1 || j.Problems[0].Phase != "condition" {
		t.Fatalf("%+v", j.Problems)
	}
	p := j.Problems[0]
	has(t, p.Format(), "condition not met: fail(request=AddTodo)")
	has(t, p.Want, "AddTodo[status>=500]")
	if st := checkStatus(j.Problems, ""); st != StatusError {
		t.Errorf("status = %s: a condition that didn't happen is an error, not a pass or a fail", st)
	}
	// A request that failed with something else doesn't count.
	other := rec(append(addTrace(t), resp(150, "AddTodo", "POST /api/todos → 422", row("status", "422"))))
	if j := l.Judge(chk, other); len(j.Problems) != 1 || j.Problems[0].Phase != "condition" {
		t.Errorf("a 422 is not a 5xx: %+v", j.Problems)
	}
	// Latency: the duration range is kept.
	slow := l.CheckNamed("slow-list")
	fast := rec([]*Event{resp(100, "ListTodos", "GET → 200", row("status", "200", "duration", "30"))})
	if j := l.Judge(slow, fast); len(j.Problems) != 1 || j.Problems[0].Phase != "condition" {
		t.Errorf("a 30 ms answer isn't a 2000 ms one: %+v", j.Problems)
	}
	took := rec([]*Event{resp(100, "ListTodos", "GET → 200", row("status", "200", "duration", "2100"))})
	if j := l.Judge(slow, took); len(j.Problems) != 0 {
		t.Errorf("%+v", j.Problems)
	}
}

// A condition problem leads: a drive that failed waiting for the faulted
// response is explained by the condition that never happened.
func TestConditionNotMetComesFirstInTheResult(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "precond", b)
	b.shows("fixture=seed", seedList)
	// The page never answers the add: nothing in the log, the drive times out.
	b.fakeBackend.onClick = func(f *fakeBackend, q string) {}
	c := &Checker{R: r, On: "test-url"}
	res := c.Run(l.CheckNamed("add-fails"))
	if res.Status != StatusError {
		t.Fatalf("status %s: %+v", res.Status, res.Problems)
	}
	if len(res.Problems) < 1 || res.Problems[0].Phase != "condition" {
		t.Errorf("the condition is the first problem: %+v", res.Problems)
	}
}

// ---------------------------------------------------------------------------
// binding kinds

func TestHTTPBinding(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "precond", b)
	b.shows("http://app/", func(q string) []map[string]string {
		switch {
		case strings.HasPrefix(q, "FilterBar"):
			return []map[string]string{{}}
		case strings.HasPrefix(q, "ListStatus"):
			return []map[string]string{{"status": "empty"}}
		}
		return nil
	})
	su := r.Setup("test-http", "EmptyList", nil)
	if len(su.Problems) != 0 {
		t.Fatalf("%+v", su.Problems)
	}
	if len(b.fetches) != 1 || !strings.HasPrefix(b.fetches[0], "POST /api/__fixture__?name=empty") {
		t.Errorf("fetches = %v", b.fetches)
	}
	// A condition by endpoint, with the request's route and method.
	cu, _ := l.ParseCondition("fail:AddTodo")
	su = r.Setup("test-http", "", []*CondUse{cu})
	if len(su.Problems) != 0 {
		t.Fatalf("%+v", su.Problems)
	}
	if got := b.fetches[len(b.fetches)-1]; !strings.HasPrefix(got, "POST /api/__fault__?path=/api/todos&method=POST") || !strings.HasSuffix(got, `{"status":500}`) {
		t.Errorf("fetch = %q", got)
	}
}

func TestLaunchBinding(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "precond", b)
	b.shows("fixture=empty", func(q string) []map[string]string {
		switch {
		case strings.HasPrefix(q, "FilterBar"):
			return []map[string]string{{}}
		case strings.HasPrefix(q, "ListStatus"):
			return []map[string]string{{"status": "empty"}}
		}
		return nil
	})
	cu, _ := l.ParseCondition("fail:AddTodo")
	su := r.Setup("test-phone", "EmptyList", []*CondUse{cu})
	if len(su.Problems) != 0 {
		t.Fatalf("%+v", su.Problems)
	}
	// The state is established by a launch with the hook's parameters; the fault is carried by
	// the relaunch the drive starts with, which keeps the hook's parameters (a relaunch is a new
	// server instance).
	u, _ := url.Parse(b.url)
	if u.Query().Get("fixture") != "empty" || u.Query().Get("fail") != "" {
		t.Errorf("establishing launch = %s", b.url)
	}
	if su.Carry.Get("fail") != "/api/todos" || su.Carry.Get("fixture") != "empty" {
		t.Errorf("relaunch carries %v", su.Carry)
	}
}

func TestProcedureBinding(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "precond", b)
	// The generic page: OnList holds, and a row appears once AddOne has run.
	added := false
	b.shows("http://app/", func(q string) []map[string]string {
		switch {
		case strings.HasPrefix(q, "FilterBar"), strings.HasPrefix(q, "NewTodoField"), strings.HasPrefix(q, "AddButton"):
			return []map[string]string{{}}
		case strings.HasPrefix(q, "TodoItem"):
			if added {
				return []map[string]string{{"id": "n1", "text": "A row to act on", "completed": "false"}}
			}
		}
		return nil
	})
	b.fakeBackend.onClick = func(f *fakeBackend, q string) {
		added = true
		f.add("POST", "/api/todos", 201, "AddTodo", "text", f.filled, "id", "n1")
	}
	su := r.Setup("test-generic", "HasOpenTodo", nil)
	if len(su.Problems) != 0 {
		t.Fatalf("%+v\nnotes: %v", su.Problems, su.Notes)
	}
	// The procedure typed its `with:` text, and the precondition then verified and captured the row.
	if b.fakeBackend.filled != "A row to act on" {
		t.Errorf("the procedure filled %q", b.fakeBackend.filled)
	}
	if su.Captures["id"].S != "n1" {
		t.Errorf("captures = %+v", su.Captures)
	}
	_ = l
	// A procedure that doesn't produce the state: precondition not met, not a pass.
	b2 := newPageBackend()
	_, r2 := runnerFor(t, "precond", b2)
	b2.shows("http://app/", func(q string) []map[string]string {
		if strings.HasPrefix(q, "FilterBar") || strings.HasPrefix(q, "NewTodoField") || strings.HasPrefix(q, "AddButton") {
			return []map[string]string{{}}
		}
		return nil
	})
	b2.fakeBackend.onClick = func(f *fakeBackend, q string) {
		f.add("POST", "/api/todos", 201, "AddTodo", "text", f.filled, "id", "n1")
	}
	su = r2.Setup("test-generic", "HasOpenTodo", nil)
	if len(su.Problems) != 1 || su.Problems[0].Phase != "precondition" {
		t.Fatalf("%+v", su.Problems)
	}
}

func TestDriverBindingInterceptsAndTearsDown(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "precond", b)
	b.shows("http://app/", seedList)
	cu, _ := l.ParseCondition("fail:AddTodo")
	su := r.Setup("test-generic", "OnList", []*CondUse{cu})
	if len(su.Problems) != 0 {
		t.Fatalf("%+v", su.Problems)
	}
	if len(b.rules) != 1 || b.rules[0].Request != "AddTodo" || b.rules[0].Status != 500 {
		t.Errorf("rules = %+v", b.rules)
	}
	// The fault is installed after the state is verified, so the setup itself isn't faulted.
	// Teardown removes the rule so it doesn't leak into the next check.
	r.Teardown(su)
	if b.cleared != 1 {
		t.Errorf("cleared %d times", b.cleared)
	}
	lat, _ := l.ParseCondition("latency:request=ListTodos,ms=1500")
	su = r.Setup("test-generic", "OnList", []*CondUse{lat})
	if len(su.Problems) != 0 || b.rules[1].DelayMs != 1500 || b.rules[1].Status != 0 {
		t.Errorf("%+v %+v", su.Problems, b.rules)
	}
}

func TestDriverBindingWithoutSightmapSupportIsAnError(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "precond", b)
	b.shows("http://app/", seedList)
	b.noIntercept = true
	cu, _ := l.ParseCondition("fail:AddTodo")
	su := r.Setup("test-generic", "OnList", []*CondUse{cu})
	if len(su.Problems) != 1 || !strings.Contains(su.Problems[0].Saw+su.Problems[0].Want, "not supported by this sightmap") {
		t.Fatalf("%+v", su.Problems)
	}
	if !errors.Is(ErrNoIntercept, ErrNoIntercept) || checkStatus(su.Problems, "") != StatusError {
		t.Error("an error, never a pass")
	}
	// A session that can't intercept at all says so the same way.
	plain := &fakeBackend{}
	r2 := newRunner(l, plain)
	su = r2.Setup("test-generic", "", []*CondUse{cu})
	if len(su.Problems) != 1 || !strings.Contains(su.Problems[0].Saw, "not supported by this sightmap") {
		t.Errorf("%+v", su.Problems)
	}
}

func TestSetupWithAnUnboundNameIsAnError(t *testing.T) {
	b := newPageBackend()
	l, r := runnerFor(t, "precond", b)
	su := r.Setup("test-bare", "OnList", nil)
	if len(su.Problems) != 1 || !strings.Contains(su.Problems[0].Saw, "no binding for precondition OnList") {
		t.Fatalf("%+v", su.Problems)
	}
	cu, _ := l.ParseCondition("fail:AddTodo")
	su = r.Setup("test-bare", "", []*CondUse{cu})
	if len(su.Problems) != 1 || !strings.Contains(su.Problems[0].Want, "a binding for condition fail") {
		t.Fatalf("%+v", su.Problems)
	}
}

// ---------------------------------------------------------------------------
// the lint table

func TestRunnabilityTable(t *testing.T) {
	l := loadRun(t, "precond")
	rep, err := Lint(l.AppDir)
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(rep.Diagnostics) {
		t.Fatalf("%s", formatAll(rep))
	}
	byName := map[string]CheckReport{}
	for _, c := range rep.Checks {
		byName[c.Name] = c
	}
	want := map[string]map[string]string{
		"add-works":     {"analytics": "recognize", "test-url": "test", "test-generic": "test", "test-http": "test", "test-bare": "-", "test-phone": "test"},
		"add-fails":     {"analytics": "recognize", "test-url": "test", "test-generic": "test (driver)", "test-http": "test", "test-bare": "-", "test-phone": "test"},
		"row-stays":     {"analytics": "recognize", "test-url": "test", "test-generic": "test (procedure)", "test-http": "-", "test-bare": "-", "test-phone": "-"},
		"empty-says-so": {"analytics": "recognize", "test-url": "test", "test-generic": "-", "test-http": "test", "test-bare": "-", "test-phone": "test"},
		"no-given":      {"analytics": "recognize", "test-url": "test", "test-generic": "test", "test-http": "test", "test-bare": "test", "test-phone": "test"},
		"slow-list":     {"analytics": "recognize", "test-url": "test", "test-generic": "test (driver)", "test-http": "-", "test-bare": "-", "test-phone": "-"},
	}
	for name, envs := range want {
		c, ok := byName[name]
		if !ok {
			t.Errorf("no check %s", name)
			continue
		}
		for env, mode := range envs {
			if c.Runs[env] != mode {
				t.Errorf("%s in %s: %q, want %q (why: %v)", name, env, c.Runs[env], mode, c.Why[env])
			}
		}
	}
	// The reasons say what is missing.
	has(t, strings.Join(byName["empty-says-so"].Why["test-generic"], "; "), "no binding for precondition EmptyList in test-generic")
	has(t, strings.Join(byName["slow-list"].Why["test-http"], "; "), "no binding for condition latency in test-http")
	// A check that can't run in the environment it names is an error.
	var out strings.Builder
	rep.Render(&out)
	has(t, out.String(), "test (procedure)")
	has(t, out.String(), "test (driver)")
}

func TestRunnabilityNamingAnEnvironmentThatCantRunTheCheck(t *testing.T) {
	rep := lintSrc(t, map[string]string{"x.yaml": `
version: 1
signals:
  - name: Add
    match: {click: AddButton}
preconditions:
  - name: OnList
    holds: [{state: FilterBar}]
environments:
  test-cli:
    causes: [click]
    observes: [click, state]
checks:
  - name: c
    given: OnList
    drive: {signal: Add}
`})
	found := false
	for _, d := range rep.Diagnostics {
		if d.Code == "check.cannot-run" && strings.Contains(d.Message, "no binding for precondition OnList in test-cli") {
			found = true
		}
	}
	if !found {
		t.Errorf("want check.cannot-run:\n%s", formatAll(rep))
	}
}

// ---------------------------------------------------------------------------
// coverage

func TestCoverageUnusedPreconditionAndCondition(t *testing.T) {
	l := loadRun(t, "precond")
	rep := Coverage(l)
	var unused []string
	for _, f := range rep.Findings {
		if f.Kind == CovUnused {
			unused = append(unused, f.Subject)
		}
	}
	if strings.Join(unused, ",") != "Spare" {
		t.Errorf("unused = %v", unused)
	}
	// A condition no check runs under is unused too, and out-of-scope excuses it.
	src := `
version: 1
signals:
  - name: Add
    match: {click: AddButton}
conditions:
  - name: slow
    params: [ms]
    observed: {response: 'ListTodos[duration>={{ms}}]'}
checks:
  - name: c
    drive: {signal: Add}
out-of-scope:
  - unused: slow
    why: kept for the next check
`
	rep2 := lintFiles(t, map[string]string{"x.yaml": src})
	if HasErrors(rep2.Diagnostics) {
		t.Fatalf("%s", formatAll(rep2))
	}
	for _, f := range rep2.Coverage.Findings {
		if f.Kind == CovUnused {
			t.Errorf("an excused condition is not open: %+v", f)
		}
	}
	excused := false
	for _, f := range rep2.Coverage.OutOfScope {
		if f.Kind == CovUnused && f.Subject == "slow" {
			excused = true
		}
	}
	if !excused {
		t.Errorf("out-of-scope: unused: slow excuses it: %+v", rep2.Coverage)
	}
	// And it is the open finding without the entry.
	open := lintFiles(t, map[string]string{"x.yaml": strings.Split(src, "out-of-scope:")[0]})
	found := false
	for _, f := range open.Coverage.Findings {
		if f.Kind == CovUnused && f.Subject == "slow" {
			found = true
		}
	}
	if !found {
		t.Errorf("a condition no check runs under is unused: %+v", open.Coverage.Findings)
	}
}

// ---------------------------------------------------------------------------
// recognition: a check found in a record that already happened

func navTodoList(ms int) *Event {
	return &Event{At: at(ms), Kind: KNavigate, Target: parseLiteralQuery("TodoList", QView), Desc: "navigated to TodoList"}
}

// addPlumber is the check's drive as a person did it: type the text, press Add, the server answers.
func addPlumber(t *testing.T, ms int, status string) []*Event {
	evs := []*Event{fill(t, ms, "NewTodoField", "Call the plumber"), click(t, ms+10, "AddButton")}
	if status == "201" {
		return append(evs, resp(ms+100, "AddTodo", "POST /api/todos → 201", row("status", "201", "text", "Call the plumber", "id", "n1")))
	}
	return append(evs, resp(ms+100, "AddTodo", "POST /api/todos → "+status, row("status", status, "text", "Call the plumber")))
}

func TestRecognizeCheckGivenAtTheStartOfTheDrive(t *testing.T) {
	l := loadRun(t, "precond")
	chk := l.CheckNamed("add-works")
	evs := append([]*Event{navTodoList(0)}, addPlumber(t, 100, "201")...)
	// The list was loaded (footer showing, nothing loading) before the drive started: the given held.
	r := rec(evs, ob("FilterBar", 50, row()), ob("ListStatus", 50), ob("FilterBar", 600, row()))
	rc := l.RecognizeCheck(r, chk)
	if rc.Status != RecMatched || !rc.GivenHeld || len(rc.Spans) != 1 || !rc.Spans[0].Counted || rc.Spans[0].Verdict != "pass" {
		t.Fatalf("%+v", rc)
	}
	// Sampled only after the drive started: the record can't say, which is
	// "unobserved", never a held given.
	late := rec(evs, ob("FilterBar", 400, row()), ob("ListStatus", 50))
	rc = l.RecognizeCheck(late, chk)
	if rc.Status != RecUnobserved {
		t.Fatalf("the record never showed the footer before the drive: %+v", rc)
	}
	has(t, strings.Join(rc.Reasons, "; "), "FilterBar was never sampled before the first event")
	// Sampled, and the footer wasn't there: the drive occurs, but not from the given.
	gone := rec(evs, ob("FilterBar", -10), ob("ListStatus", -10))
	rc = l.RecognizeCheck(gone, chk)
	if rc.Status != RecNone {
		t.Fatalf("the precondition didn't hold at the start of the span: %+v", rc)
	}
	has(t, rc.Why, "given OnList did not hold where it started")
	// A loading list is not OnList either.
	loading := rec(evs, ob("FilterBar", 50, row()), ob("ListStatus", 50, row("status", "loading")))
	if rc := l.RecognizeCheck(loading, chk); rc.Status == RecMatched {
		t.Fatalf("a list still loading is not OnList: %+v", rc)
	}
}

func TestRecognizeCheckCapturesFromTheGiven(t *testing.T) {
	l := loadRun(t, "precond")
	chk := l.CheckNamed("row-stays")
	evs := []*Event{navTodoList(0), fill(t, 100, "NewTodoField", "Another"), click(t, 110, "AddButton"),
		resp(200, "AddTodo", "POST → 201", row("status", "201", "text", "Another", "id", "n2"))}
	r := rec(evs, ob("FilterBar", 50, row()), ob("ListStatus", 50),
		ob("TodoItem", 50, row("id", "seed-1", "text", "Buy oat milk", "completed", "false")),
		ob("TodoItem", 700, row("id", "seed-1", "text", "Buy oat milk", "completed", "false")))
	rc := l.RecognizeCheck(r, chk)
	if rc.Status != RecMatched || rc.Spans[0].Binds["id"] != "seed-1" || !rc.Spans[0].Counted {
		t.Fatalf("the row the given captured is the span's, and expect finds it: %+v", rc)
	}
}

func TestRecognizeCheckCountsASpanOnlyUnderItsCondition(t *testing.T) {
	l := loadRun(t, "precond")
	chk := l.CheckNamed("add-fails")
	samples := []*Obs{ob("FilterBar", 50, row()), ob("ListStatus", 50)}
	// A real 500: the drive is there, and so is the condition's observed response.
	failed := rec(append([]*Event{navTodoList(0)}, addFailing(t, 100, "500")...), samples...)
	rc := l.RecognizeCheck(failed, chk)
	if rc.Status != RecMatched || !rc.Spans[0].Counted {
		t.Fatalf("%+v", rc)
	}
	// The same drive answered 201: no 5xx, so no span runs under the condition.
	ok := rec(append([]*Event{navTodoList(0)}, addFailing(t, 100, "201")...), samples...)
	if rc := l.RecognizeCheck(ok, chk); rc.Status == RecMatched {
		t.Fatalf("no 5xx, so no span under the condition: %+v", rc)
	}
}

func addFailing(t *testing.T, ms int, status string) []*Event {
	return []*Event{fill(t, ms, "NewTodoField", "Will fail"), click(t, ms+10, "AddButton"),
		resp(ms+100, "AddTodo", "POST /api/todos → "+status, row("status", status, "text", "Will fail", "id", "n1"))}
}

func shift(evs []*Event, ms int) []*Event {
	for _, e := range evs {
		e.At = e.At.Add(time.Duration(ms) * time.Millisecond)
	}
	return evs
}
