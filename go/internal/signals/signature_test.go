package signals

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// Lint prints each signal's derived signature on one line, `params: … reads: …
// results: …`, and `--json` carries the same three lists. The results are the
// signal's yields whose captures are observed, as a caller binds them.
func TestLintShowsEachSignalsSignature(t *testing.T) {
	rep := lintSrc(t, map[string]string{"x.yaml": `version: 1
environments:
  test-cli:
    causes: [click, input]
    observes: [click, input, request, response, state]
signals:
  # reads two properties off the page, then acts
  - name: ChoosePickerOption
    match:
      seq:
        - state: 'TodoItem[text=$property][id=$label]'
        - click: 'TodoItem[text=$property][id=$label] DeleteButton'
        - response: 'DeleteTodo[status=200]'
  - name: AddThenCount
    match:
      seq:
        - input: NewTodoField
          value: $text
        - click: AddButton
        - response: 'AddTodo[status=201][id=$id]'
        - state: {list: TodoItem, field: id, as: $ids}
  # an explicit yields: renames what the caller gets back, and leaves out what it
  # doesn't yield
  - name: Renamed
    match:
      seq:
        - click: AddButton
        - response: 'AddTodo[status=201][id=$id][text=$text]'
        - state: {list: TodoItem, field: id, as: $ids}
    yields: {created: $id, all: $ids}
  - name: Nothing
    match: {click: AddButton}
`})
	var by = map[string]SignalReport{}
	for _, s := range rep.Signals {
		by[s.Name] = s
	}
	want := map[string][3]string{
		"ChoosePickerOption": {"", "property,label", ""},
		"AddThenCount":       {"text", "", "id,ids[]"},
		"Renamed":            {"", "", "created,all[]"},
		"Nothing":            {"", "", ""},
	}
	for name, w := range want {
		s := by[name]
		got := [3]string{strings.Join(s.Params, ","), strings.Join(s.Reads, ","), strings.Join(s.Results, ",")}
		if got != w {
			t.Errorf("%s: params, reads, results = %q, want %q", name, got, w)
		}
	}

	var text bytes.Buffer
	rep.Render(&text)
	for _, line := range []string{
		"  params: -  reads: property, label  results: -\n",
		"  params: text  reads: -  results: id, ids[]\n",
		"  params: -  reads: -  results: created, all[]\n",
		// A signal with no captures says so once, not with an all-dash line too.
		"Nothing()\n  (no captures)\n",
	} {
		if !strings.Contains(text.String(), line) {
			t.Errorf("the text report lacks %q:\n%s", line, text.String())
		}
	}
	if strings.Contains(text.String(), "params: -  reads: -  results: -") {
		t.Errorf("a signal with no captures has no signature line:\n%s", text.String())
	}

	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Signals []struct {
			Name                   string
			Params, Reads, Results []string
		}
	}
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	for _, s := range back.Signals {
		if s.Name == "ChoosePickerOption" && strings.Join(s.Reads, ",") != "property,label" {
			t.Errorf("json reads = %v", s.Reads)
		}
		if s.Params == nil || s.Reads == nil || s.Results == nil {
			t.Errorf("%s: the lists are always arrays in the json: %+v", s.Name, s)
		}
	}
}
