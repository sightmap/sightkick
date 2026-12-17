package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"sightkick/internal/signals"
)

// runSignalsRun derives a procedure from a signal and runs it against a live
// `sightmap browser` session for the app's corpus (see `sightkick call --via
// cli`, which needs the same session). It exits non-zero when the run fails.
func runSignalsRun(out, errOut io.Writer, args []string) error {
	fset := flag.NewFlagSet("signals run", flag.ContinueOnError)
	var params, conditions stringList
	fset.Var(&params, "param", "A parameter, k=v (repeatable). A repeated key, or a JSON array, is a list parameter. A read may be pinned the same way.")
	fset.Var(&conditions, "condition", "A condition to cause before driving, NAME[:args] (repeatable), through the environment's binding: fail:AddTodo, latency:request=ListTodos,ms=800")
	given := fset.String("given", "", "A precondition to establish (the environment's binding) and verify before driving.")
	envName := fset.String("env", "test-cli", "The environment to perform the signal in.")
	base := fset.String("url", "", "The app's origin (default: the corpus's home view URL).")
	bin := fset.String("sightmap", "", "The sightmap binary (default: $SIGHTMAP_BIN, else `sightmap` on PATH).")
	waitMs := fset.Int("wait-ms", 5000, "How long the driver waits for a target or an untimed event.")
	asJSON := fset.Bool("json", false, "Print the trace as one JSON object instead of text.")
	reset := fset.Bool("reset", false, "Clear storage and reload the app's home page before driving (implied by --given and --condition).")
	human := fset.Bool("human", false, "Act like a person: a short, varied pause between the procedure's acts, and sightmap's --human pointer, scroll and typing within each (web only).")
	seed := fset.Int64("seed", 0, "Seed for --human, so a run can be repeated (0: from the clock).")
	fset.Usage = func() {
		fmt.Fprintln(errOut, "usage: sightkick signals run <app-dir> <signal> [flags]")
		fmt.Fprintln(errOut, "\nderive the procedure that performs a signal (parameters from --param, policy first)")
		fmt.Fprintln(errOut, "and run it step by step against the running `sightmap browser` session for the")
		fmt.Fprintln(errOut, "app's corpus. Exits non-zero on failure and says which element failed and what")
		fmt.Fprintln(errOut, "the page and the network showed.\n\nFlags:")
		fset.PrintDefaults()
	}
	if len(args) >= 1 && (args[0] == "-h" || args[0] == "--help") {
		fset.Usage()
		return nil
	}
	if len(args) < 2 || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[1], "-") {
		fset.Usage()
		return errors.New("missing <app-dir> and/or <signal>")
	}
	target, name := args[0], args[1]
	if err := fset.Parse(args[2:]); err == flag.ErrHelp {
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
	opts := signals.Options{Env: *envName}
	if opts.Params, err = signals.ParseParams(params); err != nil {
		return fail(err)
	}
	var uses []*signals.CondUse
	for _, sp := range conditions {
		cu, err := l.ParseCondition(sp)
		if err != nil {
			return fail(err)
		}
		uses = append(uses, cu)
	}
	if *given != "" && !l.HasPrecondition(*given) {
		return fail(fmt.Errorf("no precondition %q%s", *given, l.HintFor(*given, l.PreconditionNames())))
	}
	// Planning is pure: refuse what can't be performed before touching a browser.
	if _, err := signals.Invert(l, name, opts); err != nil {
		return fail(err)
	}

	sm, err := sightmapBin(*bin)
	if err != nil {
		return fail(err)
	}
	corpus, err := filepath.Abs(l.CorpusDir)
	if err != nil {
		return fail(err)
	}
	mk, url, err := sessionFor(l, l.EnvPlatform(*envName), sm, corpus, *base)
	if err != nil {
		return fail(err)
	}
	b := mk()
	cb, isCLI := b.(*signals.CLIBackend)
	if *human && !isCLI {
		return fail(errors.New("--human drives `sightmap browser` only; this environment is not a web one"))
	}
	run := &signals.Runner{L: l, B: b, Base: url, Wait: time.Duration(*waitMs) * time.Millisecond}
	if *given != "" || len(uses) > 0 {
		su := run.Setup(*envName, *given, uses)
		defer run.Teardown(su)
		if len(su.Problems) > 0 {
			for _, p := range su.Problems {
				fmt.Fprintln(errOut, p.Format())
			}
			return fail(errors.New("the setup did not hold: " + su.Problems[0].Element))
		}
		opts.Captures = su.Captures
	} else if *reset {
		if err := run.Reset(); err != nil {
			return fail(err)
		}
	}
	plan, err := signals.Invert(l, name, opts)
	if err != nil {
		return fail(err)
	}
	if *human {
		// Paced from here, after any setup: a precondition or condition established through the UI
		// runs at machine speed and does not use up the pace, so the procedure's first act has no
		// pause before it and its acts get the same seeds whatever the setup did.
		s := *seed
		if s == 0 {
			s = time.Now().UnixNano()
		}
		cb.Human = signals.NewHumanPace(s)
	}
	tr := run.Run(plan)
	tr.Params = opts.Params
	if *asJSON {
		if err := writeJSON(out, tr); err != nil {
			return err
		}
	} else {
		tr.Render(out)
	}
	if !tr.OK {
		if *asJSON {
			return errPrinted
		}
		return fmt.Errorf("%s failed", name)
	}
	return nil
}
