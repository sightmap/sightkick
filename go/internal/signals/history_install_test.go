package signals

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The session daemon keeps what it is given, so a second run against the same
// long-lived browser must not register the history watcher again: each copy
// would run at every document.

// fakeSession is a `sightmap` that logs its calls and remembers the persisted
// scripts the way the daemon does: `inject --persist` adds one (and, as the
// daemon does, runs it in the current page), and `eval` of the watcher's marker
// answers true once a script that defines it has been registered.
type fakeSession struct {
	t    *testing.T
	bin  string
	dir  string
	list string // the file of persisted scripts' sources
	log  string
}

func newFakeSession(t *testing.T) *fakeSession {
	t.Helper()
	dir := t.TempDir()
	f := &fakeSession{t: t, bin: filepath.Join(dir, "sightmap"), dir: dir, list: filepath.Join(dir, "scripts"), log: filepath.Join(dir, "calls")}
	script := fmt.Sprintf(`#!/bin/sh
S=%q
echo "$1 $2 $3" >> %q
if [ "$2" = eval ]; then
  if grep -q %s "$S" 2>/dev/null; then echo true; else echo false; fi
elif [ "$2" = inject ] && [ "$3" = --persist ]; then
  printf '%%s\n' "$4" >> "$S"
fi
`, f.list, f.log, historyVar)
	if err := os.WriteFile(f.bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fakeSession) backend() *CLIBackend {
	return &CLIBackend{Bin: f.bin, CorpusDir: f.dir, Dir: f.dir}
}

func (f *fakeSession) persisted() int {
	data, _ := os.ReadFile(f.log)
	return strings.Count(string(data), "inject --persist")
}

func TestHistoryWatcherIsRegisteredOncePerSession(t *testing.T) {
	f := newFakeSession(t)
	// Three runs, each a new process with a backend of its own, on one session.
	for i := 0; i < 3; i++ {
		b := f.backend()
		for j := 0; j < 2; j++ { // and a run asks more than once
			if err := b.WatchHistory(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n := f.persisted(); n != 1 {
		data, _ := os.ReadFile(f.list)
		t.Errorf("the watcher was registered %d times; the session holds:\n%s", n, data)
	}
}

// Another script, even one of the watcher's exact size, is somebody else's: the
// watcher is still registered. (The session's script list shows sizes only, so
// the check must not rest on one.)
func TestHistoryWatcherIsRegisteredBesideOtherScripts(t *testing.T) {
	f := newFakeSession(t)
	other := strings.Repeat("x", len(historyScript))
	if err := os.WriteFile(f.list, []byte(other+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.backend().WatchHistory(); err != nil {
		t.Fatal(err)
	}
	if n := f.persisted(); n != 1 {
		t.Errorf("registered %d times", n)
	}
}

// A page that can't answer the probe reads as "not there": the idempotent
// watcher is registered, as it is on a fresh session.
func TestHistoryWatcherWhenTheProbeFails(t *testing.T) {
	f := newFakeSession(t)
	if err := os.WriteFile(f.bin, []byte("#!/bin/sh\necho \"$1 $2 $3\" >> "+f.log+"\nif [ \"$2\" = eval ]; then echo boom >&2; exit 1; fi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := f.backend().WatchHistory(); err != nil {
		t.Fatal(err)
	}
	if n := f.persisted(); n != 1 {
		t.Errorf("registered %d times", n)
	}
}
