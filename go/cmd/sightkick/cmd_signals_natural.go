package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"sightkick/internal/signals"
)

// runNaturalExperiments is `signals check --capture`: the app's checks judged
// over captured sessions, where a person did the driving (dok §20). Each
// capture is classified with the app's corpus into a Record (what `signals
// recognize --capture` reads), then every check is found in every record and
// judged. A check with no instance is not a failure; the run exits non-zero
// only when some instance of a check failed.
func runNaturalExperiments(out io.Writer, l *signals.Loaded, files []string, names []string, asJSON bool) error {
	var recs []signals.NamedRecord
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return failWith(out, asJSON, err)
		}
		var c signals.SessionCapture
		if err := json.Unmarshal(data, &c); err != nil {
			return failWith(out, asJSON, fmt.Errorf("%s: %v", f, err))
		}
		rec, err := l.Record(&c)
		if err != nil {
			return failWith(out, asJSON, fmt.Errorf("%s: %v", f, err))
		}
		recs = append(recs, signals.NamedRecord{Name: strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)), Record: rec})
	}
	rep, err := l.NaturalExperiments(recs, names...)
	if err != nil {
		return failWith(out, asJSON, err)
	}
	rep.App = appName(l)
	if asJSON {
		if err := writeJSON(out, rep); err != nil {
			return err
		}
	} else {
		rep.Render(out)
	}
	if rep.Failed() {
		return errPrinted
	}
	return nil
}

func failWith(out io.Writer, asJSON bool, err error) error {
	if asJSON {
		writeJSON(out, jsonFailure{Error: err.Error()})
		return errPrinted
	}
	return err
}
