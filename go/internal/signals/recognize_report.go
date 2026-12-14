package signals

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// What `sightkick signals recognize` reports: every signal's matches in a
// record, with the span each covered and what it bound, or why the record
// can't say.

// Recognition statuses of one signal over a record.
const (
	RecMatched = "matched"
	// RecNone: the signal could be judged and nothing in the record matches it.
	RecNone = "none"
	// RecRefused: the matcher doesn't cover something the signal uses (dok §14),
	// so no record could be judged against it. Never a loose match.
	RecRefused = "not recognizable"
	// RecUnobserved: the signal is recognizable, but the record never sampled a
	// state it needs.
	RecUnobserved = "unobserved"
)

// RecMatch is one recognized occurrence.
type RecMatch struct {
	// StartMs and EndMs are milliseconds from the record's start.
	StartMs int64 `json:"start_ms"`
	EndMs   int64 `json:"end_ms"`
	// First and Last index the record's events the match began and ended with
	// (-1 for a signal with no events, judged on the settled page).
	First int `json:"first"`
	Last  int `json:"last"`
	// Events indexes the events the match consumed.
	Events []int             `json:"events"`
	Binds  map[string]string `json:"binds,omitempty"`
}

// RecSignal is one signal's recognition.
type RecSignal struct {
	Name    string     `json:"name"`
	Status  string     `json:"status"`
	Matches []RecMatch `json:"matches,omitempty"`
	// Reasons say why a signal is refused or unobserved.
	Reasons []string `json:"reasons,omitempty"`
	// Why says what the nearest attempt stuck on when nothing matched.
	Why string `json:"why,omitempty"`
}

// RecEvent is an event of the record as the report shows it.
type RecEvent struct {
	Index int    `json:"index"`
	Ms    int64  `json:"ms"`
	Kind  Kind   `json:"kind"`
	Desc  string `json:"desc"`
}

// RecReport is the whole of `signals recognize --json`.
type RecReport struct {
	App      string       `json:"app"`
	Duration int64        `json:"duration_ms"`
	Events   []RecEvent   `json:"events"`
	Samples  int          `json:"samples"`
	Signals  []*RecSignal `json:"signals"`
	// Checks are the app's checks found in the record as natural experiments.
	Checks []*RecCheck `json:"checks,omitempty"`
}

// RecognizeAll recognizes the named signals (default: every signal) over a
// record. A signal the matcher refuses is reported as such; the others are
// judged by Loaded.RecognizeSignal, with their yields as the match's binds.
func (l *Loaded) RecognizeAll(rec *Record, names ...string) (*RecReport, error) {
	var checkNames []string
	if len(names) == 0 {
		for _, sg := range l.Doc.Signals {
			names = append(names, sg.Name)
		}
	} else {
		// A name may be a check's: it is recognized as a natural experiment.
		var sigs []string
		for _, n := range names {
			if l.r.sigs[n] == nil && l.CheckNamed(n) != nil {
				checkNames = append(checkNames, n)
			} else {
				sigs = append(sigs, n)
			}
		}
		names = sigs
	}
	l.prepare(rec)
	rep := &RecReport{Duration: rec.End.Sub(rec.Start).Milliseconds(), Samples: len(rec.Obs), Events: []RecEvent{}}
	idx := map[*Event]int{}
	for i, e := range rec.Events {
		idx[e] = i
		rep.Events = append(rep.Events, RecEvent{Index: i, Ms: e.At.Sub(rec.Start).Milliseconds(), Kind: e.Kind, Desc: e.Desc})
	}
	for _, name := range names {
		if l.r.sigs[name] == nil {
			return nil, fmt.Errorf("no signal %q", name)
		}
		rs := &RecSignal{Name: name}
		rep.Signals = append(rep.Signals, rs)
		l.prepare(rec)
		if why := l.CanJudgeIn(rec, &Node{Kind: KSignal, Name: name}); len(why) > 0 {
			rs.Status, rs.Reasons = RecRefused, why
			continue
		}
		res := l.RecognizeSignal(rec, name)
		switch {
		case len(res.Matches) > 0:
			rs.Status = RecMatched
			for _, m := range res.Matches {
				rm := RecMatch{StartMs: m.StartAt.Sub(rec.Start).Milliseconds(), EndMs: m.EndAt.Sub(rec.Start).Milliseconds(), First: m.First, Last: m.Last, Events: []int{}, Binds: m.Binds}
				for _, e := range m.Events {
					rm.Events = append(rm.Events, idx[e])
				}
				rs.Matches = append(rs.Matches, rm)
			}
		case len(res.Unjudged) > 0:
			rs.Status, rs.Reasons = RecUnobserved, res.Unjudged
		default:
			rs.Status, rs.Why = RecNone, res.Why
		}
	}
	if len(checkNames) > 0 || len(l.Doc.Checks) > 0 && len(names) == len(l.Doc.Signals) {
		cs, err := l.RecognizeChecks(rec, checkNames...)
		if err != nil {
			return nil, err
		}
		rep.Checks = cs
	}
	return rep, nil
}

// RecognizeWatches are the reads a recorder must sample for every signal that
// can be judged to have the states it needs: the queries and the properties to
// take from each match.
func (l *Loaded) RecognizeWatches() []Watch {
	var roots []*Node
	for _, sg := range l.Doc.Signals {
		n := &Node{Kind: KSignal, Name: sg.Name}
		if len(l.canJudge(n, true)) == 0 {
			roots = append(roots, n)
		}
	}
	roots = append(roots, l.checkRoots()...)
	ws := l.Watches(roots...)
	sort.Slice(ws, func(i, j int) bool { return ws[i].Key < ws[j].Key })
	return ws
}

// Render prints the report for a person: one block per signal.
func (r *RecReport) Render(w io.Writer) {
	p := func(f string, a ...any) { fmt.Fprintf(w, f, a...) }
	p("%d events, %d samples, %.1fs\n", len(r.Events), r.Samples, float64(r.Duration)/1000)
	for _, s := range r.Signals {
		switch s.Status {
		case RecMatched:
			p("\n%s: %d match(es)\n", s.Name, len(s.Matches))
			for _, m := range s.Matches {
				var bs []string
				keys := make([]string, 0, len(m.Binds))
				for k := range m.Binds {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					bs = append(bs, "$"+k+"="+m.Binds[k])
				}
				span := "settled page"
				if m.First >= 0 {
					span = fmt.Sprintf("events %d–%d", m.First, m.Last)
				}
				p("  %.2fs–%.2fs  %s  %s\n", float64(m.StartMs)/1000, float64(m.EndMs)/1000, span, strings.Join(bs, " "))
			}
		default:
			p("\n%s: %s\n", s.Name, s.Status)
			for _, why := range s.Reasons {
				p("  %s\n", why)
			}
			if s.Why != "" {
				p("  %s\n", s.Why)
			}
		}
	}
	if len(r.Checks) > 0 {
		p("\n## Checks as natural experiments\n")
		for _, c := range r.Checks {
			c.Render(p)
		}
	}
}
