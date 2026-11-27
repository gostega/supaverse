package export

import (
	"math"
	"sort"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/spec"
)

// Every fraction the bundle hands a consumer is the world's measured
// outcome, not a mechanism parameter (ADR 0007). The spec's edge `loss` and
// a degrade's `severity` are per-attempt: the share of requests that fail.
// Parties retry, so the value they finally lose is less: a party with r
// retries facing a per-attempt failure share p loses p^(r+1) of what it
// intended. A post-incident review measures that second number ("value that
// did not complete divided by value attempted", blast-radius
// service_dependencies.schema.json), so that is what the registers carry.
//
// effectiveFraction is that measurement for a per-attempt share p at system
// ref: the value-weighted mean of p^(r+1) over the parties whose traffic
// passes through ref, weighted by the value they intend over the horizon in
// the world's metric. A party's failover is not included; it is the usage
// row's own impact_factor. With p of 0 or 1 retries change nothing and p is
// returned as is.
func effectiveFraction(run *gen.Run, ref string, p float64) float64 {
	if p <= 0 || p >= 1 {
		return p
	}
	w := run.World
	reach := reaches(w)
	var num, den float64
	for _, u := range run.Units {
		if u.Depth > w.Depth {
			continue
		}
		provider := w.Party(u.Provider)
		weight := 0.0
		for _, pid := range u.Products {
			prod := productOf(provider, pid)
			if prod.Metric != w.Metric || !reach[prod.Entry][ref] {
				continue
			}
			for _, v := range u.Volume[pid] {
				weight += v
			}
		}
		if weight == 0 {
			continue
		}
		r := w.Personas[u.Persona].Retries
		num += weight * math.Pow(p, float64(r+1))
		den += weight
	}
	if den == 0 {
		return p
	}
	// Rounded so the registers are stable to read and to diff; six places is
	// far below anything a consumer's tolerance can see.
	return math.Round(num/den*1e6) / 1e6
}

// reaches maps each system reference to the set of systems it depends on,
// transitively, itself included. A request entering at E passes through X
// when reaches[E][X].
func reaches(w *spec.World) map[string]map[string]bool {
	on := map[string][]string{}
	for _, d := range w.AllDependencies() {
		on[d.From] = append(on[d.From], d.On)
	}
	ix := w.Index()
	refs := make([]string, 0, len(ix.Systems))
	for ref := range ix.Systems {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	out := make(map[string]map[string]bool, len(refs))
	for _, start := range refs {
		seen := map[string]bool{start: true}
		stack := []string{start}
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, next := range on[cur] {
				if !seen[next] {
					seen[next] = true
					stack = append(stack, next)
				}
			}
		}
		out[start] = seen
	}
	return out
}
