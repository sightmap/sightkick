package signals

import (
	"testing"
	"time"
)

// A paced run pauses between acts but not before the first, and gives every act its own seed.
func TestHumanPacePausesBetweenActs(t *testing.T) {
	h := NewHumanPace(42)
	var slept []time.Duration
	h.Sleep = func(d time.Duration) { slept = append(slept, d) }
	seeds := map[string]bool{}
	for i := 0; i < 4; i++ {
		f := h.next()
		if len(f) != 3 || f[0] != "--human" || f[1] != "--seed" {
			t.Fatalf("flags %v", f)
		}
		seeds[f[2]] = true
	}
	if len(slept) != 3 {
		t.Fatalf("slept %d times for 4 acts, want 3", len(slept))
	}
	for _, d := range slept {
		if d < 150*time.Millisecond || d > 3*time.Second {
			t.Fatalf("gap %v outside 150ms..3s", d)
		}
	}
	if len(seeds) != 4 {
		t.Fatalf("seeds %v: want one per act", seeds)
	}
	if a, b := NewHumanPace(9).Gap(), NewHumanPace(9).Gap(); a != b {
		t.Fatal("same seed, different gaps")
	}
}
