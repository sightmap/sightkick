package signals

import (
	"encoding/json"
	"strings"
	"testing"
)

// These tests judge scripted *dense* records: the samples are a change-driven
// timeline and the record says when it is complete (Cover). They are the
// contract a capture adapter shares (dok §20): a state held at the start of a
// span is observed, not guessed; edges are transitions between consecutive
// samples; a stretch the timeline didn't cover is unobserved, never a pass.

// dense gives the record complete coverage of [from, to] ms.
func dense(r *Record, spans ...[2]int) *Record {
	for _, s := range spans {
		r.Cover = append(r.Cover, Interval{From: at(s[0]), To: at(s[1])})
		if r.End.Before(at(s[1])) {
			r.End = at(s[1]) // as Loaded.Record does: the record runs as far as its coverage
		}
	}
	r.Seal()
	return r
}

var (
	onListSamples = func() []*Obs {
		return []*Obs{ob("FilterBar", 0, row()), ob("ListStatus", 0), ob("AddButton", 0, row("disabled", "false")),
			ob("TodoItem", 0, row("id", "seed-1", "completed", "false", "text", "milk"))}
	}
)

func nav(ms int) *Event { return navTodoList(ms) }

func TestAppearIsATransitionBetweenConsecutiveSamples(t *testing.T) {
	l := loadRun(t, "natural")
	// A row that wasn't there and is: an appear.
	appears := dense(rec([]*Event{nav(0), click(t, 100, "AddButton")},
		append(onListSamples(), ob("TodoItem", 300, row("id", "seed-1", "completed", "false"), row("id", "n9", "completed", "false")))...), [2]int{0, 3000})
	res := l.RecognizeSignal(appears, "AddAppears")
	if len(res.Matches) != 1 || res.Matches[0].Binds["id"] != "n9" {
		t.Fatalf("the new row appeared after the click: %+v", res)
	}
	// A row that was already there is not an appear, however long it stays.
	same := dense(rec([]*Event{nav(0), click(t, 100, "AddButton")}, onListSamples()...), [2]int{0, 3000})
	if res := l.RecognizeSignal(same, "AddAppears"); len(res.Matches) != 0 {
		t.Fatalf("seed-1 was on the page before the click: %+v", res.Matches)
	}
	// Two stretches of coverage with no navigation between them: the change
	// across the gap isn't a transition, because nothing was watching.
	gap := rec([]*Event{nav(0), click(t, 100, "AddButton")}, onListSamples()...)
	gap.Obs = append(gap.Obs, ob("TodoItem", 1500, row("id", "seed-1", "completed", "false"), row("id", "n9", "completed", "false")))
	gap = dense(gap, [2]int{0, 800}, [2]int{1500, 3000})
	if res := l.RecognizeSignal(gap, "AddAppears"); len(res.Matches) != 0 {
		t.Fatalf("no edge is inferred across a gap in coverage: %+v", res.Matches)
	}
	// Without coverage the samples are reads, not a timeline: edges are refused.
	reads := rec([]*Event{nav(0), click(t, 100, "AddButton")}, append(onListSamples(), ob("TodoItem", 300, row("id", "n9", "completed", "false")))...)
	res = l.RecognizeSignal(reads, "AddAppears")
	if len(res.Matches) != 0 || !strings.Contains(strings.Join(res.Unjudged, ";"), "state edge") {
		t.Fatalf("an edge over plain samples is refused: %+v", res)
	}
}

func TestAppearInANewDocumentIsItsFirstRead(t *testing.T) {
	l := loadRun(t, "natural")
	// The page was replaced (a navigation) and the watcher's first read of the
	// new document shows rows: they appeared in it. Nothing is inferred about
	// what the old document had.
	r := rec([]*Event{nav(0), nav(1000)},
		ob("TodoItem", 0), ob("TodoItem", 1200, row("id", "a", "completed", "false")))
	r.Cover = []Interval{{at(0), at(900)}, {at(1200), at(3000)}}
	r.Seal()
	l.prepare(r)
	edges := 0
	for _, e := range r.Events {
		if e.Kind == KEdge {
			edges++
		}
	}
	if edges != 1 {
		t.Fatalf("the new document's first read is one appear, got %d edges", edges)
	}
}

func TestVanishAndWithoutAnEdge(t *testing.T) {
	l := loadRun(t, "natural")
	// seed-1 is deleted: the row vanishes inside the window.
	gone := dense(rec([]*Event{nav(0), click(t, 100, "TodoItem[id=seed-1] TodoDeleteButton")},
		ob("FilterBar", 0, row()), ob("ListStatus", 0),
		ob("TodoItem", 0, row("id", "seed-1", "completed", "false")), ob("TodoItem", 250)), [2]int{0, 3000})
	if res := l.RecognizeSignal(gone, "RowGoes"); len(res.Matches) != 1 {
		t.Fatalf("%+v", res)
	}
	// It stays: no vanish, and the timeline shows it stayed (there's no match,
	// and nothing says "unobserved").
	stays := dense(rec([]*Event{nav(0), click(t, 100, "TodoItem[id=seed-1] TodoDeleteButton")},
		ob("TodoItem", 0, row("id", "seed-1", "completed", "false"))), [2]int{0, 3000})
	res := l.RecognizeSignal(stays, "RowGoes")
	if len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("the row stayed: a plain none, not unobserved: %+v", res)
	}

	// `without: {appear: TodoItem}` over the span of AddRefused: no row
	// appeared while the add was refused.
	refused := func(cover [][2]int, samples ...*Obs) *Record {
		evs := []*Event{nav(0), click(t, 100, "AddButton"), resp(300, "AddTodo", "POST → 500", row("status", "500"))}
		return dense(rec(evs, samples...), cover...)
	}
	quiet := refused([][2]int{{0, 3000}}, ob("TodoItem", 0, row("id", "seed-1")))
	if res := l.RecognizeSignal(quiet, "AddRefused"); len(res.Matches) != 1 {
		t.Fatalf("nothing appeared while the add was refused: %+v", res)
	}
	// `appear: TodoItem` is the query going from no match to some (dok §2.1): a
	// second row among others is not it. A row on an empty list is.
	more := refused([][2]int{{0, 3000}}, ob("TodoItem", 0, row("id", "seed-1")), ob("TodoItem", 250, row("id", "seed-1"), row("id", "n9")))
	if res := l.RecognizeSignal(more, "AddRefused"); len(res.Matches) != 1 {
		t.Fatalf("TodoItem was already showing: %+v", res)
	}
	// A row appearing on an empty list during the span breaks it.
	broken := refused([][2]int{{0, 3000}}, ob("TodoItem", 0), ob("TodoItem", 250, row("id", "n9")))
	if res := l.RecognizeSignal(broken, "AddRefused"); len(res.Matches) != 0 {
		t.Fatalf("a row appeared: %+v", res.Matches)
	}
	// The capture stops watching before the span ends: "it didn't appear" can't
	// be shown. Unobserved, not a match.
	short := refused([][2]int{{0, 200}}, ob("TodoItem", 0, row("id", "seed-1")))
	res = l.RecognizeSignal(short, "AddRefused")
	if len(res.Matches) != 0 || !strings.Contains(strings.Join(res.Unjudged, ";"), "can't be shown") {
		t.Fatalf("coverage ends mid-span: %+v", res)
	}
	// Never sampled at all: likewise.
	blind := refused([][2]int{{0, 3000}})
	if res := l.RecognizeSignal(blind, "AddRefused"); len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("a query nobody watched shows nothing absent: %+v", res)
	}
}

func TestNegatedStateOverAnInterval(t *testing.T) {
	l := loadRun(t, "natural")
	base := func(statusSamples ...*Obs) *Record {
		return dense(rec([]*Event{nav(0), click(t, 100, "AddButton")}, statusSamples...), [2]int{0, 3000})
	}
	// "No longer loading" is a level: the status line read "loading" until 600
	// ms and was gone after. The timeline has it within the 2 s.
	if res := l.RecognizeSignal(base(ob("ListStatus", 0, row("status", "loading")), ob("ListStatus", 600)), "NoSpinner"); len(res.Matches) != 1 {
		t.Fatalf("loading ended inside the window: %+v", res)
	}
	// Still loading at the end of the window: a definite fail to match (the
	// timeline shows it did hold).
	res := l.RecognizeSignal(base(ob("ListStatus", 0, row("status", "loading"))), "NoSpinner")
	if len(res.Matches) != 0 || !strings.Contains(res.Why, "still showing a match") {
		t.Fatalf("it kept loading: %+v", res)
	}
	// The key was never sampled: unobserved, not "not loading".
	res = l.RecognizeSignal(base(ob("FilterBar", 0, row())), "NoSpinner")
	if len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("an unwatched query is neither loading nor not: %+v", res)
	}
	// The window runs past the end of coverage and nothing in it satisfied the
	// state: unobserved. (What lies beyond coverage might have been satisfying.)
	cut := dense(rec([]*Event{nav(0), click(t, 100, "AddButton")}, ob("ListStatus", 0, row("status", "loading"))), [2]int{0, 900})
	res = l.RecognizeSignal(cut, "NoSpinner")
	if len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("coverage ended while still loading: %+v", res)
	}
	// A `without:` state: the row never held in the span (covered), or did.
	noRow := dense(rec([]*Event{nav(0), click(t, 100, "AddButton"), resp(300, "AddTodo", "POST → 500", row("status", "500"))},
		ob("TodoItem", 0)), [2]int{0, 3000})
	if res := l.RecognizeSignal(noRow, "AddThenNoRow"); len(res.Matches) != 1 {
		t.Fatalf("no row held over the span: %+v", res)
	}
	someRow := dense(rec([]*Event{nav(0), click(t, 100, "AddButton"), resp(300, "AddTodo", "POST → 500", row("status", "500"))},
		ob("TodoItem", 0), ob("TodoItem", 200, row("id", "x"))), [2]int{0, 3000})
	if res := l.RecognizeSignal(someRow, "AddThenNoRow"); len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("a row held during the span: %+v", res)
	}
}

func TestHoldNeedsTheWholeInterval(t *testing.T) {
	l := loadRun(t, "natural")
	typed := func(cover [2]int, samples ...*Obs) *Record {
		return dense(rec([]*Event{nav(0), fill(t, 100, "NewTodoField", "   ")}, samples...), cover)
	}
	// Disabled from 50 ms on, through 1.1 s: holds for 1 s.
	if res := l.RecognizeSignal(typed([2]int{0, 3000}, ob("AddButton", 50, row("disabled", "true"))), "StaysDisabled"); len(res.Matches) != 1 {
		t.Fatalf("%+v", res)
	}
	// It flips back before the second is up.
	flip := typed([2]int{0, 3000}, ob("AddButton", 50, row("disabled", "true")), ob("AddButton", 600, row("disabled", "false")))
	if res := l.RecognizeSignal(flip, "StaysDisabled"); len(res.Matches) != 0 {
		t.Fatalf("it stopped holding at 600 ms: %+v", res.Matches)
	}
	// Coverage ends after 500 ms: holding for a second can't be shown.
	short := typed([2]int{0, 600}, ob("AddButton", 50, row("disabled", "true")))
	res := l.RecognizeSignal(short, "StaysDisabled")
	if len(res.Matches) != 0 || !strings.Contains(strings.Join(res.Unjudged, ";"), "hold") {
		t.Fatalf("coverage too short for the hold: %+v", res)
	}
}

func TestGivenIsObservedOrUnobservedNeverGuessed(t *testing.T) {
	l := loadRun(t, "natural")
	chk := l.CheckNamed("add-shows-row")
	evs := []*Event{nav(0), click(t, 1000, "AddButton")}
	grow := ob("TodoItem", 1200, row("id", "seed-1", "completed", "false"), row("id", "n9", "completed", "false"))
	// Held: the page was loaded and showing before the click.
	r := dense(rec(evs, append(onListSamples(), grow)...), [2]int{0, 3000})
	rc := l.RecognizeCheck(r, chk)
	if rc.Status != RecMatched || rc.Spans[0].Given != "held" || rc.Spans[0].Verdict != "pass" {
		t.Fatalf("%+v", rc)
	}
	// Not sampled before the click (coverage only starts after it): unobserved.
	late := rec(evs, append(onListSamples()[:0], ob("FilterBar", 1100, row()), ob("ListStatus", 1100), grow)...)
	late = dense(late, [2]int{1100, 3000})
	rc = l.RecognizeCheck(late, chk)
	if rc.Status == RecMatched || rc.Spans[0].Given != "unobserved" {
		t.Fatalf("a given nobody watched is unobserved: %+v", rc)
	}
	// Sampled and loading: the given does not hold, so this isn't an instance.
	loading := dense(rec(evs, ob("FilterBar", 0, row()), ob("ListStatus", 0, row("status", "loading")), grow), [2]int{0, 3000})
	rc = l.RecognizeCheck(loading, chk)
	if rc.Status != RecNone || rc.Spans[0].Given != "not held" {
		t.Fatalf("%+v", rc)
	}
}

func TestSpanEndsAtThePersonsNextAction(t *testing.T) {
	l := loadRun(t, "natural")
	chk := l.CheckNamed("refused-adds-nothing")
	// The user clicks Add (refused) and then does something else at 400 ms:
	// the window's absence of a row is judged only up to there.
	evs := []*Event{nav(0), click(t, 100, "AddButton"), resp(200, "AddTodo", "POST → 500", row("status", "500")), click(t, 400, "AddButton")}
	r := dense(rec(evs, append(onListSamples(), ob("TodoItem", 500, row("id", "seed-1", "completed", "false"), row("id", "n9", "completed", "false")))...), [2]int{0, 3000})
	rc := l.RecognizeCheck(r, chk)
	if rc.Status != RecMatched || rc.Spans[0].Verdict != "pass" {
		t.Fatalf("the row appeared after the person's next action, which is another span: %+v", rc)
	}
	// And the second click is its own occurrence, with no 5xx under it.
	if len(rc.Spans) != 2 || rc.Spans[1].Counted {
		t.Fatalf("the second add was answered by nothing the condition names: %+v", rc.Spans)
	}
}

func TestCoverageRoundTripsAndIsValidated(t *testing.T) {
	l := loadRun(t, "natural")
	capture := func(cover string) string {
		return `{"start": 5000000, "actions": [{"at": 5000100, "kind": "click", "target": "AddButton"}], "network": [], "console": [],
		"samples": [{"key": "TodoItem", "at": 5000000, "rows": []}], "coverage": ` + cover + `}`
	}
	var c SessionCapture
	if err := json.Unmarshal([]byte(capture(`[{"from": 5000000, "to": 5003000}]`)), &c); err != nil {
		t.Fatal(err)
	}
	r, err := l.Record(&c)
	if err != nil || !r.Dense() || len(r.Cover) != 1 {
		t.Fatalf("%v %+v", err, r)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var back Record
	if err := json.Unmarshal(data, &back); err != nil || !back.Dense() {
		t.Fatalf("coverage survives a record's JSON: %v", err)
	}
	for _, bad := range []string{`[{"from": 9, "to": 3}]`, `[{"from": 5000000, "to": 5002000}, {"from": 5001000, "to": 5003000}]`} {
		var c SessionCapture
		_ = json.Unmarshal([]byte(capture(bad)), &c)
		if _, err := l.Record(&c); err == nil {
			t.Errorf("coverage %s should be refused", bad)
		}
	}
	// No coverage at all is the older capture: still read, judged on reads.
	var old SessionCapture
	_ = json.Unmarshal([]byte(capture(`[]`)), &old)
	if r, err := l.Record(&old); err != nil || r.Dense() {
		t.Fatalf("%v", err)
	}
}
