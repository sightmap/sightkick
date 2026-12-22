package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A `navigate:` is the driver's own load unless an action came just before it:
// then it is the page's answer to that action, and only observed. So a flow
// can load a view, assert, and load another (the same assertion on
// every screen), and `click: Link` then `navigate: View`
// still reads "the link took you there".

const cycleViews = `version: 1
views:
  - name: CycleDetail
    route: "/team/:team/cycle/:number"
  - name: CycleCurrent
    route: "/team/:team/cycles/current"
`

const cycleSignals = `version: 1
environments:
  test-cli:
    causes: [click, input, key, navigate, reload, end]
    observes: [click, input, key, submit, navigate, request, response, message, appear, vanish, end, state]
signals:
  # navigate, assert, navigate, assert
  - name: OffOnEveryCyclesScreen
    match:
      seq:
        - navigate: 'CycleDetail[team=$team][number=$n]'
        - state: FilterBar
        - navigate: 'CycleCurrent[team=$team]'
        - state: FilterBar
  - name: OffOnANumber
    match:
      seq:
        - navigate: 'CycleDetail[team=$team][number=$n]'
        - state: FilterBar
  - name: OffOnCurrent
    match:
      seq:
        - navigate: 'CycleCurrent[team=$team]'
        - state: FilterBar
  # the same, as two signals one after the other
  - name: BothScreens
    match:
      seq:
        - signal: OffOnANumber
        - signal: OffOnCurrent
  # a click that leads somewhere: the navigation is its consequence
  - name: ClickToCurrent
    match:
      seq:
        - click: AddButton
        - navigate: 'CycleCurrent[team=$team]'
  - name: LoadThenClickToCurrent
    match:
      seq:
        - navigate: 'CycleDetail[team=$team][number=$n]'
        - click: AddButton
        - navigate: 'CycleCurrent[team=$team]'
  # a call is read from the state the caller is in
  - name: ReloadsThePage
    match: {reload: }
  - name: GoesToCurrent
    match:
      seq:
        - navigate: 'CycleCurrent[team=$team]'
  - name: ClickReloadThenNavigate
    match:
      seq:
        - click: AddButton
        - signal: ReloadsThePage
        - navigate: 'CycleDetail[team=$team][number=$n]'
  - name: ClickNavigateSignalThenNavigate
    match:
      seq:
        - click: AddButton
        - signal: GoesToCurrent
        - navigate: 'CycleDetail[team=$team2][number=$n]'
  - name: AtBoth
    match:
      seq:
        - navigate: CycleDetail
        - state: {at: 'CycleDetail[number=$n]'}
        - navigate: CycleCurrent
        - state: {at: CycleCurrent}
`

func loadCycles(t *testing.T) *Loaded {
	t.Helper()
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, ".sightmap", "views", "cycles.yaml"), []byte(cycleViews), 0o644); err != nil {
		t.Fatal(err)
	}
	sk := filepath.Join(app, ".sightkick")
	if err := os.MkdirAll(sk, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sk, "signals.yaml"), []byte(cycleSignals), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := Load(app)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range l.Diagnostics() {
		if d.Severity == "error" {
			t.Fatalf("%s", d.Format())
		}
	}
	return l
}

func actSteps(steps []*Step, out *[]*Step) {
	for _, s := range steps {
		if s.Op == OpAct || s.Op == OpObserve {
			*out = append(*out, s)
		}
		actSteps(s.Children, out)
	}
}

// Driving: both navigations are loads, in order, each to its own view's URL.
func TestDriverLoadsEveryNavigateOfAFlow(t *testing.T) {
	l := loadCycles(t)
	for sig, params := range map[string]map[string]any{
		"OffOnEveryCyclesScreen": {"team": "WEB", "n": "3"},
		"BothScreens":            {"OffOnANumber.team": "WEB", "OffOnANumber.n": "3", "OffOnCurrent.team": "WEB"},
	} {
		t.Run(sig, func(t *testing.T) {
			p := mustInvert(t, l, sig, Options{Params: params})
			var steps []*Step
			actSteps(p.Root, &steps)
			var ops []string
			for _, s := range steps {
				if s.Node.Kind == KNavigate {
					ops = append(ops, string(s.Op))
				}
			}
			if strings.Join(ops, ",") != "act,act" {
				t.Errorf("both navigates are performed, got %v", ops)
			}
			if !p.LoadFirst {
				t.Error("the first act is a navigation")
			}
			r := newRunner(l, &fakeBackend{})
			var got []string
			r.OnAct = func(e *Event) {
				if e.Kind == KNavigate {
					got = append(got, e.URL)
				}
			}
			if tr := r.Run(p); !tr.OK {
				t.Fatalf("failed: %+v", tr.Failure)
			}
			if len(got) != 2 || !strings.HasSuffix(got[0], "/team/WEB/cycle/3") || !strings.HasSuffix(got[1], "/team/WEB/cycles/current") {
				t.Errorf("loads = %v", got)
			}
		})
	}
}

// The record carries both loads as actions, as a person's two loads would be.
func TestEachDrivenNavigateIsAnActionInTheRecord(t *testing.T) {
	l := loadCycles(t)
	f := &fakeBackend{}
	r := newRunner(l, f)
	var seen []string
	r.OnAct = func(e *Event) {
		if e.Kind == KNavigate && e.Nav == "" {
			seen = append(seen, e.Target.Parts[0].Name)
		}
	}
	p := mustInvert(t, l, "OffOnEveryCyclesScreen", Options{Params: map[string]any{"team": "WEB", "n": "3"}})
	if tr := r.Run(p); !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if strings.Join(seen, ",") != "CycleDetail,CycleCurrent" {
		t.Errorf("actions = %v", seen)
	}
}

// Lint reads it the same way: the second navigation's route parameters are
// parameters (the caller says which cycle), and a flow of two loads can run.
func TestLintReadsALaterNavigateAsCaused(t *testing.T) {
	l := loadCycles(t)
	in := l.r.infos["OffOnEveryCyclesScreen"]
	for _, name := range []string{"team", "n"} {
		if c := in.byName[name]; c == nil || c.Kind != CParam {
			t.Errorf("%s should be a parameter: %+v", name, c)
		}
	}
	// A navigation after a click is a result, not a parameter.
	c := l.r.infos["ClickToCurrent"].byName["team"]
	if c == nil || c.Kind != CResult {
		t.Errorf("team of a navigation a click led to is a result: %+v", c)
	}
	if !l.r.infos["BothScreens"].causes {
		t.Error("BothScreens causes")
	}
}

// Recognition: a person's loads are the same events, so the flow is found in
// what they did.
func TestRecognitionFindsTwoLoads(t *testing.T) {
	l := loadCycles(t)
	evs := []*Event{
		loadEv(0, "http://app/team/WEB/cycle/3", "CycleDetail"),
		loadEv(2000, "http://app/team/WEB/cycles/current", "CycleCurrent"),
	}
	res := l.RecognizeSignal(rec(evs), "AtBoth")
	if len(res.Matches) != 1 || res.Matches[0].Binds["n"] != "3" {
		t.Fatalf("%+v %v %v", res.Matches, res.Why, res.Unjudged)
	}
	anchor := l.recognize(rec(evs), &Node{Kind: KSignal, Name: "AtBoth"}, recOpts{only: -1, anchor: true})
	if len(anchor.Matches) != 1 {
		t.Fatalf("as a drive's anchors: %v", anchor.Why)
	}
}

// planned is the steps the planner would perform or observe for a signal, as
// "act click" / "observe navigate".
func planned(t *testing.T, l *Loaded, sig string, params map[string]any) []string {
	t.Helper()
	var steps []*Step
	actSteps(mustInvert(t, l, sig, Options{Params: params}).Root, &steps)
	var got []string
	for _, s := range steps {
		got = append(got, string(s.Op)+" "+string(s.Node.Kind))
	}
	return got
}

// After an action a navigation is still only observed: the driver clicks and
// waits for the page to arrive, it doesn't load the URL itself. A call is read
// from the state the caller is in, by lint and by the planner alike: after a
// click, a signal that reloads leaves the procedure at a load, so the next
// navigate is the driver's own; a navigate-only signal called after a click is
// only observed there, and so is the navigate after it.
func TestPlannerReadsNavigatesFromTheCallersState(t *testing.T) {
	l := loadCycles(t)
	loaded := map[string]any{"team": "WEB", "n": "3"}
	for _, c := range []struct {
		signal string
		params map[string]any
		want   []string
	}{
		{"ClickToCurrent", nil, []string{"act click", "observe navigate"}},
		{"LoadThenClickToCurrent", loaded, []string{"act navigate", "act click", "observe navigate"}},
		{"ClickReloadThenNavigate", loaded, []string{"act click", "act reload", "act navigate"}},
		{"ClickNavigateSignalThenNavigate", nil, []string{"act click", "observe navigate", "observe navigate"}},
	} {
		t.Run(c.signal, func(t *testing.T) {
			eq(t, planned(t, l, c.signal, c.params), c.want)
		})
	}

	// Lint agrees on what is a parameter and what a result.
	kinds := func(sig string, names ...string) []string {
		var out []string
		for _, n := range names {
			if c := l.r.infos[sig].byName[n]; c != nil {
				out = append(out, n+"="+string(c.Kind))
			}
		}
		return out
	}
	eq(t, kinds("ClickReloadThenNavigate", "team", "n"), []string{"team=param", "n=param"})
	eq(t, kinds("ClickNavigateSignalThenNavigate", "team2", "n"), []string{"team2=result", "n=result"})
}

// The report reads a call from the caller's state too: in an environment that
// causes `click` but not `navigate`, a navigate-only signal called after a click
// is only observed, so the procedure can be driven, while the signal alone can't.
func TestReportReadsACallFromTheCallersState(t *testing.T) {
	rep := lintSrc(t, map[string]string{"x.yaml": `version: 1
environments:
  clicker:
    causes: [click]
    observes: [click, navigate, state]
signals:
  - name: GoesToList
    match: {navigate: TodoList}
  - name: ClickThenGoesToList
    match:
      seq:
        - click: AddButton
        - signal: GoesToList
`})
	cells := map[string]*Cell{}
	for _, s := range rep.Signals {
		cells[s.Name] = s.Env["clicker"]
	}
	if c := cells["ClickThenGoesToList"]; !c.Invert.OK {
		t.Errorf("after a click the navigation is only observed: %v", c.Invert.Reasons)
	}
	if c := cells["GoesToList"]; c.Invert.OK {
		t.Errorf("alone it has to cause the navigation, which clicker can't: %+v", c.Invert)
	}
}
