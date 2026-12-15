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
	if got := l.Runs(l.CheckNamed("focus-on-a-phone"), "test-phone"); got.Test() || !strings.Contains(strings.Join(got.Reasons(), " "), "can't move focus") {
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
