package signals

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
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
	for sig, want := range map[string]string{"TypeAndSave": "todo.draft.text", "DottedKeyDraft": "app.draft.values.title"} {
		w := l.Watches(&Node{Kind: KSignal, Name: sig})
		if len(w) != 1 || w[0].Key != "storage:"+want || w[0].Storage != want {
			t.Fatalf("%s watches: %+v, want the name %s (the key, then the path)", sig, w, want)
		}
	}
	typed := fill(t, 0, "NewTodoField", "milk")
	add := click(t, 100, "AddButton")
	for _, tc := range []struct {
		name   string
		signal string
		rec    *Record
		match  bool
		why    string // in what the recognizer says when it doesn't match
	}{
		// The capture the typed text bound is the stored value, within the wait.
		{"saved 300ms after the typing", "TypeAndSave", storageRec([]*Event{typed}, absent(10, "todo.draft.text"), stored(300, "todo.draft.text", "milk")), true, ""},
		{"a draft that holds mil is not milk", "TypeAndSave", storageRec([]*Event{typed}, stored(300, "todo.draft.text", "mil")), false, `todo.draft.text = "mil"`},
		{"nothing was saved", "TypeAndSave", storageRec([]*Event{typed}, absent(300, "todo.draft.text")), false, "nothing stored under todo.draft.text"},
		{"saved after the 1s the signal allows", "TypeAndSave", storageRec([]*Event{typed}, stored(1500, "todo.draft.text", "milk")), false, ""},
		// Absence, and a negated state.
		{"adding clears the draft", "AddClearsTheDraft", storageRec([]*Event{add}, stored(50, "todo.draft", "x"), absent(400, "todo.draft")), true, ""},
		{"the draft is still there", "AddClearsTheDraft", storageRec([]*Event{add}, stored(400, "todo.draft", "x")), false, ""},
		{"milk is not SHOUT", "DraftIsNotShouted", storageRec(nil, stored(10, "todo.draft.text", "milk")), true, ""},
		{"it is SHOUT", "DraftIsNotShouted", storageRec(nil, stored(10, "todo.draft.text", "SHOUT")), false, ""},
		// `path:` on a key that is itself dotted: the name is the key, then the path.
		{"a path under a dotted key", "DottedKeyDraft", storageRec(nil, stored(10, "app.draft.values.title", "x")), true, ""},
		{"another value under it", "DottedKeyDraft", storageRec(nil, stored(10, "app.draft.values.title", "y")), false, `app.draft.values.title = "y"`},
		// `where:` judges what the capture bound.
		{"a where that holds", "DraftReadsMilk", storageRec([]*Event{add}, stored(10, "todo.draft.text", "milk")), true, ""},
		{"a where that fails", "DraftReadsMilk", storageRec([]*Event{add}, stored(10, "todo.draft.text", "cheese")), false, "`where: $was == milk` is false"},
		// `hold:` is a claim about the stretch between reads, which reads at instants
		// don't show: a driven record can't judge it, and says so.
		{"a hold over reads at instants", "DraftStaysGone", storageRec([]*Event{add}, absent(110, "todo.draft"), absent(1200, "todo.draft")), false, "it didn't hold for 1s"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := l.RecognizeSignal(tc.rec, tc.signal)
			if (len(res.Matches) == 1) != tc.match {
				t.Fatalf("matches %d, want match=%v: %v %v", len(res.Matches), tc.match, res.Why, res.Unjudged)
			}
			has(t, res.Why, tc.why)
		})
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

// withCorpusDir puts the session flag where the caller says: at the end, or
// before the positional arguments after a `--` terminator, so the name stays
// positional and the flag is still a flag. A `--` that is itself a value
// (`fill q --`) is no terminator: the caller never asked for the flag before it.
func TestWithCorpusDirPutsTheFlagWhereTheCallerSays(t *testing.T) {
	for _, tc := range []struct {
		args []string
		at   int
		want string
	}{
		{[]string{"browser", "storage", "get", "--", "--session"}, 3, "browser storage get --sightmap-dir /c -- --session"},
		{[]string{"browser", "eval", "x"}, 3, "browser eval x --sightmap-dir /c"},
		{[]string{"browser", "fill", "q", "--", "--clear"}, 5, "browser fill q -- --clear --sightmap-dir /c"},
	} {
		if got := strings.Join(withCorpusDir(tc.args, "/c", tc.at), " "); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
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
	// storeAfter: something is stored under todo.draft once this long has passed.
	storeAfter time.Duration
}

func (s *flakyStorage) Storage(name string) (string, bool, error) {
	s.calls++
	if s.calls <= s.fail {
		return "", false, errors.New("storage is not readable on this page")
	}
	if s.storeAfter > 0 && !s.now.Before(time.Unix(2000, 0).Add(s.storeAfter)) {
		s.store["todo.draft"] = "{}"
	}
	return s.storageBackend.Storage(name)
}

// A storage state in a signal the driver performs keeps `hold:` and `after:`:
// "absent for 1s" fails when something is stored in the meantime, and a read
// that fails on the way (a navigation) is tried again.
func TestDriverHoldsAStorageState(t *testing.T) {
	l := loadRun(t, "storage")
	for _, tc := range []struct {
		name    string
		sig     string
		store   func(f *fakeBackend) *flakyStorage
		wantOK  bool
		saw     string
		elapsed time.Duration
	}{
		{"absent for the whole hold", "DraftStaysGone", func(f *fakeBackend) *flakyStorage {
			return &flakyStorage{storageBackend: &storageBackend{fakeBackend: f, store: map[string]string{}}}
		}, true, "", time.Second},
		{"stored within the hold", "DraftStaysGone", func(f *fakeBackend) *flakyStorage {
			return &flakyStorage{storageBackend: &storageBackend{fakeBackend: f, store: map[string]string{}}, storeAfter: 500 * time.Millisecond}
		}, false, "todo.draft = ", 0},
		{"failed reads are tried again", "DraftStaysGone", func(f *fakeBackend) *flakyStorage {
			return &flakyStorage{storageBackend: &storageBackend{fakeBackend: f, store: map[string]string{}}, fail: 3}
		}, true, "", time.Second},
		{"reads that keep failing are the failure", "DraftStaysGone", func(f *fakeBackend) *flakyStorage {
			return &flakyStorage{storageBackend: &storageBackend{fakeBackend: f, store: map[string]string{}}, fail: 1 << 20}
		}, false, "not readable", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeBackend{}
			b := tc.store(f)
			r := newRunnerOn(l, b, f)
			tr := r.Run(mustInvert(t, l, tc.sig, Options{}))
			if tr.OK != tc.wantOK {
				t.Fatalf("OK = %v, want %v: %+v", tr.OK, tc.wantOK, tr.Failure)
			}
			if !tc.wantOK {
				has(t, tr.Failure.Saw+tr.Failure.Message, tc.saw)
			}
			if d := f.now.Sub(time.Unix(2000, 0)); d < tc.elapsed {
				t.Errorf("finished after %v, before the %v hold", d, tc.elapsed)
			}
		})
	}
}

// A record that holds no read of storage says why when it can: the last read
// that failed, or that the driver can't read storage at all. The first is a
// sightmap without `browser storage get`, not a capture.
func TestRecordWithoutStorageReadsSaysWhy(t *testing.T) {
	l := loadRun(t, "storage")
	for _, tc := range []struct {
		name string
		page func(f *fakeBackend) Backend
		want string
	}{
		{"every read fails", func(f *fakeBackend) Backend {
			return &flakyStorage{storageBackend: &storageBackend{fakeBackend: f, store: map[string]string{}}, fail: 1 << 20}
		}, "the last read failed: storage is not readable on this page"},
		{"the driver can't read storage", func(f *fakeBackend) Backend { return f }, "the last read failed: this driver can't read web storage"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeBackend{}
			c := &Checker{R: newRunnerOn(l, tc.page(f), f), Settle: 200 * time.Millisecond}
			res := c.Run(l.CheckNamed("draft-is-saved"))
			if res.Status != StatusError {
				t.Fatalf("%s: %+v", res.Status, res.Problems)
			}
			var all []string
			for _, p := range res.Problems {
				all = append(all, p.Want, p.Saw)
			}
			has(t, strings.Join(all, "\n"), "a capture can't see web storage")
			has(t, strings.Join(all, "\n"), tc.want)
			// ...and the reason survives the record's wire form.
			data, err := res.Record.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			var back Record
			if err := back.UnmarshalJSON(data); err != nil || back.StorageErr != res.Record.StorageErr || back.StorageErr == "" {
				t.Errorf("round trip: %q vs %q, %v", back.StorageErr, res.Record.StorageErr, err)
			}
		})
	}
}

// A long stored value is cut between characters: the report stays valid UTF-8.
func TestClipTextCutsBetweenCharacters(t *testing.T) {
	long := strings.Repeat("é", 200)
	got := clipText(long, 120)
	if !utf8.ValidString(got) || utf8.RuneCountInString(got) != 120 || !strings.HasSuffix(got, "…") {
		t.Errorf("%q (%d runes)", got, utf8.RuneCountInString(got))
	}
	if got := clipText("short", 120); got != "short" {
		t.Errorf("%q", got)
	}
}
