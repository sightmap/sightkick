package signals

import (
	"strings"
	"testing"
)

// A signal that causes nothing (states, or a response it waits for) is an
// assertion when a procedure embeds it, not a reason the procedure can't run.
// On its own it still has nothing to perform.

const observesOnlySrc = `version: 1
environments:
  test-cli:
    causes: [click, input]
    observes: [click, input, request, response, state]
signals:
  - name: ListShowsItems
    match:
      seq:
        - state: FilterBar
        - state: 'ListStatus[status=ready]'
  - name: ListIsFetched
    match: {response: 'ListTodos[status=200]'}
  - name: ChooseAndSee
    match:
      seq:
        - click: 'FilterButton[filter=active]'
        - signal: ListShowsItems
        - signal: ListIsFetched
  # An embedded signal that acts but can't be performed still explains itself.
  - name: NeedsKeys
    match: {key: Enter}
  - name: ChooseThenKey
    match:
      seq:
        - click: 'FilterButton[filter=active]'
        - signal: NeedsKeys
checks:
  - name: choose-and-see
    env: test-cli
    drive: {signal: ChooseAndSee}
`

func TestASignalThatCausesNothingIsAnAssertionInAProcedure(t *testing.T) {
	rep := lintSrc(t, map[string]string{"x.yaml": observesOnlySrc})
	cells := map[string]*Cell{}
	for _, s := range rep.Signals {
		cells[s.Name] = s.Env["test-cli"]
	}

	// The procedure that embeds the assertions can be performed.
	if c := cells["ChooseAndSee"]; !c.Invert.OK {
		t.Errorf("ChooseAndSee should invert: %v", c.Invert.Reasons)
	}
	// The assertions alone have nothing to perform.
	for _, name := range []string{"ListShowsItems", "ListIsFetched"} {
		c := cells[name]
		if c.Invert.OK || !strings.Contains(strings.Join(c.Invert.Reasons, " "), "nothing to cause") {
			t.Errorf("%s alone: %+v", name, c.Invert)
		}
		if !c.Recognize.OK {
			t.Errorf("%s is still recognizable: %+v", name, c.Recognize)
		}
	}
	// A check that drives the procedure runs as a test, with no cannot-run.
	for _, d := range rep.Diagnostics {
		if d.Severity == "error" {
			t.Errorf("%s", d.Format())
		}
	}
	for _, c := range rep.Checks {
		if c.Name == "choose-and-see" && c.Runs["test-cli"] != ModeTest {
			t.Errorf("choose-and-see runs as %q: %v", c.Runs["test-cli"], c.Why)
		}
	}
	// What does act and can't be performed is still reported, via the callee.
	c := cells["ChooseThenKey"]
	if c.Invert.OK || !strings.Contains(strings.Join(c.Invert.Reasons, " "), "via NeedsKeys") {
		t.Errorf("ChooseThenKey: %+v", c.Invert)
	}
}

// The planner reads the embedded signal as observations: one act, then the
// states and the response waited for.
func TestAnEmbeddedAssertionPlansAsObservations(t *testing.T) {
	l := loadApp(t, map[string]string{"x.yaml": observesOnlySrc})
	p := mustInvert(t, l, "ChooseAndSee", Options{})
	var ops []string
	var walk func(steps []*Step)
	walk = func(steps []*Step) {
		for _, s := range steps {
			switch s.Op {
			case OpAct, OpObserve, OpState:
				ops = append(ops, string(s.Op)+" "+string(s.Node.Kind))
			}
			walk(s.Children)
		}
	}
	walk(p.Root)
	eq(t, ops, []string{"act click", "state state", "state state", "observe response"})
}
