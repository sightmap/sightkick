package signals

import (
	"encoding/json"
	"fmt"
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
}

type eventWire struct {
	At     time.Time         `json:"at"`
	Kind   Kind              `json:"kind"`
	Desc   string            `json:"desc"`
	Names  []string          `json:"names,omitempty"`
	Fields map[string]string `json:"fields,omitempty"`
	Target string            `json:"target,omitempty"`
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
	w := recordWire{Start: r.Start.UTC(), End: r.End.UTC(), Events: []eventWire{}, Samples: []sampleWire{}}
	for _, e := range r.Events {
		ew := eventWire{At: e.At.UTC(), Kind: e.Kind, Desc: e.Desc, Names: e.Names, Fields: e.Fields, Key: e.Key, Value: e.Value}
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
	Start   int64           `json:"start"`
	Actions []CaptureAction `json:"actions"`
	Network []NetEntry      `json:"network"`
	Console []ConsoleEntry  `json:"console"`
	Samples []CaptureSample `json:"samples"`
}

// CaptureAction is one thing the person did: click, input, key or navigate.
// Target and In are component queries (navigate: a view name), literal.
type CaptureAction struct {
	At     int64  `json:"at"`
	Kind   Kind   `json:"kind"`
	Target string `json:"target,omitempty"`
	In     string `json:"in,omitempty"`
	Key    string `json:"key,omitempty"`
	Value  string `json:"value,omitempty"`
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
	for i, a := range c.Actions {
		e := &Event{At: time.UnixMilli(a.At), Kind: a.Kind, Key: a.Key, Value: a.Value}
		switch a.Kind {
		case KClick, KInput, KNavigate, KKey:
		default:
			return nil, fmt.Errorf("action %d: a capture records click, input, key and navigate, not %q", i, a.Kind)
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
		switch a.Kind {
		case KClick:
			e.Desc = "clicked " + a.Target
		case KInput:
			e.Desc = fmt.Sprintf("filled %s with %s", a.Target, quoteVal(a.Value))
		case KNavigate:
			e.Desc = "navigated to " + a.Target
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
	rec.Seal()
	return rec, nil
}

// UnmarshalJSON implements json.Unmarshaler. The record comes back sealed:
// events in time order, samples in the order they were taken.
func (r *Record) UnmarshalJSON(data []byte) error {
	var w recordWire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	*r = Record{Start: w.Start, End: w.End}
	for i, ew := range w.Events {
		e := &Event{At: ew.At, Kind: ew.Kind, Desc: ew.Desc, Names: ew.Names, Fields: ew.Fields, Key: ew.Key, Value: ew.Value}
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
	r.Seal()
	return nil
}
