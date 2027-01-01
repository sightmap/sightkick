package signals

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Computed predicates read what the page computed for a component rather than what the
// corpus extracted from it: `TodoApp[style:border-radius=8px]` is the computed CSS
// property, `TodoApp[box:width>=480]` its box (x, y, left, top, right, bottom, width, height,
// in viewport CSS pixels). They are the same observation `sightmap browser get --props` makes
// (and, for the box, a query's `[width>=480]`), spelled as a predicate on the last component of a state, so an app's
// look is judged like anything else the page shows: by a check's `expect:` on the settled
// page. They take the operators `=` `!=` `>=` `<=` `>` `<` (a range is two predicates) and
// compare by meaning: colours, lengths and font weights are normalized first, so `#e2e8f0`
// equals `rgb(226, 232, 240)` and `16` equals `16px`.
const (
	stylePrefix = "style:"
	boxPrefix   = "box:"
)

var boxFields = map[string]bool{"x": true, "y": true, "left": true, "top": true, "right": true, "bottom": true, "width": true, "height": true}

var cssPropRe = regexp.MustCompile(`^(--)?[A-Za-z][A-Za-z0-9-]*$`)

// isComputed says whether a predicate property is a computed read.
func isComputed(prop string) bool {
	return strings.HasPrefix(prop, stylePrefix) || strings.HasPrefix(prop, boxPrefix)
}

// computedProblem says what is wrong with a computed property name, or "".
func computedProblem(prop string) string {
	if css, ok := strings.CutPrefix(prop, stylePrefix); ok {
		if !cssPropRe.MatchString(css) {
			return fmt.Sprintf("%q is not a CSS property name (kebab-case, like border-radius)", css)
		}
		return ""
	}
	field := strings.TrimPrefix(prop, boxPrefix)
	if !boxFields[field] {
		return fmt.Sprintf("%q is not a box field (x, y, left, top, right, bottom, width, height)", field)
	}
	return ""
}

// wireProp is the name `sightmap browser get --props` knows a computed
// property by: `style:NAME` as it is, a box field bare (`box:width` is `width`).
func wireProp(prop string) string { return strings.TrimPrefix(prop, boxPrefix) }

// hasComputed says whether any predicate of the query is a computed read.
func (q *Query) hasComputed() bool {
	if q == nil {
		return false
	}
	for _, p := range q.Parts {
		for _, pr := range p.Preds {
			if isComputed(pr.Prop) {
				return true
			}
		}
	}
	return false
}

// computedPred is a computed predicate found in the text of a component query, with the
// index of the component (in the descendant chain) it was written on.
type computedPred struct {
	part     int
	prop, op string
	value    string
}

// extractComputed takes the computed predicates out of a component query's text (sightmap's
// query grammar has no `:` in a property name), returning the text without them.
func extractComputed(s string) (string, []computedPred, error) {
	var out strings.Builder
	var found []computedPred
	part, inPart, pending := 0, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '[':
			j := i + 1
			quoted := false
			for ; j < len(s); j++ {
				if quoted {
					if s[j] == '\\' {
						j++
					} else if s[j] == '"' {
						quoted = false
					}
				} else if s[j] == '"' {
					quoted = true
				} else if s[j] == ']' {
					break
				}
			}
			if j >= len(s) {
				out.WriteString(s[i:])
				return out.String(), found, nil
			}
			body := strings.TrimSpace(s[i+1 : j])
			if strings.HasPrefix(body, stylePrefix) || strings.HasPrefix(body, boxPrefix) {
				k := strings.IndexAny(body, "=!<>")
				if k < 0 {
					return "", nil, fmt.Errorf("computed predicate [%s] needs an operator and a value", body)
				}
				op := ""
				for _, o := range []string{">=", "<=", "!=", ">", "<", "="} {
					if strings.HasPrefix(body[k:], o) {
						op = o
						break
					}
				}
				if op == "" {
					return "", nil, fmt.Errorf("computed predicate [%s]: the operators are = != >= <= > <", body)
				}
				val := strings.TrimSpace(body[k+len(op):])
				if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
					val = strings.ReplaceAll(strings.ReplaceAll(val[1:len(val)-1], `\"`, `"`), `\\`, `\`)
				}
				if val == "" {
					return "", nil, fmt.Errorf("computed predicate [%s] needs a value", body)
				}
				found = append(found, computedPred{part: part, prop: strings.TrimSpace(body[:k]), op: op, value: val})
			} else {
				out.WriteString(s[i : j+1])
			}
			i = j
		case c == ' ' || c == '\t':
			if inPart {
				inPart, pending = false, true
			}
			out.WriteByte(c)
		default:
			if !inPart && c != '#' {
				if pending {
					part++
					pending = false
				}
				inPart = true
			}
			out.WriteByte(c)
		}
	}
	return out.String(), found, nil
}

// cmpComputed applies one predicate operator to a computed read. Equality compares by meaning;
// the orderings read both sides as lengths or numbers (16px is 16) and are false for anything else.
// A property the page didn't report is never equal, so only `!=` holds.
func cmpComputed(prop, op, have string, present bool, want string) bool {
	if !present {
		return op == "!="
	}
	css := strings.TrimPrefix(prop, stylePrefix)
	switch op {
	case "=":
		return normalizeStyle(css, have) == normalizeStyle(css, want)
	case "!=":
		return normalizeStyle(css, have) != normalizeStyle(css, want)
	}
	a, ok1 := lengthOf(have)
	b, ok2 := lengthOf(want)
	if !ok1 || !ok2 {
		return false
	}
	switch op {
	case ">=":
		return a >= b
	case "<=":
		return a <= b
	case ">":
		return a > b
	case "<":
		return a < b
	}
	return false
}

// normalizeStyle is the canonical form of a computed value: a colour as rgb()/rgba(), a number or
// length without its px, a font weight keyword as its number, anything else with its spaces folded.
func normalizeStyle(prop, v string) string {
	v = strings.TrimSpace(v)
	if c, ok := parseColor(v); ok {
		return c
	}
	lv := strings.ToLower(v)
	if prop == "font-weight" {
		switch lv {
		case "normal":
			return "400"
		case "bold":
			return "700"
		}
	}
	if n, unit, ok := splitNumber(lv); ok {
		if unit == "px" {
			unit = "" // a computed length is always px, so 20 and 20px are one value
		}
		return formatNumber(n) + unit
	}
	return strings.Join(strings.Fields(lv), " ")
}

var numberRe = regexp.MustCompile(`^([+-]?(?:\d+\.?\d*|\.\d+))(px|em|rem|%|s|ms|deg)?$`)

func splitNumber(s string) (float64, string, bool) {
	m := numberRe.FindStringSubmatch(s)
	if m == nil {
		return 0, "", false
	}
	n, err := strconv.ParseFloat(m[1], 64)
	return n, m[2], err == nil
}

func formatNumber(n float64) string {
	return strconv.FormatFloat(math.Round(n*1000)/1000, 'f', -1, 64)
}

// lengthOf reads a number or a length in px.
func lengthOf(s string) (float64, bool) {
	n, unit, ok := splitNumber(strings.ToLower(strings.TrimSpace(s)))
	return n, ok && (unit == "" || unit == "px")
}

// parseColor reads #rgb, #rrggbb (and with alpha), rgb()/rgba(), hsl()/hsla() and `transparent`, and
// returns rgb(r, g, b) or rgba(r, g, b, a), the form a browser computes. A colour name or a colour
// outside sRGB is not read: write it as hex, and it compares as text if it is not recognized.
func parseColor(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	var r, g, b float64
	a := 1.0
	switch {
	case s == "transparent":
		a = 0
	case strings.HasPrefix(s, "#"):
		h := s[1:]
		if len(h) == 3 || len(h) == 4 {
			var e strings.Builder
			for _, c := range h {
				e.WriteRune(c)
				e.WriteRune(c)
			}
			h = e.String()
		}
		if len(h) != 6 && len(h) != 8 {
			return "", false
		}
		v, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return "", false
		}
		if len(h) == 8 {
			a = float64(v&0xff) / 255
			v >>= 8
		}
		r, g, b = float64(v>>16&0xff), float64(v>>8&0xff), float64(v&0xff)
	case strings.HasPrefix(s, "rgb"), strings.HasPrefix(s, "hsl"):
		args, ok := colorArgs(s)
		if !ok {
			return "", false
		}
		if len(args) == 4 {
			a = args[3]
		}
		if strings.HasPrefix(s, "rgb") {
			r, g, b = args[0], args[1], args[2]
		} else {
			r, g, b = hslToRGB(args[0], args[1], args[2])
		}
	default:
		return "", false
	}
	clamp := func(x float64) int { return int(math.Round(math.Max(0, math.Min(255, x)))) }
	a = math.Round(math.Max(0, math.Min(1, a))*100) / 100
	if a == 1 {
		return fmt.Sprintf("rgb(%d, %d, %d)", clamp(r), clamp(g), clamp(b)), true
	}
	return fmt.Sprintf("rgba(%d, %d, %d, %s)", clamp(r), clamp(g), clamp(b), formatNumber(a)), true
}

// colorArgs reads the three or four arguments of rgb(...) or hsl(...), in the comma or the space
// syntax. A percentage is its share of 255 for rgb's channels and of 1 for alpha.
func colorArgs(s string) ([]float64, bool) {
	open, end := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if open < 0 || end < open {
		return nil, false
	}
	hsl := strings.HasPrefix(s, "hsl")
	fields := strings.FieldsFunc(s[open+1:end], func(r rune) bool { return r == ',' || r == '/' || r == ' ' })
	if len(fields) != 3 && len(fields) != 4 {
		return nil, false
	}
	out := make([]float64, len(fields))
	for i, f := range fields {
		pct := strings.HasSuffix(f, "%")
		f = strings.TrimSuffix(strings.TrimSuffix(f, "%"), "deg")
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return nil, false
		}
		switch {
		case i == 3 && pct:
			v /= 100
		case !hsl && i < 3 && pct:
			v = v / 100 * 255
		}
		out[i] = v
	}
	return out, true
}

func hslToRGB(h, s, l float64) (r, g, b float64) {
	h = math.Mod(math.Mod(h, 360)+360, 360) / 360
	s, l = s/100, l/100
	if s == 0 {
		return l * 255, l * 255, l * 255
	}
	q := l * (1 + s)
	if l >= 0.5 {
		q = l + s - l*s
	}
	p := 2*l - q
	hue := func(t float64) float64 {
		t = math.Mod(t+1, 1)
		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}
		return p
	}
	return hue(h+1.0/3) * 255, hue(h) * 255, hue(h-1.0/3) * 255
}
