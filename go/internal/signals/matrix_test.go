package signals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMatrix checks the per-environment verdicts and their reasons.
func TestMatrix(t *testing.T) {
	app := t.TempDir()
	if err := os.CopyFS(filepath.Join(app, ".sightmap"), os.DirFS(filepath.Join(todoApp, ".sightmap"))); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(app, ".sightkick"), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/matrix.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, ".sightkick", "signals.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Lint(app)
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(rep.Diagnostics) {
		t.Fatalf("matrix fixture has errors:\n%s", formatAll(rep))
	}
	cell := func(sig, env string) *Cell {
		for _, s := range rep.Signals {
			if s.Name == sig {
				return s.Env[env]
			}
		}
		t.Fatalf("no signal %s", sig)
		return nil
	}
	has := func(vs []string, frag string) bool {
		for _, v := range vs {
			if strings.Contains(v, frag) {
				return true
			}
		}
		return false
	}
	type want struct {
		sig, env     string
		recognize    bool
		invert       bool
		recognizeWhy string // a fragment of a reason, when not recognizable
		invertWhy    string // a fragment of a reason (no) or note (yes)
	}
	for _, w := range []want{
		// Analytics causes nothing.
		{"Press", "analytics", true, false, "", "causes nothing"},
		// Storage is not in a capture, but a driver sees it.
		{"Draft", "analytics", false, false, "storage state not observable in analytics", "causes nothing"},
		{"Draft", "test-cli", true, true, "", ""},
		{"Replaced", "analytics", false, false, "history state not observable in analytics", ""},
		// A fault is a check's `condition:`, caused by the environment's binding; a
		// signal that observes one is as invertible as any other.
		{"ServerError", "test-cli", true, true, "", ""},
		{"ServerError", "bare-driver", false, true, "response not observable in bare-driver", "no response check"},
		{"Rejected", "test-cli", true, true, "", ""},
		{"Either", "test-cli", true, true, "", ""},
		// webmcp can't see responses: the signal can't be recognized there, and
		// inverting it loses the response check, which is said, not dropped.
		{"Created", "webmcp", false, true, "response not observable in webmcp", "no response check"},
		{"Created", "analytics", true, false, "", "causes nothing"},
		// Reasons come through a signal reference.
		{"ViaPress", "analytics", false, false, "storage state not observable in analytics (via Draft)", "causes nothing"},
		{"ViaPress", "webmcp", false, true, "", ""},
	} {
		c := cell(w.sig, w.env)
		if c.Recognize.OK != w.recognize || c.Invert.OK != w.invert {
			t.Errorf("%s in %s: recognize=%v invert=%v, want %v/%v\n  recognize: %+v\n  invert: %+v", w.sig, w.env, c.Recognize.OK, c.Invert.OK, w.recognize, w.invert, c.Recognize, c.Invert)
			continue
		}
		if w.recognizeWhy != "" && !has(c.Recognize.Reasons, w.recognizeWhy) {
			t.Errorf("%s in %s: recognize reasons %q lack %q", w.sig, w.env, c.Recognize.Reasons, w.recognizeWhy)
		}
		if w.invertWhy != "" && !has(append(append([]string(nil), c.Invert.Reasons...), c.Invert.Notes...), w.invertWhy) {
			t.Errorf("%s in %s: invert reasons/notes %q %q lack %q", w.sig, w.env, c.Invert.Reasons, c.Invert.Notes, w.invertWhy)
		}
	}
}
