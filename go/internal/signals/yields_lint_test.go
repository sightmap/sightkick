package signals

import (
	"strings"
	"testing"
)

// A call-site `yields:` names what the callee hands back, as a `with:` names
// what it can take: a key that is neither is a lint error.

const yieldsLintBase = `version: 1
environments:
  test-cli:
    causes: [click, input, key, navigate, end]
    observes: [click, input, key, navigate, request, response, message, state]
signals:
  - name: Counted
    match:
      seq:
        - state: 'ItemCount[count=$n]'
        - input: NewTodoField
          value: $text
        - click: AddButton
        - response: 'AddTodo[status=201][id=$id]'
  - name: OnlyId
    yields: {id: $id}
    match:
      seq:
        - state: 'ItemCount[count=$n]'
        - input: NewTodoField
          value: $text
        - click: AddButton
        - response: 'AddTodo[status=201][id=$id]'
`

func TestCallSiteYieldsAreCheckedAgainstTheCallee(t *testing.T) {
	for _, c := range []struct {
		name, src string
		want      string // a fragment of the one error, or "" for none
	}{
		{"a yield", `
  - name: Ok
    match:
      seq:
        - signal: Counted
          yields: {id: $got}
        - state: 'TodoItem[id=$got]'
`, ""},
		{"a read the callee yields by default", `
  - name: Ok
    match:
      seq:
        - signal: Counted
          yields: {n: $m}
`, ""},
		{"a parameter the callee doesn't yield is with:, not yields:", `
  - name: Bad
    match:
      seq:
        - signal: OnlyId
          yields: {text: $t}
`, `can't name "text" of "OnlyId": it is a param`},
		{"an unknown name, with a did-you-mean", `
  - name: Bad
    match:
      seq:
        - signal: Counted
          yields: {idd: $got}
`, `signal "Counted" has no yield "idd"`},
		{"a read the callee's own yields: leaves out", `
  - name: Bad
    match:
      seq:
        - signal: OnlyId
          yields: {n: $m}
`, `can't name "n" of "OnlyId"`},
		{"with: still takes a parameter", `
  - name: Ok
    match:
      seq:
        - signal: Counted
          with: {text: hello}
`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			rep := lintSrc(t, map[string]string{"x.yaml": yieldsLintBase + c.src})
			var errs []string
			for _, d := range rep.Diagnostics {
				if d.Severity == "error" {
					errs = append(errs, d.Code+": "+d.Message+" "+d.Hint)
				}
			}
			switch {
			case c.want == "" && len(errs) > 0:
				t.Errorf("want no error, got %v", errs)
			case c.want != "" && (len(errs) != 1 || !strings.Contains(errs[0], "yields.unknown") || !strings.Contains(errs[0], c.want)):
				t.Errorf("want one yields.unknown containing %q, got %v", c.want, errs)
			}
		})
	}
}

// The same in a check's `drive:`.
func TestDriveStepYieldsAreChecked(t *testing.T) {
	src := yieldsLintBase + `
checks:
  - name: ok
    env: test-cli
    drive:
      seq:
        - signal: Counted
          with: {text: hello}
          yields: {id: $got}
    expect: {state: 'TodoItem[id=$got]'}
  - name: bad
    env: test-cli
    drive:
      seq:
        - signal: OnlyId
          with: {text: hello}
          yields: {text: $got}
`
	rep := lintSrc(t, map[string]string{"x.yaml": src})
	var n int
	for _, d := range rep.Diagnostics {
		if d.Severity == "error" {
			n++
			if d.Code != "yields.unknown" || !strings.Contains(d.Message, `"text"`) {
				t.Errorf("%s", d.Format())
			}
		}
	}
	if n != 1 {
		t.Errorf("want the one error on `bad`, got:\n%s", formatAll(rep))
	}
}
