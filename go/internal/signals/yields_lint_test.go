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
  - name: Wrapped
    match:
      seq:
        - signal: Counted
  - name: Nothing
    yields: {}
    match:
      seq:
        - state: 'ItemCount[count=$n]'
        - click: AddButton
  # yields: points text at a different capture, so a caller's text still means $text.
  - name: Shadowed
    yields: {text: $id}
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
		{"a parameter the callee's yields: doesn't list is with:, not yields:", `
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
		{"a near miss names the yield it was close to", `
  - name: Bad
    match:
      seq:
        - signal: Counted
          yields: {idd: $got}
`, `did you mean "id"`},
		{"a part's yield", `
  - name: Ok
    match:
      seq:
        - signal: Wrapped
          yields: {Counted.id: $got}
`, ""},
		{"a name the part doesn't yield", `
  - name: Bad
    match:
      seq:
        - signal: Wrapped
          yields: {Counted.nope: $got}
`, `has no yield "Counted.nope"`},
		{"a callee that yields nothing", `
  - name: Bad
    match:
      seq:
        - signal: Nothing
          yields: {n: $got}
`, "the signal yields nothing"},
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

// In a check's drive, a step's `yields:` follows what the runner does with it:
// what the callee hands back binds the capture, and an input (a parameter, or a
// read the capture already has) is a pin that needs the capture in scope; a
// literal is a pin or an expectation, and a result can't be set to one.
func TestDriveYieldsFollowWhatTheRunnerDoes(t *testing.T) {
	check := func(drive string) string {
		return yieldsLintBase + `
checks:
  - name: c
    env: test-cli
    drive:
` + drive + `
    expect: {state: 'TodoItem[id=$x]'}
`
	}
	for _, c := range []struct {
		name, drive string
		want        string // a fragment of the one error, or "" for none
	}{
		{"a result binds", "      signal: Counted\n      yields: {id: $x}", ""},
		{"a read nothing has bound is brought back", "      signal: Counted\n      yields: {n: $x}", ""},
		{"an explicit yield binds", "      signal: OnlyId\n      yields: {id: $x}", ""},
		{"a parameter the callee's yields: doesn't list is an input, not a binding", "      signal: Counted\n      yields: {text: $x}", "`$x`, which neither"},
		// Runner.returned: the callee also has a capture `text`, and its yields: points text elsewhere.
		{"a yield shadowed by a capture of the same name is an input", "      signal: Shadowed\n      yields: {text: $x}", "`$x`, which neither"},
		{"a literal on a result bypasses nothing", "      signal: Counted\n      yields: {id: some-id}", "check.with-not-param"},
		{"a literal on a parameter is a pin", "      signal: Counted\n      yields: {text: hello}", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := check(c.drive)
			if !strings.Contains(c.drive, "$x") {
				// Nothing binds $x: the expect doesn't read it.
				src = strings.Replace(src, "$x", "9", 1)
			}
			rep := lintSrc(t, map[string]string{"x.yaml": src})
			var errs []string
			for _, d := range rep.Diagnostics {
				if d.Severity == "error" {
					errs = append(errs, d.Code+": "+d.Message+" "+d.Hint)
				}
			}
			switch {
			case c.want == "" && len(errs) > 0:
				t.Errorf("want no error, got %v", errs)
			case c.want != "" && (len(errs) != 1 || !strings.Contains(errs[0], c.want)):
				t.Errorf("want one error with %q, got %v", c.want, errs)
			}
		})
	}
}
