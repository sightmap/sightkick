package signals

import (
	"strings"
	"testing"
)

// A list state's sample holds every row of the last component, and the list is
// the rows its predicates select: by literal predicates as by the captures
// bound before it (seen in `{list: 'IssueProperties PropertyRow[property=estimate]'}`,
// which listed all eight property rows). An empty-string predicate selects a
// row whose property is empty or absent, as in a query state, since sightmap
// omits an empty property. A predicate's value is resolved before any row is
// read: an unbound capture or a list where a value is wanted is refused on an
// empty page too, as the driver refuses it, and so is a computed property.
func TestRecognizeListState(t *testing.T) {
	l := loadRun(t, "lists")
	key := "TodoItem TodoText"
	w := l.Watches(&Node{Kind: KSignal, Name: "OneWalkRow"})
	if len(w) != 1 || w[0].Key != key || len(w[0].Props) != 1 || w[0].Props[0] != "text" {
		t.Fatalf("the sample reads every TodoText with its text: %+v", w)
	}
	click := click(t, 100, `TodoItem[id="i2"] TodoCheckbox`)
	cases := []struct {
		name    string
		signal  string
		obs     *Obs
		matches int
		why     string // in the failure's why
	}{
		{"a literal selects its rows", "OneWalkRow", ob(key, 0, row("text", "Seed"), row("text", "Walk"), row("text", "Buy")), 1, ""},
		{"no row is Walk", "OneWalkRow", ob(key, 0, row("text", "Seed"), row("text", "Buy")), 0, "$walks = []"},
		{"empty or absent is empty", "ListOfEmptyStatus", ob("TodoItem", 0, row("id", "i1", "completed", ""), row("id", "i2"), row("id", "i3", "completed", "true")), 1, ""},
		{"a populated row is not empty", "ListOfEmptyStatus", ob("TodoItem", 0, row("id", "i3", "completed", "true")), 0, "$open = []"},
		{"an unbound capture can't select", "ListOfUnboundStatus", ob("TodoItem", 0), 0, "no value yet"},
		{"a list is not a value", "ListSelectedByAList", ob("TodoItem", 0), 0, "is a list"},
		{"a computed property is refused", "ListOfComputed", ob("TodoItem", 0, row("id", "i1")), 0, "read from a record"},
	}
	for _, tc := range cases {
		res := l.RecognizeSignal(rec([]*Event{click}, tc.obs), tc.signal)
		if len(res.Matches) != tc.matches {
			t.Errorf("%s: %d matches, want %d: %v %v", tc.name, len(res.Matches), tc.matches, res.Why, res.Unjudged)
			continue
		}
		if tc.why != "" {
			has(t, res.Why, tc.why)
		}
	}
}

// The driver reads the same list: an empty-string predicate is not sent to
// the daemon (which never matches a property sightmap omitted) but judged on
// the rows read, so it selects the rows that lack the property.
func TestListStateEmptyPredicateSelectsEmptyOrAbsent(t *testing.T) {
	l := loadRun(t, "lists")
	f := page{item("i1", "Seed", ""), item("i2", "Buy", "", "TodoCheckbox"), item("i3", "Walk", "true")}.backend()
	tr := runSignal(t, l, f, "ListOfEmptyStatus", Options{})
	if !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if strings.Contains(commands(tr), `completed=`) {
		t.Errorf("the empty predicate was sent to the daemon: %s", commands(tr))
	}
	has(t, commands(tr), `click TodoItem[id="i2"] TodoCheckbox`)
}

// A negation judged over a sample that never read the bound ancestor's
// properties is unobserved, not a pass: "no delete button under that row" can't
// be shown by rows that don't say which row they are under (a recording from a
// sightmap that can't read `TodoItem.id`).
func TestRecognizeNegatedStateOverASampleThatNeverReadTheAncestor(t *testing.T) {
	l := loadRun(t, "lists")
	click := click(t, 100, `TodoItem[id="i1"] TodoCheckbox`)
	for _, c := range []struct {
		name    string
		rows    []map[string]string
		matches int
		unseen  bool
	}{
		{"rows that don't say what they are under", []map[string]string{row("text", "x")}, 0, true},
		{"rows under another item", []map[string]string{row("TodoItem.id", "i2")}, 1, false},
		{"no rows at all", nil, 1, false},
	} {
		r := rec([]*Event{click}, ob("TodoItem", 0, row("id", "i1"), row("id", "i2")), ob("TodoItem TodoDeleteButton", 0, c.rows...))
		res := l.RecognizeSignal(r, "NoDeleteUnderTheRow")
		if len(res.Matches) != c.matches || (len(res.Unjudged) > 0) != c.unseen {
			t.Errorf("%s: matches = %d, unjudged = %v; want %d, unobserved = %v (%s)", c.name, len(res.Matches), res.Unjudged, c.matches, c.unseen, res.Why)
		}
		if c.unseen {
			has(t, strings.Join(res.Unjudged, "\n"), "can't be shown")
		}
	}
}

// A list under an ancestor a step before bound (`TodoItem[group=$group]
// TodoIcon`) is the descendants of the rows that capture selects. The sample
// is every TodoText with the row it is in; the capture the click pins picks the
// rows.
func TestRecognizeListUnderABoundAncestor(t *testing.T) {
	l := loadRun(t, "lists")
	w := l.Watches(&Node{Kind: KSignal, Name: "TextsUnderTheClickedRow"})
	keys := map[string]string{}
	for _, x := range w {
		keys[x.Key] = strings.Join(x.Props, ",")
	}
	if keys["TodoItem TodoText"] != "TodoItem.id,text" || keys["TodoItem"] != "id" {
		t.Fatalf("watches: %v", keys)
	}
	under := func(id, text string) map[string]string { return row("TodoItem.id", id, "text", text) }
	sample := func(click *Event) *Record {
		return rec([]*Event{click},
			ob("TodoItem", 0, row("id", "i1"), row("id", "i2")),
			ob("TodoItem TodoText", 0, under("i1", "Seed"), under("i2", "Buy"), under("i3", "Walk")))
	}
	// Unfiltered, i1's rows would be all three texts and i2's the same: the list
	// under each row is what tells them apart.
	for _, c := range []struct {
		id      string
		matches int
		why     string
	}{
		{"i2", 1, "under i2 there is Buy alone"},
		{"i1", 0, "under i1 there is Seed, not Buy"},
		{"i3", 0, "a row the page doesn't list"},
	} {
		res := l.RecognizeSignal(sample(click(t, 100, `TodoItem[id="`+c.id+`"] TodoCheckbox`)), "TextsUnderTheClickedRow")
		if len(res.Matches) != c.matches || len(res.Unjudged) != 0 {
			t.Errorf("%s: %s: %+v (%s)", c.id, c.why, res, res.Why)
		}
	}
}

// A negated state with a capture bound before it on a component above the last
// is sampled like any other (the capture counts as a literal once bound): no row
// of the last component under *that* row, not under any.
func TestRecognizeNegatedStateUnderABoundAncestor(t *testing.T) {
	l := loadRun(t, "lists")
	if why := l.CanJudge(&Node{Kind: KSignal, Name: "NoDeleteUnderTheRow"}); len(why) != 0 {
		t.Fatalf("%v", why)
	}
	sample := func(click *Event) *Record {
		return rec([]*Event{click},
			ob("TodoItem", 0, row("id", "i1"), row("id", "i2")),
			ob("TodoItem TodoDeleteButton", 0, row("TodoItem.id", "i2")))
	}
	if res := l.RecognizeSignal(sample(click(t, 100, `TodoItem[id="i1"] TodoCheckbox`)), "NoDeleteUnderTheRow"); len(res.Matches) != 1 {
		t.Fatalf("i1 has no delete button: %v %v", res.Why, res.Unjudged)
	}
	res := l.RecognizeSignal(sample(click(t, 100, `TodoItem[id="i2"] TodoCheckbox`)), "NoDeleteUnderTheRow")
	if len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("i2 has one: %+v", res)
	}
}
