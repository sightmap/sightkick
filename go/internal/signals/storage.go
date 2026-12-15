package signals

import (
	"errors"
	"fmt"
	"strings"
)

// Web storage states: `{storage: KEY, path: P, equals: V}` and `absent: true`
// (dok §2). A driver reads the page's localStorage with `sightmap browser
// storage get`; a Fullstory capture can't see it. So a state is judged in a
// check's record when the record came from driving, which samples the value
// while the drive runs, and is unrecognizable in a capture.
//
// A sample of a storage state is one row, {"value": V}, when something is
// stored under the name, and no rows when nothing is (an observed absence, as
// for any watched query). The name is the key, then the JSON path into its
// value, joined by dots (`app.draft` + `values.title` is
// `app.draft.values.title`): sightmap resolves it, preferring an exact key
// that contains dots to a path into a shorter one.

// storagePrefix starts the key of a storage sample, so it can't be taken for a
// component query's.
const storagePrefix = "storage:"

// storageName is what `storage get` is asked for.
func storageName(st *State) string {
	if st.Path == "" {
		return st.StorageKey
	}
	return st.StorageKey + "." + st.Path
}

func storageWatch(st *State) (Watch, bool) {
	if st.StorageKey == "" {
		return Watch{}, false
	}
	name := storageName(st)
	return Watch{Key: storagePrefix + name, Storage: name}, true
}

// readsStorage says whether the record holds reads of web storage: it was
// taken by a driver that reads it.
func (r *Record) readsStorage() bool {
	for _, o := range r.Obs {
		if strings.HasPrefix(o.Key, storagePrefix) {
			return true
		}
	}
	return false
}

// StorageReader is a Backend that can read what the page holds in web storage:
// the value under a key or a JSON path into it, and whether anything is there.
type StorageReader interface {
	Storage(name string) (value string, present bool, err error)
}

// readWatch is one read of a watch: the rows of its query, or the stored value.
func readWatch(b Backend, w Watch) ([]map[string]string, error) {
	if w.Storage == "" {
		return b.Get(w.Query, w.Props)
	}
	sr, ok := b.(StorageReader)
	if !ok {
		return nil, errNoStorage
	}
	v, present, err := sr.Storage(w.Storage)
	if err != nil || !present {
		return nil, err
	}
	return []map[string]string{{"value": v}}, nil
}

var errNoStorage = errors.New("this driver can't read web storage")

// storageHolds judges a storage state on what the page holds: whether it
// holds, and the capture `equals:` binds when it names one nothing has bound
// (the value stored). Negation flips the verdict and binds nothing.
func storageHolds(st *State, f *Frame, value string, present bool) (holds bool, binds map[string]string, err error) {
	switch {
	case st.Absent:
		holds = !present
	case st.Equals == nil:
		holds = present
	default:
		if c := st.Equals.Capture; c != "" {
			if v, bound := f.lookup(c); !bound {
				holds, binds = present, map[string]string{c: value}
				break
			} else if !present {
				break
			} else {
				holds = value == v.S
				break
			}
		}
		want, err := substVal(st.Equals, f)
		if err != nil {
			return false, nil, err
		}
		holds = present && value == want
	}
	if st.Negate {
		return !holds, nil, nil
	}
	if !holds {
		binds = nil
	}
	return holds, binds, nil
}

// describeStorageSaw says what the page held, for a report.
func describeStorageSaw(st *State, value string, present bool) string {
	if !present {
		return "nothing stored under " + storageName(st)
	}
	return fmt.Sprintf("%s = %s", storageName(st), quoteVal(clipText(value, 120)))
}

func clipText(s string, n int) string {
	if len(s) > n {
		return s[:n-1] + "…"
	}
	return s
}

// storageState waits for a storage state to hold, as a driver waits for any
// state: the app writes storage after an event (a draft is saved a moment after
// typing), so it is read until it holds or the wait runs out.
func (r *Runner) storageState(n *Node, st *State, f *Frame, w Wait, ts *TraceStep) error {
	sr, ok := r.B.(StorageReader)
	if !ok {
		return failf("this driver can't read web storage")
	}
	if n.Hold != nil || n.After != nil {
		return failf("`hold:` and `after:` don't apply to a storage state")
	}
	deadline := r.Now().Add(w.Timeout)
	for {
		v, present, err := sr.Storage(storageName(st))
		if err != nil {
			return err
		}
		holds, binds, err := storageHolds(st, f, v, present)
		if err != nil {
			return err
		}
		if holds {
			for _, k := range sortedKeys(binds) {
				if err := r.bindVal(f, k, str(binds[k])); err != nil {
					return err
				}
			}
			ts.Did = describeStorageSaw(st, v, present)
			return nil
		}
		if r.Now().After(deadline) {
			return &failure{want: r.desc(n, f) + r.timingNote(n), saw: describeStorageSaw(st, v, present)}
		}
		r.Sleep(r.Poll)
	}
}

// judgeStorage judges a storage state on one sample of it: a row when something
// was stored, none when nothing was.
func (m *matcher) judgeStorage(n *Node, o *Obs, c *mctx) ([]*mctx, string) {
	st := n.State
	value, present := "", len(o.Rows) > 0
	if present {
		value = o.Rows[0]["value"]
	}
	holds, binds, err := storageHolds(st, c.f, value, present)
	if err != nil {
		return nil, err.Error()
	}
	if !holds {
		return nil, describeStorageSaw(st, value, present)
	}
	c2 := c.bindAll(binds)
	if n.Where != nil {
		if ok, err := EvalExpr(n.Where, EvalEnv{Cap: c2.f.lookup}); err != nil || !ok {
			return nil, fmt.Sprintf("`where: %s` is false for %s", n.Where.Raw, describeStorageSaw(st, value, present))
		}
	}
	return []*mctx{c2}, ""
}
