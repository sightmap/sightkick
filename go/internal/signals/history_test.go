package signals

import (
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
}

func (h *historyBackend) Load(u string) error {
	h.loaded = h.now
	return h.fakeBackend.Load(u)
}

func (h *historyBackend) WatchHistory() error { h.watched++; return nil }

func (h *historyBackend) LastNavigation() (string, error) {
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

// A redirect after the load replaces the entry: the most recent navigation is
// the redirect, not the load before it. The state waits for it like any other.
func TestHistoryStateIsTheMostRecentNavigation(t *testing.T) {
	h := &historyBackend{after: "replaced", delay: 300 * time.Millisecond}
	if tr := runHistory(t, "LoadReplaces", h); !tr.OK {
		t.Fatalf("a redirect that replaces the entry 300ms after the load: %+v", tr.Failure)
	}
	if h.watched != 1 {
		t.Errorf("the driver must start watching before the navigation, once: %d", h.watched)
	}

	// The same page asked about a push: the load pushed, then the app replaced.
	tr := runHistory(t, "LoadPushes", &historyBackend{after: "replaced"})
	if tr.OK {
		t.Fatal("the entry was replaced, not pushed")
	}
	has(t, tr.Failure.Want, "{history: pushed}")
	has(t, tr.Failure.Saw, "the most recent navigation was replaced")

	// A load nobody redirects is a push.
	if tr := runHistory(t, "LoadPushes", &historyBackend{}); !tr.OK {
		t.Fatalf("a plain load pushes: %+v", tr.Failure)
	}
}

func TestHistoryStateFailsWhenTheNavigationNeverHappens(t *testing.T) {
	start := time.Unix(2000, 0)
	h := &historyBackend{}
	tr := runHistory(t, "LoadReplaces", h)
	if tr.OK {
		t.Fatal("nothing replaced the entry")
	}
	has(t, tr.Failure.Want, "within 1s")
	if d := h.now.Sub(start); d < time.Second {
		t.Errorf("gave up after %v, before the 1s the signal allows", d)
	}
}

func TestHistoryStateNegates(t *testing.T) {
	if tr := runHistory(t, "LoadDoesNotReplace", &historyBackend{}); !tr.OK {
		t.Fatalf("%+v", tr.Failure)
	}
	if tr := runHistory(t, "LoadDoesNotReplace", &historyBackend{after: "replaced"}); tr.OK {
		t.Fatal("the entry was replaced")
	}
}

// A page that was loaded before the driver watched has nothing to say; that is
// reported as such, not as a push or a replace.
func TestHistoryStateOfAPageThatWasNotWatched(t *testing.T) {
	tr := runHistory(t, "LoadReplaces", &historyBackend{unseen: true})
	if tr.OK {
		t.Fatal("an unwatched page can't show a replace")
	}
	has(t, tr.Failure.Saw, "records no navigations")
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
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "browser eval ") || !strings.HasPrefix(lines[1], "browser inject --persist") || !strings.HasPrefix(lines[2], "browser eval ") {
		t.Errorf("want a probe for the watcher, one persisted script, then one read: %q", lines)
	}
}

// ...and a negated check does not pass on it either: with no navigation seen,
// "the last one wasn't a replace" is unknown, not true.
func TestNegatedHistoryStateOfAPageThatWasNotWatched(t *testing.T) {
	tr := runHistory(t, "LoadDoesNotReplace", &historyBackend{unseen: true})
	if tr.OK {
		t.Fatal("a negated history check passed on a page the driver never watched")
	}
	has(t, tr.Failure.Saw, "records no navigations")
}
