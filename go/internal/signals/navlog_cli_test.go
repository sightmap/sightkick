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

// fakeNavLog is a `sightmap` that answers `navigations list --json [--after N] [--limit N]` from
// a log of entries, and logs its calls.
type fakeNavLog struct {
	t       *testing.T
	bin     string
	dir     string
	entries string // the daemon's log: JSON objects, comma separated
}

func newFakeNavLog(t *testing.T, entries ...string) *fakeNavLog {
	t.Helper()
	dir := t.TempDir()
	f := &fakeNavLog{t: t, bin: filepath.Join(dir, "sightmap"), dir: dir}
	f.set(entries...)
	script := fmt.Sprintf(`#!/bin/sh
echo "$*" >> %q
if [ "$1" != navigations ]; then echo "sightmap: unknown command \"$1\"" >&2; exit 1; fi
after=0; limit=0
while [ $# -gt 0 ]; do
  case "$1" in --after) after=$2; shift;; --limit) limit=$2; shift;; esac
  shift
done
node -e '
const all = JSON.parse("[" + require("fs").readFileSync(process.argv[1], "utf8") + "]");
let es = all.filter(e => e.seq > +process.argv[2]);
if (+process.argv[3] > 0) es = es.slice(-process.argv[3]);
console.log(JSON.stringify({entries: es, dropped: 0, droppedInWindow: 0}));
' %q "$after" "$limit"
`, filepath.Join(dir, "calls"), filepath.Join(dir, "log"))
	if err := os.WriteFile(f.bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fakeNavLog) set(entries ...string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, "log"), []byte(strings.Join(entries, ",")), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fakeNavLog) backend() *CLIBackend {
	return &CLIBackend{Bin: f.bin, CorpusDir: f.dir, Dir: f.dir}
}

func (f *fakeNavLog) calls() []string {
	data, _ := os.ReadFile(filepath.Join(f.dir, "calls"))
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func navJSON(seq int, kind, url string, ts int64, same bool) string {
	return fmt.Sprintf(`{"seq":%d,"tab":"T1","url":%q,"kind":%q,"ts":%d,"sameDocument":%v}`, seq, url, kind, ts, same)
}

func needNode(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
}

// What the page did inside one document since a record began comes from the daemon's log: a
// router's push, a redirect's replace, Back between entries of one document. A load, a reload
// and a Back into another document are the driver's own events.
func TestCLIBackendReadsTheNavigationLog(t *testing.T) {
	needNode(t)
	f := newFakeNavLog(t,
		navJSON(1, "loaded", "http://app/", 1700000000000, false),
		navJSON(2, "replaced", "http://app/team/WEB/active", 1700000000100, true),
	)
	b := f.backend()
	if err := b.WatchHistory(); err != nil {
		t.Fatal(err)
	}
	// The record begins on the page the log ends with; what came before is not its own.
	landed, err := b.BeginNavigations()
	if err != nil || landed != "http://app/team/WEB/active" {
		t.Fatalf("BeginNavigations = %q, %v", landed, err)
	}
	if got, err := b.DrainNavigations(); err != nil || len(got) != 0 {
		t.Fatalf("nothing happened since the record began, got %+v, %v", got, err)
	}

	f.set(
		navJSON(1, "loaded", "http://app/", 1700000000000, false),
		navJSON(2, "replaced", "http://app/team/WEB/active", 1700000000100, true),
		navJSON(3, "pushed", "http://app/team/WEB/backlog", 1700000000456, true),
		navJSON(4, "traversed", "http://app/team/WEB/active", 1700000000500, true),
		navJSON(5, "loaded", "http://app/login", 1700000000600, false),              // a new document: not the page's own change
		navJSON(6, "traversed", "http://app/team/WEB/active", 1700000000700, false), // Back into another document
		navJSON(7, "replaced", "http://app/team/WEB/triage", 1700000000800, true),
	)
	got, err := b.DrainNavigations()
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		typ, url string
		ms       int64
	}{
		{NavPushed, "http://app/team/WEB/backlog", 1700000000456},
		{NavTraversed, "http://app/team/WEB/active", 1700000000500},
		{NavReplaced, "http://app/team/WEB/triage", 1700000000800},
	}
	if len(got) != len(want) {
		t.Fatalf("drained %+v, want %d same-document navigations", got, len(want))
	}
	for i, w := range want {
		if got[i].Type != w.typ || got[i].URL != w.url || got[i].At.UnixMilli() != w.ms {
			t.Errorf("navigation %d = %+v, want %+v", i, got[i], w)
		}
	}
	// A second drain asks only for what came after the last entry it saw.
	if again, _ := b.DrainNavigations(); len(again) != 0 {
		t.Errorf("drained %+v twice", again)
	}
	calls := f.calls()
	if last := calls[len(calls)-1]; !strings.Contains(last, "--after 7") {
		t.Errorf("the last read was %q, want one after seq 7", last)
	}
}

// `{history: X}` is how the page's most recent navigation changed the history; a load is a
// push of a new entry.
func TestCLIBackendLastNavigation(t *testing.T) {
	needNode(t)
	for _, tc := range []struct {
		kind, want string
	}{{"loaded", NavPushed}, {"reloaded", "reloaded"}, {"pushed", NavPushed}, {"replaced", NavReplaced}, {"traversed", NavTraversed}} {
		f := newFakeNavLog(t, navJSON(1, "pushed", "http://app/a", 1, true), navJSON(2, tc.kind, "http://app/b", 2, tc.kind != "loaded" && tc.kind != "reloaded"))
		if got, err := f.backend().LastNavigation(); err != nil || got != tc.want {
			t.Errorf("after %s: LastNavigation = %q, %v; want %q", tc.kind, got, err, tc.want)
		}
	}
	if got, err := newFakeNavLog(t).backend().LastNavigation(); err != nil || got != "" {
		t.Errorf("an empty log: LastNavigation = %q, %v", got, err)
	}
}

// A sightmap without the log says so by name, and a run records the driver's own events.
func TestCLIBackendWithoutTheNavigationLog(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sightmap")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 'sightmap: unknown command \"navigations\"' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := (&CLIBackend{Bin: bin, CorpusDir: dir, Dir: dir}).WatchHistory()
	if !errors.Is(err, ErrNoNavigationLog) {
		t.Errorf("got %v, want ErrNoNavigationLog", err)
	}
}

// The check is made once per backend, not at every state that reads the history.
func TestCLIBackendChecksForTheLogOnce(t *testing.T) {
	needNode(t)
	f := newFakeNavLog(t)
	b := f.backend()
	for i := 0; i < 3; i++ {
		if err := b.WatchHistory(); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(f.calls()); n != 1 {
		t.Errorf("%d calls for 3 WatchHistory: %v", n, f.calls())
	}
}
