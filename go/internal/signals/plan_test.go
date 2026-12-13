package signals

import (
	"testing"
)

func TestInvertOrderAndAny(t *testing.T) {
	l := loadRun(t, "policy")
	p := mustInvert(t, l, "AddOne", Options{Params: map[string]any{"text": "milk"}})
	eq(t, dump(p.Root), []string{
		"act input: NewTodoField",
		"act click: AddButton",
		"observe response: AddTodo[status=201][text=$text]",
	})
	if p.LoadFirst {
		t.Error("a procedure that starts with a click doesn't start with a load")
	}

	// any: takes the first branch; the choice is a note, not a parameter.
	p = mustInvert(t, l, "Submit", Options{})
	eq(t, dump(p.Root), []string{"act click: AddButton"})
	has(t, p.Notes[0], "took branch #1 of 2")
}

func TestInvertParameterBinding(t *testing.T) {
	l := loadRun(t, "policy")
	// A caused capture with no value is a missing parameter, named as one.
	has(t, invertErr(t, l, "AddOne", Options{}), "missing parameter `text`: pass --param text=VALUE")
	// A result can't be supplied: the app decides it.
	has(t, invertErr(t, l, "AddOne", Options{Params: map[string]any{"text": "x", "id": "1"}}), `has no parameter "id"`)
	has(t, invertErr(t, l, "Add", Options{Params: map[string]any{"text": "x", "id": "1"}}), `"id" is a result`)
	// An unknown name gets a hint.
	has(t, invertErr(t, l, "AddOne", Options{Params: map[string]any{"txt": "x"}}), `has no parameter "txt"`)
	// A condition on a caused event constrains the parameter.
	has(t, invertErr(t, l, "Typed", Options{Params: map[string]any{"text": "ab"}}), "violate `where: len($text) > 2`")
	mustInvert(t, l, "Typed", Options{Params: map[string]any{"text": "abc"}})
}

func TestInvertPinnedRead(t *testing.T) {
	l := loadRun(t, "policy")
	// A read is not required: it is read from the page. Pinning it filters.
	p := mustInvert(t, l, "Toggle", Options{})
	eq(t, dump(p.Root), []string{
		"state state: TodoItem[text=$text][id=$id]",
		"act click: TodoItem[id=$id] TodoCheckbox",
	})
	if !p.Root[0].Pre {
		t.Error("a state before any caused event is a precondition")
	}
	p = mustInvert(t, l, "Toggle", Options{Params: map[string]any{"text": "Buy oat milk"}})
	if v, ok := p.Frame.lookup("text"); !ok || v.S != "Buy oat milk" {
		t.Errorf("the pinned read is not in the frame: %v %v", v, ok)
	}
}

func TestInvertOneOverCausedBranchesIsAnEnum(t *testing.T) {
	l := loadRun(t, "policy")
	has(t, invertErr(t, l, "Pick", Options{}), "choose an arm: pass --param which=add|clear")
	has(t, invertErr(t, l, "Pick", Options{Params: map[string]any{"which": "nope"}}), `which="nope" is not an arm`)
	p := mustInvert(t, l, "Pick", Options{Params: map[string]any{"which": "clear"}})
	eq(t, dump(p.Root), []string{"act click: ClearCompletedButton"})
}

func TestInvertOneOverObservedBranches(t *testing.T) {
	l := loadRun(t, "policy")
	// No parameter: a race; the app decides.
	p := mustInvert(t, l, "Add", Options{Params: map[string]any{"text": "x"}})
	eq(t, dump(p.Root), []string{
		"act input: NewTodoField",
		"enter Submit",
		"  act click: AddButton",
		"leave Submit",
		"race one",
		"  arm placed",
		"    observe response: AddTodo[status=201][id=$id]",
		"    state state: TodoItem[id=$id][text=$text]",
		"  arm rejected",
		"    observe response: AddTodo[status=422]",
	})

	// The caller names the arm, and only that arm runs. (What causes a 422 is the
	// environment's business: a check's `condition:`.)
	p = mustInvert(t, l, "Add", Options{Params: map[string]any{"text": "x", "outcome": "rejected"}})
	eq(t, dump(p.Root), []string{
		"act input: NewTodoField",
		"enter Submit",
		"  act click: AddButton",
		"leave Submit",
		"observe response: AddTodo[status=422]",
	})
	p = mustInvert(t, l, "Add", Options{Params: map[string]any{"text": "x", "outcome": "placed"}})
	if p.Frame.Branch != "placed" {
		t.Errorf("branch = %q", p.Frame.Branch)
	}
	has(t, invertErr(t, l, "Add", Options{Params: map[string]any{"text": "x", "outcome": "lost"}}), `outcome="lost" is not an arm`)
}

// A fault a signal observes is a plain observed response now: nothing in the
// plan arms it. The check that wants the fault says `condition:`, and the
// environment's binding causes it (setup_test.go).
func TestInvertObservedFaultNeedsNoArming(t *testing.T) {
	l := loadRun(t, "policy")
	p := mustInvert(t, l, "ServerFault", Options{Params: map[string]any{"text": "x"}})
	eq(t, dump(p.Root), []string{
		"act input: NewTodoField",
		"act click: AddButton",
		"observe response: AddTodo[status=500]",
	})
	if p.LoadFirst {
		t.Error("it doesn't start with a navigation")
	}
	// An environment that causes nothing can't perform a signal.
	if _, err := Invert(l, "Rejected", Options{Env: "analytics", Params: map[string]any{"text": "x"}}); err == nil {
		t.Error("analytics causes nothing: it can't perform a signal")
	}
	if _, err := l.ParseCondition("nope"); err == nil {
		t.Error("an undeclared condition is an error")
	}
}

func TestInvertRepAndOpt(t *testing.T) {
	l := loadRun(t, "policy")
	// rep: iterates over its list parameter's length.
	p := mustInvert(t, l, "AddMany", Options{Params: map[string]any{"AddOne.text": []string{"a", "b", "c"}}})
	var acts int
	for _, s := range p.Root {
		if s.Op == OpEnter {
			acts++
		}
	}
	if acts != 3 {
		t.Errorf("3 values, %d iterations", acts)
	}
	// With no list it runs `min` times, and the parameter is still needed.
	has(t, invertErr(t, l, "AddMany", Options{}), "missing parameter `text`")
	// Fewer values than min is refused.
	has(t, invertErr(t, l, "AddMany", Options{Params: map[string]any{"AddOne.text": []string{"a"}}}), "needs at least 2 iterations")

	// opt: runs only when its parameter is bound.
	p = mustInvert(t, l, "MaybeNoted", Options{})
	eq(t, dump(p.Root), []string{"act click: AddButton"})
	p = mustInvert(t, l, "MaybeNoted", Options{Params: map[string]any{"note": "hi"}})
	eq(t, dump(p.Root), []string{"act input: NewTodoField", "act click: AddButton"})
}

func TestInvertEachInWrittenOrder(t *testing.T) {
	l := loadRun(t, "policy")
	p := mustInvert(t, l, "Both", Options{})
	eq(t, dump(p.Root), []string{
		"group each",
		"  act click: AddButton",
		"  act click: ClearCompletedButton",
	})
	if !p.Root[0].Unordered {
		t.Error("each: is unordered for what it observes")
	}
}

func TestInvertTodoSignals(t *testing.T) {
	l, err := Load(todoApp)
	if err != nil {
		t.Fatal(err)
	}
	// Every signal the matrix says is invertible in test-cli (given values for its
	// parameters) derives a plan.
	cases := map[string]Options{
		"LoadList":       {},
		"AddTodo":        {Params: map[string]any{"text": "x"}},
		"ToggleTodo":     {Params: map[string]any{"text": "Buy oat milk"}},
		"DeleteTodo":     {Params: map[string]any{"text": "Water the ferns"}},
		"ChooseFilter":   {Params: map[string]any{"filter": "active"}},
		"ClearCompleted": {},
		"BlankIsIgnored": {Params: map[string]any{"blank": "  "}},
	}
	for name, opts := range cases {
		if _, err := Invert(l, name, opts); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// ToggleTodo's pin is a filter on the state it is read from, then the click on that row.
	p := mustInvert(t, l, "ToggleTodo", Options{Params: map[string]any{"text": "Buy oat milk"}})
	eq(t, dump(p.Root), []string{
		"state state: TodoItem[text=$text][id=$id][completed=$was]",
		"act click: TodoItem[id=$id] TodoCheckbox",
		"observe response: UpdateTodo[status=200][id=$id][completed=$now]",
		"state state: TodoItem[id=$id][completed=$now]",
	})
	// LoadList starts with a navigation, which carries the conditions' query by itself.
	p = mustInvert(t, l, "LoadList", Options{})
	if !p.LoadFirst {
		t.Error("LoadList starts with navigate: the load carries the query")
	}
	// A signal with only observed elements has no procedure.
	has(t, invertErr(t, l, "CountFollows", Options{}), "can't be performed in test-cli")
}

func TestInvertRefusesBrokenSignals(t *testing.T) {
	l := loadRun(t, "policy")
	l.sink.errorf(Pos{File: "x.yaml"}, "test.code", "a problem")
	has(t, invertErr(t, l, "Submit", Options{}), "run `sightkick signals lint`")
	has(t, invertErr(t, loadRun(t, "policy"), "Nope", Options{}), `no signal "Nope"`)
	has(t, invertErr(t, loadRun(t, "policy"), "Submit", Options{Env: "bare"}), `no environment "bare"`)
}
