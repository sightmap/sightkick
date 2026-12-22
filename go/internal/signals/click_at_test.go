package signals

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `click: Q` with `at: {x, y}` clicks a point in Q's box, given as fractions of
// its width and height from the top left: a backdrop under a centred card has
// no clickable center.

// pointBackend is a session that can click at a point and knows where the
// target sits.
type pointBackend struct {
	*fakeBackend
	clicks [][2]int
	box    map[string]string
	extra  int // more rows than one, for an ambiguous query
}

func (b *pointBackend) ClickAt(x, y int) error {
	b.clicks = append(b.clicks, [2]int{x, y})
	return nil
}

func newPointBackend() *pointBackend {
	b := &pointBackend{fakeBackend: &fakeBackend{}, box: map[string]string{"left": "100", "top": "50", "width": "200", "height": "100"}}
	b.fakeBackend.rows = func(q string, props []string) []map[string]string {
		if !strings.Contains(strings.Join(props, ","), "width") {
			return nil
		}
		rows := []map[string]string{b.box}
		for i := 0; i < b.extra; i++ {
			rows = append(rows, b.box)
		}
		return rows
	}
	return b
}

// Where a point click lands: the wanted pixel in the box, kept inside it. A box
// that begins part-way into a pixel is clicked inside it, not on its neighbour
// (0 across a box at 100.75 is pixel 101).
func TestClickAtAPointInTheBox(t *testing.T) {
	std := map[string]string{"left": "100", "top": "50", "width": "200", "height": "100"}
	for _, c := range []struct {
		name, signal string
		box          map[string]string
		want         [2]int
	}{
		// 5% across a box 200 wide at 100, 95% down one 100 tall at 50.
		{"inside", "ClickTheCorner", std, [2]int{110, 145}},
		// x: 1 is the last pixel of 100..300, y: 0 the first of 50..150.
		{"far edge", "ClickTheEnd", std, [2]int{299, 50}},
		// x: 101 is the first whole pixel in 100.75..141.25; y: half of 50.2..60.2 is 55.2.
		{"fractional box", "ClickTheNearEdge", map[string]string{"left": "100.75", "top": "50.2", "width": "40.5", "height": "10"}, [2]int{101, 55}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := loadRun(t, "click-at")
			b := newPointBackend()
			b.box = c.box
			var got *Event
			r := newRunnerOn(l, b, b.fakeBackend)
			r.OnAct = func(e *Event) { got = e }
			tr := r.Run(mustInvert(t, l, c.signal, Options{}))
			if !tr.OK {
				t.Fatalf("failed: %+v", tr.Failure)
			}
			if len(b.clicks) != 1 || b.clicks[0] != c.want {
				t.Errorf("clicks = %v, want %v", b.clicks, c.want)
			}
			for _, cmd := range b.fakeBackend.cmds {
				if strings.HasPrefix(cmd, "click ") {
					t.Errorf("the center click must not also happen: %q", cmd)
				}
			}
			// The record carries it as a click on the element, as a recording would.
			if got == nil || got.Kind != KClick || got.Target == nil || got.Target.Parts[0].Name != "AddButton" {
				t.Errorf("event = %+v", got)
			}
		})
	}
}

// A box with no whole pixel in it can't be clicked at a point.
func TestClickAtABoxWithNoWholePixelFails(t *testing.T) {
	l := loadRun(t, "click-at")
	b := newPointBackend()
	b.box = map[string]string{"left": "100.2", "top": "50", "width": "0.5", "height": "10"}
	tr := newRunnerOn(l, b, b.fakeBackend).Run(mustInvert(t, l, "ClickTheNearEdge", Options{}))
	if tr.OK || len(b.clicks) != 0 {
		t.Fatalf("a box 0.5px wide at 100.2 holds no whole pixel: %+v %v", tr.OK, b.clicks)
	}
	has(t, tr.Failure.Want+tr.Failure.Saw, "whole pixel")
}

// A sightmap too old to report an element's box says what to upgrade to.
func TestClickAtSaysWhichSightmapItNeeds(t *testing.T) {
	l := loadRun(t, "click-at")
	b := newPointBackend()
	b.box = map[string]string{} // the properties come back empty
	tr := newRunnerOn(l, b, b.fakeBackend).Run(mustInvert(t, l, "ClickTheCorner", Options{}))
	if tr.OK {
		t.Fatal("no box, no point")
	}
	has(t, tr.Failure.Message+tr.Failure.Want+tr.Failure.Saw, "v0.41.0")
}

// A read that fails for its own reason (a timeout, a lost session) is reported
// as it is, not as a sightmap too old to know the box.
type getFails struct{ *pointBackend }

func (getFails) Get(string, []string) ([]map[string]string, error) {
	return nil, errors.New("no answer after 1m0s")
}

func TestClickAtReportsAFailedReadAsItIs(t *testing.T) {
	l := loadRun(t, "click-at")
	b := getFails{newPointBackend()}
	tr := newRunnerOn(l, b, b.fakeBackend).Run(mustInvert(t, l, "ClickTheCorner", Options{}))
	if tr.OK {
		t.Fatal("a failed read can't pass")
	}
	text := tr.Failure.Message + tr.Failure.Want + tr.Failure.Saw
	has(t, text, "no answer after 1m0s")
	if strings.Contains(text, "v0.41.0") {
		t.Errorf("a timeout is not an old sightmap: %s", text)
	}
}

func TestClickAtNeedsOneElementAndADriverThatCan(t *testing.T) {
	l := loadRun(t, "click-at")
	b := newPointBackend()
	b.extra = 1
	tr := newRunnerOn(l, b, b.fakeBackend).Run(mustInvert(t, l, "ClickTheCorner", Options{}))
	if tr.OK || len(b.clicks) != 0 {
		t.Fatalf("two matches have no one box: %+v", tr)
	}
	has(t, tr.Failure.Want+tr.Failure.Saw, "2 matches")

	// No element at all is "no match", not advice for an ambiguous query.
	b = newPointBackend()
	b.fakeBackend.rows = func(string, []string) []map[string]string { return nil }
	tr = newRunnerOn(l, b, b.fakeBackend).Run(mustInvert(t, l, "ClickTheCorner", Options{}))
	if tr.OK {
		t.Fatal("no element, no click")
	}
	has(t, tr.Failure.Saw, "no match")
	if strings.Contains(tr.Failure.Saw, "predicate") {
		t.Errorf("zero rows is not an ambiguous query: %s", tr.Failure.Saw)
	}

	f := &fakeBackend{}
	tr = newRunner(l, f).Run(mustInvert(t, l, "ClickTheCorner", Options{}))
	if tr.OK {
		t.Fatal("a driver that can't click at a point can't pass")
	}
	has(t, tr.Failure.Message+tr.Failure.Want+tr.Failure.Saw, "can't click at a point")
}

func TestCLIBackendClicksAtAPointInsideTheViewport(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sightmap")
	log := filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\ncase \"$2\" in eval) echo '\"1280,800\"';; esac\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	b := &CLIBackend{Bin: bin, CorpusDir: dir, Dir: dir}
	if err := b.ClickAt(64, 760); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "browser click --x 64 --y 760") {
		t.Errorf("calls: %s", calls)
	}
	if err := b.ClickAt(64, 800); err == nil || !strings.Contains(err.Error(), "outside the 1280x800 viewport") {
		t.Errorf("a point below the viewport clicks nothing: %v", err)
	}
}

func TestClickAtLint(t *testing.T) {
	l := loadRun(t, "click-at")
	chk := l.CheckNamed("corner-on-a-phone")
	got := l.Runs(chk, "test-phone")
	if got.Test() || !strings.Contains(strings.Join(got.Reasons(), " "), "no point to click") {
		t.Errorf("a device has no point to click: %+v", got)
	}
	if got := l.Runs(l.CheckNamed("corner"), "test-cli"); !got.Test() {
		t.Errorf("the browser does: %+v", got)
	}
	bad := func(at string) *Report {
		return lintSrc(t, map[string]string{"x.yaml": "version: 1\nsignals:\n  - name: S\n    match:\n      click: AddButton\n      at: " + at + "\n"})
	}
	for at, want := range map[string]string{
		"{x: 1.5, y: 0}":  "not a fraction",
		"{x: 0.5}":        "both `x` and `y`",
		"{x: left, y: 0}": "not a fraction",
	} {
		rep := bad(at)
		if !strings.Contains(formatAll(rep), want) {
			t.Errorf("at: %s: want %q in:\n%s", at, want, formatAll(rep))
		}
	}
	// A failed step, a failure element and a lint reason say which kind of click it was.
	if n := (&Node{Kind: KClick, Query: &Query{Raw: "AddButton"}, At: &Point{X: 0.05, Y: 0.95}}); n.Describe() != "click: AddButton at (0.05, 0.95)" {
		t.Errorf("Describe = %q", n.Describe())
	}
	rep := lintSrc(t, map[string]string{"x.yaml": "version: 1\nsignals:\n  - name: S\n    match:\n      input: NewTodoField\n      at: {x: 0, y: 0}\n"})
	has(t, formatAll(rep), "does not apply to `input:`")
}
