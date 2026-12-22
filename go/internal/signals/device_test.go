package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sm "github.com/sightmap/sightmap/go/sightmap"
)

// testdata/device-snapshot.json is a real `sightmap device snapshot --json --probe` of todo's
// SwiftUI build (native/todo-ios) over its `seed` fixture, read with the iOS view of todo's
// corpus: four rows, one completed, "3 items left", the All filter pressed.
func deviceSnap(t *testing.T) *DeviceSnapshot {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "device-snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseDeviceSnapshot(data)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDeviceFindByQuery(t *testing.T) {
	s := deviceSnap(t)
	cases := []struct {
		query string
		want  int
	}{
		{`TodoItem`, 4},
		{`TodoItem[id="seed-2"]`, 1},
		{`TodoItem[completed="true"]`, 1},
		{`TodoItem[text^="Draft"]`, 1},
		{`TodoItem#2`, 1},
		{`TodoItem#9`, 0},
		// A descendant query scopes a part to a row: this is what ToggleTodo clicks.
		{`TodoItem[id="seed-1"] TodoCheckbox`, 1},
		{`TodoItem TodoDeleteButton`, 4},
		{`FilterBar FilterButton`, 3},
		{`FilterButton[pressed="true"]`, 1},
		{`TodoInput FilterButton`, 0}, // not an ancestor
		{`NoSuchComponent`, 0},
	}
	for _, c := range cases {
		ms, err := s.Find(c.query)
		if err != nil {
			t.Fatalf("%s: %v", c.query, err)
		}
		if len(ms) != c.want {
			t.Errorf("%s: %d matches, want %d", c.query, len(ms), c.want)
		}
	}
}

func TestDeviceGetReadsPropertiesInDocumentOrder(t *testing.T) {
	s := deviceSnap(t)
	rows, err := s.Get("TodoItem", []string{"id", "completed"})
	if err != nil {
		t.Fatal(err)
	}
	var ids, done []string
	for _, r := range rows {
		ids, done = append(ids, r["id"]), append(done, r["completed"])
	}
	if got := strings.Join(ids, ","); got != "seed-1,seed-2,seed-3,seed-4" {
		t.Errorf("ids %s", got)
	}
	if got := strings.Join(done, ","); got != "false,true,false,false" {
		t.Errorf("completed %s", got)
	}
	// An empty field has no `value` at all, as on the web (sightmap omits an empty value).
	rows, _ = s.Get("NewTodoField", []string{"value", "placeholder"})
	if len(rows) != 1 || rows[0]["value"] != "" || rows[0]["placeholder"] != "What needs doing?" {
		t.Errorf("field row %v", rows)
	}
	if _, present := rows[0]["value"]; present {
		t.Error("an empty value is absent from the row")
	}
}

func TestDeviceExpectConditions(t *testing.T) {
	s := deviceSnap(t)
	cond := func(specs ...string) []propCond {
		var out []propCond
		for _, sp := range specs {
			pc, err := parsePropCond(sp)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, pc)
		}
		return out
	}
	cases := []struct {
		name string
		c    DeviceConds
		ok   bool
		saw  string // a fragment of what the failure shows
	}{
		{"count holds", DeviceConds{Query: `ItemCount`, Props: cond(`count=3`)}, true, ""},
		{"count differs", DeviceConds{Query: `ItemCount`, Props: cond(`count=4`)}, false, `count="3"`},
		{"every match", DeviceConds{Query: `TodoItem`, Props: cond(`completed!=maybe`)}, true, ""},
		{"one match fails", DeviceConds{Query: `TodoItem`, Props: cond(`completed=false`)}, false, "4 match"},
		{"absent", DeviceConds{Query: `NewTodoField`, Props: cond(`value=`)}, true, ""},
		{"present", DeviceConds{Query: `ItemCount`, Props: cond(`text!=`)}, true, ""},
		{"disabled is state", DeviceConds{Query: `AddButton`, Props: cond(`disabled=true`)}, true, ""},
		{"not disabled", DeviceConds{Query: `ClearCompletedButton`, Props: cond(`disabled!=true`)}, true, ""},
		{"visible", DeviceConds{Query: `TodoTitle`, Props: cond(`visible=true`)}, true, ""},
		{"gone: absent", DeviceConds{Query: `ListStatus`, Gone: true}, true, ""},
		{"gone: present", DeviceConds{Query: `TodoItem`, Gone: true}, false, "4 match(es) still present"},
		{"no match names the view", DeviceConds{Query: `ListError`}, false, "on view TodoScreen"},
		{"ordering", DeviceConds{Query: `ItemCount`, Props: cond(`count>=3`)}, true, ""},
	}
	for _, c := range cases {
		ok, saw, err := s.Evaluate(c.c)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if ok != c.ok {
			t.Errorf("%s: ok=%v (saw %q), want %v", c.name, ok, saw, c.ok)
		}
		if !c.ok && !strings.Contains(saw, c.saw) {
			t.Errorf("%s: saw %q, want it to contain %q", c.name, saw, c.saw)
		}
	}
}

func TestDeviceLevelsAndTimes(t *testing.T) {
	bundle := "com.potemkin.todonext"
	cases := []struct {
		e    deviceLog
		want string
	}{
		{deviceLog{Level: "info", Source: "os_log", Subsystem: bundle}, "info"},
		{deviceLog{Level: "error", Source: "os_log", Subsystem: bundle}, "error"},
		{deviceLog{Level: "fault", Source: "os_log", Subsystem: "com.apple.x"}, "error"},
		// The app's own `default` record is its warning (os_log has none); an Apple one is noise.
		{deviceLog{Level: "default", Source: "os_log", Subsystem: bundle}, "warn"},
		{deviceLog{Level: "default", Source: "os_log", Subsystem: "com.apple.x"}, "log"},
		{deviceLog{Level: "stdout", Source: "stdout"}, "log"},
		{deviceLog{Level: "stderr", Source: "stderr"}, "error"},
	}
	for _, c := range cases {
		if got := deviceLevel(c.e, bundle); got != c.want {
			t.Errorf("%+v: level %q, want %q", c.e, got, c.want)
		}
	}
	for _, s := range []string{"2026-12-09T23:43:36.594Z", "2026-12-09 17:44:00.249090-0500"} {
		if _, err := parseDeviceTime(s); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	a, _ := parseDeviceTime("2026-12-09T22:44:00.249Z")
	b, _ := parseDeviceTime("2026-12-09 17:44:00.249000-0500")
	if !a.Equal(b) {
		t.Errorf("the two stamps of one instant differ: %v %v", a, b)
	}
}

func TestDeviceConsoleIsClassifiedAgainstMessages(t *testing.T) {
	b := &DeviceBackend{Corpus: &sm.Corpus{Messages: []sm.MessageDef{
		{Name: "UnknownFixtureWarning", Level: "WARN", Message: "unknown fixture"},
		{Name: "UncaughtException", Level: "EXCEPTION"},
	}}}
	warn := ConsoleEntry{Level: "warn", Text: `[todo] unknown fixture "nope"`}
	b.classify(&warn)
	if len(warn.Matches) != 1 || warn.Matches[0] != "UnknownFixtureWarning" {
		t.Errorf("warn classified %v", warn.Matches)
	}
	// A handled failure, logged at error, is not an uncaught exception.
	handled := ConsoleEntry{Level: "error", Text: "loading the list failed"}
	b.classify(&handled)
	if len(handled.Matches) != 0 {
		t.Errorf("a handled error matched %v", handled.Matches)
	}
}

// The environment lint is what decides a check can't run on a platform: the check is skipped, not
// failed, and the reason names what the environment can't cause.
func TestRunsInSkipsWhatTheEnvironmentCannotCause(t *testing.T) {
	l := loadRun(t, "ios-env")
	chk := l.CheckNamed("toggle")
	if v := l.RunsIn(chk, "test-ios"); !v.OK {
		t.Fatalf("toggle should run on ios: %v", v.Reasons)
	}
	sub := l.CheckNamed("needs-submit")
	if v := l.RunsIn(sub, "test-cli"); !v.OK {
		t.Fatalf("needs-submit should run on the web: %v", v.Reasons)
	}
	v := l.RunsIn(sub, "test-ios")
	if v.OK || !strings.Contains(strings.Join(v.Reasons, " "), "submit") {
		t.Fatalf("needs-submit must not run on ios, naming submit: %+v", v)
	}
	if p := l.EnvPlatform("test-ios"); p != PlatformIOS {
		t.Errorf("platform %q", p)
	}
	if p := l.EnvPlatform("test-cli"); p != PlatformWeb {
		t.Errorf("platform %q", p)
	}

	r := &Runner{L: l, B: &fakeBackend{}, Base: "ios://x/"}
	res := (&Checker{R: r, On: "test-ios"}).Run(sub)
	if res.Status != StatusSkip || res.Failed() {
		t.Errorf("a check the environment can't perform is skipped, not failed: %+v", res)
	}
}

func TestIOSEnvironmentRefusesAViewport(t *testing.T) {
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "version: 1\nenvironments:\n  phone:\n    platform: ios\n    viewport: {width: 390, height: 844}\n    causes: [click]\n"
	if err := os.WriteFile(filepath.Join(app, ".sightkick", "signals.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := Load(app)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, d := range l.Diagnostics() {
		found = found || d.Code == "resolve.platform-viewport"
	}
	if !found {
		t.Errorf("an iOS environment naming a viewport must be an error: %v", l.Diagnostics())
	}
}

// An iOS environment that lists an event a device can't cause in `causes:` is a
// resolve error, whatever the event: the same environment on the web is fine.
func TestIOSEnvironmentRefusesWhatADeviceCannotDo(t *testing.T) {
	for _, ev := range []string{"hover", "focus", "blur"} {
		app := t.TempDir()
		if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755); err != nil {
			t.Fatal(err)
		}
		yaml := "version: 1\nenvironments:\n  phone:\n    platform: ios\n    causes: [click, " + ev + "]\n  web:\n    causes: [click, " + ev + "]\n"
		if err := os.WriteFile(filepath.Join(app, ".sightkick", "signals.yaml"), []byte(yaml), 0o644); err != nil {
			t.Fatal(err)
		}
		l, err := Load(app)
		if err != nil {
			t.Fatal(err)
		}
		var n int
		for _, d := range l.Diagnostics() {
			if d.Code == "resolve.platform-"+ev {
				n++
				if d.Severity != "error" || !strings.Contains(d.Message, `"phone"`) || !strings.Contains(d.Message, "`"+ev+"`") {
					t.Errorf("%s: the error names the wrong environment or event: %s", ev, d.Message)
				}
			}
		}
		if n != 1 {
			t.Errorf("%s: want one platform error, for the iOS environment only: %v", ev, l.Diagnostics())
		}
	}
}

// fakeScript writes a `sightmap` that answers each subcommand from a canned table, so DeviceBackend's
// command line and its reading of the answers are tested without a simulator.
func fakeScript(t *testing.T, answers map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	var cases strings.Builder
	for k, v := range answers {
		file := filepath.Join(dir, strings.ReplaceAll(k, " ", "_")+".out")
		if err := os.WriteFile(file, []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
		cases.WriteString("  '" + k + "') cat '" + file + "';;\n")
	}
	bin := filepath.Join(dir, "sightmap")
	script := "#!/bin/sh\necho \"$@\" >> '" + filepath.Join(dir, "calls") + "'\ncase \"$2 $3\" in\n" + cases.String() + "  *) echo \"error: unscripted $1 $2\" >&2; exit 1;;\nesac\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestDeviceBackendReadsLogsAndSnapshotsThroughTheCLI(t *testing.T) {
	snap, err := os.ReadFile(filepath.Join("testdata", "device-snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	status := `{"ok":true,"result":{"running":true,"status":{"udid":"U","bundleId":"com.potemkin.todonext","console":{"streaming":true},"network":{"sources":[{"name":"har","state":"active"}]}}}}`
	bin := fakeScript(t, map[string]string{
		"status --json":      status,
		"snapshot --json":    string(snap),
		"click NewTodoField": "ok\n",
		"fill NewTodoField":  "ok\n",
		"key return":         "ok\n",
		"network list": `{"ok":true,"result":{"entries":[` +
			`{"index":3,"time":"2026-12-09T23:43:36.594Z","method":"POST","url":"http://localhost:3201/api/todos","status":201,"durationMs":9,"matches":["AddTodo"],"props":[{"name":"text","value":"x"}]},` +
			`{"index":4,"time":"2026-12-09T23:43:37Z","method":"GET","status":200,"durationMs":5}]}}`,
		"console list": `{"ok":true,"result":{"last":9,"entries":[` +
			`{"index":7,"time":"2026-12-09 17:44:00.249090-0500","level":"default","source":"os_log","subsystem":"com.potemkin.todonext","message":"unknown fixture nope"}]}}`,
	})
	b := &DeviceBackend{Bin: bin, CorpusDir: t.TempDir(), Corpus: &sm.Corpus{Messages: []sm.MessageDef{{Name: "UnknownFixtureWarning", Level: "WARN", Message: "unknown fixture"}}}}

	if err := b.Live(); err != nil {
		t.Fatalf("Live: %v", err)
	}
	es, err := b.Network()
	if err != nil {
		t.Fatal(err)
	}
	// An entry with no URL (the summary source: the build lacks get-task-allow) names no request.
	if len(es) != 1 || es[0].Matches[0] != "AddTodo" || es[0].Props[0].Value != "x" || es[0].Path() != "/api/todos" {
		t.Fatalf("network %+v", es)
	}
	cs, err := b.Console()
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 || cs[0].Level != "warn" || len(cs[0].Matches) != 1 || cs[0].Matches[0] != "UnknownFixtureWarning" {
		t.Fatalf("console %+v", cs)
	}

	res, err := b.Expect(`ItemCount`, ExpectOpts{Props: []string{"count=3"}, Timeout: time.Second})
	if err != nil || !res.OK {
		t.Fatalf("expect count=3: %+v %v", res, err)
	}
	res, _ = b.Expect(`ItemCount`, ExpectOpts{Props: []string{"count=9"}, Timeout: 150 * time.Millisecond})
	if res.OK || !strings.Contains(res.Msg, "timed out after 150ms") || !strings.Contains(res.Msg, `count="3"`) {
		t.Fatalf("a state that never holds fails with what the screen showed: %+v", res)
	}
	res, _ = b.Expect(`ItemCount`, ExpectOpts{Props: []string{"count=9"}, Timeout: time.Millisecond})
	if res.OK || !strings.Contains(res.Msg, "timed out after 1ms") {
		t.Fatalf("untimed: %+v", res)
	}

	// Enter after typing into a field goes to that field: no tap first. Into any other, it taps.
	if err := b.Fill("NewTodoField", "hello"); err != nil {
		t.Fatal(err)
	}
	if err := b.Keys("Enter", "NewTodoField"); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(filepath.Join(filepath.Dir(bin), "calls"))
	if !strings.Contains(string(calls), "key return") || strings.Contains(string(calls), "click NewTodoField") {
		t.Errorf("Enter is `key return` to the field just filled, with no tap; calls:\n%s", calls)
	}
	if err := b.Keys("Enter", "NewTodoField"); err != nil {
		t.Fatal(err)
	}
}

func TestDeviceBackendLiveSaysWhyNot(t *testing.T) {
	for name, c := range map[string]struct{ status, want string }{
		"no session": {`{"ok":true,"result":{"running":false}}`, "no running device session"},
		"app exited": {`{"ok":true,"result":{"running":true,"status":{"appExited":true,"console":{"streaming":true}}}}`, "the app has exited"},
		"no har":     {`{"ok":true,"result":{"running":true,"status":{"console":{"streaming":true},"network":{"sources":[{"name":"har","state":"unavailable"},{"name":"summary","state":"active"}]}}}}`, "get-task-allow"},
		"no console": {`{"ok":true,"result":{"running":true,"status":{"console":{"streaming":false}}}}`, "console"},
	} {
		b := &DeviceBackend{Bin: fakeScript(t, map[string]string{"status --json": c.status}), CorpusDir: t.TempDir()}
		err := b.Live()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to say %q", name, err, c.want)
		}
	}
}
