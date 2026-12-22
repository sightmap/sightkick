package signals

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The session daemon keeps what it is given, so a second run against the same
// long-lived browser must not register the history watcher again: each copy
// would run at every document.

// fakeSession is a `sightmap` that logs its calls and keeps the daemon's two
// kinds of state apart: the persisted scripts (`inject --persist` adds one,
// `inject --list` shows them one to a line, and `inject --remove` drops them
// all) and the current page, which keeps each variable a script has defined in
// it (the daemon runs a script it persists in the current page, and the page
// keeps its variables after the script is removed). `eval` of `window.NAME !==
// undefined` answers for the variable NAME.
type fakeSession struct {
	t    *testing.T
	bin  string
	dir  string
	list string // the file of persisted scripts' sources
	page string // the page's variables: one file per variable defined
	log  string
}

func newFakeSession(t *testing.T) *fakeSession {
	t.Helper()
	dir := t.TempDir()
	f := &fakeSession{t: t, bin: filepath.Join(dir, "sightmap"), dir: dir, list: filepath.Join(dir, "scripts"), page: filepath.Join(dir, "page"), log: filepath.Join(dir, "calls")}
	if err := os.MkdirAll(f.page, 0o755); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf(`#!/bin/sh
S=%q
P=%q
echo "$1 $2 $3" >> %q
if [ "$2" = eval ]; then
  v=${5#window.}; v=${v%%%% *}
  if [ -e "$P/$v" ]; then echo true; else echo false; fi
elif [ "$2" = inject ] && [ "$3" = --list ]; then
  if [ -s "$S" ]; then
    n=0
    while read -r line; do n=$((n+1)); echo "script-$n  (${#line} bytes, 1 tab(s))"; done < "$S"
  else
    echo "No persisted scripts."
  fi
elif [ "$2" = inject ] && [ "$3" = --remove ]; then
  : > "$S"
elif [ "$2" = inject ] && [ "$3" = --persist ]; then
  printf '%%s\n' "$4" >> "$S"
  for v in %s %s; do
    if printf '%%s' "$4" | grep -qF "window.$v ="; then : > "$P/$v"; fi
  done
fi
`, f.list, f.page, f.log, historyVar, navLogVar)
	if err := os.WriteFile(f.bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

// olderWatcher is the session a previous version left behind: it persisted a
// watcher that defines only the latest-navigation variable.
func (f *fakeSession) olderWatcher() {
	f.t.Helper()
	old := "(() => { window." + historyVar + " = 'pushed'; })()"
	if err := os.WriteFile(f.list, []byte(old+"\n"), 0o644); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.page, historyVar), nil, 0o644); err != nil {
		f.t.Fatal(err)
	}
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

// `sightkick browser` clears the session's persisted scripts, but a page that
// already ran the watcher keeps its variable: the marker alone is not a
// registration, so the watcher is registered again.
func TestHistoryWatcherIsRegisteredWhenOnlyTheMarkerRemains(t *testing.T) {
	f := newFakeSession(t)
	if err := f.backend().WatchHistory(); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(f.bin, "browser", "inject", "--remove").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := f.backend().WatchHistory(); err != nil {
		t.Fatal(err)
	}
	if n := f.persisted(); n != 2 {
		t.Errorf("registered %d times, want the second run to register again", n)
	}
}

// A document the watcher joins late (it runs in the current one too) may have
// had its entry replaced already: it starts with nothing seen, not with the
// push of a normal load. Run for real, in node, with a page standing in.
func TestHistoryWatcherSeedsOnlyAtDocumentStart(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	for _, tc := range []struct{ readyState, want string }{
		{"loading", "pushed"},
		{"complete", ""},
	} {
		src := fmt.Sprintf(`const window = {};
const document = {readyState: %q};
const performance = {getEntriesByType: () => [{type: 'navigate'}]};
%s
process.stdout.write(JSON.stringify(window.%s));`, tc.readyState, "const navigation = undefined;\n"+historyScript, historyVar)
		out, err := exec.Command(node, "-e", src).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", tc.readyState, err, out)
		}
		if got := string(out); got != fmt.Sprintf("%q", tc.want) {
			t.Errorf("readyState %s: the watcher starts with %s, want %q", tc.readyState, got, tc.want)
		}
	}
}

// A session whose daemon persisted the previous watcher (it defines only the
// latest-navigation variable) answers the old marker, but has no navigation
// log: the current script is registered beside it.
func TestHistoryWatcherIsRegisteredBesideAnOlderWatcher(t *testing.T) {
	f := newFakeSession(t)
	f.olderWatcher()
	b := f.backend()
	if err := b.WatchHistory(); err != nil {
		t.Fatal(err)
	}
	if n := f.persisted(); n != 1 {
		t.Fatalf("registered %d times, want the current script beside the older one", n)
	}
	// ...and once is enough: the next run finds the log's own marker.
	if err := f.backend().WatchHistory(); err != nil {
		t.Fatal(err)
	}
	if n := f.persisted(); n != 1 {
		t.Errorf("registered %d times in all", n)
	}
}

// A sightmap with no `browser inject` can't register the watcher, and says so
// by name rather than by failing the run's every command.
func TestHistoryWatcherWithoutInject(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sightmap")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 'unknown subcommand \"inject\"' >&2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := (&CLIBackend{Bin: bin, CorpusDir: dir, Dir: dir}).WatchHistory()
	if !errors.Is(err, ErrNoPersist) {
		t.Errorf("got %v, want ErrNoPersist", err)
	}
}
