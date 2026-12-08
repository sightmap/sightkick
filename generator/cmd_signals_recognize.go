package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"sightkick/generator/internal/signals"
)

// runSignalsRecognize finds the app's signals in a record of a session that
// already happened: no browser, no driving. The record is either a Record (what
// `signals check --json` prints for each check) or a capture (the actions, logs
// and page samples a recorder took), which is classified with the app's corpus
// first. It exits non-zero only when it could not read its input; a signal that
// is not recognized, or can't be, is a result.
func runSignalsRecognize(out, errOut io.Writer, args []string) error {
	fset := flag.NewFlagSet("signals recognize", flag.ContinueOnError)
	recordFile := fset.String("record", "", "A Record as JSON: a check's `record`, or a file holding one.")
	captureFile := fset.String("capture", "", "A capture as JSON: actions, network and console logs as the daemon returned them, and page samples.")
	watches := fset.Bool("watches", false, "Print the reads a recorder must sample (query and properties), and stop.")
	asJSON := fset.Bool("json", false, "Print the report as one JSON object instead of text.")
	fset.Usage = func() {
		fmt.Fprintln(errOut, "usage: sightkick signals recognize <app-dir> (--record FILE | --capture FILE) [signals...] [--json]")
		fmt.Fprintln(errOut, "       sightkick signals recognize <app-dir> --watches [--json]")
		fmt.Fprintln(errOut, "\nrecognize the app's signals (default: all) in a recorded session and report each")
		fmt.Fprintln(errOut, "match with the events it spans and what it bound. A signal using something the")
		fmt.Fprintln(errOut, "matcher doesn't cover (`rep:`, `appear:`, `vanish:`, ...) is reported as not")
		fmt.Fprintln(errOut, "recognizable, not guessed at.\n\nFlags:")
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
		return fail(errors.New("the signals have errors (run `sightkick signals lint`)"))
	}
	if *watches {
		ws := l.RecognizeWatches()
		if *asJSON {
			return writeJSON(out, ws)
		}
		for _, w := range ws {
			fmt.Fprintf(out, "%s  (props: %s)\n", w.Query, strings.Join(w.Props, ", "))
		}
		return nil
	}
	if (*recordFile == "") == (*captureFile == "") {
		return fail(errors.New("pass exactly one of --record and --capture"))
	}

	var rec *signals.Record
	if *recordFile != "" {
		data, err := os.ReadFile(*recordFile)
		if err != nil {
			return fail(err)
		}
		rec, err = readRecord(data)
		if err != nil {
			return fail(fmt.Errorf("%s: %v", *recordFile, err))
		}
	} else {
		data, err := os.ReadFile(*captureFile)
		if err != nil {
			return fail(err)
		}
		var c signals.SessionCapture
		if err := json.Unmarshal(data, &c); err != nil {
			return fail(fmt.Errorf("%s: %v", *captureFile, err))
		}
		if rec, err = l.Record(&c); err != nil {
			return fail(fmt.Errorf("%s: %v", *captureFile, err))
		}
	}

	rep, err := l.RecognizeAll(rec, names...)
	if err != nil {
		return fail(err)
	}
	rep.App = appName(l)
	if *asJSON {
		return writeJSON(out, rep)
	}
	rep.Render(out)
	return nil
}

// readRecord reads a Record from JSON: the Record itself, or a `signals check
// --json` report holding one (the first check's, or the only one's).
func readRecord(data []byte) (*signals.Record, error) {
	var probe struct {
		Events json.RawMessage `json:"events"`
		Checks []struct {
			Name   string          `json:"name"`
			Record json.RawMessage `json:"record"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, err
	}
	if probe.Events == nil {
		switch {
		case len(probe.Checks) == 1 && probe.Checks[0].Record != nil:
			data = probe.Checks[0].Record
		case len(probe.Checks) > 1:
			return nil, fmt.Errorf("the report holds %d checks: pass one check's `record`", len(probe.Checks))
		default:
			return nil, errors.New("not a record: no `events`")
		}
	}
	var rec signals.Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

// appName is the app directory's name, however the directory was given
// (`.` included).
func appName(l *signals.Loaded) string {
	sk, err := filepath.Abs(l.SkDir)
	if err != nil {
		sk = l.SkDir
	}
	return filepath.Base(filepath.Dir(sk))
}
