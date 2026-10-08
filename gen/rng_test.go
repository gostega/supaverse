package gen

import (
	"math"
	"testing"
)

// The stream is a supaverse promise, not Go's: a bundle is identified by its
// seed and version, so the draws for a (seed, labels) pair must never change
// without a version bump. These values were recorded at 0.1.0. If this test
// fails, either revert the change or bump internal/version and regenerate
// bundles/ (docs/adr/0004).
func TestStreamGolden(t *testing.T) {
	s := NewStream(20261008, "merchants", "m-0000", "hourly_value")
	got := []float64{s.Float64(), s.Float64(), s.Normal(), s.LogNormal(100, 0.5)}
	want := []float64{0.3320890770039152, 0.1136275967176793, -0.15529544859198977, 71.13019937889975}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-15 {
			t.Fatalf("draw %d: got %.17g want %.17g (whole: %v)", i, got[i], want[i], got)
		}
	}
}

func TestStreamsAreIndependentOfLabelConcatenation(t *testing.T) {
	a := NewStream(1, "ab", "c").Float64()
	b := NewStream(1, "a", "bc").Float64()
	if a == b {
		t.Fatal("labels must be length-prefixed; 'ab'+'c' collided with 'a'+'bc'")
	}
}

func TestPickHonoursWeights(t *testing.T) {
	s := NewStream(7, "pick")
	counts := make([]int, 3)
	for i := 0; i < 30000; i++ {
		counts[s.Pick([]float64{0.6, 0.3, 0.1})]++
	}
	for i, want := range []float64{0.6, 0.3, 0.1} {
		got := float64(counts[i]) / 30000
		if math.Abs(got-want) > 0.02 {
			t.Errorf("weight %d: got %.3f want %.1f", i, got, want)
		}
	}
}
