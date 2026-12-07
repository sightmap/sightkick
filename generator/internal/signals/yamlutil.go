package signals

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// parser turns YAML nodes into the AST, reporting every malformed shape as a
// diagnostic. It never panics and never skips a key: a mapping is read through
// a `mapping`, which reports the keys nobody took.
type parser struct {
	file string
	in   string // the declaration being read: "signal AddTodo"
	sink *sink
}

func (p *parser) pos(n *yaml.Node, path string) Pos {
	line := 0
	if n != nil {
		line = n.Line
	}
	return Pos{File: p.file, Line: line, In: p.in, Path: path}
}

// resolveAlias follows YAML aliases.
func resolveAlias(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

func kindName(n *yaml.Node) string {
	switch n.Kind {
	case yaml.MappingNode:
		return "a mapping"
	case yaml.SequenceNode:
		return "a list"
	case yaml.ScalarNode:
		if n.Tag == "!!null" {
			return "nothing"
		}
		return "a scalar"
	}
	return "something else"
}

func isNull(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

// str reads a scalar string, or reports what was found instead.
func (p *parser) str(n *yaml.Node, path, what string) (string, bool) {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		p.sink.errorf(p.pos(n, path), "shape.expected", "%s must be a string, not %s", what, kindNameOrNone(n))
		return "", false
	}
	return n.Value, true
}

func kindNameOrNone(n *yaml.Node) string {
	if n == nil {
		return "missing"
	}
	return kindName(n)
}

// strList reads a list of strings.
func (p *parser) strList(n *yaml.Node, path, what string) ([]string, bool) {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.SequenceNode {
		p.sink.errorf(p.pos(n, path), "shape.expected", "%s must be a list of names, not %s", what, kindNameOrNone(n))
		return nil, false
	}
	var out []string
	ok := true
	for i, it := range n.Content {
		s, sok := p.str(it, fmt.Sprintf("%s[%d]", path, i), what+" item")
		if !sok {
			ok = false
			continue
		}
		out = append(out, s)
	}
	return out, ok
}

// mapping is a YAML mapping read key by key.
type mapping struct {
	p       *parser
	n       *yaml.Node
	path    string
	allowed []string
	vals    map[string]*yaml.Node
	keys    map[string]*yaml.Node
	order   []string
	used    map[string]bool
}

// mapping reads n as a mapping whose keys must be among allowed. A duplicate
// key is an error. It returns nil (after reporting) when n is not a mapping.
func (p *parser) mapping(n *yaml.Node, path, what string, allowed ...string) *mapping {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.MappingNode {
		p.sink.errorf(p.pos(n, path), "shape.expected", "%s must be a mapping, not %s", what, kindNameOrNone(n))
		return nil
	}
	m := &mapping{p: p, n: n, path: path, allowed: allowed, vals: map[string]*yaml.Node{}, keys: map[string]*yaml.Node{}, used: map[string]bool{}}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		key := k.Value
		if _, dup := m.vals[key]; dup {
			p.sink.errorf(p.pos(k, join(path, key)), "key.duplicate", "key %q appears twice", key)
			continue
		}
		m.vals[key] = v
		m.keys[key] = k
		m.order = append(m.order, key)
	}
	return m
}

func join(path string, keys ...string) string {
	for _, key := range keys {
		if path == "" {
			path = key
		} else {
			path += "." + key
		}
	}
	return path
}

func (m *mapping) has(key string) bool { _, ok := m.vals[key]; return ok }

// take returns the value of key and marks it read.
func (m *mapping) take(key string) (*yaml.Node, bool) {
	v, ok := m.vals[key]
	if ok {
		m.used[key] = true
	}
	return v, ok
}

func (m *mapping) pos(key string) Pos {
	if k, ok := m.keys[key]; ok {
		return m.p.pos(k, join(m.path, key))
	}
	return m.p.pos(m.n, m.path)
}

// useKnown marks every allowed key as read, so that after a structural error
// only the keys that are really unknown are reported on top of it.
func (m *mapping) useKnown() {
	for _, k := range m.allowed {
		m.used[k] = true
	}
}

// finish reports every key that was not taken.
func (m *mapping) finish() {
	for _, key := range m.order {
		if m.used[key] {
			continue
		}
		hint := hintFor(key, m.allowed)
		if len(m.allowed) > 0 {
			hint = strings.Replace(hint, "available:", "keys here:", 1)
		}
		m.p.sink.hinted(m.pos(key), "key.unknown", hint, "unknown key %q", key)
	}
}
