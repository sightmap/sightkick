package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"sightkick/generator/internal/signals"
)

// runSignalsRun derives a procedure from a signal and runs it against a live
// `sightmap browser` session for the app's corpus (see `sightkick call --via
// cli`, which needs the same session). It exits non-zero when the run fails.
func runSignalsRun(out, errOut io.Writer, args []string) error {
	fset := flag.NewFlagSet("signals run", flag.ContinueOnError)
	var params, scenarios stringList
	fset.Var(&params, "param", "A parameter, k=v (repeatable). A repeated key, or a JSON array, is a list parameter. A read may be pinned the same way.")
	fset.Var(&scenarios, "scenario", "A scenario to arm before driving, NAME[:args] (repeatable): fail:/api/todos, latency:800")
	envName := fset.String("env", "test-cli", "The environment to perform the signal in.")
	base := fset.String("url", "", "The app's origin (default: the corpus's home view URL).")
	bin := fset.String("sightmap", "", "The sightmap binary (default: $SIGHTMAP_BIN, else `sightmap` on PATH).")
	waitMs := fset.Int("wait-ms", 5000, "How long the driver waits for a target or an untimed event.")
	asJSON := fset.Bool("json", false, "Print the trace as one JSON object instead of text.")
	reset := fset.Bool("reset", false, "Clear storage and reload the app's home page before driving.")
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
	for _, sp := range scenarios {
		st, err := l.ParseScenario(sp)
		if err != nil {
			return fail(err)
		}
		opts.Scenarios = append(opts.Scenarios, st)
	}
	plan, err := signals.Invert(l, name, opts)
	if err != nil {
		return fail(err)
	}

	url := *base
	if url == "" {
		url = l.BaseURL()
	}
	if url == "" {
		return fail(errors.New("no base URL: pass --url, or give a view `url:` in the corpus"))
	}
	sm := *bin
	if sm == "" {
		sm = os.Getenv("SIGHTMAP_BIN")
	}
	if sm == "" {
		if sm, err = exec.LookPath("sightmap"); err != nil {
			return fail(errors.New("the sightmap CLI is required: put it on PATH, or pass --sightmap BIN or set SIGHTMAP_BIN"))
		}
	}
	corpus, err := filepath.Abs(l.CorpusDir)
	if err != nil {
		return fail(err)
	}
	be := &signals.CLIBackend{Bin: sm, CorpusDir: corpus, Dir: filepath.Dir(l.SkDir)}
	run := &signals.Runner{L: l, B: be, Base: url, Wait: time.Duration(*waitMs) * time.Millisecond}
	if *reset {
		if err := run.Reset(); err != nil {
			return fail(err)
		}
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
