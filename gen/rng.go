package gen

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
	"math/rand/v2"
)

// Stream is a party's or actor's own random stream, seeded from
// (world seed, labels...) so that the same seed reproduces the same
// intentions for the same party regardless of how many other parties exist
// or in what order they are generated (AGENTS.md: deterministic intentions).
//
// The generator draws through its own uniform and normal so the sequence
// depends only on PCG, which is a fixed algorithm, and not on the standard
// library's distribution code, which may change between Go versions.
type Stream struct{ r *rand.Rand }

// NewStream derives a stream. Labels are hashed, so a party id and an actor
// id never collide with another pair that happens to concatenate the same.
func NewStream(seed uint64, labels ...string) *Stream {
	h := sha256.New()
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], seed)
	h.Write(b[:])
	for _, l := range labels {
		binary.LittleEndian.PutUint64(b[:], uint64(len(l)))
		h.Write(b[:])
		h.Write([]byte(l))
	}
	sum := h.Sum(nil)
	return &Stream{r: rand.New(rand.NewPCG(binary.LittleEndian.Uint64(sum[:8]), binary.LittleEndian.Uint64(sum[8:16])))}
}

// Float64 is uniform in [0, 1).
func (s *Stream) Float64() float64 { return float64(s.r.Uint64()>>11) / (1 << 53) }

// Normal is a standard normal draw (Box-Muller, one draw per call; the
// second value is discarded to keep the stream simple to reason about).
func (s *Stream) Normal() float64 {
	u1 := s.Float64()
	for u1 == 0 {
		u1 = s.Float64()
	}
	u2 := s.Float64()
	return math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)
}

// LogNormal draws from a lognormal with that median and ln-sigma.
func (s *Stream) LogNormal(median, sigma float64) float64 {
	if sigma == 0 {
		return median
	}
	return median * math.Exp(sigma*s.Normal())
}

// Pick returns the index chosen from weights (which need not sum to 1).
func (s *Stream) Pick(weights []float64) int {
	total := 0.0
	for _, w := range weights {
		total += w
	}
	x := s.Float64() * total
	for i, w := range weights {
		x -= w
		if x < 0 {
			return i
		}
	}
	return len(weights) - 1
}

// Chance is true with probability p.
func (s *Stream) Chance(p float64) bool { return s.Float64() < p }
