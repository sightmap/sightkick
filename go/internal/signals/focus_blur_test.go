package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `focus: Q` and `blur: Q` are caused events (dok §2, events): the driver gives
// Q keyboard focus, or moves it away; a record carries them as actions.

type focusBackend struct {
	*fakeBackend
	moves []string
}

func (b *focusBackend) Focus(q string) error { b.moves = append(b.moves, "focus "+q); return nil }
func (b *focusBackend) Blur(q string) error  { b.moves = append(b.moves, "blur "+q); return nil }

func TestFocusAndBlurAreCaused(t *testing.T) {
	l := loadRun(t, "focus-blur")
	b := &focusBackend{fakeBackend: &fakeBackend{}}
	var waited int
	b.fakeBackend.expect = func(q string, o ExpectOpts) ExpectResult {
		if strings.HasPrefix(q, "NewTodoField") {
			waited++
		}
		return ExpectResult{OK: true}
	}
	var seen []Kind
	r := newRunnerOn(l, b, b.fakeBackend)
	r.OnAct = func(e *Event) { seen = append(seen, e.Kind) }
	if tr := r.Run(mustInvert(t, l, "FocusThenBlur", Options{})); !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if strings.Join(b.moves, "; ") != "focus NewTodoField; blur NewTodoField" {
		t.Errorf("moves = %v", b.moves)
	}
	if len(seen) != 2 || seen[0] != KFocus || seen[1] != KBlur {
		t.Errorf("actions = %v", seen)
	}
	// Each waits for its target to be actionable first, like a click.
	if waited < 2 {
		t.Errorf("the driver's own wait before each: %d", waited)
	}
}

func TestFocusNeedsADriverThatCanMoveIt(t *testing.T) {
	l := loadRun(t, "focus-blur")
	tr := newRunner(l, &fakeBackend{}).Run(mustInvert(t, l, "FocusThenBlur", Options{}))
	if tr.OK {
		t.Fatal("a driver that can't move focus can't pass")
	}
	has(t, tr.Failure.Message+tr.Failure.Want+tr.Failure.Saw, "can't move focus")
}

func TestFocusAndBlurAreRecognizedInARecord(t *testing.T) {
	l := loadRun(t, "focus-blur")
	evs := []*Event{
		{At: at(0), Kind: KFocus, Target: query(t, "NewTodoField"), Desc: "focused"},
		{At: at(50), Kind: KBlur, Target: query(t, "NewTodoField"), Desc: "blurred"},
	}
	if res := l.RecognizeSignal(rec(evs), "FocusThenBlur"); len(res.Matches) != 1 {
		t.Errorf("matches = %d (%s)", len(res.Matches), res.Why)
	}
	// A focus on another field isn't this one, and a click isn't a focus.
	other := []*Event{
		{At: at(0), Kind: KFocus, Target: query(t, "AddButton"), Desc: "focused"},
		{At: at(50), Kind: KBlur, Target: query(t, "NewTodoField"), Desc: "blurred"},
	}
	if res := l.RecognizeSignal(rec(other), "FocusThenBlur"); len(res.Matches) != 0 {
		t.Errorf("another element: %d", len(res.Matches))
	}
	clicks := []*Event{click(t, 0, "NewTodoField"), {At: at(50), Kind: KBlur, Target: query(t, "NewTodoField"), Desc: "blurred"}}
	if res := l.RecognizeSignal(rec(clicks), "FocusThenBlur"); len(res.Matches) != 0 {
		t.Errorf("a click is not a focus: %d", len(res.Matches))
	}
}

// A state written right before a focus or blur is read at the instant of the
// action, as before a click: blur-triggered validation shows after the blur, and
// must not stand in for the page that was blurred.
func TestAStateBeforeFocusOrBlurIsReadAtTheAction(t *testing.T) {
	l := loadRun(t, "focus-blur")
	evs := []*Event{
		{At: at(0), Kind: KFocus, Target: query(t, "NewTodoField"), Desc: "focused"},
		{At: at(500), Kind: KBlur, Target: query(t, "NewTodoField"), Desc: "blurred"},
	}
	for _, c := range []struct {
		name    string
		samples []*Obs
		matches int
	}{
		{"disabled when blurred", []*Obs{ob("AddButton", 0, row("disabled", "false")), ob("AddButton", 400, row("disabled", "true"))}, 1},
		{"disabled only before the blur", []*Obs{ob("AddButton", 0, row("disabled", "true")), ob("AddButton", 300, row("disabled", "false"))}, 0},
		{"disabled only by the blur", []*Obs{ob("AddButton", 0, row("disabled", "false")), ob("AddButton", 600, row("disabled", "true"))}, 0},
	} {
		r := dense(rec(evs, c.samples...), [2]int{0, 3000})
		if res := l.RecognizeSignal(r, "DisabledWhenBlurred"); len(res.Matches) != c.matches {
			t.Errorf("%s: matches = %d, want %d (%s)", c.name, len(res.Matches), c.matches, res.Why)
		}
	}
}

// A navigation the page made on its own before a focus or blur is recorded
// before it, as before a click: the action drains the page's log first.
type navFocusBackend struct{ *navBackend }

func (b navFocusBackend) Focus(string) error { return nil }
func (b navFocusBackend) Blur(string) error  { return nil }

func TestFocusDrainsThePagesNavigationsFirst(t *testing.T) {
	l := loadNav(t, `version: 1
environments:
  test-cli:
    causes: [click, focus, blur, navigate, end]
    observes: [click, focus, blur, navigate, request, response, appear, vanish, end, state]
signals:
  - name: ClickThenFocus
    match:
      seq:
        - click: AddButton
        - focus: NewTodoField
`)
	b := &navBackend{fakeBackend: &fakeBackend{}}
	b.then = func(n *navBackend, cmd string) {
		if strings.HasPrefix(cmd, "click") {
			n.push(NavPushed, "http://app/team/WEB/backlog", 0)
		}
	}
	r := newRunnerOn(l, navFocusBackend{b}, b.fakeBackend)
	var kinds []Kind
	r.OnAct = func(e *Event) { kinds = append(kinds, e.Kind) }
	if tr := r.Run(mustInvert(t, l, "ClickThenFocus", Options{})); !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	if len(kinds) != 3 || kinds[0] != KClick || kinds[1] != KNavigate || kinds[2] != KFocus {
		t.Errorf("events = %v, want click, navigate, focus", kinds)
	}
}

func TestACaptureCarriesFocusAndBlur(t *testing.T) {
	l := loadRun(t, "focus-blur")
	capture := &SessionCapture{Start: 1000, Actions: []CaptureAction{
		{At: 1010, Kind: KFocus, Target: "NewTodoField"},
		{At: 1020, Kind: KBlur, Target: "NewTodoField"},
	}}
	r, err := l.Record(capture)
	if err != nil {
		t.Fatal(err)
	}
	if res := l.RecognizeSignal(r, "FocusThenBlur"); len(res.Matches) != 1 {
		t.Errorf("matches = %d", len(res.Matches))
	}
	capture.Actions[0].Kind = "scroll"
	if _, err := l.Record(capture); err == nil || !strings.Contains(err.Error(), "focus, blur") {
		t.Errorf("a capture says what it records: %v", err)
	}
}

func TestFocusLint(t *testing.T) {
	l := loadRun(t, "focus-blur")
	if got := l.Runs(l.CheckNamed("focus-moves"), "test-cli"); !got.Test() {
		t.Errorf("an environment that causes focus and blur: %+v", got)
	}
	if got := l.Runs(l.CheckNamed("focus-moves"), "test-static"); got.Test() || !strings.Contains(strings.Join(got.Reasons(), " "), "not causable") {
		t.Errorf("one that doesn't can't: %+v", got)
	}
	// A device can't move focus, so its environment doesn't list it (that is a
	// resolve error, see TestIOSEnvironmentRefusesWhatADeviceCannotDo).
	if got := l.Runs(l.CheckNamed("focus-on-a-phone"), "test-phone"); got.Test() || !strings.Contains(strings.Join(got.Reasons(), " "), "not causable") {
		t.Errorf("a device can't: %+v", got)
	}
}

func TestCLIBackendMovesFocus(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sightmap")
	log := filepath.Join(dir, "calls")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho \"$@\" >> "+log+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	b := &CLIBackend{Bin: bin, CorpusDir: dir, Dir: dir}
	if err := b.Focus("NewTodoField"); err != nil {
		t.Fatal(err)
	}
	if err := b.Blur("NewTodoField"); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "browser focus NewTodoField") || !strings.Contains(string(calls), "browser blur NewTodoField") {
		t.Errorf("calls: %s", calls)
	}
}
