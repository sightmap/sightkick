package signals

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeBackend is a scripted session: a clock the runner's waits advance, a
// network and console log that caused events append to, and a hook per query
// for what the page shows.
type fakeBackend struct {
	now     time.Time
	net     []NetEntry
	con     []ConsoleEntry
	cmds    []string
	filled  string
	onClick func(f *fakeBackend, q string)
	onHover func(f *fakeBackend, q string)
	onFill  func(f *fakeBackend, q, v string)
	expect  func(q string, o ExpectOpts) ExpectResult
	rows    func(q string, props []string) []map[string]string
	next    int
}

func (f *fakeBackend) add(method, url string, status int, matches string, props ...string) {
	e := NetEntry{Index: f.next, Method: method, URL: "http://app" + url, Status: status, Ts: f.now.UnixMilli(), DurationMs: 10}
	f.next++
	if matches != "" {
		e.Matches = []string{matches}
	}
	for i := 0; i+1 < len(props); i += 2 {
		e.Props = append(e.Props, PropValue{props[i], props[i+1]})
	}
	f.net = append(f.net, e)
}

func (f *fakeBackend) Click(q string) error {
	f.cmds = append(f.cmds, "click "+q)
	if f.onClick != nil {
		f.onClick(f, q)
	}
	return nil
}
func (f *fakeBackend) Hover(q string) error {
	f.cmds = append(f.cmds, "hover "+q)
	if f.onHover != nil {
		f.onHover(f, q)
	}
	return nil
}
func (f *fakeBackend) Fill(q, v string) error {
	f.cmds = append(f.cmds, "fill "+q+" "+v)
	f.filled = v
	if f.onFill != nil {
		f.onFill(f, q, v)
	}
	return nil
}
func (f *fakeBackend) Keys(k, focus string) error {
	f.cmds = append(f.cmds, "keys "+k+" --focus "+focus)
	return nil
}
func (f *fakeBackend) Load(u string) error     { f.cmds = append(f.cmds, "load "+u); return nil }
func (f *fakeBackend) Navigate(u string) error { return f.Load(u) }
func (f *fakeBackend) History(d string) error  { f.cmds = append(f.cmds, d); return nil }
func (f *fakeBackend) ClearStorage() error     { return nil }
func (f *fakeBackend) Resize(w, h int) error {
	f.cmds = append(f.cmds, fmt.Sprintf("resize %dx%d", w, h))
	return nil
}
func (f *fakeBackend) Expect(q string, o ExpectOpts) (ExpectResult, error) {
	f.cmds = append(f.cmds, "expect "+q+fmt.Sprintf(" %+v", o))
	if f.expect != nil {
		return f.expect(q, o), nil
	}
	return ExpectResult{OK: true}, nil
}
func (f *fakeBackend) Get(q string, props []string) ([]map[string]string, error) {
	f.cmds = append(f.cmds, "get "+q)
	if f.rows != nil {
		return f.rows(q, props), nil
	}
	return nil, nil
}
func (f *fakeBackend) Page() (PageInfo, error)          { return PageInfo{URL: "http://app/"}, nil }
func (f *fakeBackend) Network() ([]NetEntry, error)     { return f.net, nil }
func (f *fakeBackend) Console() ([]ConsoleEntry, error) { return f.con, nil }
func (f *fakeBackend) Probe() error {
	f.con = append(f.con, ConsoleEntry{Index: len(f.con), Level: "debug", Text: probeText, Ts: f.now.UnixMilli()})
	return nil
}
func (f *fakeBackend) Drain() []string { out := f.cmds; f.cmds = nil; return out }

func newRunner(l *Loaded, f *fakeBackend) *Runner { return newRunnerOn(l, f, f) }

// newRunnerOn runs against b, with f's clock.
func newRunnerOn(l *Loaded, b Backend, f *fakeBackend) *Runner {
	f.now = time.Unix(2000, 0)
	return &Runner{L: l, B: b, Base: "http://app", Wait: 500 * time.Millisecond, Poll: 50 * time.Millisecond,
		Now:   func() time.Time { return f.now },
		Sleep: func(d time.Duration) { f.now = f.now.Add(d) }}
}

func runSignal(t *testing.T, l *Loaded, f *fakeBackend, sig string, opts Options) *Trace {
	t.Helper()
	p := mustInvert(t, l, sig, opts)
	return newRunner(l, f).Run(p)
}

func TestRunBindsResultsAndSubstitutes(t *testing.T) {
	l := loadRun(t, "policy")
	f := &fakeBackend{}
	// A response that came before the click must not satisfy it.
	f.add("POST", "/api/todos", 201, "AddTodo", "text", "old", "id", "stale")
	f.onClick = func(f *fakeBackend, q string) {
		f.add("POST", "/api/todos", 201, "AddTodo", "text", f.filled, "id", "new-1")
	}
	var asked []string
	f.expect = func(q string, o ExpectOpts) ExpectResult {
		asked = append(asked, q)
		return ExpectResult{OK: true}
	}
	tr := runSignal(t, l, f, "Add", Options{Params: map[string]any{"text": "milk", "outcome": "placed"}})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if tr.Results["id"] != "new-1" || tr.Results["outcome"] != "placed" {
		t.Errorf("results = %v", tr.Results)
	}
	// The bound $id is in the next state's query.
	var found bool
	for _, q := range asked {
		if strings.Contains(q, `TodoItem[id="new-1"][text="milk"]`) {
			found = true
		}
	}
	if !found {
		t.Errorf("the state after the response didn't use the bound id: %v", asked)
	}
}

func TestRunRaceTakesWhicheverShowsFirstAndBindsBranch(t *testing.T) {
	l := loadRun(t, "policy")
	f := &fakeBackend{}
	f.onClick = func(f *fakeBackend, q string) { f.add("POST", "/api/todos", 422, "AddTodo", "text", f.filled) }
	tr := runSignal(t, l, f, "Add", Options{Params: map[string]any{"text": "milk"}})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if tr.Results["outcome"] != "rejected" {
		t.Errorf("results = %v", tr.Results)
	}
	var raced *TraceStep
	for _, s := range tr.Steps {
		if s.Op == OpRace {
			raced = s
		}
	}
	if raced == nil || raced.Branch != "rejected" {
		t.Errorf("race step = %+v", raced)
	}
}

func TestRunRaceNoArmShows(t *testing.T) {
	l := loadRun(t, "policy")
	f := &fakeBackend{} // the click causes nothing
	tr := runSignal(t, l, f, "Add", Options{Params: map[string]any{"text": "milk"}})
	if tr.OK {
		t.Fatal("no arm showed: should fail")
	}
	has(t, tr.Failure.Want, "placed: response: AddTodo[status=201]")
	has(t, tr.Failure.Want, "rejected: response: AddTodo[status=422]")
	has(t, tr.Failure.Saw, "none of the arms showed")
}

func TestRunTimeoutReportsTheElementAndTheNetwork(t *testing.T) {
	l := loadRun(t, "policy")
	f := &fakeBackend{}
	f.onClick = func(f *fakeBackend, q string) { f.add("POST", "/api/todos", 500, "AddTodo", "text", f.filled) }
	tr := runSignal(t, l, f, "AddOne", Options{Params: map[string]any{"text": "milk"}})
	if tr.OK || tr.Failure == nil {
		t.Fatal("a 500 is not the 201 the signal wants")
	}
	fl := tr.Failure
	if fl.Path != "AddOne/seq[3]/response: AddTodo[status=201][text=$text]" {
		t.Errorf("path = %q", fl.Path)
	}
	has(t, fl.Want, `AddTodo[status=201][text="milk"]`)
	has(t, fl.Want, "within 3s")
	// What the network showed instead.
	has(t, fl.Saw, "POST /api/todos → 500 [AddTodo]")
	if tr.Steps[len(tr.Steps)-1].OK {
		t.Error("the failing step is marked failed")
	}
	// The wait honoured within: 3s on the fake clock, not the driver's default.
	if d := f.now.Sub(time.Unix(2000, 0)); d < 3*time.Second {
		t.Errorf("gave up after %v, before the 3s the signal allows", d)
	}
}

func TestRunReadsPinnedAndRebindsOnCompare(t *testing.T) {
	l, err := Load(todoApp)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeBackend{}
	var queries []string
	f.rows = func(q string, props []string) []map[string]string {
		queries = append(queries, q)
		return []map[string]string{{"id": "seed-1", "completed": "false"}}
	}
	f.onClick = func(f *fakeBackend, q string) {
		// The server answers for another row: not the response this click is owed.
		f.add("PATCH", "/api/todos/seed-9", 200, "UpdateTodo", "completed", "true")
	}
	tr := runSignal(t, l, f, "ToggleTodo", Options{Params: map[string]any{"text": "Buy oat milk"}})
	if tr.OK {
		t.Fatal("a response about another todo must not satisfy the click")
	}
	// The pin filters the state the read comes from, and the read binds $id and $was.
	if len(queries) == 0 || !strings.Contains(queries[0], `TodoItem[text="Buy oat milk"]`) {
		t.Errorf("get queries = %v", queries)
	}
	if got := tr.Steps[0].Binds; got["id"] != "seed-1" || got["was"] != "false" {
		t.Errorf("reads = %v", got)
	}
	// The click used the id that was read.
	has(t, strings.Join(tr.Steps[1].Commands, "\n"), `TodoItem[id="seed-1"] TodoCheckbox`)

	// The matching response (its :id comes from the URL) binds $now and passes.
	f2 := &fakeBackend{rows: f.rows}
	f2.onClick = func(f *fakeBackend, q string) {
		f.add("PATCH", "/api/todos/seed-1", 200, "UpdateTodo", "completed", "true")
	}
	tr = runSignal(t, l, f2, "ToggleTodo", Options{Params: map[string]any{"text": "Buy oat milk"}})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if tr.Results["completed"] != "true" || tr.Results["id"] != "seed-1" {
		t.Errorf("results = %v", tr.Results)
	}
}

func TestRunWhereOnAResponse(t *testing.T) {
	l, err := Load(todoApp)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeBackend{rows: func(q string, props []string) []map[string]string {
		return []map[string]string{{"id": "seed-1", "completed": "false"}}
	}}
	// ToggleTodo says `where: $now != $was`: a toggle that changed nothing fails.
	f.onClick = func(f *fakeBackend, q string) {
		f.add("PATCH", "/api/todos/seed-1", 200, "UpdateTodo", "completed", "false")
	}
	tr := runSignal(t, l, f, "ToggleTodo", Options{Params: map[string]any{"text": "Buy oat milk"}})
	if tr.OK {
		t.Fatal("completed did not change")
	}
}

func TestRunRepRebindsPerIterationAndCollectsLists(t *testing.T) {
	l := loadRun(t, "policy")
	f := &fakeBackend{}
	n := 0
	f.onClick = func(f *fakeBackend, q string) {
		n++
		f.add("POST", "/api/todos", 201, "AddTodo", "text", f.filled, "id", "id-"+strconv.Itoa(n))
	}
	tr := runSignal(t, l, f, "AddMany", Options{Params: map[string]any{"AddOne.text": []string{"a", "b"}}})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	var fills []string
	for _, s := range tr.Steps {
		for _, c := range s.Commands {
			if strings.HasPrefix(c, "fill ") {
				fills = append(fills, c)
			}
		}
	}
	if len(fills) != 2 || !strings.HasSuffix(fills[0], " a") || !strings.HasSuffix(fills[1], " b") {
		t.Errorf("each iteration fills its own value: %v", fills)
	}
}

func TestRunGroupWithoutForbidsAResponse(t *testing.T) {
	l, err := Load(todoApp)
	if err != nil {
		t.Fatal(err)
	}
	// BlankIsIgnored: no AddTodo request may happen.
	f := &fakeBackend{}
	f.onClick = func(f *fakeBackend, q string) {}
	tr := runSignal(t, l, f, "BlankIsIgnored", Options{Params: map[string]any{"blank": "  "}})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	f = &fakeBackend{}
	f.onFill = func(f *fakeBackend, q, v string) { f.add("POST", "/api/todos", 422, "AddTodo", "text", v) }
	tr = runSignal(t, l, f, "BlankIsIgnored", Options{Params: map[string]any{"blank": "  "}})
	if tr.OK {
		t.Fatal("the app sent the request the signal forbids")
	}
	has(t, tr.Failure.Want, "no request: AddTodo")
	has(t, tr.Failure.Saw, "POST /api/todos → 422")
}

// A navigation that starts a signal carries the query the conditions in effect
// put on the URL; a procedure that doesn't start with one reloads the page to
// carry it (the hook is read at load).
func TestRunCarriesTheConditionsQuery(t *testing.T) {
	l, err := Load(todoApp)
	if err != nil {
		t.Fatal(err)
	}
	loadsOf := func(tr *Trace) (loads []string) {
		for _, s := range tr.Steps {
			for _, c := range s.Commands {
				if strings.HasPrefix(c, "load ") {
					loads = append(loads, c)
				}
			}
		}
		return
	}
	f := &fakeBackend{}
	r := newRunner(l, f)
	r.Carry = url.Values{"latency": {"800"}}
	tr := r.Run(mustInvert(t, l, "LoadList", Options{}))
	// The navigation is the first act, so it carries the query; no extra reload.
	if loads := loadsOf(tr); len(loads) != 1 || loads[0] != "load http://app/?latency=800" {
		t.Errorf("loads = %v", loads)
	}

	f = &fakeBackend{}
	f.onClick = func(f *fakeBackend, q string) { f.add("POST", "/api/todos", 500, "AddTodo", "text", f.filled) }
	r = newRunner(l, f)
	r.Carry = url.Values{"fail": {"/api/todos"}}
	tr = r.Run(mustInvert(t, l, "AddFails", Options{Params: map[string]any{"text": "x"}}))
	if loads := loadsOf(tr); len(loads) != 1 || loads[0] != "load http://app/?fail=%2Fapi%2Ftodos" {
		t.Errorf("loads = %v", loads)
	}
}

func TestRunDeadSessionIsNotAnAppFault(t *testing.T) {
	l := loadRun(t, "policy")
	base := &fakeBackend{}
	p := mustInvert(t, l, "AddOne", Options{Params: map[string]any{"text": "x"}})
	tr := newRunnerOn(l, &deadConsole{base}, base).Run(p)
	if tr.OK {
		t.Fatal("a session that records nothing can't prove anything")
	}
	has(t, tr.Failure.Message, "not recording")
}

type deadConsole struct{ *fakeBackend }

func (d *deadConsole) Probe() error { return nil }

func TestParseParamsAndConditions(t *testing.T) {
	got, err := ParseParams([]string{"a=1", "b=x", "b=y", `c=["p","q"]`})
	if err != nil {
		t.Fatal(err)
	}
	if got["a"] != "1" || fmt.Sprint(got["b"]) != "[x y]" || fmt.Sprint(got["c"]) != "[p q]" {
		t.Errorf("params = %v", got)
	}
	if _, err := ParseParams([]string{"nokey"}); err == nil {
		t.Error("k=v required")
	}
	l, _ := Load(todoApp)
	cu, err := l.ParseCondition("fail:AddTodo")
	if err != nil || cu.Values["request"] != "AddTodo" {
		t.Errorf("condition = %+v %v", cu, err)
	}
	if _, err := l.ParseCondition("latency:request=ListTodos"); err == nil {
		t.Error("latency needs ms")
	}
}

func TestRouteParamsAndURLProperties(t *testing.T) {
	l, _ := Load(todoApp)
	if v, ok := routeParamValues("/api/todos/:id", "/api/todos/seed-1"); !ok || v["id"] != "seed-1" {
		t.Errorf("%v %v", v, ok)
	}
	if _, ok := routeParamValues("/api/todos/:id", "/api/todos"); ok {
		t.Error("too short")
	}
	if got := urlProps(l.Corpus, "UpdateTodo", "http://x/api/todos/seed-2"); got["id"] != "seed-2" {
		t.Errorf("route binding: %v", got)
	}
	// ListTodos declares filter as a url.query property.
	if got := urlProps(l.Corpus, "ListTodos", "http://x/api/todos?filter=active"); got["filter"] != "active" {
		t.Errorf("url.query: %v", got)
	}
}
