package signals

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// This file is the pure half of the device backend: a `sightmap device snapshot --json` tree, and
// the evaluation of a component query and of `browser expect`'s conditions over it. `sightmap
// device` has no `expect` or `get` (sightmap-dbdb), so the backend reads whole snapshots and does
// what those commands do for a page. Nothing here runs a process.

// DeviceNode is one node of a snapshot's tree. A node the corpus names carries `component` and the
// properties extracted for it.
type DeviceNode struct {
	ID        string            `json:"id"`
	Role      string            `json:"role"`
	Name      string            `json:"name"`
	Text      string            `json:"text"`
	Value     string            `json:"value"`
	State     map[string]string `json:"state"`
	Component string            `json:"component"`
	Props     map[string]string `json:"props"`
	Visible   bool              `json:"isVisible"`
	Bounds    struct {
		X      float64 `json:"x"`
		Y      float64 `json:"y"`
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	} `json:"bounds"`
	Children []*DeviceNode `json:"children"`
}

// DeviceSnapshot is the result of `device snapshot --json`.
type DeviceSnapshot struct {
	View string      `json:"view"`
	Tree *DeviceNode `json:"tree"`
}

// ParseDeviceSnapshot reads the JSON `device snapshot --json` printed (the envelope or its result).
func ParseDeviceSnapshot(data []byte) (*DeviceSnapshot, error) {
	var env struct {
		OK     bool            `json:"ok"`
		Result *DeviceSnapshot `json:"result"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("device snapshot: unexpected output: %v", err)
	}
	if env.Result == nil || env.Result.Tree == nil {
		return nil, fmt.Errorf("device snapshot: no tree in the output")
	}
	return env.Result, nil
}

// deviceMatch is a component node that a query selected.
type deviceMatch struct{ node *DeviceNode }

// props are what the node can be asked about: the interactive state (`disabled`, `selected`,
// `checked`), then the properties the corpus extracted (which win), then `visible` and the box.
func (m deviceMatch) props() map[string]string {
	out := map[string]string{}
	for k, v := range m.node.State {
		out[k] = v
	}
	for k, v := range m.node.Props {
		out[k] = v
	}
	out["visible"] = strconv.FormatBool(m.node.Visible)
	out["left"] = trimFloat(m.node.Bounds.X)
	out["top"] = trimFloat(m.node.Bounds.Y)
	out["width"] = trimFloat(m.node.Bounds.Width)
	out["height"] = trimFloat(m.node.Bounds.Height)
	out["right"] = trimFloat(m.node.Bounds.X + m.node.Bounds.Width)
	out["bottom"] = trimFloat(m.node.Bounds.Y + m.node.Bounds.Height)
	return out
}

func trimFloat(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// Find returns the nodes a component query selects, in document order. A query is a descendant
// chain: the last part is the target, each earlier part an ancestor (not necessarily the parent) of
// the one after it. `#N` picks the Nth target.
func (s *DeviceSnapshot) Find(query string) ([]deviceMatch, error) {
	q := parseLiteralQuery(query, QComponent)
	if q == nil || len(q.Parts) == 0 {
		return nil, fmt.Errorf("not a component query: %q", query)
	}
	var out []deviceMatch
	var walk func(n *DeviceNode, chain []*DeviceNode)
	walk = func(n *DeviceNode, chain []*DeviceNode) {
		if n.Component != "" && matchesChain(q, n, chain) {
			out = append(out, deviceMatch{n})
		}
		for _, c := range n.Children {
			walk(c, append(chain, n))
		}
	}
	walk(s.Tree, nil)
	if q.Index >= 0 {
		if q.Index >= len(out) {
			return nil, nil
		}
		return []deviceMatch{out[q.Index]}, nil
	}
	return out, nil
}

// matchesChain says whether n is the target of the query: the last part matches n, and the earlier
// parts match, in order, some of n's ancestors (outermost first).
func matchesChain(q *Query, n *DeviceNode, ancestors []*DeviceNode) bool {
	last := len(q.Parts) - 1
	if !partMatches(q.Parts[last], n) {
		return false
	}
	i := last - 1
	for a := len(ancestors) - 1; a >= 0 && i >= 0; a-- {
		if ancestors[a].Component != "" && partMatches(q.Parts[i], ancestors[a]) {
			i--
		}
	}
	return i < 0
}

func partMatches(p QPart, n *DeviceNode) bool {
	if n.Component != p.Name {
		return false
	}
	for _, pr := range p.Preds {
		have, ok := n.Props[pr.Prop]
		want := ""
		if pr.Val != nil {
			want = pr.Val.Raw
		}
		if !cmpPred(pr.Op, have, ok, want, pr.CI) {
			return false
		}
	}
	return true
}

// propCond is one `--prop` of `browser expect`: NAME=VALUE, NAME!=VALUE, NAME^=V, NAME*=V, NAME>=N
// (and the other orderings); `NAME=` means absent and `NAME!=` present.
type propCond struct{ name, op, want string }

var propRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_.-]*)(!=|\^=|\*=|>=|<=|=|>|<)(.*)$`)

func parsePropCond(spec string) (propCond, error) {
	m := propRe.FindStringSubmatch(spec)
	if m == nil {
		return propCond{}, fmt.Errorf("not a condition: %q", spec)
	}
	return propCond{m[1], m[2], m[3]}, nil
}

// holds says whether one match satisfies the condition.
func (c propCond) holds(props map[string]string) bool {
	have, ok := props[c.name]
	switch {
	case c.op == "=" && c.want == "":
		return !ok || have == ""
	case c.op == "!=" && c.want == "":
		return ok && have != ""
	}
	return cmpPred(c.op, have, ok, c.want, false)
}

// DeviceConds is what an expect asks of a snapshot.
type DeviceConds struct {
	Query string
	Props []propCond
	Gone  bool
}

// Evaluate reports whether the conditions hold in the snapshot and, when they don't, what the
// snapshot showed: the matches and the properties the conditions asked about.
func (s *DeviceSnapshot) Evaluate(c DeviceConds) (bool, string, error) {
	ms, err := s.Find(c.Query)
	if err != nil {
		return false, "", err
	}
	if c.Gone {
		if len(ms) == 0 {
			return true, "", nil
		}
		return false, fmt.Sprintf("%d match(es) still present%s", len(ms), describeMatches(ms, c.Props)), nil
	}
	if len(ms) == 0 {
		return false, "no match" + s.viewNote(), nil
	}
	for _, m := range ms {
		props := m.props()
		for _, pc := range c.Props {
			if !pc.holds(props) {
				return false, fmt.Sprintf("%d match(es); %s fails %s%s%s", len(ms), describeNode(m, c.Props), pc.name, pc.op, pc.want), nil
			}
		}
	}
	return true, "", nil
}

func (s *DeviceSnapshot) viewNote() string {
	if s.View == "" {
		return " (no view of the corpus matches the screen)"
	}
	return " on view " + s.View
}

func describeNode(m deviceMatch, asked []propCond) string {
	props := m.props()
	var parts []string
	seen := map[string]bool{}
	for _, pc := range asked {
		if seen[pc.name] {
			continue
		}
		seen[pc.name] = true
		if v, ok := props[pc.name]; ok {
			parts = append(parts, fmt.Sprintf("%s=%q", pc.name, v))
		} else {
			parts = append(parts, pc.name+" absent")
		}
	}
	keys := make([]string, 0, len(m.node.Props))
	for k := range m.node.Props {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%q", k, m.node.Props[k]))
	}
	return "[" + m.node.Component + " " + strings.Join(parts, " ") + "]"
}

func describeMatches(ms []deviceMatch, asked []propCond) string {
	var rows []string
	for i, m := range ms {
		if i == 5 {
			rows = append(rows, fmt.Sprintf("... and %d more", len(ms)-5))
			break
		}
		rows = append(rows, describeNode(m, asked))
	}
	return ": " + strings.Join(rows, ", ")
}

// Get reads the named properties off every match, in document order; a property the node doesn't
// carry is absent from its row (the shape `browser get --props` has).
func (s *DeviceSnapshot) Get(query string, names []string) ([]map[string]string, error) {
	ms, err := s.Find(query)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]string, 0, len(ms))
	for _, m := range ms {
		props := m.props()
		row := map[string]string{}
		for _, n := range names {
			if v, ok := props[n]; ok && v != "" {
				row[n] = v
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// urlGlobMatches is `browser expect --url`: the page path equals the pattern or matches it with `*`.
func urlGlobMatches(pattern, p string) bool {
	if pattern == p {
		return true
	}
	ok, _ := path.Match(pattern, p)
	return ok
}
