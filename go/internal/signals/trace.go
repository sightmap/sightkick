package signals

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// Trace is what a run did and saw, step by step. It is the structured output
// of `sightkick signals run --json`.
type Trace struct {
	Signal    string         `json:"signal"`
	Env       string         `json:"env"`
	Policy    string         `json:"policy"`
	Base      string         `json:"base,omitempty"`
	Params    map[string]any `json:"params,omitempty"`
	Scenarios []string       `json:"scenarios,omitempty"`
	OK        bool           `json:"ok"`
	Ms        int64          `json:"ms"`
	Steps     []*TraceStep   `json:"steps"`
	Results   map[string]any `json:"results,omitempty"`
	Notes     []string       `json:"notes,omitempty"`
	Failure   *Failure       `json:"failure,omitempty"`
}

// TraceStep is one element of the derived procedure, as run.
type TraceStep struct {
	Path     string         `json:"path"`
	Signal   string         `json:"signal,omitempty"`
	Depth    int            `json:"depth"`
	Op       Op             `json:"op"`
	Element  string         `json:"element,omitempty"`
	OK       bool           `json:"ok"`
	AtMs     int64          `json:"at_ms"`
	Ms       int64          `json:"ms"`
	Did      string         `json:"did,omitempty"`
	Binds    map[string]any `json:"binds,omitempty"`
	Branch   string         `json:"branch,omitempty"`
	Commands []string       `json:"commands,omitempty"`
	Error    string         `json:"error,omitempty"`
}

// Failure names the element that failed and what the page or the network
// showed instead.
type Failure struct {
	Signal      string `json:"signal"`
	Path        string `json:"path"`
	Element     string `json:"element"`
	Want        string `json:"want,omitempty"`
	Saw         string `json:"saw,omitempty"`
	Message     string `json:"message"`
	Description string `json:"description,omitempty"`
}

// Render prints the trace for a person.
func (t *Trace) Render(w io.Writer) {
	fmt.Fprintf(w, "%s in %s (policy %s)", t.Signal, t.Env, t.Policy)
	if len(t.Params) > 0 {
		var ks []string
		for k := range t.Params {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		var ps []string
		for _, k := range ks {
			ps = append(ps, fmt.Sprintf("%s=%v", k, t.Params[k]))
		}
		fmt.Fprintf(w, " with %s", strings.Join(ps, " "))
	}
	if len(t.Scenarios) > 0 {
		fmt.Fprintf(w, ", scenario %s", strings.Join(t.Scenarios, ", "))
	}
	fmt.Fprintln(w)
	for _, s := range t.Steps {
		mark := "✓"
		if !s.OK {
			mark = "✗"
		}
		ind := strings.Repeat("  ", s.Depth)
		line := fmt.Sprintf("%s %s%-8s %s", mark, ind, s.Op, s.Element)
		if s.Did != "" {
			line += " — " + s.Did
		}
		if len(s.Binds) > 0 {
			var ks []string
			for k := range s.Binds {
				ks = append(ks, k)
			}
			sort.Strings(ks)
			var bs []string
			for _, k := range ks {
				bs = append(bs, fmt.Sprintf("$%s=%v", k, s.Binds[k]))
			}
			line += "  [" + strings.Join(bs, " ") + "]"
		}
		if s.Ms > 0 && s.Op != OpEnter && s.Op != OpGroup {
			line += fmt.Sprintf("  (%dms)", s.Ms)
		}
		fmt.Fprintln(w, line)
	}
	for _, n := range t.Notes {
		fmt.Fprintln(w, "note:", n)
	}
	if len(t.Results) > 0 {
		var ks []string
		for k := range t.Results {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		var rs []string
		for _, k := range ks {
			rs = append(rs, fmt.Sprintf("%s=%v", k, t.Results[k]))
		}
		fmt.Fprintf(w, "results: %s\n", strings.Join(rs, " "))
	}
	if f := t.Failure; f != nil {
		fmt.Fprintf(w, "\nFAILED at %s\n  %s\n", f.Path, f.Element)
		if f.Want != "" {
			fmt.Fprintf(w, "  want: %s\n", f.Want)
		}
		if f.Saw != "" {
			fmt.Fprintf(w, "  saw:  %s\n", strings.ReplaceAll(f.Saw, "\n", "\n        "))
		}
		if f.Want == "" && f.Saw == "" {
			fmt.Fprintf(w, "  %s\n", f.Message)
		}
		if f.Description != "" {
			fmt.Fprintf(w, "  %s: %s\n", f.Signal, strings.TrimSpace(f.Description))
		}
		return
	}
	fmt.Fprintf(w, "\nok (%dms)\n", t.Ms)
}
