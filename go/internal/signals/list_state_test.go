package signals

import "testing"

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
