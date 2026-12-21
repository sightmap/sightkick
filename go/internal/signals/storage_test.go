package signals

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// storageBackend is a page that keeps web storage: what the app writes when it
// is typed into, by the names `storage get` is asked for.
type storageBackend struct {
	*fakeBackend
	store map[string]string
	reads []string
	// lag is how long after a fill the app saves its draft.
	lag     time.Duration
	filled  time.Time
	pending string
}

func (s *storageBackend) Fill(q, v string) error {
	s.filled, s.pending = s.now, v
	return s.fakeBackend.Fill(q, v)
}

func (s *storageBackend) Storage(name string) (string, bool, error) {
	s.reads = append(s.reads, name)
	if s.pending != "" && !s.now.Before(s.filled.Add(s.lag)) {
		s.store["todo.draft.text"] = s.pending
	}
	v, ok := s.store[name]
	return v, ok, nil
}

// A state is a row when something is stored and none when nothing is.
func storageRec(evs []*Event, obs ...*Obs) *Record { return rec(evs, obs...) }

func stored(ms int, name, value string) *Obs {
	return ob("storage:"+name, ms, row("value", value))
}

func absent(ms int, name string) *Obs { return ob("storage:"+name, ms) }

// The sample of a storage state is the value under its name, read by the
// driver; the matcher compares it, binds a capture, and judges absence.
func TestRecognizeStorageStates(t *testing.T) {
	l := loadRun(t, "storage")
	w := l.Watches(&Node{Kind: KSignal, Name: "TypeAndSave"})
	if len(w) != 1 || w[0].Key != "storage:todo.draft.text" || w[0].Storage != "todo.draft.text" {
		t.Fatalf("watches: %+v", w)
	}
	typed := fill(t, 0, "NewTodoField", "milk")

	// The capture the typed text bound is the stored value, within the wait.
	r := storageRec([]*Event{typed}, absent(10, "todo.draft.text"), stored(300, "todo.draft.text", "milk"))
	if res := l.RecognizeSignal(r, "TypeAndSave"); len(res.Matches) != 1 {
		t.Fatalf("the draft was saved 300ms after: %v %v", res.Why, res.Unjudged)
	}
	r = storageRec([]*Event{typed}, stored(300, "todo.draft.text", "mil"))
	res := l.RecognizeSignal(r, "TypeAndSave")
	if len(res.Matches) != 0 || len(res.Unjudged) != 0 {
		t.Fatalf("a draft that holds mil is not milk: %+v", res)
	}
	has(t, res.Why, `todo.draft.text = "mil"`)
	r = storageRec([]*Event{typed}, absent(300, "todo.draft.text"))
	res = l.RecognizeSignal(r, "TypeAndSave")
	if len(res.Matches) != 0 {
		t.Fatalf("%+v", res.Matches)
	}
	has(t, res.Why, "nothing stored under todo.draft.text")
	// Too late: after the state's 1s.
	r = storageRec([]*Event{typed}, stored(1500, "todo.draft.text", "milk"))
	if res := l.RecognizeSignal(r, "TypeAndSave"); len(res.Matches) != 0 {
		t.Fatal("saved after the 1s the signal allows")
	}

	// Absence, and a negated state.
	add := click(t, 100, "AddButton")
	if res := l.RecognizeSignal(storageRec([]*Event{add}, stored(50, "todo.draft", "x"), absent(400, "todo.draft")), "AddClearsTheDraft"); len(res.Matches) != 1 {
		t.Fatalf("%v", res.Why)
	}
	if res := l.RecognizeSignal(storageRec([]*Event{add}, stored(400, "todo.draft", "x")), "AddClearsTheDraft"); len(res.Matches) != 0 {
		t.Fatal("the draft is still there")
	}
	not := storageRec(nil, stored(10, "todo.draft.text", "milk"))
	if res := l.RecognizeSignal(not, "DraftIsNotShouted"); len(res.Matches) != 1 {
		t.Fatalf("milk is not SHOUT: %v", res.Why)
	}
	shout := storageRec(nil, stored(10, "todo.draft.text", "SHOUT"))
	if res := l.RecognizeSignal(shout, "DraftIsNotShouted"); len(res.Matches) != 0 {
		t.Fatal("it is SHOUT")
	}
}

// A record that holds no read of storage can't judge a storage state, and a
// pattern meant for captures says so up front: a capture can't see storage.
func TestStorageIsUnrecognizableInACapture(t *testing.T) {
	l := loadRun(t, "storage")
	sig := &Node{Kind: KSignal, Name: "AddClearsTheDraft"}
	if why := l.canJudge(sig, true); len(why) == 0 {
		t.Fatal("a capture-recognizable pattern can't read storage")
	} else {
		has(t, strings.Join(why, ";"), "a capture can't see web storage")
	}
	// A driven record that took reads can.
	driven := storageRec([]*Event{click(t, 100, "AddButton")}, absent(400, "todo.draft"))
	if why := l.CanJudgeIn(driven, sig); len(why) != 0 {
		t.Errorf("a driven record that read storage: %v", why)
	}
	// One that never read it is refused, by name, not passed.
	capture := rec([]*Event{click(t, 100, "AddButton")}, ob("ItemCount", 0, row("count", "3")))
	res := l.RecognizeSignal(capture, "AddClearsTheDraft")
	if len(res.Matches) != 0 || len(res.Unjudged) == 0 {
		t.Fatalf("%+v", res)
	}
	has(t, strings.Join(res.Unjudged, ";"), "a capture can't see web storage")
	// The driver's own pre-drive check allows it.
	if why := l.CanJudge(sig); len(why) != 0 {
		t.Errorf("a driven check can judge storage: %v", why)
	}
}

// A check's `expect:` on storage is sampled while the drive runs and once it
// has settled, and judged from the record: here the app saves its draft a moment
// after the typing, which the settled sample sees.
func TestCheckJudgesStorageFromADrive(t *testing.T) {
	run := func(name string, lag time.Duration) *CheckResult {
		l := loadRun(t, "storage")
		f := &fakeBackend{}
		b := &storageBackend{fakeBackend: f, store: map[string]string{}, lag: lag}
		r := newRunnerOn(l, b, f)
		return (&Checker{R: r}).Run(l.CheckNamed(name))
	}
	if res := run("draft-is-saved", 30*time.Millisecond); res.Status != StatusPass {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
	if res := run("draft-is-saved-as-typed", 0); res.Status != StatusPass {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
	// The app never saves it: a fail with what the page held.
	res := run("draft-is-saved", time.Hour)
	if res.Status != StatusFail {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
	has(t, res.Problems[0].Saw, "nothing stored under todo.draft.text")
	// A page that is not asked to hold a draft passes "absent".
	if res := run("draft-is-gone", time.Hour); res.Status != StatusPass {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
	// The record holds the reads, so it can be recognized again later.
	l := loadRun(t, "storage")
	f := &fakeBackend{}
	b := &storageBackend{fakeBackend: f, store: map[string]string{}}
	rr := (&Checker{R: newRunnerOn(l, b, f)}).Run(l.CheckNamed("draft-is-saved"))
	if rr.Record == nil || !rr.Record.readsStorage() {
		t.Fatalf("the record holds no read of storage: %+v", rr.Record)
	}
	data, err := rr.Record.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var back Record
	if err := back.UnmarshalJSON(data); err != nil || !back.readsStorage() {
		t.Fatalf("round trip: %v", err)
	}
}

// A driver that can't read storage says so rather than passing: the sampler
// gets no reads, the state is unobserved.
func TestCheckWithoutAStorageReaderCantJudge(t *testing.T) {
	l := loadRun(t, "storage")
	f := &fakeBackend{}
	res := (&Checker{R: newRunnerOn(l, f, f)}).Run(l.CheckNamed("draft-is-saved"))
	if res.Status != StatusError {
		t.Fatalf("%s: %+v", res.Status, res.Problems)
	}
}

// The driver waits for a storage state in a signal it drives, like any state.
func TestDriverWaitsForAStorageState(t *testing.T) {
	l := loadRun(t, "storage")
	f := &fakeBackend{}
	b := &storageBackend{fakeBackend: f, store: map[string]string{}, lag: 300 * time.Millisecond}
	r := newRunnerOn(l, b, f)
	r.Wait = time.Second
	tr := r.Run(mustInvert(t, l, "TypeAndSave", Options{Params: map[string]any{"text": "milk"}}))
	if !tr.OK {
		t.Fatalf("%+v", tr.Failure)
	}
	b2 := &storageBackend{fakeBackend: &fakeBackend{}, store: map[string]string{}, lag: time.Hour}
	r2 := newRunnerOn(l, b2, b2.fakeBackend)
	tr = r2.Run(mustInvert(t, l, "TypeAndSave", Options{Params: map[string]any{"text": "milk"}}))
	if tr.OK {
		t.Fatal("nothing was saved")
	}
	has(t, tr.Failure.Saw, "nothing stored under todo.draft.text")
}

// The CLI backend reads `storage get`: the value, an absence (a missing key or
// path) and an error are three things.
func TestCLIBackendReadsStorage(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sightmap")
	script := `#!/bin/sh
for last; do :; done
case "$last" in
  todo.draft.text) echo milk;;
  todo.empty) echo;;
  todo.gone) echo 'sightmap browser: storage get: no localStorage "todo.gone" (keys: a)' >&2; exit 1;;
  todo.draft.nope) echo 'sightmap browser: storage get: localStorage todo.draft = "{}", with no .nope' >&2; exit 1;;
  *) echo 'sightmap browser: storage get: localStorage is not readable on this page: denied' >&2; exit 1;;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	b := &CLIBackend{Bin: bin, CorpusDir: dir, Dir: dir}
	for name, want := range map[string]struct {
		v       string
		present bool
	}{"todo.draft.text": {"milk", true}, "todo.empty": {"", true}, "todo.gone": {"", false}, "todo.draft.nope": {"", false}} {
		v, ok, err := b.Storage(name)
		if err != nil || v != want.v || ok != want.present {
			t.Errorf("%s = %q, %v, %v; want %q, %v", name, v, ok, err, want.v, want.present)
		}
	}
	// The name is positional, after the options: a key that starts with a dash is
	// a key, not a flag (`--session` would list sessionStorage's keys instead).
	if v, ok, err := b.Storage("--session"); err == nil || ok || v != "" {
		t.Errorf("a dash-prefixed key is read as a key: %q %v %v", v, ok, err)
	}
	if _, _, err := b.Storage("other"); err == nil || !strings.Contains(err.Error(), "not readable") {
		t.Errorf("an unreadable page is an error: %v", err)
	}
}

// withCorpusDir puts the session flag before a `--` terminator, so a name after
// it stays positional and the flag is still a flag.
func TestWithCorpusDirKeepsTheTerminatorLast(t *testing.T) {
	got := strings.Join(withCorpusDir([]string{"browser", "storage", "get", "--", "--session"}, "/c"), " ")
	if want := "browser storage get --sightmap-dir /c -- --session"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	got = strings.Join(withCorpusDir([]string{"browser", "eval", "x"}, "/c"), " ")
	if want := "browser eval x --sightmap-dir /c"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A page whose storage can't be read yet (mid-navigation) is not settled: two
// failed reads are not two agreeing ones, and an observed absence is.
func TestSettleDoesNotTreatFailedStorageReadsAsStable(t *testing.T) {
	l := loadRun(t, "storage")
	run := func(failFor int) (reads int) {
		f := &fakeBackend{}
		b := &flakyStorage{storageBackend: &storageBackend{fakeBackend: f, store: map[string]string{}}, fail: failFor}
		r := newRunnerOn(l, b, f)
		c := &Checker{R: r}
		rec := NewRecord(r.Now())
		c.settle([]Watch{{Key: "storage:todo.draft", Storage: "todo.draft"}}, rec, 0)
		return b.calls
	}
	// Absent from the start: two reads agree and the page is settled.
	if n := run(0); n != 2 {
		t.Errorf("an observed absence settles after two reads, got %d", n)
	}
	// Three failed reads, then readable: it takes two good ones after.
	if n := run(3); n != 5 {
		t.Errorf("failed reads must not settle: %d reads", n)
	}
}

type flakyStorage struct {
	*storageBackend
	fail, calls int
}

func (s *flakyStorage) Storage(name string) (string, bool, error) {
	s.calls++
	if s.calls <= s.fail {
		return "", false, errors.New("storage is not readable on this page")
	}
	return s.storageBackend.Storage(name)
}
