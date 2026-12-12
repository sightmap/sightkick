package signals

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// cellText is what an environment can do with a signal, in a word or two.
func cellText(c *Cell) string {
	switch {
	case c == nil:
		return "—"
	case c.Recognize.OK && c.Invert.OK:
		return "recognize, invert"
	case c.Recognize.OK:
		return "recognize"
	case c.Invert.OK:
		return "invert"
	}
	return "no"
}

// Render writes the report for a terminal or a golden file: diagnostics, each
// signal's captures and yields, the environment matrix, and why not.
func (r *Report) Render(w io.Writer) {
	fmt.Fprintf(w, "%s: %d signal(s), %d scenario(s), %d environment(s), %d check(s)\n", r.App,
		r.Counts["signals"], r.Counts["scenarios"], r.Counts["environments"], r.Counts["checks"])

	fmt.Fprintf(w, "\n## Diagnostics\n\n")
	if len(r.Diagnostics) == 0 {
		fmt.Fprintln(w, "none")
	}
	for _, d := range r.Diagnostics {
		fmt.Fprintln(w, d.Format())
	}

	fmt.Fprintf(w, "\n## Captures\n")
	for _, s := range r.Signals {
		fmt.Fprintf(w, "\n%s\n", s.signature())
		if len(s.Captures) == 0 {
			fmt.Fprintln(w, "  (no captures)")
		}
		for _, c := range s.Captures {
			kind := c.Kind
			if c.Kind == string(CList) {
				kind = "list of " + c.Of + "s"
			}
			note := ""
			if c.Derived {
				note = " (a part's)"
			}
			fmt.Fprintf(w, "  $%-14s %-16s %s%s\n", c.Name, kind, c.Source, note)
		}
	}

	fmt.Fprintf(w, "\n## Environments\n\n")
	header := []string{"Signal"}
	header = append(header, r.Environments...)
	rows := [][]string{header}
	for _, s := range r.Signals {
		row := []string{s.Name}
		for _, e := range r.Environments {
			row = append(row, cellText(s.Env[e]))
		}
		rows = append(rows, row)
	}
	writeTable(w, rows)

	var why []string
	for _, s := range r.Signals {
		for _, e := range r.Environments {
			c := s.Env[e]
			if c == nil {
				continue
			}
			for _, rs := range c.Recognize.Reasons {
				why = append(why, fmt.Sprintf("%s in %s: not recognizable: %s", s.Name, e, rs))
			}
			for _, rs := range c.Invert.Reasons {
				why = append(why, fmt.Sprintf("%s in %s: not invertible: %s", s.Name, e, rs))
			}
			for _, n := range c.Invert.Notes {
				why = append(why, fmt.Sprintf("%s in %s: invertible, but %s", s.Name, e, n))
			}
		}
	}
	if len(why) > 0 {
		fmt.Fprintf(w, "\n## Why not, and with what caveats\n\n")
		for _, l := range why {
			fmt.Fprintln(w, "- "+l)
		}
	}

	if len(r.Fixtures) > 0 {
		fmt.Fprintf(w, "\n## Fixtures\n\n")
		rows := [][]string{{"Fixture", "holds", "armed by", "read by"}}
		for _, f := range r.Fixtures {
			var holds []string
			for _, k := range sortedIntKeys(f.Holds) {
				holds = append(holds, fmt.Sprintf("%d %s", f.Holds[k], k))
			}
			rows = append(rows, []string{f.Name, dash(strings.Join(holds, ", ")), nameList(f.Checks), nameList(f.ReadBy)})
		}
		writeTable(w, rows)
	}

	if len(r.Checks) > 0 {
		fmt.Fprintf(w, "\n## Checks\n\n")
		withFix := len(r.Fixtures) > 0
		header := []string{"Check", "env", "drive", "expect", "runs"}
		if withFix {
			header = append(header, "fixture", "depends on it")
		}
		rows := [][]string{header}
		for _, c := range r.Checks {
			runs := "yes"
			if !c.Runs {
				runs = "no"
			}
			row := []string{c.Name, c.Env, dash(c.Drive), dash(c.Expect), runs}
			if withFix {
				row = append(row, dash(c.Fixture), dash(string(c.Depends)))
			}
			rows = append(rows, row)
		}
		writeTable(w, rows)
	}
	if r.Coverage != nil {
		r.Coverage.render(w)
	}
}

// render writes the coverage section: a summary by kind, each open
// finding, and what the signals file excuses, with its reasons.
func (c *CoverageReport) render(w io.Writer) {
	fmt.Fprintf(w, "\n## Coverage\n\n")
	rows := [][]string{{"Finding", "open", "out of scope"}}
	for _, k := range append(append([]string(nil), coverageKinds...), CovStaleScope) {
		open, out := 0, 0
		for _, f := range c.Findings {
			if f.Kind == k {
				open++
			}
		}
		for _, f := range c.OutOfScope {
			if f.Kind == k {
				out++
			}
		}
		if k == CovStaleScope && open == 0 {
			continue
		}
		rows = append(rows, []string{k, strconv.Itoa(open), strconv.Itoa(out)})
	}
	writeTable(w, rows)
	if len(c.Findings) > 0 {
		fmt.Fprintln(w)
		for _, f := range c.Findings {
			fmt.Fprintln(w, f.Format())
		}
	}
	if len(c.OutOfScope) > 0 {
		fmt.Fprintf(w, "\n### Out of scope\n\n")
		rows := [][]string{{"Finding", "Subject", "Why"}}
		for _, f := range c.OutOfScope {
			rows = append(rows, []string{f.Kind, f.Subject, f.Why})
		}
		writeTable(w, rows)
	}
}

func dash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// signature renders `Name(params) → {yields}`.
func (s SignalReport) signature() string {
	var params, outs []string
	for _, c := range s.Captures {
		if c.Kind == string(CParam) || c.Kind == string(CList) && c.Of == string(CParam) {
			n := c.Name
			if c.Kind == string(CList) {
				n += ": list"
			}
			params = append(params, n)
		}
	}
	for _, y := range s.Yields {
		n := y.Name
		switch y.Kind {
		case string(CParam):
			n += " (param)"
		case string(CRead):
			n += " (read)"
		case string(CBranch):
			n += " (branch)"
		case string(CList):
			n += " (list)"
		}
		outs = append(outs, n)
	}
	sig := fmt.Sprintf("%s(%s)", s.Name, strings.Join(params, ", "))
	if len(outs) > 0 {
		sig += " → {" + strings.Join(outs, ", ") + "}"
	}
	if s.Cycle {
		sig += "  [in a cycle]"
	}
	return sig
}

func writeTable(w io.Writer, rows [][]string) {
	widths := make([]int, len(rows[0]))
	for _, r := range rows {
		for i, c := range r {
			if n := len([]rune(c)); n > widths[i] {
				widths[i] = n
			}
		}
	}
	line := func(r []string) {
		var b strings.Builder
		b.WriteString("|")
		for i, c := range r {
			b.WriteString(" " + c + strings.Repeat(" ", widths[i]-len([]rune(c))) + " |")
		}
		fmt.Fprintln(w, b.String())
	}
	line(rows[0])
	var sep strings.Builder
	sep.WriteString("|")
	for _, n := range widths {
		sep.WriteString(strings.Repeat("-", n+2) + "|")
	}
	fmt.Fprintln(w, sep.String())
	for _, r := range rows[1:] {
		line(r)
	}
}

func sortedIntKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sortStrings(out)
	return out
}

// nameList is up to three names, or how many there are.
func nameList(ns []string) string {
	switch {
	case len(ns) == 0:
		return "\u2014"
	case len(ns) > 3:
		return fmt.Sprintf("%d checks", len(ns))
	}
	return strings.Join(ns, ", ")
}
