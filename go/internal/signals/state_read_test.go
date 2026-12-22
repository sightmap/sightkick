package signals

import (
	"regexp"
	"strings"
	"testing"
)

// page is a scripted DOM for the state reads: a list of todo items, each with
// the children it has. It answers the queries the runner sends, which are the
// only forms these tests use: `TodoItem[...]` and `TodoItem[...] CHILD[...]`.
type pageItem struct {
	props    map[string]string // id, text, completed (absent when the row lacks it)
	children map[string]map[string]string
}

type page []pageItem

var (
	compoundRe = regexp.MustCompile(`(\w+)((?:\[[^\]]*\])*)`)
	predRe     = regexp.MustCompile(`\[(\w+)="((?:[^"\\]|\\.)*)"\]`)
)

func holdsAll(q string, props map[string]string) bool {
	for _, m := range predRe.FindAllStringSubmatch(q, -1) {
		if v, ok := props[m[1]]; !ok || v != m[2] {
			return false
		}
	}
	return true
}

// rows answers a query with the properties asked, in document order.
func (p page) rows(q string, want []string) []map[string]string {
	parts := compoundRe.FindAllStringSubmatch(q, -1)
	var out []map[string]string
	for _, it := range p {
		if !holdsAll(parts[0][2], it.props) {
			continue
		}
		rows := []map[string]string{it.props}
		if len(parts) > 1 {
			rows = nil
			if c, ok := it.children[parts[1][1]]; ok && holdsAll(parts[1][2], c) {
				rows = append(rows, c)
			}
		}
		for _, r := range rows {
			row := map[string]string{}
			for _, w := range want {
				if v, ok := r[w]; ok {
					row[w] = v
				}
			}
			out = append(out, row)
		}
	}
	return out
}

func (p page) backend() *fakeBackend {
	f := &fakeBackend{}
	f.rows = p.rows
	f.expect = func(q string, o ExpectOpts) ExpectResult {
		if len(p.rows(q, nil)) == 0 {
			return ExpectResult{Msg: "expect: timed out"}
		}
		return ExpectResult{OK: true}
	}
	return f
}

func item(id, text, completed string, children ...string) pageItem {
	it := pageItem{props: map[string]string{"id": id, "text": text}, children: map[string]map[string]string{}}
	if completed != "" {
		it.props["completed"] = completed
	}
	for _, c := range children {
		it.children[c] = map[string]string{}
	}
	it.children["TodoText"] = map[string]string{"text": text}
	return it
}

func todos() page {
	return page{
		item("i1", "Seed", "true", "TodoCheckbox"),
		item("i2", "Buy", "false", "TodoCheckbox", "TodoDeleteButton"),
		item("i3", "Walk", "false", "TodoCheckbox", "TodoDeleteButton"),
	}
}

// commands are every command the run sent, in order.
func commands(tr *Trace) string {
	var out []string
	for _, st := range tr.Steps {
		out = append(out, st.Commands...)
	}
	return strings.Join(out, "\n")
}

// A state holds when some match satisfies the captures and the `where:`
// together: the first row, Seed, fails it, and the next is read.
func TestStateReadsPastARowWhereRejects(t *testing.T) {
	l := loadRun(t, "statereads")
	f := todos().backend()
	tr := runSignal(t, l, f, "ClickAnotherItem", Options{})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if got := tr.Steps[0].Binds; got["id"] != "i2" || got["text"] != "Buy" {
		t.Errorf("binds = %v: want the first row that satisfies where", got)
	}
	has(t, commands(tr), `click TodoItem[id="i2"] TodoCheckbox`)
}

// Where no row satisfies it, the step fails and says which rows it tried.
func TestStateReadNoRowSatisfiesWhere(t *testing.T) {
	l := loadRun(t, "statereads")
	f := page{item("i1", "Seed", "true")}.backend()
	tr := runSignal(t, l, f, "ClickAnotherItem", Options{})
	if tr.OK {
		t.Fatal("the only row is Seed: where can't hold")
	}
	has(t, tr.Failure.Want, "where: $text != Seed")
	has(t, tr.Failure.Saw, `$text = "Seed"`)
}

// A row that satisfies where after the state first holds is waited for.
func TestStateReadWaitsForARowThatSatisfiesWhere(t *testing.T) {
	l := loadRun(t, "statereads")
	p := page{item("i1", "Seed", "true")}
	f := p.backend()
	f.expect = func(q string, o ExpectOpts) ExpectResult {
		if len(p.rows(q, nil)) == 0 {
			return ExpectResult{Msg: "expect: timed out"}
		}
		return ExpectResult{OK: true}
	}
	polls := 0
	f.rows = func(q string, want []string) []map[string]string {
		if polls++; polls == 3 {
			p = append(p, item("i2", "Buy", "false", "TodoCheckbox"))
		}
		return p.rows(q, want)
	}
	tr := runSignal(t, l, f, "ClickAnotherItem", Options{})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	has(t, commands(tr), `TodoItem[id="i2"]`)
}

// Every compound's captures bind, from the ancestor that matched.
func TestStateReadsBindAncestorCaptures(t *testing.T) {
	l := loadRun(t, "statereads")
	f := todos().backend()
	tr := runSignal(t, l, f, "ClickWalk", Options{})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if got := tr.Steps[0].Binds; got["id"] != "i3" || got["text"] != "Walk" {
		t.Errorf("binds = %v", got)
	}
	has(t, commands(tr), `click TodoItem[id="i3"] TodoDeleteButton`)
}

// An ancestor with nothing under it that completes the query is not the match:
// i1 has no delete button.
func TestStateReadsAncestorOnlyMustHaveTheRestUnderIt(t *testing.T) {
	l := loadRun(t, "statereads")
	f := todos().backend()
	tr := runSignal(t, l, f, "ClickDelete", Options{})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if got := tr.Steps[0].Binds; got["id"] != "i2" {
		t.Errorf("binds = %v: i1 has no TodoDeleteButton", got)
	}
	has(t, commands(tr), `click TodoItem[id="i2"] TodoDeleteButton`)
}

// A failure names the state's query even when no ancestor shows the captured
// property, so nothing was searched.
func TestStateReadFailureNamesTheQueryWhenNoAncestorShowsTheProperty(t *testing.T) {
	l := loadRun(t, "statereads")
	f := page{{props: map[string]string{"text": "Buy"}, children: map[string]map[string]string{"TodoDeleteButton": {}}}}.backend()
	tr := runSignal(t, l, f, "ClickDelete", Options{})
	if tr.OK {
		t.Fatal("no item shows an id: the state can't hold")
	}
	has(t, tr.Failure.Want, "TodoItem TodoDeleteButton to show id")
}

// Ancestors that carry the same captured values are one candidate: what binds
// is a complete match (the third item has the delete button the first lacks),
// and the search does not claim a document order between ancestors it can't
// tell apart.
func TestStateReadsOfAncestorsThatShareValuesBindACompleteMatch(t *testing.T) {
	l := loadRun(t, "statereads")
	f := page{
		item("i1", "Seed", "true", "TodoCheckbox"),
		item("i2", "Buy", "false", "TodoCheckbox", "TodoDeleteButton"),
		item("i1", "Seed", "true", "TodoCheckbox", "TodoDeleteButton"),
	}.backend()
	tr := runSignal(t, l, f, "ClickDelete", Options{})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if got := tr.Steps[0].Binds["id"]; got != "i1" && got != "i2" {
		t.Errorf("binds = %v: a complete match", tr.Steps[0].Binds)
	}
}

// A capture bound earlier is compared on an ancestor, not read again.
func TestStateReadsCompareBoundAncestorCaptures(t *testing.T) {
	l := loadRun(t, "statereads")
	f := todos().backend()
	tr := runSignal(t, l, f, "SameItem", Options{})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	has(t, commands(tr), `get TodoItem[id="i3"] TodoText`)
	if got := tr.Steps[1].Binds; got["text"] != "Walk" {
		t.Errorf("binds = %v", got)
	}
}

// A capture on a property asserts it is present: a row without it is no
// candidate, however early it comes.
func TestStateReadSkipsRowsLackingTheProperty(t *testing.T) {
	l := loadRun(t, "statereads")
	f := page{item("i0", "Nameless", ""), item("i2", "Buy", "false", "TodoCheckbox")}.backend()
	tr := runSignal(t, l, f, "ClickWithStatus", Options{})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if got := tr.Steps[0].Binds; got["id"] != "i2" || got["was"] != "false" {
		t.Errorf("binds = %v", got)
	}

	f = page{item("i0", "Nameless", "")}.backend()
	if tr := runSignal(t, l, f, "ClickWithStatus", Options{}); tr.OK {
		t.Fatal("no row shows completed: the state can't hold")
	}
}

// An empty-property predicate is checked on the row the captures bind from:
// the first row has a completed value, the second has none and is the match.
func TestStateReadChecksEmptyPropertyOnTheBoundRow(t *testing.T) {
	l := loadRun(t, "statereads")
	f := page{item("i1", "Seed", "true", "TodoCheckbox"), item("i2", "Nameless", "", "TodoCheckbox")}.backend()
	tr := runSignal(t, l, f, "ClickUncompleted", Options{})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if got := tr.Steps[0].Binds; got["id"] != "i2" {
		t.Errorf("binds = %v: i1 has a completed value", got)
	}
	has(t, commands(tr), `click TodoItem[id="i2"] TodoCheckbox`)

	// No row satisfies it: the state fails rather than binding a populated row.
	f = page{item("i1", "Seed", "true", "TodoCheckbox")}.backend()
	if tr := runSignal(t, l, f, "ClickUncompleted", Options{}); tr.OK {
		t.Fatalf("the only row has completed=true: %v", tr.Steps[0].Binds)
	}
}

// Recognition reads the same way: a state holds when some row of the sample
// satisfies the captures and the `where:` together, and the click that
// follows decides which row it was.
func TestRecognizeStateConsidersEveryRow(t *testing.T) {
	l := loadRun(t, "statereads")
	rows := ob("TodoItem", 0, row("id", "i1", "text", "Seed"), row("id", "i2", "text", "Buy"))
	on := func(id string) *Record {
		return rec([]*Event{click(t, 100, `TodoItem[id="`+id+`"] TodoCheckbox`)}, rows)
	}
	if res := l.RecognizeSignal(on("i2"), "ClickAnotherItem"); len(res.Matches) != 1 || res.Matches[0].Binds["id"] != "i2" {
		t.Fatalf("a click on the row where allows: %+v %v", res.Matches, res.Why)
	}
	if res := l.RecognizeSignal(on("i1"), "ClickAnotherItem"); len(res.Matches) != 0 {
		t.Fatalf("Seed is the row where rejects: %+v", res.Matches)
	}
}

// A capture on a component above the last is read from the sample: the sample
// of the last component carries its ancestor's properties (`TodoItem.id`), and
// the matcher applies the predicates and binds the captures from them. A record
// that never sampled the component says so, and a sample without the ancestor's
// properties (a sightmap that can't read them) is no match, not a guess.
func TestRecognizeAncestorCaptureReadsTheSampledAncestor(t *testing.T) {
	l := loadRun(t, "statereads")
	w := l.Watches(&Node{Kind: KSignal, Name: "ClickWalk"})
	if len(w) != 1 || w[0].Key != "TodoItem TodoText" || strings.Join(w[0].Props, ",") != "TodoItem.id,TodoItem.completed,text" {
		t.Fatalf("the sample reads each TodoText with the row it is in: %+v", w)
	}
	click := click(t, 100, `TodoItem[id="i3"] TodoDeleteButton`)
	under := func(id, completed, text string) map[string]string {
		return row("TodoItem.id", id, "TodoItem.completed", completed, "text", text)
	}
	r := rec([]*Event{click}, ob("TodoItem TodoText", 0, under("i1", "true", "Seed"), under("i2", "false", "Buy"), under("i3", "false", "Walk")))
	res := l.RecognizeSignal(r, "ClickWalk")
	if len(res.Matches) != 1 || res.Matches[0].Binds["id"] != "i3" || res.Matches[0].Binds["text"] != "Walk" {
		t.Fatalf("%+v %v %v", res.Matches, res.Why, res.Unjudged)
	}
	// Walk is under a row that is completed: the literal predicate of the
	// ancestor holds too.
	done := rec([]*Event{click}, ob("TodoItem TodoText", 0, under("i3", "true", "Walk")))
	if res := l.RecognizeSignal(done, "ClickWalk"); len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("a completed row doesn't count: %+v", res)
	}
	// Rows with no ancestor properties: nothing selects them.
	bare := rec([]*Event{click}, ob("TodoItem TodoText", 0, row("text", "Walk")))
	res = l.RecognizeSignal(bare, "ClickWalk")
	if len(res.Matches) != 0 {
		t.Fatalf("%+v", res.Matches)
	}
	has(t, res.Why, "can't read an ancestor's properties")
	// Never sampled at all: unobserved.
	res = l.RecognizeSignal(rec([]*Event{click}, ob("TodoText", 0, row("text", "Walk"))), "ClickWalk")
	if len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("%+v", res)
	}
	has(t, strings.Join(res.Unjudged, "\n"), "never sampled")
}

// What still can't be sampled says why.
func TestStatesThatCantBeSampled(t *testing.T) {
	l := loadRun(t, "lists")
	for sig, frag := range map[string]string{
		"IndexUnderCapture": "an index",
		"StyleUnderCapture": "a computed read",
		"TwoRowsAbove":      "also TodoItem",
		// The first capture-carrying part above is fine; the computed read below it is the cause.
		"StyleBelowAnotherCapture": "a computed read",
	} {
		why := strings.Join(l.CanJudge(&Node{Kind: KSignal, Name: sig}), "\n")
		has(t, why, "can't be sampled")
		has(t, why, frag)
	}
}

// A list state's query takes the captures bound before it, so the list is the
// rows that match them. The page has two items with i2's status.
func TestListStateSubstitutesBoundCaptures(t *testing.T) {
	l := loadRun(t, "statereads")
	f := todos().backend()
	tr := runSignal(t, l, f, "ClickWhenTwoShareStatus", Options{})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	has(t, commands(tr), `TodoItem[completed="false"]`)

	// Seed's status is shared by nobody else.
	f = page{item("i1", "Seed", "true"), item("i2", "Buy", "false"), item("i3", "Walk", "true")}.backend()
	if tr := runSignal(t, l, f, "ClickWhenTwoShareStatus", Options{}); tr.OK {
		t.Fatal("one item has i2's status: the count is 1, not 2")
	} else {
		has(t, tr.Failure.Saw, "$ids = [i2]")
	}
}

// Recognition reads the same list: the sample holds every item, and the list
// is the ones with the bound status.
func TestRecognizeListStateSubstitutesBoundCaptures(t *testing.T) {
	l := loadRun(t, "statereads")
	click := click(t, 100, `TodoItem[id="i2"] TodoCheckbox`)
	rows := func(rs ...map[string]string) *Record {
		return rec([]*Event{click}, ob("TodoItem", 0, rs...))
	}
	three := rows(row("id", "i1", "completed", "true"), row("id", "i2", "completed", "false"), row("id", "i3", "completed", "false"))
	if res := l.RecognizeSignal(three, "ClickWhenTwoShareStatus"); len(res.Matches) != 1 {
		t.Fatalf("two of three items are not completed: %+v %v", res.Matches, res.Why)
	}
	// Unfiltered the list would have three; with the other item completed
	// the matching list has one.
	alone := rows(row("id", "i1", "completed", "true"), row("id", "i2", "completed", "false"), row("id", "i3", "completed", "true"))
	res := l.RecognizeSignal(alone, "ClickWhenTwoShareStatus")
	if len(res.Matches) != 0 {
		t.Fatalf("only i2 is not completed: %+v", res.Matches)
	}
	has(t, res.Why, "[i2]")
	// With every item sharing the status the count is 3, not 2.
	all := rows(row("id", "i2", "completed", "false"), row("id", "i3", "completed", "false"), row("id", "i4", "completed", "false"))
	if res := l.RecognizeSignal(all, "ClickWhenTwoShareStatus"); len(res.Matches) != 0 {
		t.Fatalf("three share the status: %+v", res.Matches)
	}
}

// A capture nothing bound before the list can't select its rows.
func TestRecognizeListStateWithUnboundCapture(t *testing.T) {
	l := loadRun(t, "statereads")
	r := rec([]*Event{click(t, 100, `TodoItem[id="i2"] TodoCheckbox`)}, ob("TodoItem", 0, row("id", "i2", "completed", "false")))
	res := l.RecognizeSignal(r, "ListWithUnboundCapture")
	if len(res.Matches) != 0 {
		t.Fatalf("%+v", res.Matches)
	}
	has(t, res.Why, "`$never`")
}
