package signals

import (
	"strings"
	"testing"
)

// A list state's last compound selects rows by its literal predicates, as it
// does by the captures bound before it: the sample's key leaves the predicates
// off (the matcher applies them), so the list holds what they select and not
// every row of the component. Seen in `{list: 'IssueProperties
// PropertyRow[property=estimate]'}`, which listed all eight property rows.
func TestRecognizeListStateFiltersOnLiteralPredicates(t *testing.T) {
	l := loadRun(t, "lists")
	key := "TodoItem TodoText"
	w := l.Watches(&Node{Kind: KSignal, Name: "OneWalkRow"})
	if len(w) != 1 || w[0].Key != key || len(w[0].Props) != 1 || w[0].Props[0] != "text" {
		t.Fatalf("the sample reads every TodoText with its text: %+v", w)
	}
	three := rec([]*Event{click(t, 100, `TodoItem[id="i2"] TodoCheckbox`)},
		ob(key, 0, row("text", "Seed"), row("text", "Walk"), row("text", "Buy")))
	if res := l.RecognizeSignal(three, "OneWalkRow"); len(res.Matches) != 1 {
		t.Fatalf("one of the three rows is Walk: %v", res.Why)
	}
	// With the filter dropped the list would hold all three.
	none := rec([]*Event{click(t, 100, `TodoItem[id="i2"] TodoCheckbox`)},
		ob(key, 0, row("text", "Seed"), row("text", "Buy")))
	res := l.RecognizeSignal(none, "OneWalkRow")
	if len(res.Matches) != 0 {
		t.Fatalf("no row is Walk: %+v", res.Matches)
	}
	has(t, res.Why, "$walks = []")
}

// A row that lacks a property is not one whose property is empty: the
// driver's component query rejects it even for an empty-string predicate, so
// the list holds only the row that says it is empty.
func TestRecognizeListStateMissingPropertyIsNotEmpty(t *testing.T) {
	l := loadRun(t, "lists")
	click := click(t, 100, `TodoItem[id="i2"] TodoCheckbox`)
	both := rec([]*Event{click}, ob("TodoItem", 0, row("id", "i1", "completed", ""), row("id", "i2")))
	if res := l.RecognizeSignal(both, "ListOfEmptyStatus"); len(res.Matches) != 1 {
		t.Fatalf("i1 says completed is empty, i2 doesn't carry it: %v", res.Why)
	}
	only := rec([]*Event{click}, ob("TodoItem", 0, row("id", "i2")))
	res := l.RecognizeSignal(only, "ListOfEmptyStatus")
	if len(res.Matches) != 0 {
		t.Fatalf("a row without the property is not an empty one: %+v", res.Matches)
	}
	has(t, res.Why, "$open = []")
}

// A predicate's value is resolved before the rows are read: an unbound capture
// or a list is refused on an empty page and on one where no row would be
// compared, as the driver refuses it before reading the page.
func TestRecognizeListStateResolvesPredicateValuesFirst(t *testing.T) {
	l := loadRun(t, "lists")
	click := click(t, 100, `TodoItem[id="i2"] TodoCheckbox`)
	for _, sig := range []string{"ListOfUnboundStatus", "ListSelectedByAList"} {
		empty := rec([]*Event{click}, ob("TodoItem", 0))
		res := l.RecognizeSignal(empty, sig)
		if len(res.Matches) != 0 {
			t.Fatalf("%s matched on an empty page: %+v", sig, res.Matches)
		}
		if !strings.Contains(res.Why, "no value yet") && !strings.Contains(res.Why, "is a list") {
			t.Errorf("%s: %q should say the value can't be resolved", sig, res.Why)
		}
	}
}
