package signals

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Selector narrows which checks a run performs. Every field that is set narrows
// further (the run is the intersection); each list field is an "any of".
type Selector struct {
	Names []string // exact check names
	Files []string // declaring files, as the layer spells them (`todo.yaml`) or as a path to one
	Match []string // name patterns: `*` matches any run of characters, everything else is literal
	Env   string   // the checks of this environment
	// Shard, 1..ShardOf, keeps every ShardOf-th of what is left, so ShardOf runs that
	// differ only in Shard cover the selection exactly once between them. A shard
	// of a selection smaller than ShardOf can be empty; that is not an error.
	Shard, ShardOf int
}

// SelectChecks returns the checks the selector picks, in declaration order (or
// in the order of Names, when there are any). A name no check has, a file that
// declares no check, and a selection that comes out empty are errors: a run
// that silently checks nothing looks like a pass. (A shard may be empty: the
// selection it is a part of was not.)
func (l *Loaded) SelectChecks(s Selector) ([]*Check, error) {
	var checks []*Check
	if len(s.Names) == 0 {
		checks = l.Doc.Checks
	}
	for _, n := range s.Names {
		c := l.CheckNamed(n)
		if c == nil {
			var have []string
			for _, c := range l.Doc.Checks {
				have = append(have, c.Name)
			}
			return nil, fmt.Errorf("no check %q (have: %s)", n, strings.Join(have, ", "))
		}
		checks = append(checks, c)
	}

	var files map[string]bool
	if len(s.Files) > 0 {
		declared := map[string]bool{}
		for _, c := range l.Doc.Checks {
			declared[c.Pos.File] = true
		}
		files = map[string]bool{}
		for _, f := range s.Files {
			rel := l.layerFile(f)
			if !declared[rel] {
				var have []string
				for d := range declared {
					have = append(have, d)
				}
				sort.Strings(have)
				return nil, fmt.Errorf("no checks are declared in %q (files declaring checks: %s)", f, strings.Join(have, ", "))
			}
			files[rel] = true
		}
	}

	var out []*Check
	for _, c := range checks {
		if s.Env != "" && c.Env != s.Env {
			continue
		}
		if files != nil && !files[c.Pos.File] {
			continue
		}
		if len(s.Match) > 0 && !matchAny(s.Match, c.Name) {
			continue
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no checks to run: %s", s.describe(len(l.Doc.Checks)))
	}
	if s.ShardOf > 1 {
		var shard []*Check
		for i, c := range out {
			if i%s.ShardOf == s.Shard-1 {
				shard = append(shard, c)
			}
		}
		out = shard
	}
	return out, nil
}

func (s Selector) describe(total int) string {
	var by []string
	if len(s.Names) > 0 {
		by = append(by, "names")
	}
	if len(s.Files) > 0 {
		by = append(by, "--file "+strings.Join(s.Files, ", "))
	}
	if len(s.Match) > 0 {
		by = append(by, "--match "+strings.Join(s.Match, ", "))
	}
	if s.Env != "" {
		by = append(by, "--env "+s.Env)
	}
	if len(by) == 0 {
		return "the app declares no checks"
	}
	return fmt.Sprintf("none of the %d checks satisfies all of %s", total, strings.Join(by, " and "))
}

// layerFile turns what a user typed for --file into the form Pos.File has: a
// slash path relative to the .sightkick layer. A bare name is already that; a
// path (`.sightkick/todo.yaml`, or an absolute one) is made relative to the layer.
func (l *Loaded) layerFile(arg string) string {
	arg = filepath.ToSlash(arg)
	if !strings.Contains(arg, "/") {
		return arg
	}
	sk, err1 := filepath.Abs(l.SkDir)
	abs, err2 := filepath.Abs(arg)
	if err1 != nil || err2 != nil {
		return arg
	}
	if rel, err := filepath.Rel(sk, abs); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return arg
}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if globMatch(p, name) {
			return true
		}
	}
	return false
}

// globMatch reports whether name matches pattern, where `*` matches any run of
// characters (`/` and spaces too) and every other character, `[` and `?`
// included, stands for itself: check names carry both (`style/Tab[current=page]
// on lists@desktop`).
func globMatch(pattern, name string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == name
	}
	if !strings.HasPrefix(name, parts[0]) {
		return false
	}
	name = name[len(parts[0]):]
	last := parts[len(parts)-1]
	for _, p := range parts[1 : len(parts)-1] {
		i := strings.Index(name, p)
		if i < 0 {
			return false
		}
		name = name[i+len(p):]
	}
	return strings.HasSuffix(name, last)
}
