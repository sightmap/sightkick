package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"sightkick/internal/gen"
	"sightkick/runtimebundle"
	"sightkick/webmcpinspector"
)

// stringList is a repeatable string flag (e.g. --chrome-flag=A --chrome-flag=B).
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// runBrowser is the one-command debug/drive setup: it compiles the corpus to IR,
// emits the embedded runtime bundle, starts a sightmap browser session with the
// right flags, and persist-injects runtime+IR so the tools register on the page
// (and survive navigations). It shells out to the sightmap CLI, which owns the
// browser session; sightkick only supplies the artifacts + orchestration.
func runBrowser(args []string) error {
	fset := flag.NewFlagSet("browser", flag.ContinueOnError)
	fset.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: sightkick browser <corpus-dir> [flags]")
		fset.PrintDefaults()
	}
	urlFlag := fset.String("url", "", "URL to open (default: the corpus home view's URL)")
	profile := fset.String("profile", "", "Chrome user data dir (passed through to sightmap)")
	cdpPort := fset.Int("cdp-port", 0, "Chrome remote debugging port (passed through to sightmap)")
	headless := fset.Bool("headless", false, "Run headless (passed through to sightmap)")
	webmcp := fset.Bool("webmcp", false, "Expose the native document.modelContext (adds --enable-features=WebMCP) and auto-load the bundled WebMCP inspector extension (an in-browser client for the injected tools) alongside sightmap's overlay. See --no-inspector.")
	noInspector := fset.Bool("no-inspector", false, "With --webmcp, skip loading the bundled WebMCP inspector extension (just enable the native surface for e.g. 'sightmap browser mcp').")
	extensions := fset.String("extensions", "", "Comma-separated EXTRA unpacked-extension DIRECTORIES (the folder containing manifest.json, not the file) to load. Relative paths resolve against your CWD. These are merged with the inspector + overlay that --webmcp loads; without --webmcp, note that passing this replaces sightmap's auto-loaded overlay.")
	noStart := fset.Bool("no-start", false, "Skip 'sightmap browser start'; inject into an already-running session")
	var chromeFlags stringList
	fset.Var(&chromeFlags, "chrome-flag", "Extra Chrome flag, e.g. --chrome-flag=--no-sandbox (repeatable; passed through to sightmap)")
	// The corpus dir is the first arg; flags follow it (Go's flag package stops
	// at the first positional, so we split them explicitly rather than require
	// flags-before-dir).
	if len(args) >= 1 && (args[0] == "-h" || args[0] == "--help") {
		fset.Usage()
		return nil
	}
	if len(args) < 1 {
		fset.Usage()
		return fmt.Errorf("missing <corpus-dir>")
	}
	target := args[0]
	if strings.HasPrefix(target, "-") {
		fset.Usage()
		return fmt.Errorf("first argument must be the corpus dir, got flag %q", target)
	}
	if err := fset.Parse(args[1:]); err == flag.ErrHelp {
		return nil
	} else if err != nil {
		return err
	}

	// The sightmap CLI owns the browser session; it's a hard prerequisite.
	sm, err := exec.LookPath("sightmap")
	if err != nil {
		return fmt.Errorf("the 'sightmap' CLI is required but not on PATH — install it: npm i -g @sightmap/sightmap")
	}
	// 'browser inject' is required (added to sightmap after 0.28). A stale sightmap
	// earlier on PATH silently shadows a newer one and exits 0 on unknown
	// subcommands, so probe explicitly and fail loudly rather than "succeed" with
	// nothing injected.
	if !sightmapHasInject(sm) {
		return fmt.Errorf(
			"the sightmap CLI at %s (%s) has no 'browser inject' command — it's too old.\n"+
				"       a stale install may be shadowing a newer one; check 'which -a sightmap' and update/reorder PATH",
			sm, sightmapVersion(sm))
	}

	// Run every sightmap subcommand from the app dir (the parent of the
	// .sightkick tool layer) so its .sightmap/.session lands next to the corpus —
	// the session is then discoverable by any `sightmap browser` command run from
	// that dir, and start won't go sessionless for lack of a .sightmap/.
	app, err := gen.ResolveApp(target)
	if err != nil {
		return err
	}
	appDir := app.Dir

	// 1) Compile the corpus + manifest to IR.
	ir, diags, err := gen.Build(target)
	if err != nil {
		return err
	}
	if len(diags) > 0 {
		fmt.Fprintln(os.Stderr, gen.Format(diags))
	}
	if gen.HasErrors(diags) {
		return fmt.Errorf("build failed: %d error(s)", gen.CountErrors(diags))
	}
	irJSON, err := json.Marshal(ir)
	if err != nil {
		return err
	}

	// 2) Compose the combined runtime+IR script. Set window.__sightkick_ir BEFORE
	//    the bundle so the entry point loads it as part of boot (boot reads
	//    window.__sightkick_ir if the host set one before the bundle ran). We must
	//    NOT append window.__sightkick.load(ir) after the bundle: boot is now
	//    readiness-gated (sites-67f3), so on a persisted document_start re-injection
	//    window.__sightkick doesn't exist yet when the trailing line would run — the
	//    IR would silently never load. Written to a stable temp path so a re-inject
	//    overwrites it and it works whether sightmap persists the content or the path.
	var b strings.Builder
	b.WriteString("window.__sightkick_ir=")
	b.Write(irJSON)
	b.WriteString(";\n")
	b.Write(runtimebundle.JS)
	b.WriteString("\n")
	scriptPath := filepath.Join(os.TempDir(), "sightkick-inject.js")
	if err := os.WriteFile(scriptPath, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("write inject script: %w", err)
	}

	// 3) Start the session (unless injecting into an existing one).
	if !*noStart {
		startURL := *urlFlag
		if startURL == "" {
			u, uerr := gen.StartURL(target)
			if uerr != nil || u == "" {
				return fmt.Errorf("no --url given and the corpus declares no home-view URL; pass --url")
			}
			startURL = u
		}
		startArgs := []string{"browser", "start", "--detach", "--url", startURL}
		if *profile != "" {
			// Abs-resolve path flags against the user's CWD: we run sightmap from
			// appDir, so a relative path would otherwise resolve against the corpus
			// dir, not where the user typed it.
			p, aerr := filepath.Abs(*profile)
			if aerr != nil {
				return fmt.Errorf("resolve --profile: %w", aerr)
			}
			startArgs = append(startArgs, "--profile", p)
		}
		if *cdpPort != 0 {
			startArgs = append(startArgs, "--cdp-port", strconv.Itoa(*cdpPort))
		}
		if *headless {
			startArgs = append(startArgs, "--headless")
		}
		// Assemble the extensions to load. Any user --extensions come first; when
		// --webmcp loads the inspector we also re-add sightmap's overlay, because
		// passing --extensions at all suppresses the overlay sightmap would
		// otherwise auto-load.
		var exts []string
		if *extensions != "" {
			userExts, aerr := absCSVList(*extensions)
			if aerr != nil {
				return fmt.Errorf("resolve --extensions: %w", aerr)
			}
			exts = append(exts, userExts...)
		}
		if *webmcp && !*noInspector {
			if overlay := sightmapOverlayDir(); overlay != "" {
				exts = appendUnique(exts, overlay)
			} else {
				fmt.Fprintln(os.Stderr, "  note: sightmap overlay (~/.sightmap/extension) not found; loading the inspector without it")
			}
			inspector, ierr := webmcpinspector.EnsureExtracted()
			if ierr != nil {
				return fmt.Errorf("prepare WebMCP inspector extension: %w", ierr)
			}
			exts = appendUnique(exts, inspector)
			fmt.Fprintf(os.Stderr, "→ loading WebMCP inspector extension (v%s) — open it from Chrome's side panel\n", webmcpinspector.Version())
		}
		if len(exts) > 0 {
			startArgs = append(startArgs, "--extensions", strings.Join(exts, ","))
		}
		if *webmcp {
			// Native WebMCP: Chrome 159 turns it on with the WebMCP feature and
			// ignores the WebMCPTesting name upstream documents. Current sightmap
			// passes it by default; passing it here covers older ones.
			startArgs = append(startArgs,
				"--chrome-flag=--enable-features=WebMCP")
		}
		for _, f := range chromeFlags {
			startArgs = append(startArgs, "--chrome-flag="+f)
		}
		fmt.Fprintf(os.Stderr, "→ starting sightmap browser at %s …\n", startURL)
		if err := runSightmap(sm, appDir, startArgs); err != nil {
			return fmt.Errorf("sightmap browser start: %w", err)
		}
		waitForTab(sm, appDir, startURL) // best-effort: the content tab opens a beat after --detach returns
	}

	// 4) Persist-inject runtime+IR so the tools register now and re-register on
	//    every new document (surviving full navigations). REPLACE, don't stack:
	//    clear any injection this session already persisted first, so a rebuilt
	//    runtime isn't clobbered by an older generation on the next reload (the
	//    daemon re-fires all persisted scripts in order, so an older runtime
	//    re-registering AFTER a newer one silently wins — a convincing false
	//    negative when iterating on the runtime).
	clearPersistedInjections(sm, appDir)
	fmt.Fprintf(os.Stderr, "→ injecting runtime + IR (%d tool(s), persisted) …\n", len(ir.Tools))
	if err := runSightmap(sm, appDir, []string{"browser", "inject", "--file", scriptPath, "--persist"}); err != nil {
		return fmt.Errorf("sightmap browser inject: %w", err)
	}

	// The session lives in appDir/.sightmap, so drive commands must run there.
	cd := ""
	if appDir != "." && appDir != "" {
		cd = "cd " + appDir + " && "
	}
	fmt.Fprintf(os.Stderr, "\n✓ sightkick tools are live on the page. Drive them:\n")
	fmt.Fprintf(os.Stderr, "    sightkick call %s <tool> --param k=v ...\n", target)
	fmt.Fprintf(os.Stderr, "  ('call' runs natively against this session — it shells out to 'sightmap\n")
	fmt.Fprintf(os.Stderr, "   browser <verb>' for each step rather than driving the runtime just\n")
	fmt.Fprintf(os.Stderr, "   injected above, so it isn't subject to that runtime's portal-click gap)\n")
	fmt.Fprintf(os.Stderr, "  list registered tools:\n")
	fmt.Fprintf(os.Stderr, "    %ssightmap browser mcp list\n", cd)
	fmt.Fprintf(os.Stderr, "  stop the session:  %ssightmap browser stop\n", cd)
	return nil
}

// sightmapHasInject reports whether the sightmap CLI supports 'browser inject'.
// Probing 'inject --list' with no session yields "no running session" when the
// subcommand exists, or "unknown subcommand" when it doesn't (older sightmap
// exits 0 either way, so the exit code can't be trusted).
func sightmapHasInject(sm string) bool {
	out, _ := exec.Command(sm, "browser", "inject", "--list").CombinedOutput()
	return !strings.Contains(string(out), "unknown subcommand")
}

// sightmapVersion returns the sightmap CLI's reported version (best-effort).
func sightmapVersion(sm string) string {
	out, _ := exec.Command(sm, "version").CombinedOutput()
	v := strings.TrimSpace(string(out))
	if v == "" {
		return "unknown version"
	}
	return v
}

// absCSVList abs-resolves each comma-separated path against the current working
// directory, returning the non-empty entries. Used for --extensions so a
// relative path the user typed still points where they meant, even though
// sightmap runs from the corpus dir. Each entry must be an unpacked-extension
// DIRECTORY (the folder containing manifest.json), not the manifest file itself.
func absCSVList(csv string) ([]string, error) {
	var out []string
	for _, p := range strings.Split(csv, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		a, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// appendUnique appends dir to list unless it's already present (paths are
// absolute here, so a plain equality check dedupes correctly).
func appendUnique(list []string, dir string) []string {
	for _, d := range list {
		if d == dir {
			return list
		}
	}
	return append(list, dir)
}

// sightmapOverlayDir returns sightmap's auto-extracted overlay extension
// directory (~/.sightmap/extension) if it exists, else "". sightmap only
// auto-loads the overlay when --extensions is omitted, so we re-add it
// explicitly whenever we pass --extensions ourselves.
func sightmapOverlayDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(home, ".sightmap", "extension")
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return ""
}

// runSightmap runs a sightmap subcommand from dir (so .sightmap/.session
// resolves against the corpus), routing its human output to stderr so
// sightkick's own stdout stays clean.
func runSightmap(sm, dir string, args []string) error {
	cmd := exec.Command(sm, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// clearPersistedInjections removes every script the session has persisted, so a
// (re-)inject REPLACES the runtime+IR instead of stacking on top of it. Stacking
// is a silent footgun: the daemon re-fires all persisted scripts in document
// order on every reload, so an older runtime generation re-registers AFTER a
// freshly-rebuilt one and clobbers it. `sightkick browser` owns the session's
// injection, so clearing prior persisted scripts before adding the current one
// is the right contract. Best-effort: if there's no session (or inject is
// unsupported), --list errors and we simply do nothing.
func clearPersistedInjections(sm, dir string) {
	list := exec.Command(sm, "browser", "inject", "--list")
	list.Dir = dir
	out, err := list.Output()
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		// list format: "<id>  (N bytes, M tab(s))"; skip "No persisted scripts."
		// and any other non-entry lines.
		if line == "" || !strings.Contains(line, "byte") {
			continue
		}
		id := strings.Fields(line)[0]
		if id == "" {
			continue
		}
		rm := exec.Command(sm, "browser", "inject", "--remove", id)
		rm.Dir = dir
		_ = rm.Run() // best-effort; ignore a lost race with another remover
	}
}

// waitForTab polls `sightmap browser status` until it lists the started URL's
// host (the content tab opens a beat after --detach returns). Best-effort: it
// returns after a short timeout regardless, since inject reports its own error
// if no session is up.
func waitForTab(sm, dir, startURL string) {
	host := ""
	if u, err := url.Parse(startURL); err == nil {
		host = u.Host
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		status := exec.Command(sm, "browser", "status")
		status.Dir = dir
		out, _ := status.CombinedOutput()
		s := string(out)
		if strings.Contains(s, "running") && (host == "" || strings.Contains(s, host)) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
