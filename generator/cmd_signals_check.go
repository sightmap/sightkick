package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"sightkick/generator/internal/signals"
)

// checkReport is the one JSON object `signals check --json` prints.
type checkReport struct {
	App     string                 `json:"app"`
	Base    string                 `json:"base"`
	Passed  int                    `json:"passed"`
	Failed  int                    `json:"failed"`
	Errored int                    `json:"errored"`
	XFailed int                    `json:"xfailed"`
	Skipped int                    `json:"skipped,omitempty"`
	Checks  []*signals.CheckResult `json:"checks"`
}

// runSignalsCheck runs the checks of an app against a live `sightmap browser`
// session: each check resets the app to its seed, drives its `drive:`, and
// judges the trace the drive left (its `expect:` by recognition, its
// `without:` signals over the whole drive). It prints one line per check and
// exits non-zero if any fails or can't be judged.
func runSignalsCheck(out, errOut io.Writer, args []string) error {
	fset := flag.NewFlagSet("signals check", flag.ContinueOnError)
	base := fset.String("url", "", "The app's origin (default: the corpus's home view URL).")
	bin := fset.String("sightmap", "", "The sightmap binary (default: $SIGHTMAP_BIN, else `sightmap` on PATH).")
	waitMs := fset.Int("wait-ms", 5000, "How long the driver waits for a target or an untimed event.")
	asJSON := fset.Bool("json", false, "Print the results as one JSON object instead of lines.")
	keepGoing := fset.Bool("keep-going", false, "Run the remaining checks after one fails or errors (default: stop at the first).")
	envName := fset.String("env", "", "Run only the checks of this environment (default: all).")
	on := fset.String("on", "", "Run every check in this environment instead of its own `env:` (an iOS environment drives `sightmap device`): the same checks on another platform. A check the environment can't perform, and every style check, is skipped.")
	verbose := fset.Bool("v", false, "Also print each check's drive trace.")
	fset.Usage = func() {
		fmt.Fprintln(errOut, "usage: sightkick signals check <app-dir> [names...] [flags]")
		fmt.Fprintln(errOut, "\nrun the named checks (default: all) against the running `sightmap browser` session for")
		fmt.Fprintln(errOut, "the app's corpus. Each check clears storage and reloads the app first, drives its `drive:`,")
		fmt.Fprintln(errOut, "then judges the trace: `expect:` is recognized in what the drive did and showed, and no")
		fmt.Fprintln(errOut, "`without:` signal may match. One line per check; exits non-zero on a failure, or when a")
		fmt.Fprintln(errOut, "check can't be judged. A check marked `xfail:` is expected to fail and fails the run only")
		fmt.Fprintln(errOut, "if it passes.\n\nFlags:")
		fset.PrintDefaults()
	}
	if len(args) >= 1 && (args[0] == "-h" || args[0] == "--help") {
		fset.Usage()
		return nil
	}
	if len(args) < 1 || strings.HasPrefix(args[0], "-") {
		fset.Usage()
		return errors.New("missing <app-dir>")
	}
	target := args[0]
	// Names and flags may be mixed: names are the arguments that aren't flags.
	var names, flags []string
	for rest := args[1:]; len(rest) > 0; rest = rest[1:] {
		a := rest[0]
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			if !strings.Contains(a, "=") && !isBoolFlag(fset, a) && len(rest) > 1 {
				rest = rest[1:]
				flags = append(flags, rest[0])
			}
			continue
		}
		names = append(names, a)
	}
	if err := fset.Parse(flags); err == flag.ErrHelp {
		return nil
	} else if err != nil {
		return err
	}
	fail := func(err error) error {
		if *asJSON {
			writeJSON(out, jsonFailure{Error: err.Error()})
			return errPrinted
		}
		return err
	}

	l, err := signals.Load(target)
	if err != nil {
		return fail(err)
	}
	if signals.HasErrors(l.Diagnostics()) {
		var msgs []string
		for _, d := range l.Diagnostics() {
			if d.Severity == "error" {
				msgs = append(msgs, d.Format())
			}
		}
		return fail(fmt.Errorf("the signals have errors (run `sightkick signals lint`):\n  %s", strings.Join(msgs, "\n  ")))
	}
	// A check is a behaviour check (`checks:`) or a style check compiled from
	// the style layer (`style/QUERY@viewport`); both run and report alike.
	type item struct {
		chk   *signals.Check
		style *signals.StyleCheck
	}
	var checks []item
	if len(names) == 0 {
		for _, c := range l.Doc.Checks {
			if *envName == "" || c.Env == *envName {
				checks = append(checks, item{chk: c})
			}
		}
		for _, sc := range l.StyleChecks() {
			if *envName == "" || sc.Env == *envName {
				checks = append(checks, item{style: sc})
			}
		}
		if len(checks) == 0 {
			return fail(errors.New("the app declares no checks"))
		}
	}
	for _, n := range names {
		if c := l.CheckNamed(n); c != nil {
			checks = append(checks, item{chk: c})
			continue
		}
		if sc := l.StyleNamed(n); sc != nil {
			checks = append(checks, item{style: sc})
			continue
		}
		var have []string
		for _, c := range l.Doc.Checks {
			have = append(have, c.Name)
		}
		for _, sc := range l.StyleChecks() {
			have = append(have, sc.Name)
		}
		return fail(fmt.Errorf("no check %q (have: %s)", n, strings.Join(have, ", ")))
	}

	if *on != "" && !l.HasEnv(*on) {
		return fail(fmt.Errorf("no environment %q to run on (declared: %s)", *on, strings.Join(l.EnvNames(), ", ")))
	}
	// The platform the checks run on: the environment `--on` names, else the one the first check
	// names (every check of one run drives one session).
	platform := signals.PlatformWeb
	switch {
	case *on != "":
		platform = l.EnvPlatform(*on)
	case len(checks) > 0 && checks[0].chk != nil:
		platform = l.EnvPlatform(checks[0].chk.Env)
	}
	sm, err := sightmapBin(*bin)
	if err != nil {
		return fail(err)
	}
	corpus, err := filepath.Abs(l.CorpusDir)
	if err != nil {
		return fail(err)
	}
	mk, url, err := sessionFor(l, platform, sm, corpus, *base)
	if err != nil {
		return fail(err)
	}
	runner := &signals.Runner{L: l, B: mk(), Base: url, Wait: time.Duration(*waitMs) * time.Millisecond}
	checker := &signals.Checker{R: runner, On: *on, Sampler: func() signals.Backend { return mk() }}

	rep := &checkReport{Base: url, Checks: []*signals.CheckResult{}}
	rep.App = appName(l)
	failed := false
	for _, c := range checks {
		var res *signals.CheckResult
		if c.style != nil {
			if *on != "" {
				res = checker.SkipStyle(c.style, *on)
			} else {
				res = checker.RunStyle(c.style)
			}
		} else {
			res = checker.Run(c.chk)
		}
		rep.Checks = append(rep.Checks, res)
		switch res.Status {
		case signals.StatusPass:
			rep.Passed++
		case signals.StatusXFail:
			rep.XFailed++
		case signals.StatusSkip:
			rep.Skipped++
		case signals.StatusError:
			rep.Errored++
		default:
			rep.Failed++
		}
		if !*asJSON {
			fmt.Fprintln(out, res.Line())
			if *verbose && res.Drive != nil {
				res.Drive.Render(out)
			}
		}
		if res.Failed() {
			failed = true
			if !*keepGoing {
				break
			}
		}
	}
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(out, "\n%d passed, %d failed, %d can't be judged, %d expected failures", rep.Passed, rep.Failed, rep.Errored, rep.XFailed)
		if rep.Skipped > 0 {
			fmt.Fprintf(out, ", %d skipped (the environment can't perform them)", rep.Skipped)
		}
		if skipped := len(checks) - len(rep.Checks); skipped > 0 {
			fmt.Fprintf(out, ", %d not run (--keep-going runs them)", skipped)
		}
		fmt.Fprintln(out)
	}
	if failed {
		if *asJSON {
			return errPrinted
		}
		return errPrinted
	}
	return nil
}

// isBoolFlag says whether a flag takes no value, so `--json` doesn't swallow
// the check name after it.
func isBoolFlag(fset *flag.FlagSet, arg string) bool {
	f := fset.Lookup(strings.TrimLeft(arg, "-"))
	if f == nil {
		return false
	}
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}
