package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"sightkick/internal/signals"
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
	var files, matches stringList
	fset.Var(&files, "file", "Run only the checks declared in this .sightkick/ file, e.g. `todo.yaml` (repeatable: any of them).")
	fset.Var(&matches, "match", "Run only the checks whose name matches this `pattern`, where `*` matches any run of characters, e.g. 'style/*on lists*' (repeatable: any of them).")
	shard := fset.String("shard", "", "Run only part I of N (`I/N`, from 1) of the selected checks: every N-th one, so N runs with I = 1..N cover the selection exactly once.")
	on := fset.String("on", "", "Run every check in this environment instead of its own `env:` (an iOS environment drives `sightmap device`): the same checks on another platform. A check the environment can't perform is skipped.")
	verbose := fset.Bool("v", false, "Also print each check's drive trace.")
	var captures stringList
	fset.Var(&captures, "capture", "Judge the checks over a captured session instead of driving them (repeatable): a natural\nexperiment. Finds every instance of each check in the captures and judges it; no browser.")
	fset.Usage = func() {
		fmt.Fprintln(errOut, "usage: sightkick signals check <app-dir> [names...] [--file F] [--match PATTERN] [--shard I/N] [flags]")
		fmt.Fprintln(errOut, "       sightkick signals check <app-dir> [names...] --capture FILE [--capture FILE ...] [--json]")
		fmt.Fprintln(errOut, "\nrun the named checks (default: all; --file, --match and --env narrow them further) against the running `sightmap browser` session for")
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
	if len(captures) > 0 {
		if *on != "" || *base != "" || *bin != "" || *envName != "" || len(files) > 0 || len(matches) > 0 || *shard != "" {
			return fail(errors.New("--capture judges recorded sessions: it takes no --on, --env, --file, --match, --shard, --url or --sightmap"))
		}
		return runNaturalExperiments(out, l, captures, names, *asJSON)
	}
	sel := signals.Selector{Names: names, Files: files, Match: matches, Env: *envName}
	if *shard != "" {
		var ok bool
		if sel.Shard, sel.ShardOf, ok = parseShard(*shard); !ok {
			return fail(fmt.Errorf("--shard %q: want I/N with 1 <= I <= N, e.g. 2/4", *shard))
		}
	}
	checks, err := l.SelectChecks(sel)
	if err != nil {
		return fail(err)
	}

	if *on != "" && !l.HasEnv(*on) {
		return fail(fmt.Errorf("no environment %q to run on (declared: %s)", *on, strings.Join(l.EnvNames(), ", ")))
	}
	// A selection with nothing in it (a valid shard of a small selection) is a
	// success that needs no session, so no browser or device is started for it.
	var checker *signals.Checker
	url := *base
	if len(checks) > 0 {
		// The platform the checks run on: the environment `--on` names, else the
		// one the first check names (every check of one run drives one session).
		platform := l.EnvPlatform(checks[0].Env)
		if *on != "" {
			platform = l.EnvPlatform(*on)
		}
		sm, err := sightmapBin(*bin)
		if err != nil {
			return fail(err)
		}
		corpus, err := filepath.Abs(l.CorpusDir)
		if err != nil {
			return fail(err)
		}
		var mk func() signals.Backend
		mk, url, err = sessionFor(l, platform, sm, corpus, *base)
		if err != nil {
			return fail(err)
		}
		runner := &signals.Runner{L: l, B: mk(), Base: url, Wait: time.Duration(*waitMs) * time.Millisecond}
		checker = &signals.Checker{R: runner, On: *on, Sampler: func() signals.Backend { return mk() }}
	}

	rep := &checkReport{Base: url, Checks: []*signals.CheckResult{}}
	rep.App = appName(l)
	failed := false
	for _, c := range checks {
		var res *signals.CheckResult
		res = checker.Run(c)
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

// parseShard reads `I/N` exactly: two whole integers around a single slash,
// 1 <= I <= N. Trailing text (`1/2/3`, `1/2x`) is rejected, not ignored.
func parseShard(v string) (i, n int, ok bool) {
	a, b, found := strings.Cut(v, "/")
	if !found {
		return 0, 0, false
	}
	var err1, err2 error
	i, err1 = strconv.Atoi(a)
	n, err2 = strconv.Atoi(b)
	if err1 != nil || err2 != nil || i < 1 || i > n {
		return 0, 0, false
	}
	return i, n, true
}
