package signals

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// A page's own navigations (a redirect, a router's push) are events of the
// record, and `{at: VIEW}` reads the route parameters off their URLs. The corpus
// is todo's plus the views below.

const navViews = `version: 1
views:
  - name: Home
    route: "/"
  - name: Issues
    route: "/team/:team/:tab"
  - name: Triage
    route: "/team/:team/triage"
  - name: Issue
    route: "/issue/:id"
  - name: Inbox
    route: "/inbox"
    properties:
      - name: issue
        extract: {from: url.query, path: issue}
`

func loadNav(t *testing.T, signals string) *Loaded {
	t.Helper()
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, ".sightmap", "views", "nav.yaml"), []byte(navViews), 0o644); err != nil {
		t.Fatal(err)
	}
	sk := filepath.Join(app, ".sightkick")
	if err := os.MkdirAll(sk, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sk, "signals.yaml"), []byte(signals), 0o644); err != nil {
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

const navSignals = `version: 1
signals:
  - name: LoadsATab
    match:
      seq:
        - navigate: Home
        - state: {at: 'Issues[team=$team][tab=$tab]'}
          within: 5s
    yields: {team: $team, tab: $tab}
  - name: LandsOnTriage
    match:
      seq:
        - navigate: Home
        - state: {at: 'Triage[team=$team]'}
          within: 5s
  - name: StaysHome
    match:
      seq:
        - navigate: Home
        - state: {at: Home}
          negate: true
          within: 1s
  - name: PicksTab
    match:
      seq:
        - click: AddButton
        - navigate: Issues
        - click: ClearCompletedButton
  - name: OnTheTeamsTab
    match:
      seq:
        - state: {at: 'Issues[tab=$tab]'}
        - click: AddButton
  - name: IsOnTheWebTeam
    match:
      seq:
        - navigate: Home
        - state: {at: 'Issues[team=$team]'}
          within: 5s
          where: $team == WEB
`

// navEv is a navigation the page made: where it went, resolved to a view by the
// corpus (as the driver does).
func navEv(ms int, how, url, view string) *Event {
	e := &Event{At: at(ms), Kind: KNavigate, Nav: how, URL: url, Desc: how + " " + url}
	if view != "" {
		e.Target = viewTarget(view)
	}
	return e
}

func loadEv(ms int, url, view string) *Event {
	return &Event{At: at(ms), Kind: KNavigate, URL: url, Target: viewTarget(view), Desc: "navigated to " + url}
}

// The driver loads Root; the app redirects (replaceState) to a tab. The state
// is waited for like any other, so the redirect that comes 120ms after the load
// is the page the signal asks about, and it binds the route's parameters.
func TestAtReadsARedirectAndItsRouteParameters(t *testing.T) {
	l := loadNav(t, navSignals)
	evs := []*Event{loadEv(0, "http://app/", "Home"), navEv(120, NavReplaced, "http://app/team/WEB/active", "Issues")}
	res := l.RecognizeSignal(rec(evs), "LoadsATab")
	if len(res.Matches) != 1 || res.Matches[0].Binds["team"] != "WEB" || res.Matches[0].Binds["tab"] != "active" {
		t.Fatalf("%+v %v %v", res.Matches, res.Why, res.Unjudged)
	}

	// With only the driver's own load, the page was at Home: the reading that
	// said "was at Root" before the redirect was recorded.
	res = l.RecognizeSignal(rec(evs[:1]), "LoadsATab")
	if len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("a page that never left Home: %+v", res)
	}
	has(t, res.Why, "the page was at Home")

	// A redirect that lands after the state's window is too late.
	late := []*Event{evs[0], navEv(6000, NavReplaced, "http://app/team/WEB/active", "Issues")}
	if res := l.RecognizeSignal(rec(late), "LoadsATab"); len(res.Matches) != 0 {
		t.Fatalf("6s after the load is not within 5s: %+v", res.Matches)
	}
}

// A view's route decides which view a URL is, most specific first: a team's
// triage queue is Triage, not an Issues tab named triage. A navigation the
// record holds by URL alone is resolved the same way.
func TestAtResolvesTheMostSpecificView(t *testing.T) {
	l := loadNav(t, navSignals)
	evs := []*Event{loadEv(0, "http://app/", "Home"), navEv(100, NavPushed, "http://app/team/WEB/triage", "")}
	if res := l.RecognizeSignal(rec(evs), "LandsOnTriage"); len(res.Matches) != 1 || res.Matches[0].Binds["team"] != "WEB" {
		t.Fatalf("%+v %v", res.Matches, res.Why)
	}
	if res := l.RecognizeSignal(rec(evs), "LoadsATab"); len(res.Matches) != 0 {
		t.Fatalf("/team/WEB/triage is Triage: %+v", res.Matches)
	}
}

// Parameters are compared, not only the view: the page at issue 2 is not at
// the Issues tab a pattern pinned to another team, and a binding that the page
// then contradicts doesn't hold.
func TestAtComparesParametersAndWhere(t *testing.T) {
	l := loadNav(t, navSignals)
	web := []*Event{loadEv(0, "http://app/", "Home"), navEv(50, NavReplaced, "http://app/team/WEB/all", "Issues")}
	if res := l.RecognizeSignal(rec(web), "IsOnTheWebTeam"); len(res.Matches) != 1 {
		t.Fatalf("%v", res.Why)
	}
	ops := []*Event{loadEv(0, "http://app/", "Home"), navEv(50, NavReplaced, "http://app/team/OPS/all", "Issues")}
	res := l.RecognizeSignal(rec(ops), "IsOnTheWebTeam")
	if len(res.Matches) != 0 {
		t.Fatalf("`where: $team == WEB` is false for OPS: %+v", res.Matches)
	}
	has(t, res.Why, "where")
}

// A navigation the page made is what the app did. It is not a person's action:
// it doesn't come between the actions of a drive, so a drive that clicks, has the
// router push, and clicks again is found; a load the person made in between is
// another action and breaks it.
func TestPageNavigationsAreNotAnAction(t *testing.T) {
	l := loadNav(t, navSignals)
	push := navEv(200, NavPushed, "http://app/team/WEB/active", "Issues")
	evs := []*Event{click(t, 100, "AddButton"), push, click(t, 400, "ClearCompletedButton")}
	if res := l.RecognizeSignal(rec(evs), "PicksTab"); len(res.Matches) != 1 {
		t.Fatalf("navigate: sees the page's push: %v", res.Why)
	}
	anchor := l.recognize(rec(evs), &Node{Kind: KSignal, Name: "PicksTab"}, recOpts{only: -1, anchor: true})
	if len(anchor.Matches) != 1 {
		t.Fatalf("the push is not somebody doing something else: %v", anchor.Why)
	}
	person := []*Event{click(t, 100, "AddButton"), loadEv(200, "http://app/team/WEB/active", "Issues"), click(t, 400, "ClearCompletedButton")}
	anchor = l.recognize(rec(person), &Node{Kind: KSignal, Name: "PicksTab"}, recOpts{only: -1, anchor: true})
	if len(anchor.Matches) != 1 {
		// the person's load is the pattern's own navigate: it is the drive
		t.Fatalf("the person's load is the drive's own step: %v", anchor.Why)
	}
	if userAction(push) || !userAction(person[1]) {
		t.Errorf("userAction: page push %v, person's load %v", userAction(push), userAction(person[1]))
	}
}

// A negated state holds when the page isn't at the view; a leading one is the
// page where the first event found it.
func TestAtNegatedAndLeading(t *testing.T) {
	l := loadNav(t, navSignals)
	away := []*Event{loadEv(0, "http://app/", "Home"), navEv(100, NavPushed, "http://app/team/WEB/active", "Issues")}
	if res := l.RecognizeSignal(rec(away), "StaysHome"); len(res.Matches) != 1 {
		t.Fatalf("the page left Home within 1s: %v", res.Why)
	}
	if res := l.RecognizeSignal(rec(away[:1]), "StaysHome"); len(res.Matches) != 0 {
		t.Fatalf("the page never left Home: %+v", res.Matches)
	}
	lead := []*Event{navEv(0, NavPushed, "http://app/team/WEB/backlog", "Issues"), click(t, 100, "AddButton")}
	if res := l.RecognizeSignal(rec(lead), "OnTheTeamsTab"); len(res.Matches) != 1 || res.Matches[0].Binds["tab"] != "backlog" {
		t.Fatalf("%+v %v", res.Matches, res.Why)
	}
	// A leading state reads the page before the first event: a navigation after
	// it doesn't count.
	late := []*Event{click(t, 100, "AddButton"), navEv(200, NavPushed, "http://app/team/WEB/backlog", "Issues")}
	if res := l.RecognizeSignal(rec(late), "OnTheTeamsTab"); len(res.Matches) != 0 {
		t.Fatalf("%+v", res.Matches)
	}
}

// A navigation held by view name alone (the older capture) can say which view,
// not which parameters: a state that reads one is unobserved, never held.
func TestAtNeedsTheURLToReadParameters(t *testing.T) {
	l := loadNav(t, navSignals)
	byName := []*Event{loadEv(0, "", "Home"), {At: at(100), Kind: KNavigate, Target: viewTarget("Issues"), Desc: "navigated to Issues"}}
	res := l.RecognizeSignal(rec(byName), "LoadsATab")
	if len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("parameters of a navigation with no URL are unobserved: %+v", res)
	}
	has(t, strings.Join(res.Unjudged, ";"), "carries no URL")
}

// The record's wire form keeps the URL and how the page navigated, and a
// capture's navigate carries them too.
func TestNavigationSurvivesTheWireAndCaptures(t *testing.T) {
	l := loadNav(t, navSignals)
	r := rec([]*Event{loadEv(0, "http://app/", "Home"), navEv(120, NavReplaced, "http://app/team/WEB/active", "Issues")})
	data, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var back Record
	if err := back.UnmarshalJSON(data); err != nil {
		t.Fatal(err)
	}
	if e := back.Events[1]; e.URL != "http://app/team/WEB/active" || e.Nav != NavReplaced {
		t.Errorf("round trip lost it: %+v", e)
	}
	if res := l.RecognizeSignal(&back, "LoadsATab"); len(res.Matches) != 1 {
		t.Fatalf("%v", res.Why)
	}

	c := &SessionCapture{Start: at(0).UnixMilli(), Actions: []CaptureAction{
		{At: at(0).UnixMilli(), Kind: KNavigate, Target: "Home", URL: "http://app/"},
		{At: at(130).UnixMilli(), Kind: KNavigate, Target: "Issues", URL: "http://app/team/WEB/active", History: NavReplaced},
	}}
	rc, err := l.Record(c)
	if err != nil {
		t.Fatal(err)
	}
	if res := l.RecognizeSignal(rc, "LoadsATab"); len(res.Matches) != 1 {
		t.Fatalf("a capture that says where the page went: %v %v", res.Why, res.Unjudged)
	}
	if userAction(rc.Events[1]) {
		t.Error("a capture's replace is the app's")
	}
	c.Actions[1].History = "sideways"
	if _, err := l.Record(c); err == nil {
		t.Error("a history that isn't pushed, replaced or traversed is refused")
	}
	c.Actions[1].History, c.Actions[1].Kind = NavPushed, KClick
	if _, err := l.Record(c); err == nil {
		t.Error("only a navigate has a history")
	}
}

// A capture's navigate that says only where the page went (a recorder sends
// each one as a `navigate` with `history`) is at the view the corpus gives its
// URL, as the driver's own record has it, so `navigate: VIEW` matches it and its
// description says where.
func TestCaptureNavigateWithOnlyAURL(t *testing.T) {
	l := loadNav(t, navSignals)
	c := &SessionCapture{Start: at(0).UnixMilli(), Actions: []CaptureAction{
		{At: at(0).UnixMilli(), Kind: KNavigate, URL: "http://app/"},
		{At: at(130).UnixMilli(), Kind: KNavigate, URL: "http://app/team/WEB/active", History: NavReplaced},
	}}
	rc, err := l.Record(c)
	if err != nil {
		t.Fatal(err)
	}
	if e := rc.Events[0]; e.Target == nil || e.Target.Parts[0].Name != "Home" || e.Desc != "navigated to /" {
		t.Errorf("a load that carries only a URL: %+v", e)
	}
	if res := l.RecognizeSignal(rc, "LoadsATab"); len(res.Matches) != 1 {
		t.Fatalf("the capture's navigation sequence: %v %v", res.Why, res.Unjudged)
	}
}

// ---------------------------------------------------------------------------
// the driver

// navBackend is a page that keeps a log of its navigations: what the app does
// after each command is scripted by `then`, stamped on the fake clock.
type navBackend struct {
	*fakeBackend
	watched, drains int
	log             []Navigation
	then            func(n *navBackend, cmd string)
}

func (n *navBackend) WatchHistory() error             { n.watched++; return nil }
func (n *navBackend) LastNavigation() (string, error) { return "pushed", nil }
func (n *navBackend) BeginNavigations() (string, error) {
	n.drains++
	n.log = nil
	return "http://app/", nil
}
func (n *navBackend) DrainNavigations() ([]Navigation, error) {
	n.drains++
	out := n.log
	n.log = nil
	return out, nil
}
func (n *navBackend) Load(u string) error {
	if n.then != nil {
		n.then(n, "load "+u)
	}
	return n.fakeBackend.Load(u)
}
func (n *navBackend) Click(q string) error {
	if n.then != nil {
		n.then(n, "click "+q)
	}
	return n.fakeBackend.Click(q)
}

func (n *navBackend) push(how, url string, after time.Duration) {
	n.log = append(n.log, Navigation{Type: how, URL: url, At: n.now.Add(after)})
}

const driveNav = `version: 1
environments:
  test-cli:
    causes: [click, input, key, navigate, reload, end]
    observes: [click, input, key, submit, navigate, request, response, message, appear, vanish, end, state]
signals:
  - name: LoadsThenClicksThenReloads
    match:
      seq:
        - navigate: Home
        - click: AddButton
        - reload:
`

func runNav(t *testing.T, b *navBackend, record bool) (*Trace, []*Event) {
	t.Helper()
	l := loadNav(t, driveNav)
	b.fakeBackend = &fakeBackend{}
	r := newRunnerOn(l, b, b.fakeBackend)
	var evs []*Event
	if record {
		r.OnAct = func(e *Event) { evs = append(evs, e) }
	}
	tr := r.Run(mustInvert(t, l, "LoadsThenClicksThenReloads", Options{}))
	r.drainNavigations()
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].At.Before(evs[j].At) })
	return tr, evs
}

// Every navigation the page makes comes out as a navigate event with its URL,
// among the driver's own, in time order: the redirect after the load, the
// router's push while the click runs, and (read before the reload replaces the
// document) the log that went with it.
func TestDriverRecordsThePagesNavigations(t *testing.T) {
	b := &navBackend{}
	b.then = func(n *navBackend, cmd string) {
		switch {
		case strings.HasPrefix(cmd, "load") && n.drains == 2:
			n.push(NavReplaced, "http://app/team/WEB/active", time.Millisecond)
			n.now = n.now.Add(50 * time.Millisecond) // the load takes a while
		case strings.HasPrefix(cmd, "click"):
			// the push lands while the command runs: before the click, which is
			// stamped when the command returns, is
			n.now = n.now.Add(3 * time.Millisecond)
			n.push(NavPushed, "http://app/team/WEB/backlog", 0)
			n.now = n.now.Add(20 * time.Millisecond)
		}
	}
	tr, evs := runNav(t, b, true)
	if !tr.OK {
		t.Fatalf("%+v", tr.Failure)
	}
	var kinds []string
	for _, e := range evs {
		kinds = append(kinds, string(e.Kind)+"/"+e.Nav+" "+e.URL)
	}
	if len(evs) != 5 || evs[0].Kind != KNavigate || evs[0].URL != "http://app/" || evs[0].Nav != "" || evs[4].Kind != KReload {
		t.Fatalf("events: %q", kinds)
	}
	redirect, click, push := evs[1], evs[2], evs[3]
	if redirect.Nav != NavReplaced || redirect.URL != "http://app/team/WEB/active" || redirect.Target == nil || redirect.Target.Parts[0].Name != "Issues" {
		t.Errorf("redirect: %+v", redirect)
	}
	if !redirect.At.After(evs[0].At) {
		t.Errorf("the load is stamped when it began, so the redirect during it comes after: %v vs %v", redirect.At, evs[0].At)
	}
	if click.Kind != KClick || push.Nav != NavPushed || push.At.Before(click.At) {
		t.Errorf("the push the click made is recorded after the click: %q", kinds)
	}
	if b.watched == 0 {
		t.Error("the driver must watch the history to keep the log")
	}
}

// What the driver does with the log, by how the page and the run are set up:
// without a record there is nothing to tell, so the log isn't started or read;
// what the page did before the drive (the setup's own redirect) isn't the
// drive's; a page whose log can't be read can't be recorded, so the run fails at
// the start; and a sightmap that can't register the watcher records the driver's
// own events, with a note.
type brokenLog struct{ *navBackend }

func (brokenLog) BeginNavigations() (string, error) { return "", os.ErrClosed }

type noPersist struct{ *navBackend }

func (noPersist) WatchHistory() error { return ErrNoPersist }

func TestDriverNavigationLog(t *testing.T) {
	for _, tc := range []struct {
		name    string
		record  bool
		backend func(f *fakeBackend) (Backend, *navBackend)
		wantOK  bool
		note    string // in the trace's notes
		idle    bool   // the log is neither started nor read
	}{
		{name: "without a record", backend: func(f *fakeBackend) (Backend, *navBackend) {
			n := &navBackend{fakeBackend: f}
			return n, n
		}, wantOK: true, idle: true},
		{name: "navigations from before the drive are discarded", record: true, backend: func(f *fakeBackend) (Backend, *navBackend) {
			n := &navBackend{fakeBackend: f}
			n.log = []Navigation{{Type: NavReplaced, URL: "http://app/team/OLD/active", At: time.Unix(1990, 0)}}
			return n, n
		}, wantOK: true},
		{name: "an unreadable log fails the run", record: true, backend: func(f *fakeBackend) (Backend, *navBackend) {
			n := &navBackend{fakeBackend: f}
			return brokenLog{n}, n
		}},
		{name: "a sightmap that can't watch records the driver's own events", record: true, backend: func(f *fakeBackend) (Backend, *navBackend) {
			n := &navBackend{fakeBackend: f}
			return noPersist{n}, n
		}, wantOK: true, note: "navigations aren't recorded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := loadNav(t, driveNav)
			f := &fakeBackend{}
			b, n := tc.backend(f)
			r := newRunnerOn(l, b, f)
			var evs []*Event
			if tc.record {
				r.OnAct = func(e *Event) { evs = append(evs, e) }
			}
			tr := r.Run(mustInvert(t, l, "LoadsThenClicksThenReloads", Options{}))
			if tr.OK != tc.wantOK {
				t.Fatalf("OK = %v, want %v: %+v", tr.OK, tc.wantOK, tr.Failure)
			}
			if tc.idle && (n.watched != 0 || n.drains != 0) {
				t.Errorf("watched %d, drained %d", n.watched, n.drains)
			}
			for _, e := range evs {
				if strings.Contains(e.URL, "OLD") {
					t.Errorf("a navigation from before the drive is in the record: %+v", e)
				}
			}
			if tc.note != "" {
				has(t, strings.Join(tr.Notes, "\n"), tc.note)
				if len(evs) == 0 {
					t.Error("the driver's own events are still recorded")
				}
			}
		})
	}
}

// A navigation the page logged before the drive acts is read before the action,
// whatever the action does: a click that follows a link replaces the document,
// and the old document's log goes with it.
func TestDriverReadsNavigationsBeforeAnActionThatReplacesTheDocument(t *testing.T) {
	b := &navBackend{}
	b.then = func(n *navBackend, cmd string) {
		switch {
		case strings.HasPrefix(cmd, "load") && n.drains == 2:
			// the router pushes a route once the page has booted
			n.push(NavPushed, "http://app/team/WEB/backlog", 10*time.Millisecond)
		case strings.HasPrefix(cmd, "click"):
			n.log = nil // the click navigates to a new document: its log is gone
		}
	}
	tr, evs := runNav(t, b, true)
	if !tr.OK {
		t.Fatalf("%+v", tr.Failure)
	}
	for _, e := range evs {
		if e.Nav == NavPushed && e.URL == "http://app/team/WEB/backlog" {
			return
		}
	}
	t.Fatalf("the push before the click was lost with the document: %d events", len(evs))
}

// The CLI backend starts the log and reads the URL with one eval.
func TestCLIBackendBeginsNavigationsWithTheURL(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sightmap")
	log := filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\n" + `case "$2" in eval) echo '"http://app/team/WEB/active?a=b"';; esac` + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	b := &CLIBackend{Bin: bin, CorpusDir: dir, Dir: dir}
	u, err := b.BeginNavigations()
	if err != nil || u != "http://app/team/WEB/active?a=b" {
		t.Fatalf("%q %v", u, err)
	}
	calls, _ := os.ReadFile(log)
	if n := strings.Count(string(calls), "\n"); n != 1 || !strings.Contains(string(calls), "splice(0)") || !strings.Contains(string(calls), "location.href") {
		t.Errorf("the log is cleared and the URL read in one eval: %q", calls)
	}
}

// The CLI backend reads the log with one eval and parses what it prints.
func TestCLIBackendDrainsNavigations(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sightmap")
	script := "#!/bin/sh\n" + `case "$2" in eval) echo '[{"type": "replaced", "url": "http://app/team/WEB/active", "at": 1700000000123}, {"type": "pushed", "url": "http://app/team/WEB/backlog", "at": 1700000000456}]';; esac` + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	b := &CLIBackend{Bin: bin, CorpusDir: dir, Dir: dir}
	got, err := b.DrainNavigations()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Type != NavReplaced || got[1].URL != "http://app/team/WEB/backlog" || got[0].At.UnixMilli() != 1700000000123 {
		t.Errorf("%+v", got)
	}
	if !strings.Contains(historyScript, navLogVar) || !strings.Contains(historyScript, "currententrychange") {
		t.Error("the persisted script must keep the log")
	}
}

// ---------------------------------------------------------------------------
// the page a record begins on

const landSignals = `version: 1
environments:
  test-cli:
    causes: [click, input, key, navigate, reload, end]
    observes: [click, input, key, submit, navigate, request, response, message, appear, vanish, end, state]
signals:
  - name: OnATab
    match:
      seq:
        - state: {at: 'Issues[team=$team][tab=$tab]'}
        - click: AddButton
    yields: {tab: $tab}
  - name: GoesHome
    match:
      seq:
        - navigate: Home
        - click: AddButton
  - name: Click
    match: {click: AddButton}
checks:
  - name: lands-on-a-tab
    drive: {signal: Click}
    expect: {signal: OnATab}
  - name: ends-on-a-tab
    expect: {state: {at: 'Issues[tab=active]'}}
  - name: lands-home
    drive: {signal: Click}
    expect: {state: {at: Home}}
`

// pageAt is a page that is somewhere when the drive starts: what a `url:`
// binding's load left.
type pageAt struct {
	*fakeBackend
	url string
}

func (p pageAt) Page() (PageInfo, error) { return PageInfo{URL: p.url}, nil }

// A check whose `given:` was set up by a load has no navigation of the drive's
// to say where the page was. The record begins with the page the setup left, so
// `{at: VIEW}` reads it: before the first event, and as the settled page.
func TestRecordBeginsOnTheLandedPage(t *testing.T) {
	l := loadNav(t, landSignals)
	run := func(name, url string) *CheckResult {
		f := &fakeBackend{}
		return (&Checker{R: newRunnerOn(l, pageAt{f, url}, f)}).Run(l.CheckNamed(name))
	}
	if res := run("lands-on-a-tab", "http://app/team/WEB/backlog?fixture=seed"); res.Status != StatusPass {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
	if res := run("lands-on-a-tab", "http://app/"); res.Status != StatusFail {
		t.Fatalf("a page at Home is not on a tab: %s %+v", res.Status, res.Problems)
	}
	if res := run("ends-on-a-tab", "http://app/team/WEB/active"); res.Status != StatusPass {
		t.Fatalf("a drive-less check reads the settled page: %s %+v", res.Status, res.Problems)
	}
	// The drive's click is the only thing the person did: landing isn't an event
	// the drive caused, and a pattern's `navigate:` doesn't take it for one.
	res := run("lands-home", "http://app/")
	if res.Status != StatusPass {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
	ev := res.Record.Events[0]
	if ev.Kind != KNavigate || ev.Nav != NavLanded || ev.URL != "http://app/" || ev.Target == nil || ev.Target.Parts[0].Name != "Home" || userAction(ev) {
		t.Errorf("the record begins with %+v", ev)
	}
	if got := l.RecognizeSignal(rec([]*Event{ev, click(t, 100, "AddButton")}), "GoesHome"); len(got.Matches) != 0 {
		t.Fatalf("the landing is not a `navigate:`: %+v", got.Matches)
	}
}

// pageAtRaces is a page whose router moved on between the driver's reading of
// the page and the log's start: the URL read with the log is the later one.
type pageAtRaces struct {
	*navBackend
	stale, current string
}

func (p pageAtRaces) Page() (PageInfo, error) { return PageInfo{URL: p.stale}, nil }
func (p pageAtRaces) BeginNavigations() (string, error) {
	p.navBackend.log = nil
	return p.current, nil
}

// The record begins on the page the log began on, read in the same call as the
// log's start, so a route change after the setup is not dropped with the log.
func TestRecordLandedPageIsReadWithTheNavigationLog(t *testing.T) {
	l := loadNav(t, landSignals)
	f := &fakeBackend{}
	nb := &navBackend{fakeBackend: f}
	b := pageAtRaces{nb, "http://app/", "http://app/team/WEB/backlog"}
	res := (&Checker{R: newRunnerOn(l, b, f)}).Run(l.CheckNamed("lands-on-a-tab"))
	if res.Status != StatusPass {
		t.Fatalf("the record began on the stale page: %s %+v", res.Status, res.Problems)
	}
	if ev := res.Record.Events[0]; ev.Nav != NavLanded || ev.URL != "http://app/team/WEB/backlog" {
		t.Errorf("the record begins with %+v", ev)
	}
}

// A capture says the page it began on with `url`.
func TestCaptureBeginsOnItsURL(t *testing.T) {
	l := loadNav(t, landSignals)
	c := &SessionCapture{Start: at(0).UnixMilli(), URL: "http://app/team/WEB/all", Actions: []CaptureAction{{At: at(500).UnixMilli(), Kind: KClick, Target: "AddButton"}}}
	r, err := l.Record(c)
	if err != nil {
		t.Fatal(err)
	}
	res := l.RecognizeSignal(r, "OnATab")
	if len(res.Matches) != 1 || res.Matches[0].Binds["tab"] != "all" {
		t.Fatalf("%v %v", res.Why, res.Unjudged)
	}
	c.URL = ""
	r, _ = l.Record(c)
	if res := l.RecognizeSignal(r, "OnATab"); len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("a capture that says nothing about where it began can't judge: %+v", res)
	}
}

// ---------------------------------------------------------------------------
// view properties read from the query string

const querySignals = `version: 1
environments:
  test-cli:
    causes: [click, input, key, navigate, reload, end]
    observes: [click, input, key, submit, navigate, request, response, message, appear, vanish, end, state]
signals:
  - name: InboxIssue
    match:
      seq:
        - navigate: Inbox
        - state: {at: 'Inbox[issue=$issue]'}
          within: 1s
    yields: {issue: $issue}
  - name: InboxIssueIsWeb130
    match:
      seq:
        - navigate: Inbox
        - state: {at: 'Inbox[issue=WEB-130]'}
          within: 1s
  - name: InboxIssueBoundThenCompared
    match:
      seq:
        - navigate: Inbox
        - state: {at: 'Inbox[issue=$issue]'}
          within: 1s
        - state: {at: 'Inbox[issue=$issue]'}
          within: 1s
  - name: InboxIssueTwice
    match:
      seq:
        - navigate: Inbox
        - state: {at: 'Inbox[issue!=WEB-1][issue=WEB-130]'}
          within: 1s
  - name: InboxIssueAfter
    match:
      seq:
        - navigate: Inbox
        - state: {at: 'Inbox[issue=WEB-130]'}
          after: 500ms
          within: 2s
  - name: InboxIssueHeld
    match:
      seq:
        - navigate: Inbox
        - state: {at: 'Inbox[issue=WEB-130]'}
          hold: 300ms
  - name: TeamIssue
    match:
      seq:
        - navigate: Home
        - state: {at: 'Issue[id=$id]'}
          within: 1s
    yields: {id: $id}
  - name: NotIssueWeb1
    match:
      seq:
        - navigate: Home
        - state: {at: 'Issue[id!=WEB-1]'}
          within: 1s
  - name: InboxRoute
    match:
      seq:
        - navigate: Home
        - state: {at: Inbox}
          within: 1s
`

// urlBackend is a page at a URL: the one the driver loaded, then, after
// `later`, whatever the app moves it to.
type urlBackend struct {
	*fakeBackend
	url        string
	then       string
	after      time.Duration
	afterReads int // or after this many reads of the page
	reads      int
	loaded     time.Time
	expects    []string
}

func (u *urlBackend) Load(raw string) error {
	u.loaded = u.now
	return u.fakeBackend.Load(raw)
}

func (u *urlBackend) Page() (PageInfo, error) {
	u.reads++
	if u.then != "" && (u.afterReads > 0 && u.reads > u.afterReads || u.afterReads == 0 && !u.now.Before(u.loaded.Add(u.after))) {
		return PageInfo{URL: u.then}, nil
	}
	return PageInfo{URL: u.url}, nil
}

func (u *urlBackend) Expect(q string, o ExpectOpts) (ExpectResult, error) {
	if o.URL != "" {
		u.expects = append(u.expects, o.URL)
	}
	return u.fakeBackend.Expect(q, o)
}

func runQuery(t *testing.T, sig string, b *urlBackend) *Trace {
	t.Helper()
	l := loadNav(t, querySignals)
	b.fakeBackend = &fakeBackend{}
	return newRunnerOn(l, b, b.fakeBackend).Run(mustInvert(t, l, sig, Options{}))
}

// The driver reads a view's properties off the page's URL, route parameters
// and query properties alike, and judges the route and the properties as one
// condition on one sampled URL.
func TestAtDriverJudgesTheURL(t *testing.T) {
	const inbox = "http://app/inbox"
	cases := []struct {
		name   string
		signal string
		b      *urlBackend
		ok     bool
		binds  map[string]string // what the trace yields
		want   []string          // in the failure's want
		saw    []string          // in the failure's saw
		daemon string            // the URL glob the daemon must have been asked to wait for
	}{
		// A query property: a capture binds to it ("" when the query has no such
		// key), and a literal or bound value is waited for.
		{name: "capture binds the query value", signal: "InboxIssue", b: &urlBackend{url: inbox + "?issue=WEB-130&fixture=seed"},
			ok: true, binds: map[string]string{"issue": "WEB-130"}},
		{name: "no such key binds the empty string", signal: "InboxIssue", b: &urlBackend{url: inbox + "?fixture=seed"},
			ok: true, binds: map[string]string{"issue": ""}},
		{name: "a literal the URL carries", signal: "InboxIssueIsWeb130", b: &urlBackend{url: inbox + "?issue=WEB-130"}, ok: true},
		{name: "a literal it doesn't", signal: "InboxIssueIsWeb130", b: &urlBackend{url: inbox + "?issue=WEB-131"},
			want: []string{`Inbox[issue="WEB-130"]`}, saw: []string{"/inbox?issue=WEB-131"}},
		{name: "the app sets the query after the load", signal: "InboxIssueIsWeb130",
			b: &urlBackend{url: inbox, then: inbox + "?issue=WEB-130", after: 300 * time.Millisecond}, ok: true},
		{name: "a bound capture is compared afterwards", signal: "InboxIssueBoundThenCompared", b: &urlBackend{url: inbox + "?issue=WEB-130"}, ok: true},
		{name: "a bound capture that changed", signal: "InboxIssueBoundThenCompared",
			b: &urlBackend{url: inbox + "?issue=WEB-130", then: inbox + "?issue=WEB-9", afterReads: 1}},

		// The route and the query are one condition on one URL: a page on another
		// route carrying the query value has not reached the view.
		{name: "another route with the query value", signal: "InboxIssueIsWeb130", b: &urlBackend{url: "http://app/other?issue=WEB-130"},
			saw: []string{"/other?issue=WEB-130"}},
		{name: "the route and the query never held together", signal: "InboxIssueIsWeb130",
			b: &urlBackend{url: inbox + "?issue=WEB-1", then: "http://app/other?issue=WEB-130", after: 200 * time.Millisecond}},
		{name: "a capture binds from the URL that passed", signal: "InboxIssue",
			b:  &urlBackend{url: "http://app/other?issue=WEB-130", then: inbox + "?issue=WEB-7", after: 200 * time.Millisecond},
			ok: true, binds: map[string]string{"issue": "WEB-7"}},

		// Each predicate on a property compares with its own value.
		{name: "two predicates on one property both hold", signal: "InboxIssueTwice", b: &urlBackend{url: inbox + "?issue=WEB-130"}, ok: true},
		{name: "one of two predicates fails", signal: "InboxIssueTwice", b: &urlBackend{url: inbox + "?issue=WEB-1"},
			want: []string{`issue!="WEB-1"`, `issue="WEB-130"`}},

		// after: and hold: are measured against the whole condition.
		{name: "after: the condition held from the start", signal: "InboxIssueAfter", b: &urlBackend{url: inbox + "?issue=WEB-130"}},
		{name: "after: the query arrives at 700ms", signal: "InboxIssueAfter",
			b: &urlBackend{url: inbox + "?issue=WEB-1", then: inbox + "?issue=WEB-130", after: 700 * time.Millisecond}, ok: true},
		{name: "hold: the query appeared after the route had held", signal: "InboxIssueHeld",
			b: &urlBackend{url: inbox + "?issue=WEB-1", then: inbox + "?issue=WEB-130", after: 100 * time.Millisecond}},
		{name: "hold: the whole condition held throughout", signal: "InboxIssueHeld", b: &urlBackend{url: inbox + "?issue=WEB-130"}, ok: true},

		// A route parameter binds as before; `!=` on one is a comparison, not an
		// equality with the other value.
		{name: "route parameter binds", signal: "TeamIssue", b: &urlBackend{url: "http://app/issue/WEB-7"},
			ok: true, binds: map[string]string{"id": "WEB-7"}},
		{name: "route parameter !=, another issue", signal: "NotIssueWeb1", b: &urlBackend{url: "http://app/issue/WEB-7"}, ok: true},
		{name: "route parameter !=, the issue it excludes", signal: "NotIssueWeb1", b: &urlBackend{url: "http://app/issue/WEB-1"},
			want: []string{`id!="WEB-1"`}, saw: []string{"/issue/WEB-1"}},

		// A state about the route alone is still waited for by the daemon.
		{name: "route only goes to the daemon", signal: "InboxRoute", b: &urlBackend{url: inbox}, ok: true, daemon: "/inbox"},
	}
	for _, tc := range cases {
		tr := runQuery(t, tc.signal, tc.b)
		if tr.OK != tc.ok {
			t.Errorf("%s: ok = %v, want %v: %+v", tc.name, tr.OK, tc.ok, tr.Failure)
			continue
		}
		for k, v := range tc.binds {
			if tr.Results[k] != v {
				t.Errorf("%s: %s = %q, want %q", tc.name, k, tr.Results[k], v)
			}
		}
		if !tr.OK {
			for _, w := range tc.want {
				has(t, tr.Failure.Want, w)
			}
			for _, w := range tc.saw {
				has(t, tr.Failure.Saw, w)
			}
		}
		if tc.daemon != "" && !slices.Contains(tc.b.expects, tc.daemon) {
			t.Errorf("%s: the daemon was asked to wait for %v, want %s", tc.name, tc.b.expects, tc.daemon)
		}
	}
}

// Recognition reads the query by the same rule, off the navigation's URL.
func TestAtReadsViewPropertiesFromTheQueryInARecord(t *testing.T) {
	l := loadNav(t, querySignals)
	with := func(raw string) *Record {
		return rec([]*Event{loadEv(0, "http://app/", "Home"), navEv(50, NavReplaced, raw, "Inbox")})
	}
	res := l.RecognizeSignal(with("http://app/inbox?issue=WEB-130&fixture=seed"), "InboxIssue")
	if len(res.Matches) != 1 || res.Matches[0].Binds["issue"] != "WEB-130" {
		t.Fatalf("%+v %v", res.Matches, res.Why)
	}
	// With no query the driver binds ""; so does the recognizer.
	res = l.RecognizeSignal(rec([]*Event{loadEv(0, "http://app/inbox?fixture=seed", "Inbox")}), "InboxIssue")
	if len(res.Matches) != 1 || res.Matches[0].Binds["issue"] != "" {
		t.Fatalf("%+v %v %v", res.Matches, res.Why, res.Unjudged)
	}
	if res := l.RecognizeSignal(with("http://app/inbox?issue=WEB-131"), "InboxIssueIsWeb130"); len(res.Matches) != 0 {
		t.Fatalf("WEB-131 is not WEB-130: %+v", res.Matches)
	}
	if res := l.RecognizeSignal(with("http://app/inbox?issue=WEB-130"), "InboxIssueIsWeb130"); len(res.Matches) != 1 {
		t.Fatalf("%v", res.Why)
	}
}
