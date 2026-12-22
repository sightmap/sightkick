package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `at: View[prop=…]` is judged from the page's URL, so it can only ask about
// what the URL holds: a route parameter, a `url.path` property or a `url.query`
// property. A property the URL doesn't hold (here, a route parameter that a
// `url.path` property renames) can't be judged, so the state is refused at load
// rather than passing on any page of the view.

const atPropertyViews = `version: 1
views:
  - name: Inbox
    route: "/inbox"
    properties:
      - name: sort
        extract: {from: url.query, path: sort}
  - name: Item
    route: "/item/:id/:tab"
    properties:
      - name: slug
        extract: {from: url.path, path: id}
`

func lintAtView(t *testing.T, signals string) *Report {
	t.Helper()
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, ".sightmap", "views", "at.yaml"), []byte(atPropertyViews), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, ".sightkick", "signals.yaml"), []byte(signals), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := LintWith(app, true)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestAtRefusesAPropertyTheURLDoesNotHold(t *testing.T) {
	signal := func(state string) string {
		return "version: 1\nsignals:\n  - name: S\n    match:\n      seq:\n        - click: AddButton\n        - state: " + state + "\n          within: 1s\n"
	}
	holds := func(state string) string {
		return "version: 1\npreconditions:\n  - name: P\n    holds:\n      - " + state + "\n"
	}
	cases := []struct {
		name, src string
		refused   bool
	}{
		{"a route parameter a url.path property renamed", signal("{at: 'Item[id=$x]'}"), true},
		{"a renamed route parameter, with an operator", signal("{at: 'Item[id!=a]'}"), true},
		{"in a precondition's holds", holds("at: 'Item[id=a]'"), true},
		{"a url.path property", signal("{at: 'Item[slug=$x]'}"), false},
		{"a route parameter", signal("{at: 'Item[tab=$x]'}"), false},
		{"a url.query property", signal("{at: 'Inbox[sort=$x]'}"), false},
		{"the view alone", signal("{at: Item}"), false},
	}
	for _, c := range cases {
		rep := lintAtView(t, c.src)
		var found bool
		for _, d := range rep.Diagnostics {
			if d.Code == "resolve.at-property" && d.Severity == "error" && strings.Contains(d.Message, "isn't read from the URL") {
				found = true
			}
		}
		if found != c.refused {
			t.Errorf("%s: refused = %v, want %v:\n%s", c.name, found, c.refused, formatAll(rep))
		}
	}
}
