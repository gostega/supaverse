package gen

import (
	"math"
	"sort"

	"github.com/gostega/supaverse/spec"
)

// Impair computes, for a fault, the fraction of each system's requests that
// fail: the world's own mechanics, not blast-radius's estimate.
//
// A system fails a request when any dependency it needs for that request has
// failed. With independent edges, f(s) = 1 - prod over edges (1 - loss * f(on)),
// so two half-broken paths compound rather than the strongest winning, which
// is one of the places where the estimator's model and the world's may
// disagree; that disagreement is the signal the backtest is for. Cycles
// converge because the map is monotone and bounded; the loop stops at a
// fixpoint or a generous iteration cap.
func Impair(w *spec.World, f spec.Fault) map[string]float64 {
	deps := w.AllDependencies()
	byFrom := map[string][]spec.Dependency{}
	for _, d := range deps {
		byFrom[d.From] = append(byFrom[d.From], d)
	}
	ix := w.Index()
	fail := map[string]float64{}
	fixed := map[string]float64{}
	switch f.Kind {
	case spec.FaultStop:
		fixed[f.Target] = 1
	case spec.FaultDegrade:
		fixed[f.Target] = f.Severity
	case spec.FaultStarve:
		// The shared component is exhausted by `by`: it fails for everyone,
		// `by` included. Same shape as a stop; the record says why.
		fixed[f.Target] = 1
	}
	for ref, v := range fixed {
		fail[ref] = v
	}
	refs := make([]string, 0, len(ix.Systems))
	for ref := range ix.Systems {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	for iter := 0; iter < 1000; iter++ {
		delta := 0.0
		for _, ref := range refs {
			if _, ok := fixed[ref]; ok {
				continue
			}
			ok := 1.0
			for _, d := range byFrom[ref] {
				ok *= 1 - d.Loss*fail[d.On]
			}
			v := math.Round((1-ok)*1e12) / 1e12
			delta = math.Max(delta, math.Abs(v-fail[ref]))
			if v > 0 {
				fail[ref] = v
			} else {
				delete(fail, ref)
			}
		}
		if delta < 1e-12 {
			break
		}
	}
	return fail
}
