package signals

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// compileLayer lints and compiles files as an app's .sightkick/ over todo's corpus.
func compileLayer(t *testing.T, src string) (string, []Diagnostic) {
	t.Helper()
	_, sk := lintLayer(t, map[string]string{"s.yaml": src})
	l, err := Load(filepath.Dir(sk))
	if err != nil {
		t.Fatal(err)
	}
	tools, diags := CompileTools(l)
	b, _ := json.Marshal(tools)
	return string(b), diags
}

const compileBase = `
signals:
  - name: Add
    match:
      seq:
        - state: AddButton
        - signal: Type
          with: {text: $text}
        - click: AddButton
        - response: 'AddTodo[status=201][text=$text][id=$id]'
          within: 3s
        - state: 'TodoItem[id=$id][text=$text]'
          within: 2s
    yields: {id: $id}
  - name: Type
    match:
      input: NewTodoField
      value: $text
  - name: Delete
    match:
      seq:
        - state: 'TodoItem[text=$text][id=$id]'
        - click: 'TodoItem[id=$id] TodoDeleteButton'
        - vanish: 'TodoItem[id=$id]'
  - name: Filtered
    match:
      seq:
        - click: AddButton
        - state: 'TodoItem[id=$id]'
          where: $id != ''
  - name: Quiet
    match:
      seq:
        - click: AddButton
      without: {request: AddTodo}
  - name: Retitle
    match:
      seq:
        - input: NewTodoField
          value: $text
        - click: AddButton
        - state: 'TodoItem[text=$text]'
          within: 2s
        - state: FilterBar
  - name: Saves
    match:
      seq:
        - input: NewTodoField
          value: $text
        - click: AddButton
        - state: ListStatus
        - state: 'TodoItem[text=$text]'
        - state: ListStatus
          negate: true
  - name: Still
    match:
      seq:
        - click: AddButton
      without: {appear: TodoItem}
preconditions:
  - name: OnList
    holds: [{at: TodoList}]
environments:
  webmcp:
    causes: [click, input, key, submit]
    observes: [click, input, key, submit, request, response, appear, vanish, state]
    offers: [tools]
`

// TestCompileTools: a tool's signal flattened into IR steps over variables,
// its arguments and results, and its gate.
func TestCompileTools(t *testing.T) {
	got, diags := compileLayer(t, compileBase+`
tools:
  - name: add_todo
    signal: Add
    description: Add a todo.
    offered: OnList
  - name: delete_todo
    signal: Delete
    description: Delete a todo.
    params:
      text: {required: true, description: Its text}
  - name: filtered
    signal: Filtered
    description: Uses a where.
  - name: quiet
    signal: Quiet
    description: Uses a without over a request.
  - name: retitle
    signal: Retitle
    description: Ends in a state over its argument.
    requires: OnList
`)
	for _, d := range diags {
		if d.Severity == "error" {
			t.Fatalf("diagnostic: %s", d.Format())
		}
	}
	for _, want := range []string{
		`"name":"add_todo"`,
		`"offered":{"view":"TodoList","route":"/"}`,
		`"params":[{"name":"text","var":"0.text","role":"param","required":true}]`,
		`{"name":"id","var":"0.id","role":"result"}`,
		// The call copies the caller's text in, and unifies it back out.
		`{"op":"enter","label":"signal: Type","binds":[{"to":"1.text","from":"0.text"}]}`,
		`"op":"act","kind":"input"`, `"value":"{{1.text}}"`,
		`{"op":"leave","label":"end of signal: Type","binds":[{"to":"0.text","from":"1.text"}]}`,
		// The response binds the id the server chose, and compares the text sent.
		`"op":"observe","kind":"response"`, `"request":{"name":"AddTodo"`, `"withinMs":3000`,
		`"extractor":{"kind":"status"},"op":"=","value":"201"`,
		`"var":"0.id"`,
		// delete_todo: the read the caller must give, and the reads it reports.
		`"name":"delete_todo"`, `{"name":"text","var":"0.text","role":"read","required":true}`,
		`{"name":"id","var":"0.id","role":"read"}`,
		`"op":"observe","kind":"vanish"`,
		// A where: is an expression over the variables.
		`"where":{"kind":"bin","text":"!=","args":[{"kind":"var","text":"0.id"},{"kind":"str"}]}`,
		// A without: is a span mark, the span's steps, and a check.
		`{"op":"span","label":"span of seq","span":"s0"}`, `"op":"without","kind":"request"`,
		// requires: the precondition's states; already: the end state over the argument only
		// (FilterBar reads no argument; add_todo yields a result, so it has none).
		`"requires":{"name":"OnList","steps":[{"op":"at","label":"state: {at: TodoList}","view":"TodoList","route":"/"}]}`,
		`"already":[{"op":"state","label":"state: TodoItem[text=$text]"`,
		// ... with the states after it that read no argument, judged alongside.
		`{"op":"state","label":"state: FilterBar"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("compiled tools lack %s", want)
		}
	}
	if strings.Count(got, `"already"`) != 1 {
		t.Errorf("want one tool with an already check, got %d", strings.Count(got, `"already"`))
	}
	if t.Failed() {
		var pretty bytes.Buffer
		json.Indent(&pretty, []byte(got), "", " ")
		t.Log(pretty.String())
	}
}

// TestAlreadyKeepsOppositeStates: a state and its negation on the same query
// are two checks, not one (an indicator that shows, then goes).
func TestAlreadyKeepsOppositeStates(t *testing.T) {
	got, diags := compileLayer(t, compileBase+`
tools:
  - name: saves
    signal: Saves
    description: Waits for a status to show and go.
`)
	for _, d := range diags {
		if d.Severity == "error" {
			t.Fatalf("diagnostic: %s", d.Format())
		}
	}
	i := strings.Index(got, `"already"`)
	if i < 0 {
		t.Fatalf("no already check: %s", got)
	}
	already := got[i:]
	if !strings.Contains(already, `"label":"state: ListStatus","query"`) || !strings.Contains(already, `"negate":true`) {
		t.Errorf("already lacks one of the opposite ListStatus states: %s", already)
	}
}

// TestCompileToolsRefuses what the in-page runtime can't run, naming it.
func TestCompileToolsRefuses(t *testing.T) {
	_, diags := compileLayer(t, compileBase+`
tools:
  - name: still
    signal: Still
    description: Uses a without over an appear.
`)
	if len(diags) != 1 || diags[0].Code != "tool.compile-unsupported" || !strings.Contains(diags[0].Message, "`without: {appear: ...}`") {
		t.Fatalf("diagnostics: %v", diags)
	}
}
