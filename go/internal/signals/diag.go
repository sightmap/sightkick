package signals

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"sightkick/internal/gen"
)

// Pos locates something in the source: the file (relative to the .sightkick
// dir), the line, the declaration it sits in ("signal AddTodo") and the path
// within it ("match.seq[2].within").
type Pos struct {
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
	In   string `json:"in,omitempty"`
	Path string `json:"path,omitempty"`
}

func (p Pos) String() string {
	var b strings.Builder
	if p.File != "" {
		b.WriteString(p.File)
		if p.Line > 0 {
			fmt.Fprintf(&b, ":%d", p.Line)
		}
	}
	if p.In != "" {
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(p.In)
	}
	if p.Path != "" {
		b.WriteString(" › ")
		b.WriteString(p.Path)
	}
	return b.String()
}

// Diagnostic is one finding, with a location. Errors make lint fail.
type Diagnostic struct {
	Severity string `json:"severity"` // "error" | "warning"
	Code     string `json:"code"`
	Message  string `json:"message"`
	Hint     string `json:"hint,omitempty"`
	Pos
}

// Format renders a diagnostic for the terminal.
func (d Diagnostic) Format() string {
	mark := "⚠"
	if d.Severity == "error" {
		mark = "✗"
	}
	s := fmt.Sprintf("%s %s: [%s] %s", mark, d.Pos, d.Code, d.Message)
	if d.Hint != "" {
		s += "\n    " + d.Hint
	}
	return s
}

// sink collects diagnostics.
type sink struct{ list []Diagnostic }

func (s *sink) add(sev string, pos Pos, code, hint, format string, args ...any) {
	d := Diagnostic{Severity: sev, Code: code, Message: fmt.Sprintf(format, args...), Hint: hint, Pos: pos}
	// An inherited procedure binding is read in each environment that extends
	// it and says the same thing each time: report it once.
	if !slices.Contains(s.list, d) {
		s.list = append(s.list, d)
	}
}

func (s *sink) errorf(pos Pos, code, format string, args ...any) {
	s.add("error", pos, code, "", format, args...)
}

func (s *sink) hinted(pos Pos, code, hint, format string, args ...any) {
	s.add("error", pos, code, hint, format, args...)
}

func (s *sink) warnf(pos Pos, code, format string, args ...any) {
	s.add("warning", pos, code, "", format, args...)
}

// unknown reports a name that doesn't resolve, with a "did you mean" hint when
// a candidate is close, else the list of available names.
func (s *sink) unknown(pos Pos, code, what, name string, candidates []string, format string, args ...any) {
	msg := fmt.Sprintf("unknown %s %q", what, name)
	if format != "" {
		msg += " " + fmt.Sprintf(format, args...)
	}
	s.add("error", pos, code, hintFor(name, candidates), "%s", msg)
}

// hintFor is the "did you mean" text for name among candidates.
func hintFor(name string, candidates []string) string {
	sorted := append([]string(nil), candidates...)
	sort.Strings(sorted)
	if best := suggest(name, sorted); best != "" {
		return fmt.Sprintf("did you mean %q?", best)
	}
	return "available: " + gen.CandidateList(sorted)
}

// suggest returns the candidate nearest to name, or "" when none is close.
func suggest(name string, candidates []string) string {
	best, bestD := "", -1
	l := strings.ToLower(name)
	for _, c := range candidates {
		d := levenshtein(l, strings.ToLower(c))
		if bestD < 0 || d < bestD {
			best, bestD = c, d
		}
	}
	if bestD < 0 {
		return ""
	}
	limit := len(name) / 3
	if limit < 2 {
		limit = 2
	}
	if bestD > limit || best == name {
		return ""
	}
	return best
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// HasErrors reports whether any diagnostic is an error.
func HasErrors(ds []Diagnostic) bool { return Count(ds, "error") > 0 }

// Count returns the number of diagnostics of a severity.
func Count(ds []Diagnostic, sev string) int {
	n := 0
	for _, d := range ds {
		if d.Severity == sev {
			n++
		}
	}
	return n
}

func sortDiagnostics(ds []Diagnostic) {
	sort.SliceStable(ds, func(i, j int) bool {
		a, b := ds[i], ds[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.Message < b.Message
	})
}
