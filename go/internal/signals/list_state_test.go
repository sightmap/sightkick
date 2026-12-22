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
