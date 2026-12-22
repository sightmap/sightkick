package signals

import (
	"reflect"
	"strings"
	"testing"
)

// Environment `extends:`: the child inherits what the parent binds (`establish:`
// and `condition:` bindings merge by name, a name the child binds again replaces
// the parent's), adds its own, and replaces the single-valued keys it sets
// (`causes:`, `observes:`, `viewport:`, `platform:`) whole.

const extendBase = `version: 1
signals:
  - name: Add
    match: {click: AddButton}
preconditions:
  - name: OnList
    holds: [{state: FilterBar}]
  - name: EmptyList
    extends: OnList
    holds: [{state: TodoItem, negate: true}]
conditions:
  - name: fail
    params: [request]
    observed: {response: '{{request}}[status>=500]'}
  - name: latency
    params: [request, ms]
    observed: {response: '{{request}}[duration>={{ms}}]'}
`

func envsOf(t *testing.T, src string) (*Loaded, map[string]*Environment) {
	t.Helper()
	l := loadApp(t, map[string]string{"x.yaml": extendBase + src})
	return l, l.r.envs
}

func TestEnvironmentExtendsInheritsAndOverrides(t *testing.T) {
	l, envs := envsOf(t, `
environments:
  base:
    causes: [click, input, navigate]
    observes: [click, response, state]
    viewport: {width: 1280, height: 800}
    establish:
      OnList: {url: '/?fixture=seed'}
      EmptyList: {url: '/?fixture=empty'}
    condition:
      fail: {url: '?fail={{path(request)}}'}
      latency: {url: '?latency={{ms}}'}
  mobile:
    extends: base
    viewport: {width: 390, height: 844}
    establish:
      EmptyList: {url: '/?fixture=empty&mobile=1'}
  quiet:
    extends: mobile
    causes: [click]
    condition:
      fail: {url: '?failing={{path(request)}}'}
`)
	if errs := errorsOf(l); len(errs) > 0 {
		t.Fatalf("%v", errs)
	}
	base, mobile, quiet := envs["base"], envs["mobile"], envs["quiet"]

	// mobile: everything of base, its own viewport, EmptyList replaced.
	if !reflect.DeepEqual(mobile.Causes, base.Causes) || !reflect.DeepEqual(mobile.Observes, base.Observes) {
		t.Errorf("causes/observes are inherited: %v %v", mobile.Causes, mobile.Observes)
	}
	if mobile.Viewport == nil || mobile.Viewport.W != 390 || base.Viewport.W != 1280 {
		t.Errorf("a viewport the child sets replaces the parent's: %+v (parent %+v)", mobile.Viewport, base.Viewport)
	}
	if !reflect.DeepEqual(mobile.EstablishOrder, []string{"OnList", "EmptyList"}) {
		t.Errorf("order: %v", mobile.EstablishOrder)
	}
	if mobile.Establish["OnList"] != base.Establish["OnList"] {
		t.Error("an unmentioned binding is the parent's")
	}
	if got := mobile.Establish["EmptyList"].URL; got != "/?fixture=empty&mobile=1" {
		t.Errorf("a binding by the same name is replaced: %q", got)
	}
	if base.Establish["EmptyList"].URL != "/?fixture=empty" {
		t.Error("the parent is untouched")
	}
	if len(mobile.Condition) != 2 {
		t.Errorf("conditions inherited: %v", mobile.ConditionOrder)
	}

	// quiet: a chain; causes replaced whole, observes and the viewport come through.
	if !reflect.DeepEqual(quiet.Causes, []string{"click"}) {
		t.Errorf("causes set by the child replace the parent's: %v", quiet.Causes)
	}
	if !reflect.DeepEqual(quiet.Observes, base.Observes) || quiet.Viewport.W != 390 {
		t.Errorf("a chain inherits through: %v %+v", quiet.Observes, quiet.Viewport)
	}
	if got := quiet.Condition["fail"].URL; got != "?failing={{path(request)}}" {
		t.Errorf("fail = %q", got)
	}
	if quiet.Establish["EmptyList"].URL != "/?fixture=empty&mobile=1" {
		t.Error("quiet sees mobile's override")
	}
}

// A child that sets `causes: []` causes nothing: an empty list is a value.
func TestEnvironmentExtendsEmptyListReplaces(t *testing.T) {
	_, envs := envsOf(t, `
environments:
  base:
    causes: [click]
    observes: [click, state]
  watcher:
    extends: base
    causes: []
`)
	if len(envs["watcher"].Causes) != 0 || len(envs["watcher"].Observes) != 2 {
		t.Errorf("%+v", envs["watcher"])
	}
}

func TestEnvironmentExtendsErrors(t *testing.T) {
	for _, c := range []struct{ name, src, code, has string }{
		{"unknown parent", "environments:\n  base:\n    causes: [click]\n  child:\n    extends: bsae\n", "env.extends-unknown", `did you mean "base"`},
		{"cycle", "environments:\n  a:\n    extends: b\n  b:\n    extends: c\n  c:\n    extends: a\n", "env.extends-cycle", "a → b → c → a"},
		{"empty", "environments:\n  base:\n    causes: [click]\n  child:\n    extends: \"\"\n", "env.extends-empty", "names no environment"},
		{"itself", "environments:\n  a:\n    extends: a\n", "env.extends-cycle", "a → a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			rep := lintSrc(t, map[string]string{"x.yaml": extendBase + c.src})
			n := 0
			for _, d := range rep.Diagnostics {
				if d.Code == c.code && d.Severity == "error" && strings.Contains(d.Message+"\n"+d.Hint, c.has) {
					n++
				}
			}
			if n != 1 {
				t.Errorf("want one %s containing %q, got:\n%s", c.code, c.has, formatAll(rep))
			}
		})
	}
}

// Lint judges the resolved environment: an inherited binding for a name that
// doesn't exist is an error once, not once per environment, and a child that
// changes the platform sees its parent's bindings on its own terms.
func TestEnvironmentExtendsIsLintedResolved(t *testing.T) {
	rep := lintSrc(t, map[string]string{"x.yaml": extendBase + `
environments:
  base:
    causes: [click]
    observes: [click, state]
    establish:
      OnLst: {url: '/'}
  child:
    extends: base
  other:
    extends: base
`})
	n := 0
	for _, d := range rep.Diagnostics {
		if d.Code == "binding.unknown" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("one binding.unknown for the one binding, got %d:\n%s", n, formatAll(rep))
	}

	rep = lintSrc(t, map[string]string{"x.yaml": extendBase + `
environments:
  web:
    causes: [click]
    establish:
      OnList: {url: '/'}
  device:
    extends: web
    platform: ios
`})
	found := false
	for _, d := range rep.Diagnostics {
		if d.Code == "binding.url" && strings.Contains(d.Message, "device") {
			found = true
		}
	}
	if !found {
		t.Errorf("an inherited url: binding is wrong on an ios child:\n%s", formatAll(rep))
	}
}

// A procedure binding is read again in each environment that inherits it (its
// `from:` chain runs in the child's bindings), but what is wrong with it in
// itself is reported once.
func TestEnvironmentExtendsInheritedProcedureErrorIsReportedOnce(t *testing.T) {
	rep := lintSrc(t, map[string]string{"x.yaml": extendBase + `
environments:
  base:
    causes: [click]
    observes: [click, state]
    establish:
      OnList: {url: '/'}
      EmptyList: {procedure: Nope, from: OnList}
  child:
    extends: base
  other:
    extends: base
`})
	n := 0
	for _, d := range rep.Diagnostics {
		if d.Code == "resolve.signal" && strings.Contains(d.Message, "Nope") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("one resolve.signal for the one procedure, got %d:\n%s", n, formatAll(rep))
	}
}

// Writing `platform: web` over a parent that left the platform out changes
// nothing, so the inherited bindings are not checked again for the child.
func TestEnvironmentExtendsSameImplicitPlatformIsNotRechecked(t *testing.T) {
	rep := lintSrc(t, map[string]string{"x.yaml": extendBase + `
environments:
  base:
    causes: [click]
    observes: [click, state]
    establish:
      OnLst: {url: '/'}
  child:
    extends: base
    platform: web
`})
	n := 0
	for _, d := range rep.Diagnostics {
		if d.Code == "binding.unknown" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("one binding.unknown for the one binding, got %d:\n%s", n, formatAll(rep))
	}
}

// The runner sees the resolved environment too: a check in a child environment
// runs with the parent's bindings.
func TestEnvironmentExtendsRunnability(t *testing.T) {
	rep := lintSrc(t, map[string]string{"x.yaml": extendBase + `
environments:
  base:
    causes: [click]
    observes: [click, response, state]
    establish:
      OnList: {url: '/?fixture=seed'}
  child:
    extends: base
checks:
  - name: adds
    env: child
    given: OnList
    drive: {signal: Add}
    expect: {state: FilterBar}
`})
	for _, d := range rep.Diagnostics {
		if d.Severity == "error" {
			t.Errorf("%s", d.Format())
		}
	}
}

// An environment whose parent chain fails (a cycle, or a parent that isn't
// declared) inherits nothing from it: what would be copied must not depend on
// the order the environments are declared in, and a failed chain must not add
// errors of its own downstream.
func TestEnvironmentExtendsFailedChainInheritsNothing(t *testing.T) {
	for _, c := range []struct{ name, src string }{
		{"cycle", "environments:\n  a:\n    extends: b\n  b:\n    extends: a\n    causes: [click]\n    establish:\n      OnList: {url: '/'}\n"},
		{"cycle, other order", "environments:\n  b:\n    extends: a\n    causes: [click]\n    establish:\n      OnList: {url: '/'}\n  a:\n    extends: b\n"},
		{"unknown parent", "environments:\n  a:\n    extends: b\n  b:\n    extends: nope\n    causes: [click]\n    establish:\n      OnList: {url: '/'}\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := loadApp(t, map[string]string{"x.yaml": extendBase + c.src})
			a := l.r.envs["a"]
			if len(a.Causes) != 0 || len(a.Establish) != 0 {
				t.Errorf("a took %v and %v from a parent whose chain failed", a.Causes, a.Establish)
			}
		})
	}
}
