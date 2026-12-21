package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `back:` and `forward:` are caused events (dok §2, events): the driver goes
// one step through the history, and a record carries them as actions.

// historyMoves is a fake session that remembers how it was moved through history.
type historyMoves struct {
	*fakeBackend
	moves []string
}

func (h *historyMoves) History(dir string) error {
	h.moves = append(h.moves, dir)
	return nil
}

func TestBackAndForwardAreCausedInOrder(t *testing.T) {
	l := loadRun(t, "back-forward")
	h := &historyMoves{fakeBackend: &fakeBackend{}}
	if tr := newRunnerOn(l, h, h.fakeBackend).Run(mustInvert(t, l, "ThereAndBack", Options{})); !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	moves := h.moves
	if strings.Join(moves, ",") != "back,forward" {
		t.Errorf("history moves = %v", moves)
	}
}

func TestBackAndForwardShowAsActionsInTheRecord(t *testing.T) {
	l := loadRun(t, "back-forward")
	var seen []Kind
	f := &fakeBackend{}
	r := newRunner(l, f)
	r.OnAct = func(e *Event) { seen = append(seen, e.Kind) }
	if tr := r.Run(mustInvert(t, l, "ThereAndBack", Options{})); !tr.OK {
		t.Fatalf("failed: %+v", tr.Failure)
	}
	want := []Kind{KNavigate, KClick, KBack, KForward}
	if len(seen) != len(want) {
		t.Fatalf("actions = %v", seen)
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Errorf("actions = %v, want %v", seen, want)
		}
	}
}

func TestBackAndForwardAreRecognizedInARecord(t *testing.T) {
	l := loadRun(t, "back-forward")
	evs := []*Event{
		{At: at(0), Kind: KNavigate, Target: &Query{Raw: "TodoList", Kind: QView, Index: -1, Parts: []QPart{{Name: "TodoList"}}}, Desc: "navigated"},
		click(t, 10, "AddButton"),
		{At: at(20), Kind: KBack, Desc: "went back"},
		{At: at(30), Kind: KForward, Desc: "went forward"},
	}
	if res := l.RecognizeSignal(rec(evs), "ThereAndBack"); len(res.Matches) != 1 {
		t.Errorf("matches = %d (%s)", len(res.Matches), res.Why)
	}
	// Forward before back is another trace.
	evs[2], evs[3] = &Event{At: at(20), Kind: KForward, Desc: "went forward"}, &Event{At: at(30), Kind: KBack, Desc: "went back"}
	if res := l.RecognizeSignal(rec(evs), "ThereAndBack"); len(res.Matches) != 0 {
		t.Errorf("forward then back is not there and back: %d", len(res.Matches))
	}
}

// Lint: an environment that doesn't list `back` and `forward` among what it
// causes can't run a check that goes back.
func TestBackNeedsAnEnvironmentThatCausesIt(t *testing.T) {
	l := loadRun(t, "back-forward")
	chk := l.CheckNamed("there-and-back")
	if got := l.Runs(chk, "test-cli"); !got.Test() {
		t.Errorf("test-cli causes back and forward: %+v", got)
	}
	got := l.Runs(chk, "test-static")
	if got.Test() || !strings.Contains(strings.Join(got.Reasons(), " "), "back") {
		t.Errorf("test-static can't go back, and says so: %+v", got)
	}
}

// The CLI backend uses sightmap's own `back` and `forward`, which wait for the
// page and fail when the history has no entry; an older sightmap without them
// gets history.back() through eval.
func TestCLIBackendGoesBackAndForward(t *testing.T) {
	run := func(script string) (string, error) {
		dir := t.TempDir()
		bin := filepath.Join(dir, "sightmap")
		log := filepath.Join(dir, "calls")
		if err := os.WriteFile(bin, []byte("#!/bin/sh\necho \"$1 $2 $3\" >> "+log+"\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
		b := &CLIBackend{Bin: bin, CorpusDir: dir, Dir: dir}
		err := b.History("back")
		if err == nil {
			err = b.History("forward")
		}
		calls, _ := os.ReadFile(log)
		return strings.TrimSpace(string(calls)), err
	}
	calls, err := run("exit 0\n")
	if err != nil || !strings.HasPrefix(calls, "browser back") || !strings.Contains(calls, "browser forward") {
		t.Errorf("calls %q, err %v", calls, err)
	}
	calls, err = run("case \"$2\" in back|forward) echo \"unknown subcommand \\\"$2\\\"\" >&2;; esac\n")
	if err != nil || !strings.Contains(calls, "browser eval history.back()") || !strings.Contains(calls, "browser eval history.forward()") {
		t.Errorf("fallback: calls %q, err %v", calls, err)
	}
	// A history with no entry is the native verb's own error, and is not retried
	// through eval: here eval would succeed, and hide it. Only `back` is called.
	calls, err = run("case \"$2\" in eval) exit 0;; esac\necho 'sightmap browser: back: nothing to go back to' >&2; exit 1\n")
	if err == nil || !strings.Contains(err.Error(), "nothing to go back to") {
		t.Errorf("a history with no entry is an error: %v", err)
	}
	if strings.Contains(calls, "eval") || strings.Contains(calls, "\n") || !strings.HasPrefix(calls, "browser back") {
		t.Errorf("only the native back is called, never eval: %q", calls)
	}
}
