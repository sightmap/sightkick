package signals

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// historyBackend is a page that answers LastNavigation from a script of what
// the app does after a load: nothing at first (the load itself is a push), then
// whatever `after` says once `delay` of the fake clock has passed.
type historyBackend struct {
	*fakeBackend
	watched int
	loaded  time.Time
	delay   time.Duration
	after   string // what the app does after the load, "" for nothing
	unseen  bool   // the page was loaded before the driver was watching
	failing int    // reads that fail before the page answers (a redirect replacing the document)
}

func (h *historyBackend) Load(u string) error {
	h.loaded = h.now
	return h.fakeBackend.Load(u)
}

func (h *historyBackend) WatchHistory() error { h.watched++; return nil }

func (h *historyBackend) LastNavigation() (string, error) {
	if h.failing > 0 {
		h.failing--
		return "", errors.New("eval: the document was replaced")
	}
	switch {
	case h.unseen:
		return "", nil
	case h.after != "" && !h.now.Before(h.loaded.Add(h.delay)):
		return h.after, nil
	}
	return "pushed", nil
}

func runHistory(t *testing.T, sig string, h *historyBackend) *Trace {
	t.Helper()
	l := loadRun(t, "history")
	h.fakeBackend = &fakeBackend{}
	return newRunnerOn(l, h, h.fakeBackend).Run(mustInvert(t, l, sig, Options{}))
}

// What the page says about its most recent navigation, judged by each state:
// a redirect after the load is the navigation, and the load before it no
// longer is; a negated state, `hold:` and `after:` keep their meaning; a page
// the driver never watched satisfies neither polarity; a read that fails while
// the document is replaced is no observation yet.
func TestHistoryState(t *testing.T) {
	const redirect = 300 * time.Millisecond
	for _, tc := range []struct {
		name   string
		signal string
		h      historyBackend
		wantOK bool
		want   string // in the failure's `want`
		saw    string // in the failure's `saw`
		waited time.Duration
	}{
		{name: "a redirect after the load replaces the entry", signal: "LoadReplaces", h: historyBackend{after: "replaced", delay: redirect}, wantOK: true},
		{name: "a push waits for nothing after the load", signal: "LoadPushes", h: historyBackend{}, wantOK: true},
		{name: "the load pushed, then the app replaced", signal: "LoadPushes", h: historyBackend{after: "replaced"},
			want: "{history: pushed}", saw: "the most recent navigation was replaced"},
		{name: "the navigation never happens", signal: "LoadReplaces", h: historyBackend{},
			want: "within 1s", saw: "the most recent navigation was pushed", waited: time.Second},
		{name: "a negated state holds on a plain load", signal: "LoadDoesNotReplace", h: historyBackend{}, wantOK: true},
		{name: "a negated state fails on a replaced entry", signal: "LoadDoesNotReplace", h: historyBackend{after: "replaced"},
			want: "{history: replaced}", saw: "replaced"},
		{name: "a page that was not watched can't show a replace", signal: "LoadReplaces", h: historyBackend{unseen: true},
			saw: "records no navigations"},
		{name: "nor can it show the absence of one", signal: "LoadDoesNotReplace", h: historyBackend{unseen: true},
			saw: "records no navigations"},
		// Without `hold:` a negated state asserts the entry at the first read: the
		// load itself is a push, so a late redirect doesn't fail it.
		{name: "a negated state without hold passes before a late redirect", signal: "LoadDoesNotReplace", h: historyBackend{after: "replaced", delay: redirect}, wantOK: true},
		{name: "a negated state that must hold sees the late redirect", signal: "LoadStaysUnreplaced", h: historyBackend{after: "replaced", delay: redirect},
			want: "(for 1s)", saw: "the most recent navigation was replaced"},
		{name: "a negated state that must hold passes when nothing replaces", signal: "LoadStaysUnreplaced", h: historyBackend{}, wantOK: true},
		{name: "hold: needs the state to last", signal: "LoadReplacesHeld", h: historyBackend{after: "replaced", delay: 100 * time.Millisecond}, wantOK: true, waited: 300 * time.Millisecond},
		{name: "after: doesn't accept a state that already holds", signal: "LoadReplacesAfter", h: historyBackend{after: "replaced"},
			saw: "it already held"},
		{name: "after: accepts it once the time has passed", signal: "LoadReplacesAfter", h: historyBackend{after: "replaced", delay: redirect}, wantOK: true},
		{name: "a read that fails during a redirect is tried again", signal: "LoadReplaces", h: historyBackend{after: "replaced", failing: 3}, wantOK: true},
		{name: "reads that keep failing are the failure", signal: "LoadReplaces", h: historyBackend{failing: 1 << 20},
			saw: "the document was replaced"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := tc.h
			tr := runHistory(t, tc.signal, &h)
			if tr.OK != tc.wantOK {
				t.Fatalf("OK = %v, want %v: %+v", tr.OK, tc.wantOK, tr.Failure)
			}
			if tc.wantOK {
				if h.watched != 1 {
					t.Errorf("the driver must start watching before the navigation, once: %d", h.watched)
				}
			} else {
				has(t, tr.Failure.Want, tc.want)
				has(t, tr.Failure.Saw+tr.Failure.Message, tc.saw)
			}
			if d := h.now.Sub(time.Unix(2000, 0)); d < tc.waited {
				t.Errorf("finished after %v, before the %v the signal needs", d, tc.waited)
			}
		})
	}
}

// A backend that can't read the history says so, rather than passing.
func TestHistoryStateWithoutAHistorian(t *testing.T) {
	l := loadRun(t, "history")
	f := &fakeBackend{}
	tr := newRunner(l, f).Run(mustInvert(t, l, "LoadReplaces", Options{}))
	if tr.OK {
		t.Fatal("a driver that can't read the history can't pass the state")
	}
	has(t, tr.Failure.Message+tr.Failure.Saw+tr.Failure.Want, "can't read the history state")
}

// The CLI backend registers the script once per session (after probing the page for it), at the start of every document, and reads the answer off the page.
func TestCLIBackendWatchesAndReadsHistory(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sightmap")
	log := filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$1 $2 $3\" >> " + log + "\n" + `case "$2" in eval) echo '"replaced"';; esac` + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	b := &CLIBackend{Bin: bin, CorpusDir: dir, Dir: dir}
	for i := 0; i < 2; i++ {
		if err := b.WatchHistory(); err != nil {
			t.Fatal(err)
		}
	}
	got, err := b.LastNavigation()
	if err != nil || got != "replaced" {
		t.Errorf("LastNavigation = %q, %v", got, err)
	}
	calls, _ := os.ReadFile(log)
	lines := strings.Split(strings.TrimSpace(string(calls)), "\n")
	if len(lines) != 3 || lines[0] != "browser inject --list" || !strings.HasPrefix(lines[1], "browser inject --persist") || !strings.HasPrefix(lines[2], "browser eval ") {
		t.Errorf("want a look at the session's scripts, one persisted script, then one read: %q", lines)
	}
}
