package signals

import (
	"testing"
	"time"
)

func timingNode(within, after, hold, from string) *Node {
	n := &Node{}
	mk := func(raw string) *Timing {
		if raw == "" {
			return nil
		}
		d, err := time.ParseDuration(raw)
		if err != nil {
			panic(err)
		}
		return &Timing{Dur: d, Raw: raw, From: from}
	}
	n.Within, n.After, n.Hold = mk(within), mk(after), mk(hold)
	return n
}

func TestTranslateTiming(t *testing.T) {
	t0 := time.Unix(1000, 0)
	now := t0.Add(400 * time.Millisecond)
	anchors := map[string]time.Time{"press": t0}
	cases := []struct {
		name                      string
		n                         *Node
		def                       time.Duration
		timeout, notBefore, holds time.Duration
	}{
		{"within is a timeout", timingNode("3s", "", "", ""), 0, 3 * time.Second, 0, 0},
		{"no timing is the default", timingNode("", "", "", ""), 5 * time.Second, 5 * time.Second, 0, 0},
		{"an untimed state is read once", timingNode("", "", "", ""), 0, time.Millisecond, 0, 0},
		{"after is not-before", timingNode("3s", "500ms", "", ""), 0, 3 * time.Second, 500 * time.Millisecond, 0},
		{"hold is for", timingNode("", "", "2s", ""), 0, time.Millisecond, 0, 2 * time.Second},
		// from: measures from the named element, and what has elapsed since is taken off.
		{"within from an anchor", timingNode("1500ms", "", "", "press"), 0, 1100 * time.Millisecond, 0, 0},
		{"after from an anchor", timingNode("3s", "800ms", "", "press"), 0, 2600 * time.Millisecond, 400 * time.Millisecond, 0},
		{"after already past", timingNode("3s", "300ms", "", "press"), 0, 2600 * time.Millisecond, 0, 0},
	}
	for _, c := range cases {
		w, err := Translate(c.n, now, now, anchors, c.def)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if w.Timeout != c.timeout || w.NotBefore != c.notBefore || w.For != c.holds {
			t.Errorf("%s: timeout=%v notBefore=%v for=%v, want %v %v %v", c.name, w.Timeout, w.NotBefore, w.For, c.timeout, c.notBefore, c.holds)
		}
		if !w.Deadline.Equal(now.Add(w.Timeout)) {
			t.Errorf("%s: deadline %v", c.name, w.Deadline)
		}
	}
	if _, err := Translate(timingNode("1s", "", "", "nowhere"), now, now, anchors, 0); err == nil {
		t.Error("an anchor that hasn't happened is an error")
	}
	if _, err := Translate(timingNode("1s", "2s", "", ""), now, now, anchors, 0); err == nil {
		t.Error("after: beyond within: can never hold")
	}
	// A within: from the previous element is the app's time, not the driver's:
	// the commands between elements aren't charged to it.
	late := now.Add(2 * time.Second)
	w, _ := Translate(timingNode("3s", "", "", ""), late, now, anchors, 0)
	if w.Timeout != 3*time.Second {
		t.Errorf("driver latency charged to the app: %v", w.Timeout)
	}
	if Ms(1500*time.Microsecond) != 2 || Ms(time.Second) != 1000 {
		t.Error("Ms rounds up to whole milliseconds")
	}
}
