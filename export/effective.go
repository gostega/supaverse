package export

import (
	"fmt"
	"math"
	"sort"
	"strings"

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

// meter measures post-retry fractions for one run. It is built once per
// export: the transitive closure of the system graph and each party's
// horizon volume per product, reused across every edge and degrade, so a
// register costs one pass over the units per measured fraction and nothing
// more.
type meter struct {
	reach   map[string]map[string]bool
	traffic []unitTraffic
}

// unitTraffic is one party's intended volume over the horizon, per product,
// with the product's entry system and metric.
type unitTraffic struct {
	retries  int
	products []productTraffic
}

type productTraffic struct {
	entry, metric string
	volume        float64
}

func newMeter(run *gen.Run) *meter {
	w := run.World
	m := &meter{reach: reaches(w)}
	for _, u := range run.Units {
		if u.Depth > w.Depth {
			continue
		}
		provider := w.Party(u.Provider)
		ut := unitTraffic{retries: w.Personas[u.Persona].Retries}
		for _, pid := range u.Products {
			prod := productOf(provider, pid)
			var v float64
			for _, x := range u.Volume[pid] {
				v += x
			}
			if v > 0 {
				ut.products = append(ut.products, productTraffic{entry: prod.Entry, metric: prod.Metric, volume: v})
			}
		}
		m.traffic = append(m.traffic, ut)
	}
	return m
}

// fraction is the measurement for a per-attempt share p at system ref: the
// volume-weighted mean of p^(r+1) over the parties whose traffic passes
// through ref. Weights are in the world's metric when any such traffic
// crosses ref; otherwise in the metric of the products that do, which is
// what a review of that traffic would measure. A party's failover is not
// included; it is the usage row's own impact_factor. With p of 0 or 1
// retries change nothing and p is returned as is.
//
// A share strictly between 0 and 1 that nobody's traffic crosses, or that
// only products in two different non-world metrics cross, cannot be
// measured; returning p would put a per-attempt value in a register of
// post-retry values with nothing saying which is which, so it is an error.
func (m *meter) fraction(w *spec.World, ref string, p float64) (float64, error) {
	if p <= 0 || p >= 1 {
		return p, nil
	}
	num, den := map[string]float64{}, map[string]float64{}
	for _, u := range m.traffic {
		f := math.Pow(p, float64(u.retries+1))
		for _, pr := range u.products {
			if !m.reach[pr.entry][ref] {
				continue
			}
			num[pr.metric] += pr.volume * f
			den[pr.metric] += pr.volume
		}
	}
	metric := w.Metric
	if den[metric] == 0 {
		others := make([]string, 0, len(den))
		for k := range den {
			others = append(others, k)
		}
		sort.Strings(others)
		switch len(others) {
		case 0:
			return 0, fmt.Errorf("%s: a per-attempt share of %v that no party's traffic crosses cannot be measured after retries; make it 0 or 1, or route a product through it", ref, p)
		case 1:
			metric = others[0]
		default:
			return 0, fmt.Errorf("%s: a per-attempt share of %v is crossed only by products in different metrics (%s), which have no common weight", ref, p, strings.Join(others, ", "))
		}
	}
	// Rounded so the registers are stable to read and to diff; six places is
	// far below anything a consumer's tolerance can see.
	return math.Round(num[metric]/den[metric]*1e6) / 1e6, nil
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
