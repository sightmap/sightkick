package main

// End-to-end coverage for `sightkick signals run`: it drives todo-next in a real
// headless browser through a real `sightmap browser` session. Nothing is stubbed.
//
// Gated on SIGHTKICK_SIGNALS_E2E=1 so CI, which has no browser and no served app,
// stays green. Prerequisites:
//   - a current sightmap binary:  SIGHTMAP_BIN=/path/to/sightmap (needs `browser expect
//     --for/--not-before/--prop`, `browser get`; v0.40's is too old)
//   - potemkin's village/todo-next served:  npx vite --port 6841 --strictPort
//     (override with SIGHTKICK_E2E_URL)
//
// Run:  SIGHTKICK_SIGNALS_E2E=1 SIGHTMAP_BIN=... go test -run TestSignalsRunE2E -v .

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sightkick/generator/internal/signals"
)

func TestSignalsRunE2E(t *testing.T) {
	if os.Getenv("SIGHTKICK_SIGNALS_E2E") == "" {
		t.Skip("set SIGHTKICK_SIGNALS_E2E=1 to drive todo-next in a browser (see the file header)")
	}
	bin := os.Getenv("SIGHTMAP_BIN")
	if bin == "" {
		t.Fatal("SIGHTMAP_BIN must name a current sightmap binary")
	}
	base := os.Getenv("SIGHTKICK_E2E_URL")
	if base == "" {
		base = "http://localhost:6841"
	}
	if resp, err := http.Get(base + "/"); err != nil {
		t.Fatalf("todo-next is not served at %s: %v\n  start it: npx vite --port 6841 --strictPort (in village/todo-next)", base, err)
	} else {
		resp.Body.Close()
	}

	// The app dir is a copy, so the session file lands in a temp dir.
	app := t.TempDir()
	if err := os.CopyFS(app, os.DirFS("internal/signals/testdata/todo-next")); err != nil {
		t.Fatal(err)
	}
	corpus := filepath.Join(app, ".sightmap")
	sm := func(args ...string) ([]byte, error) {
		cmd := exec.Command(bin, append(args, "--sightmap-dir", corpus)...)
		cmd.Stdin = nil
		return cmd.CombinedOutput()
	}
	sm("browser", "stop")
	if out, err := sm("browser", "start", "--detach", "--headless", "--port", "0", "--cdp-port", "0",
		"--url", base+"/", "--profile", filepath.Join(t.TempDir(), "profile")); err != nil {
		t.Fatalf("start session: %v\n%s", err, out)
	}
	t.Cleanup(func() { sm("browser", "stop") })
	// --detach returns once the daemon serves; the tab opens a beat later.
	deadline := time.Now().Add(30 * time.Second)
	for {
		if out, err := sm("browser", "get", "page"); err == nil && strings.Contains(string(out), base) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no content tab opened within 30s")
		}
		time.Sleep(250 * time.Millisecond)
	}

	run := func(t *testing.T, reset bool, args ...string) (signals.Trace, error) {
		t.Helper()
		argv := append([]string{app}, args...)
		argv = append(argv, "--url", base, "--sightmap", bin, "--json")
		if reset {
			argv = append(argv, "--reset")
		}
		var out, errOut bytes.Buffer
		err := runSignalsRun(&out, &errOut, argv)
		var tr signals.Trace
		if jerr := json.Unmarshal(out.Bytes(), &tr); jerr != nil {
			t.Fatalf("not a trace: %v\n%s\n%s", jerr, out.String(), errOut.String())
		}
		return tr, err
	}

	pass := []struct {
		name  string
		reset bool
		args  []string
		want  map[string]any
	}{
		{"AddTodo", true, []string{"AddTodo", "--param", "text=Call the plumber"}, nil},
		{"ToggleTodo", true, []string{"ToggleTodo", "--param", "text=Buy oat milk"}, map[string]any{"id": "seed-1", "completed": "true"}},
		{"DeleteTodo", true, []string{"DeleteTodo", "--param", "text=Water the ferns"}, map[string]any{"id": "seed-2"}},
		// all is the pressed filter after a reset, so the three filters share one session.
		{"ChooseFilter active", true, []string{"ChooseFilter", "--param", "filter=active"}, nil},
		{"ChooseFilter completed", false, []string{"ChooseFilter", "--param", "filter=completed"}, nil},
		{"ChooseFilter all", false, []string{"ChooseFilter", "--param", "filter=all"}, nil},
		{"ClearCompleted", true, []string{"ClearCompleted"}, map[string]any{"left": "3"}},
		{"LoadList", true, []string{"LoadList", "--scenario", "latency:800"}, map[string]any{"left": "3"}},
		{"BlankIsIgnored", true, []string{"BlankIsIgnored", "--param", "blank=   "}, nil},
	}
	for _, c := range pass {
		t.Run(c.name, func(t *testing.T) {
			tr, err := run(t, c.reset, c.args...)
			if err != nil || !tr.OK {
				t.Fatalf("failed: %v\n%+v", err, tr.Failure)
			}
			for k, v := range c.want {
				if tr.Results[k] != v {
					t.Errorf("result %s = %v, want %v (results %v)", k, tr.Results[k], v, tr.Results)
				}
			}
		})
	}

	// AddFails is expected to fail today: the app clears the field before the add
	// resolves, then throws (NOTES.md Q5). The report says so.
	t.Run("AddFails fails as the app does", func(t *testing.T) {
		tr, err := run(t, true, "AddFails", "--param", "text=Will fail", "--scenario", "fail:/api/todos")
		if err == nil || tr.OK || tr.Failure == nil {
			t.Fatal("AddFails must fail while the app discards the text")
		}
		f := tr.Failure
		if f.Signal != "AddFails" || !strings.Contains(f.Element, "NewTodoField") {
			t.Errorf("failure names %q / %q", f.Signal, f.Element)
		}
		for _, frag := range []string{"POST /api/todos → 500", "console exception"} {
			if !strings.Contains(f.Saw, frag) {
				t.Errorf("the report doesn't show %q:\n%s", frag, f.Saw)
			}
		}
		if !strings.Contains(f.Description, "Expected to fail today") {
			t.Errorf("the report doesn't say it is expected: %q", f.Description)
		}
	})
}
