package signals

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `hover:` is a caused event on a component query, like `click:`: it parses,
// binds what its query captures as a parameter, takes a gate, needs an
// environment that causes it, is performed by the CLI driver as `browser
// hover`, and is recognized from a capture's `hover` action.

func TestHoverParsesAsACausedEvent(t *testing.T) {
	l := loadRun(t, "hover")
	sg := l.r.sigs["DeleteByHover"]
	first := sg.Match.Children[0]
	if first.Kind != KHover || first.Query == nil || first.Query.Raw != "TodoItem[id=$id]" || first.Gate == nil {
		t.Fatalf("hover element: %+v", first)
	}
	if got := first.Describe(); got != "hover: TodoItem[id=$id]" {
		t.Errorf("Describe = %q", got)
	}
	var id *Capture
	for _, c := range sg.Captures {
		if c.Name == "id" {
			id = c
		}
	}
	if id == nil || id.Kind != CParam {
		t.Fatalf("$id binds on a caused hover, so it is a parameter: %+v", id)
	}
}

func TestHoverNeedsAnEnvironmentThatCausesIt(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "run", "hover.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	rep := lintFiles(t, map[string]string{"signals.yaml": string(src)})
	var cells map[string]*Cell
	for _, s := range rep.Signals {
		if s.Name == "DeleteByHover" {
			cells = s.Env
		}
	}
	if c := cells["test-cli"]; c == nil || !c.Invert.OK {
		t.Fatalf("test-cli causes hover: %+v", c)
	}
	c := cells["clicks-only"]
	if c == nil || c.Invert.OK || !strings.Contains(strings.Join(c.Invert.Reasons, ";"), "hover: TodoItem[id=$id] not causable in clicks-only") {
		t.Fatalf("clicks-only can't cause a hover: %+v", c)
	}
	if c := cells["analytics"]; c == nil || !c.Recognize.OK {
		t.Fatalf("analytics observes hover, so it recognizes the signal: %+v", c)
	}
}

func TestHoverIsAKnownCauseToken(t *testing.T) {
	rep := lintFiles(t, map[string]string{"x.yaml": `version: 1
environments:
  e:
    causes: [hover, hovr]
    observes: [hover, state]
`})
	var msgs []string
	for _, d := range rep.Diagnostics {
		msgs = append(msgs, d.Message)
	}
	all := strings.Join(msgs, "\n")
	if !strings.Contains(all, `"hovr"`) || strings.Contains(all, `"hover"`) {
		t.Fatalf("hover is a cause and observe token, hovr is not:\n%s", all)
	}
}

func TestRunHoversThenClicks(t *testing.T) {
	l := loadRun(t, "hover")
	f := &fakeBackend{}
	hovered := false
	f.onHover = func(f *fakeBackend, q string) { hovered = true }
	f.onClick = func(f *fakeBackend, q string) {
		f.add("DELETE", "/api/todos/n1", 204, "DeleteTodo", "status", "204")
	}
	f.expect = func(q string, o ExpectOpts) ExpectResult {
		// The delete button shows only once the row is hovered.
		if strings.Contains(q, "TodoDeleteButton") && !hovered {
			return ExpectResult{OK: false, Msg: "no match"}
		}
		return ExpectResult{OK: true}
	}
	tr := runSignal(t, l, f, "DeleteByHover", Options{Params: map[string]any{"id": "n1"}})
	if !tr.OK {
		t.Fatalf("run failed: %+v", tr)
	}
	var acts []string
	for _, s := range tr.Steps {
		if s.Op == OpAct {
			acts = append(acts, s.Did)
		}
	}
	eq(t, acts, []string{`hovered TodoItem[id="n1"]`, `clicked TodoItem[id="n1"] TodoDeleteButton`})
}

func TestHoverIsRefusedWhereTheEnvironmentCantCauseIt(t *testing.T) {
	l := loadRun(t, "hover")
	msg := invertErr(t, l, "DeleteByHover", Options{Env: "clicks-only", Params: map[string]any{"id": "n1"}})
	has(t, msg, "hover")
}

func TestHoverIsRecognizedFromACapture(t *testing.T) {
	l := loadRun(t, "hover")
	raw := `{"start": 5000000, "actions": [
	  {"at": 5000100, "kind": "hover", "target": "TodoItem[id=n1]"},
	  {"at": 5000400, "kind": "click", "target": "TodoItem[id=n1] TodoDeleteButton"}],
	 "network": [{"method": "DELETE", "url": "http://app/api/todos/n1", "status": 204, "ts": 5000450, "durationMs": 10, "matches": ["DeleteTodo"], "props": []}],
	 "samples": [{"key": "TodoItem", "at": 5000050, "rows": [{"id": "n1", "completed": "false"}]}]}`
	var c SessionCapture
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatal(err)
	}
	r, err := l.Record(&c)
	if err != nil {
		t.Fatal(err)
	}
	res := l.RecognizeSignal(r, "DeleteByHover")
	if len(res.Matches) != 1 || res.Matches[0].Binds["id"] != "n1" {
		t.Fatalf("one hover-then-delete, binding id: %+v", res)
	}

	// Without the hover the signal isn't there: the click alone is not it.
	c.Actions = c.Actions[1:]
	r, err = l.Record(&c)
	if err != nil {
		t.Fatal(err)
	}
	if res := l.RecognizeSignal(r, "DeleteByHover"); len(res.Matches) != 0 {
		t.Fatalf("no hover, no match: %+v", res)
	}
}

func TestCaptureRefusesAnUnknownActionKind(t *testing.T) {
	l := loadRun(t, "hover")
	_, err := l.Record(&SessionCapture{Actions: []CaptureAction{{At: 1, Kind: "scroll", Target: "TodoItem"}}})
	if err == nil || !strings.Contains(err.Error(), "click, focus, blur, hover, input, key and navigate") {
		t.Fatalf("err = %v", err)
	}
}

// A recorder may log hovers the pattern doesn't name (the pointer crossing
// other rows on its way). Over a change-driven capture, where a drive is its
// actions one after another, they don't interrupt it the way another click
// does.
func TestIncidentalHoverDoesNotInterruptADrive(t *testing.T) {
	l := loadRun(t, "hover")
	evs := func(between *Event) []*Event {
		out := []*Event{
			{At: at(100), Kind: KHover, Target: query(t, "TodoItem[id=n1]"), Desc: "hovered TodoItem[id=n1]"},
		}
		if between != nil {
			out = append(out, between)
		}
		return append(out, click(t, 400, "TodoItem[id=n1] TodoDeleteButton"),
			resp(450, "DeleteTodo", "DELETE → 204", row("status", "204")))
	}
	judge := func(r *Record) *NatCheck {
		rep, err := l.NaturalExperiments([]NamedRecord{{"s", r}}, "delete-by-hover")
		if err != nil {
			t.Fatal(err)
		}
		return rep.Checks[0]
	}
	hov := &Event{At: at(200), Kind: KHover, Target: query(t, "TodoItem[id=n2]"), Desc: "hovered TodoItem[id=n2]"}
	if c := judge(dense(rec(evs(hov), ob("TodoItem", 50, row("id", "n1", "completed", "false"))), [2]int{0, 3000})); c.Passed != 1 {
		t.Fatalf("a hover over another row on the way is not another action: %+v", c)
	}
	other := click(t, 200, "AddButton")
	if c := judge(dense(rec(evs(other), ob("TodoItem", 50, row("id", "n1", "completed", "false"))), [2]int{0, 3000})); c.Passed != 0 {
		t.Fatalf("a click in between is a different session of the page: %+v", c)
	}
}

// Under strict `next:` matching, a hover the pattern doesn't name is skipped like
// a derived edge, so a recorder that starts logging hovers doesn't break a match.
// A click in between still does.
func TestIncidentalHoverDoesNotBreakNextMatching(t *testing.T) {
	l := loadRun(t, "hover")
	matches := func(between *Event) int {
		evs := []*Event{click(t, 100, "TodoItem[id=n1] TodoDeleteButton")}
		if between != nil {
			evs = append(evs, between)
		}
		evs = append(evs, resp(300, "DeleteTodo", "DELETE → 204", row("status", "204")))
		return len(l.RecognizeSignal(rec(evs), "DeleteRightAway").Matches)
	}
	if n := matches(nil); n != 1 {
		t.Fatalf("click then response is the signal: %d matches", n)
	}
	hov := &Event{At: at(200), Kind: KHover, Target: query(t, "TodoItem[id=n2]"), Desc: "hovered TodoItem[id=n2]"}
	if n := matches(hov); n != 1 {
		t.Fatalf("an unnamed hover between the two does not interrupt next: %d matches", n)
	}
	if n := matches(click(t, 200, "AddButton")); n != 0 {
		t.Fatalf("a click between the two does: %d matches", n)
	}
}
