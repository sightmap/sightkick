package signals

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// The wire form of a Record. It is what `signals check --json` prints for each
// check and what `signals recognize --record` reads, so a record can leave the
// process that made it and be recognized later, or by something that is not the
// checker at all (a recorder over a `sightmap browser` session, a Fullstory
// capture). Times are RFC 3339 with nanoseconds, in UTC; a component query is
// the literal text the driver sent (every capture already substituted).

type recordWire struct {
	Start   time.Time    `json:"start"`
	End     time.Time    `json:"end"`
	Events  []eventWire  `json:"events"`
	Samples []sampleWire `json:"samples"`
	Cover   []coverWire  `json:"coverage,omitempty"`
	// StorageErr: the last failed read of web storage (see Record.StorageErr).
	StorageErr string `json:"storage_error,omitempty"`
}

type coverWire struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

type eventWire struct {
	At     time.Time         `json:"at"`
	Kind   Kind              `json:"kind"`
	Desc   string            `json:"desc"`
	Names  []string          `json:"names,omitempty"`
	Fields map[string]string `json:"fields,omitempty"`
	Target string            `json:"target,omitempty"`
	URL    string            `json:"url,omitempty"`
	Nav    string            `json:"nav,omitempty"`
	In     string            `json:"in,omitempty"`
	Key    string            `json:"key,omitempty"`
	Value  string            `json:"value,omitempty"`
}

type sampleWire struct {
	Key  string              `json:"key"`
	At   time.Time           `json:"at"`
	Rows []map[string]string `json:"rows"`
}

// MarshalJSON implements json.Marshaler.
func (r *Record) MarshalJSON() ([]byte, error) {
	w := recordWire{Start: r.Start.UTC(), End: r.End.UTC(), Events: []eventWire{}, Samples: []sampleWire{}, StorageErr: r.StorageErr}
	for _, iv := range r.Cover {
		w.Cover = append(w.Cover, coverWire{From: iv.From.UTC(), To: iv.To.UTC()})
	}
	for _, e := range r.Events {
		if e.Kind == KEdge {
			continue // derived from the samples when the record is read again
		}
		ew := eventWire{At: e.At.UTC(), Kind: e.Kind, Desc: e.Desc, Names: e.Names, Fields: e.Fields, Key: e.Key, Value: e.Value, URL: e.URL, Nav: e.Nav}
		if e.Target != nil {
			ew.Target = e.Target.Raw
		}
		if e.In != nil {
			ew.In = e.In.Raw
		}
		w.Events = append(w.Events, ew)
	}
	for _, o := range r.Obs {
		rows := o.Rows
		if rows == nil {
			rows = []map[string]string{}
		}
		w.Samples = append(w.Samples, sampleWire{Key: o.Key, At: o.At.UTC(), Rows: rows})
	}
	return json.Marshal(w)
}

// SessionCapture is what a recorder saw of a session nobody was driving: the actions
// taken, the daemon's network and console logs as it returned them, and samples
// of the page. Times are Unix milliseconds, as the daemon stamps its logs. A
// capture is not a Record: the logs still have to be classified by the corpus,
// which is what Record does.
type SessionCapture struct {
	Start int64 `json:"start"`
	// URL is the page the session began on, when it did not begin with a
	// `navigate` action: where `{at: VIEW}` reads before the first one.
	URL     string          `json:"url,omitempty"`
	Actions []CaptureAction `json:"actions"`
	Network []NetEntry      `json:"network"`
	Console []ConsoleEntry  `json:"console"`
	Samples []CaptureSample `json:"samples"`
	// Coverage says when the samples are a complete timeline: during each
	// interval every change of every watched query made a sample, so a state
	// holds from its sample until the next one and a transition is a pair of
	// consecutive samples. Absent: the samples are reads at instants and the
	// recognizer judges as it always has (a state is only what a read showed;
	// no edges, nothing "held"). See docs/capture-format.md.
	Coverage []CaptureCover `json:"coverage,omitempty"`
}

// CaptureCover is one stretch of a capture in which its samples are complete,
// in Unix milliseconds. A page reload, a navigation to a new document or an
// outage of the watcher ends an interval and the next one begins with a fresh
// sample of every watched query: nothing is inferred across the boundary.
type CaptureCover struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

// CaptureAction is one thing the person did: click, focus, blur, hover, input, key or navigate.
// Target and In are component queries (navigate: a view name), literal. A
// navigate may carry the URL the page went to, which is what lets a state read
// the view's route parameters, and `history` ("pushed", "replaced" or
// "traversed") when the page changed its own history (a router, a redirect)
// rather than a person loading a page: that is the app's doing, not an action
// of the person's, and recognition doesn't take it for one.
type CaptureAction struct {
	At      int64  `json:"at"`
	Kind    Kind   `json:"kind"`
	Target  string `json:"target,omitempty"`
	URL     string `json:"url,omitempty"`
	History string `json:"history,omitempty"`
	In      string `json:"in,omitempty"`
	Key     string `json:"key,omitempty"`
	Value   string `json:"value,omitempty"`
}

// CaptureSample is one read of a watched query.
type CaptureSample struct {
	Key  string              `json:"key"`
	At   int64               `json:"at"`
	Rows []map[string]string `json:"rows"`
}

// Record classifies a capture with the app's corpus and returns what the
// recognizer judges: the actions as events, the logs as requests, responses
// and messages, and the samples.
func (l *Loaded) Record(c *SessionCapture) (*Record, error) {
	if l.Corpus == nil {
		return nil, fmt.Errorf("the corpus could not be loaded")
	}
	rec := NewRecord(time.UnixMilli(c.Start))
	if c.URL != "" {
		rec.Add(landedEvent(l, rec.Start, c.URL))
	}
	for i, a := range c.Actions {
		e := &Event{At: time.UnixMilli(a.At), Kind: a.Kind, Key: a.Key, Value: a.Value, URL: a.URL, Nav: a.History}
		switch a.Kind {
		case KClick, KFocus, KBlur, KHover, KInput, KNavigate, KKey:
		default:
			return nil, fmt.Errorf("action %d: a capture records click, focus, blur, hover, input, key and navigate, not %q", i, a.Kind)
		}
		if a.History != "" && a.Kind != KNavigate {
			return nil, fmt.Errorf("action %d: `history` belongs to a navigate, not %q", i, a.Kind)
		}
		if h := a.History; h != "" && h != NavPushed && h != NavReplaced && h != NavTraversed {
			return nil, fmt.Errorf("action %d: `history` is pushed, replaced or traversed, not %q", i, h)
		}
		if a.Target != "" {
			if e.Target = parseLiteralQuery(a.Target, QComponent); e.Target == nil {
				return nil, fmt.Errorf("action %d: bad target query %q", i, a.Target)
			}
		}
		if a.In != "" {
			if e.In = parseLiteralQuery(a.In, QComponent); e.In == nil {
				return nil, fmt.Errorf("action %d: bad `in` query %q", i, a.In)
			}
		}
		// A navigate that says only where the page went is at the view the corpus
		// gives that URL, as the driver's own record has it, so `navigate: VIEW`
		// matches it.
		if a.Kind == KNavigate && e.Target == nil && a.URL != "" {
			if v := l.Corpus.ViewForURL(a.URL); v != nil {
				e.Target = viewTarget(v.Name)
			}
		}
		switch a.Kind {
		case KClick:
			e.Desc = "clicked " + a.Target
		case KFocus:
			e.Desc = "focused " + a.Target
		case KBlur:
			e.Desc = "blurred " + a.Target
		case KHover:
			e.Desc = "hovered " + a.Target
		case KInput:
			e.Desc = fmt.Sprintf("filled %s with %s", a.Target, quoteVal(a.Value))
		case KNavigate:
			e.Desc = "navigated to " + a.Target
			if a.Target == "" && a.URL != "" {
				e.Desc = "navigated to " + requestURI(a.URL)
			}
		case KKey:
			e.Desc = "pressed " + a.Key
			if a.In != "" {
				e.Desc += " in " + a.In
			}
		}
		rec.Add(e)
	}
	rec.AddNetwork(l.Corpus, c.Network)
	rec.AddConsole(c.Console)
	for _, s := range c.Samples {
		rec.Sample(s.Key, time.UnixMilli(s.At), s.Rows)
	}
	for i, cv := range c.Coverage {
		if cv.To < cv.From {
			return nil, fmt.Errorf("coverage %d: ends (%d) before it starts (%d)", i, cv.To, cv.From)
		}
		rec.Cover = append(rec.Cover, Interval{From: time.UnixMilli(cv.From), To: time.UnixMilli(cv.To)})
	}
	sort.Slice(rec.Cover, func(i, j int) bool { return rec.Cover[i].From.Before(rec.Cover[j].From) })
	for i := 1; i < len(rec.Cover); i++ {
		if rec.Cover[i].From.Before(rec.Cover[i-1].To) {
			return nil, fmt.Errorf("coverage intervals overlap at %d", rec.Cover[i].From.UnixMilli())
		}
	}
	if n := len(rec.Cover); n > 0 && rec.Cover[n-1].To.After(rec.End) {
		rec.End = rec.Cover[n-1].To
	}
	rec.Seal()
	l.prepare(rec)
	return rec, nil
}

// UnmarshalJSON implements json.Unmarshaler. The record comes back sealed:
// events in time order, samples in the order they were taken.
func (r *Record) UnmarshalJSON(data []byte) error {
	var w recordWire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	*r = Record{Start: w.Start, End: w.End, StorageErr: w.StorageErr}
	for i, ew := range w.Events {
		e := &Event{At: ew.At, Kind: ew.Kind, Desc: ew.Desc, Names: ew.Names, Fields: ew.Fields, Key: ew.Key, Value: ew.Value, URL: ew.URL, Nav: ew.Nav}
		if ew.Target != "" {
			if e.Target = parseLiteralQuery(ew.Target, QComponent); e.Target == nil {
				return fmt.Errorf("event %d: bad target query %q", i, ew.Target)
			}
		}
		if ew.In != "" {
			if e.In = parseLiteralQuery(ew.In, QComponent); e.In == nil {
				return fmt.Errorf("event %d: bad `in` query %q", i, ew.In)
			}
		}
		r.Events = append(r.Events, e)
	}
	for _, s := range w.Samples {
		r.Obs = append(r.Obs, &Obs{Key: s.Key, At: s.At, Rows: s.Rows})
	}
	for _, iv := range w.Cover {
		r.Cover = append(r.Cover, Interval{From: iv.From, To: iv.To})
	}
	r.Seal()
	return nil
}
