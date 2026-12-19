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
// scripts the way the daemon does: `inject --persist` adds one, `inject --list`
// prints each as `ID  (N bytes, T tab(s))`.
type fakeSession struct {
	t    *testing.T
	bin  string
	dir  string
	list string // the file of persisted scripts
	log  string
}

func newFakeSession(t *testing.T, listSupported bool) *fakeSession {
	t.Helper()
	dir := t.TempDir()
	f := &fakeSession{t: t, bin: filepath.Join(dir, "sightmap"), dir: dir, list: filepath.Join(dir, "scripts"), log: filepath.Join(dir, "calls")}
	listCase := `echo "No persisted scripts." ; [ -s "$S" ] && cat "$S"`
	if !listSupported {
		listCase = `echo 'sightmap browser: unknown flag: -list' >&2; exit 1`
	}
	script := fmt.Sprintf(`#!/bin/sh
S=%q
echo "$1 $2 $3" >> %q
if [ "$2" = inject ] && [ "$3" = --list ]; then
  %s
elif [ "$2" = inject ] && [ "$3" = --persist ]; then
  n=$(( $(wc -l < "$S" 2>/dev/null || echo 0) + 1 ))
  printf 'inj-%%d  (%%d bytes, 1 tab(s))\n' "$n" "$(printf %%s "$4" | wc -c)" >> "$S"
fi
`, f.list, f.log, listCase)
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
	f := newFakeSession(t, true)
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

// A script of another size is somebody else's (or an older watcher): ours is
// still registered.
func TestHistoryWatcherIsRegisteredBesideOtherScripts(t *testing.T) {
	f := newFakeSession(t, true)
	if err := os.WriteFile(f.list, []byte("inj-1  (12 bytes, 1 tab(s))\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.backend().WatchHistory(); err != nil {
		t.Fatal(err)
	}
	if n := f.persisted(); n != 1 {
		t.Errorf("registered %d times", n)
	}
}

// A sightmap that can't list persisted scripts gets the script as before.
func TestHistoryWatcherWithoutAScriptList(t *testing.T) {
	f := newFakeSession(t, false)
	if err := f.backend().WatchHistory(); err != nil {
		t.Fatal(err)
	}
	if n := f.persisted(); n != 1 {
		t.Errorf("registered %d times", n)
	}
}
