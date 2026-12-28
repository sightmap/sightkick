package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sightkick/internal/gen"
)

// lintLayer lints files as the whole .sightkick/ layer of an app with todo's corpus.
func lintLayer(t *testing.T, files map[string]string) (*Report, string) {
	t.Helper()
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	sk := filepath.Join(app, ".sightkick")
	os.MkdirAll(sk, 0o755)
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(sk, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rep, err := Lint(app)
	if err != nil {
		t.Fatal(err)
	}
	return rep, sk
}

const toolsBase = `
signals:
  - name: Load
    match:
      seq:
        - navigate: TodoList
        - state: FilterBar
  - name: Delete
    match:
      seq:
        - state: 'TodoItem[text=$text][id=$id]'
        - click: 'TodoItem[id=$id] TodoDeleteButton'
preconditions:
  - name: OnList
    holds: [{at: TodoList}]
  - name: HasFilterBar
    holds: [{state: FilterBar}]
environments:
  webmcp:
    causes: [click, input, key, submit]
    observes: [click, input, key, submit, request, response, state]
    offers: [tools]
  tools-too:
    extends: webmcp
`

// TestToolsSemantics: what each environment that offers tools must be able to
// do, the warning on a gate no route ties down, and the tool as reported.
func TestToolsSemantics(t *testing.T) {
	rep, _ := lintLayer(t, map[string]string{"s.yaml": toolsBase + `
tools:
  - name: load_list
    signal: Load
    description: Open the list.
    env: webmcp
  - name: delete_todo
    signal: Delete
    description: Delete a todo.
    offered: HasFilterBar
    params:
      id: {as: todo, required: true, description: The todo's id}
`})
	var got []string
	for _, d := range rep.Diagnostics {
		got = append(got, d.Severity+" "+d.Code+": "+d.Message)
	}
	joined := strings.Join(got, "\n")
	if len(got) != 2 ||
		!strings.Contains(joined, "error tool.cannot-perform: tool load_list can't be performed in webmcp") ||
		!strings.Contains(joined, "warning tool.offered-not-route: tool delete_todo is offered while HasFilterBar") {
		t.Fatalf("diagnostics:\n%s", joined)
	}
	if len(rep.Tools) != 2 {
		t.Fatalf("tools: %+v", rep.Tools)
	}
	del := rep.Tools[0]
	if del.Name != "delete_todo" || del.signature() != "delete_todo(todo) → Delete" || strings.Join(del.Envs, ",") != "webmcp,tools-too" {
		t.Errorf("delete_todo reported as %s in %v: %+v", del.signature(), del.Envs, del)
	}
	if p := del.Params[0]; p.Capture != "id" || p.Role != "read" || !p.Required {
		t.Errorf("delete_todo's parameter: %+v", p)
	}
	if load := rep.Tools[1]; strings.Join(load.Envs, ",") != "webmcp" {
		t.Errorf("load_list's environments: %v", load.Envs)
	}
	var b strings.Builder
	rep.Render(&b)
	for _, want := range []string{"## Tools", "delete_todo(todo) → Delete", "offered in: webmcp, tools-too  while: HasFilterBar", "todo             read $id       The todo's id"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("render lacks %q:\n%s", want, b.String())
		}
	}
}

// TestToolsWithoutAnOfferingEnvironment warns: tools nobody registers.
func TestToolsWithoutAnOfferingEnvironment(t *testing.T) {
	src := strings.Replace(toolsBase, "    offers: [tools]\n", "", 1) + `
tools:
  - name: delete_todo
    signal: Delete
    description: Delete a todo.
`
	rep, _ := lintLayer(t, map[string]string{"s.yaml": src})
	if cs := codes(rep); strings.Join(cs, ",") != "tool.no-environment" {
		t.Fatalf("codes: %v\n%s", cs, formatAll(rep))
	}
}

// TestSignalToolsBesideTheToolLayer: the older hand-written layer and signal
// tools share `tools:` until the layer goes. Each side reads only its own.
func TestSignalToolsBesideTheToolLayer(t *testing.T) {
	layer := "version: 1\nname: x\ntools:\n  - name: t\n    steps: []\n"
	signalTools := toolsBase + `
tools:
  - name: delete_todo
    signal: Delete
    description: Delete a todo.
    params:
      id: {required: true}
`
	rep, sk := lintLayer(t, map[string]string{"a.yaml": layer, "b.yaml": signalTools})
	if HasErrors(rep.Diagnostics) || len(rep.Tools) != 1 {
		t.Fatalf("lint: %d tools\n%s", len(rep.Tools), formatAll(rep))
	}
	m, diags, err := gen.LoadManifest(sk)
	if err != nil {
		t.Fatal(err)
	}
	// The layer judges only its own tool (`t` has no steps, which it says);
	// the signal tool's mapping of params must not reach its decoder.
	for _, d := range diags {
		if d.Code == "manifest.parse-error" || strings.Contains(d.Message, "delete_todo") {
			t.Errorf("manifest: %+v", d)
		}
	}
	if len(m.Tools) != 1 || m.Tools[0].Name != "t" {
		t.Errorf("manifest tools: %+v", m.Tools)
	}
}
