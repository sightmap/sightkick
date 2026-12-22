package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"sightkick/internal/signals"
)

// runSignals dispatches `sightkick signals <subcommand>`.
func runSignals(args []string) error {
	if len(args) < 1 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(os.Stderr, "usage: sightkick signals lint <app-dir> [--coverage] [--strict] [--json]")
		fmt.Fprintln(os.Stderr, "       sightkick signals run <app-dir> <signal> [--param k=v ...] [--env test-cli] [--url BASE] [--given PRECONDITION] [--condition NAME[:args]] [--sightmap BIN] [--json]")
		fmt.Fprintln(os.Stderr, "       sightkick signals recognize <app-dir> (--record FILE | --capture FILE) [signals...] [--json]")
		fmt.Fprintln(os.Stderr, "       sightkick signals check <app-dir> [names...] [--file F] [--match PATTERN] [--shard I/N] [--url BASE] [--sightmap BIN] [--json] [--keep-going]")
		fmt.Fprintln(os.Stderr, "       sightkick signals check <app-dir> [names...] --capture FILE [--capture FILE ...] [--json]   (natural experiments)")
		if len(args) < 1 {
			return errors.New("missing subcommand")
		}
		return nil
	}
	switch args[0] {
	case "lint":
		return runSignalsLint(os.Stdout, os.Stderr, args[1:])
	case "run":
		return runSignalsRun(os.Stdout, os.Stderr, args[1:])
	case "check":
		return runSignalsCheck(os.Stdout, os.Stderr, args[1:])
	case "recognize":
		return runSignalsRecognize(os.Stdout, os.Stderr, args[1:])
	}
	return fmt.Errorf("unknown signals subcommand %q (have: lint, run, check, recognize)", args[0])
}

// runSignalsLint parses and resolves every signal, precondition, condition, environment and
// check under <app-dir>/.sightkick and prints the diagnostics and the
// per-signal table. It needs no `tools:`. It exits non-zero on errors; with
// --json the report is the one object on stdout, as for outline and explain.
func runSignalsLint(out, errOut io.Writer, args []string) error {
	fset := flag.NewFlagSet("signals lint", flag.ContinueOnError)
	asJSON := fset.Bool("json", false, "Print the report as one JSON object instead of text.")
	coverage := fset.Bool("coverage", false, "Also report what the design leaves unsaid: signals no check drives, branches no check pins,\nrequests with no failure outcome, components nothing reads. Warnings; `out-of-scope:` in the signals file excuses one.")
	strict := fset.Bool("strict", false, "Imply --coverage, and exit non-zero while any coverage finding is open.")
	fset.Usage = func() {
		fmt.Fprintln(errOut, "usage: sightkick signals lint <app-dir> [--coverage] [--strict] [--json]")
		fmt.Fprintln(errOut, "\nread the signals, preconditions, conditions, environments and checks in .sightkick/*.yaml,")
		fmt.Fprintln(errOut, "resolve every name against the corpus, and report each signal's captures")
		fmt.Fprintln(errOut, "and what each environment can do with it. Exits non-zero on errors.\n\nFlags:")
		fset.PrintDefaults()
	}
	target, err := parseTargetArgs(fset, args)
	if err == flag.ErrHelp {
		return nil
	} else if err != nil {
		return err
	}
	rep, err := signals.LintWith(target, *coverage || *strict)
	if err != nil {
		if *asJSON {
			writeJSON(out, jsonFailure{Error: err.Error()})
			return errPrinted
		}
		return err
	}
	if *asJSON {
		if err := writeJSON(out, rep); err != nil {
			return err
		}
	} else {
		rep.Render(out)
	}
	if n := rep.Counts["errors"]; n > 0 {
		if *asJSON {
			return errPrinted
		}
		return fmt.Errorf("%d error(s) in the signals", n)
	}
	if n := rep.Counts["coverage"]; *strict && n > 0 {
		if *asJSON {
			return errPrinted
		}
		return fmt.Errorf("%d coverage finding(s) open (--strict); close them or mark them `out-of-scope:`", n)
	}
	return nil
}
