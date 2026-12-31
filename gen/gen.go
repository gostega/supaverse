// Package gen is the level-0 engine: it computes what the population does
// analytically. No requests, no actors; millions of parties in seconds. It
// reads the same spec the emulator will, and its output is the same shape
// (a Run: population, volume, truth), so the two can be compared.
package gen

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/gostega/supaverse/spec"
	"github.com/gostega/supaverse/truth"
)

// TimeMode is what this engine writes into every bundle (docs/design.md:
// compression lies, so record the mode).
const TimeMode = "computed"

// Unit is a generated party: a customer of a declared party.
type Unit struct {
	ID          string
	Population  string
	Kind        string
	Provider    string // party id it is a customer of
	Depth       int    // relationship hops from the observer
	Persona     string
	Products    []string // product ids of the provider, spec order
	Fallback    *spec.Fallback
	HourlyValue float64
	Ticket      float64
	// Volume and Attempts are per product per horizon bucket: what the party
	// intended, before any incident.
	Volume   map[string][]float64
	Attempts map[string][]int
}

// Run is a generated world: everything the exporter needs.
type Run struct {
	World   *spec.World
	Seed    uint64
	Buckets []time.Time
	Units   []Unit
	Truth   []truth.Summary
	Records []truth.Record

	impairments map[string]map[string]float64
}

// Generate runs the level-0 engine for a world with a seed.
func Generate(w *spec.World, seed uint64) (*Run, error) {
	for _, p := range w.Parties {
		if w.Fidelity.Level(p.ID) != spec.LevelStatistical {
			return nil, fmt.Errorf("party %q is at fidelity level %d; only level 0 is implemented", p.ID, w.Fidelity.Level(p.ID))
		}
	}
	for _, p := range w.Populations {
		if w.Fidelity.Level(p.ID) != spec.LevelStatistical {
			return nil, fmt.Errorf("population %q is at fidelity level %d; only level 0 is implemented", p.ID, w.Fidelity.Level(p.ID))
		}
	}
	run := &Run{World: w, Seed: seed, Buckets: w.Horizon.Buckets()}
	curves := normaliseCurves(w.Curves)
	for _, pop := range w.Populations {
		for i := 0; i < pop.Count; i++ {
			run.Units = append(run.Units, generateUnit(w, seed, pop, i, curves, run.Buckets))
		}
	}
	for _, inc := range w.Incidents {
		run.truthFor(inc)
	}
	run.Records = run.records()
	return run, nil
}

// unitID is <prefix><index>, zero-padded to the population's width.
func unitID(pop spec.Population, i int) string {
	width := len(fmt.Sprint(pop.Count - 1))
	if width < 4 {
		width = 4
	}
	return fmt.Sprintf("%s%0*d", pop.IDPrefix, width, i)
}

func generateUnit(w *spec.World, seed uint64, pop spec.Population, i int, curves map[string]spec.Curve, buckets []time.Time) Unit {
	id := unitID(pop, i)
	// One stream per attribute (TPC-H's dbgen does the same per column), so
	// adding an attribute or a draw never reshuffles the ones that exist, and
	// any unit can be regenerated alone (docs/adr/0004).
	attr := func(name string) *Stream { return NewStream(seed, pop.ID, id, name) }
	weights := make([]float64, len(pop.Personas))
	for j, wp := range pop.Personas {
		weights[j] = wp.Weight
	}
	personaName := pop.Personas[attr("persona").Pick(weights)].Persona
	persona := w.Personas[personaName]
	u := Unit{
		ID: id, Population: pop.ID, Kind: pop.Kind, Provider: pop.CustomerOf, Depth: depthOf(w, pop.CustomerOf),
		Persona: personaName, Volume: map[string][]float64{}, Attempts: map[string][]int{},
	}
	u.HourlyValue = attr("hourly_value").LogNormal(persona.HourlyValue.Median, persona.HourlyValue.Sigma)
	u.Ticket = attr("ticket").LogNormal(persona.Ticket.Median, persona.Ticket.Sigma)
	for _, pt := range pop.Products {
		if pt.Probability >= 1 || attr("product:"+pt.ID).Chance(pt.Probability) {
			u.Products = append(u.Products, pt.ID)
		}
	}
	// One draw per fallback rule, so adding a rule does not reshuffle the
	// others; the first that hits applies.
	for j := range pop.Fallback {
		hit := attr(fmt.Sprintf("fallback:%d", j)).Chance(pop.Fallback[j].Probability)
		if hit && u.Fallback == nil {
			u.Fallback = &pop.Fallback[j]
		}
	}
	curve := curves[persona.Curve]
	provider := w.Party(pop.CustomerOf)
	for _, pid := range u.Products {
		prod := productOf(provider, pid)
		vol := make([]float64, len(buckets))
		att := make([]int, len(buckets))
		// A separate stream per product so products are independent of each
		// other and of how many the unit took.
		ns := NewStream(seed, pop.ID, id, "volume", pid)
		for b, t := range buckets {
			local := t.Add(time.Duration(persona.UTCOffsetHours) * time.Hour)
			shape := curve.Hourly[local.Hour()] * curve.Weekly[weekdayMonday0(local)]
			expected := u.HourlyValue * shape
			if prod.Metric != w.Metric {
				// A count metric: value is the number of requests, which
				// scales with the party's size the same way.
				expected = u.HourlyValue / u.Ticket * shape
			}
			if persona.Noise > 0 {
				expected *= math.Exp(persona.Noise*ns.Normal() - persona.Noise*persona.Noise/2)
			}
			vol[b] = math.Round(expected)
			if prod.Metric == w.Metric {
				att[b] = int(math.Round(vol[b] / u.Ticket))
			} else {
				att[b] = int(vol[b])
			}
			if vol[b] > 0 && att[b] == 0 {
				att[b] = 1
			}
		}
		u.Volume[pid] = vol
		u.Attempts[pid] = att
	}
	return u
}

func productOf(p *spec.Party, id string) spec.Product {
	for _, pr := range p.Products {
		if pr.ID == id {
			return pr
		}
	}
	return spec.Product{}
}

// depthOf counts relationship hops from the observer to a provider's
// customers: a customer of the observer is depth 1. Declared parties are
// not customers of anything yet, so every generated unit is depth 1 today;
// consumers (level 2) will make this a real walk.
func depthOf(w *spec.World, provider string) int {
	if provider == w.Observer {
		return 1
	}
	return 2
}

func weekdayMonday0(t time.Time) int { return (int(t.Weekday()) + 6) % 7 }

func normaliseCurves(in map[string]spec.Curve) map[string]spec.Curve {
	out := map[string]spec.Curve{}
	for name, c := range in {
		out[name] = spec.Curve{Hourly: normalise(c.Hourly), Weekly: normalise(c.Weekly)}
	}
	return out
}

func normalise(xs []float64) []float64 {
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	out := make([]float64, len(xs))
	if sum == 0 {
		return out
	}
	mean := sum / float64(len(xs))
	for i, x := range xs {
		out[i] = x / mean
	}
	return out
}

// lossShare is what the world's mechanics make of a per-attempt failure
// probability for a unit: the share of its intents that are finally lost,
// the share recovered through a fallback, and the mean attempts per intent.
func lossShare(p float64, retries int, fb *spec.Fallback) (lost, recovered, attemptsPerIntent float64) {
	if p <= 0 {
		return 0, 0, 1
	}
	final := math.Pow(p, float64(retries+1))
	attempts := 0.0
	for k := 0; k <= retries; k++ {
		attempts += math.Pow(p, float64(k)) // probability of making attempt k+1
	}
	if fb != nil {
		return final * (1 - fb.Keeps), final * fb.Keeps, attempts
	}
	return final, 0, attempts
}

// hourOutcome is the split of one unit-product-hour under one incident.
// affectedCount and affectedValue are the intents that fell inside that
// incident's window; every loss figure is a share of those, rounded once, so
// a total failure loses exactly what was intended and never a rounding error
// more.
type hourOutcome struct {
	failedCount, recoveredCount int
	failedValue, recoveredValue float64
	affectedCount               int
	affectedValue               float64
	extraAttempts               int // retries beyond the first attempt
}

// hourSplits divides one unit-product-hour among the incidents touching it
// (spec order, same order as incidentsAt) and returns each one's outcome.
// The hour's intents are allocated to the incidents and to the untouched
// remainder jointly, by largest remainder, so the parts never exceed the
// whole however many incidents share the hour; the summary and the log both
// read these same parts and therefore agree.
func (r *Run) hourSplits(u Unit, pid string, b int, incs []*spec.Incident) []hourOutcome {
	n, v := u.Attempts[pid][b], u.Volume[pid][b]
	out := make([]hourOutcome, len(incs))
	if n == 0 || len(incs) == 0 {
		return out
	}
	// Counts: exact shares, floors, then the leftover to the largest
	// remainders. The last element is the untouched remainder of the hour.
	exact := make([]float64, len(incs)+1)
	rest := 1.0
	for i, inc := range incs {
		o := inc.Window.Overlap(r.Buckets[b])
		exact[i] = o * float64(n)
		rest -= o
	}
	exact[len(incs)] = math.Max(rest, 0) * float64(n)
	counts := make([]int, len(exact))
	left := n
	for i, e := range exact {
		counts[i] = int(math.Floor(e + 1e-9))
		left -= counts[i]
	}
	order := make([]int, len(exact))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, c int) bool {
		return exact[order[a]]-math.Floor(exact[order[a]]+1e-9) > exact[order[c]]-math.Floor(exact[order[c]]+1e-9)
	})
	for k := 0; left > 0; k++ {
		counts[order[k%len(order)]]++
		left--
	}
	// Values: floor of each part's share so the untouched remainder is never
	// negative; when nothing in the hour is untouched the residual goes to
	// the last incident so the parts sum to the hour.
	unit := v / float64(n)
	var allocated float64
	for i := range incs {
		out[i].affectedCount = counts[i]
		out[i].affectedValue = math.Floor(float64(counts[i])*unit + 1e-9)
		allocated += out[i].affectedValue
	}
	if counts[len(incs)] == 0 {
		out[len(incs)-1].affectedValue += v - allocated
	}
	prod := productOf(r.World.Party(u.Provider), pid)
	persona := r.World.Personas[u.Persona]
	for i, inc := range incs {
		h := &out[i]
		p := r.impairment(inc)[prod.Entry]
		if p == 0 || h.affectedCount == 0 {
			continue
		}
		lost, rec, perIntent := lossShare(p, persona.Retries, u.Fallback)
		affected := float64(h.affectedCount)
		h.failedCount = int(math.Round(affected * lost))
		h.recoveredCount = int(math.Round(affected * rec))
		if h.failedCount+h.recoveredCount > h.affectedCount {
			h.failedCount = h.affectedCount - h.recoveredCount
		}
		h.failedValue = math.Round(float64(h.failedCount) * unit)
		h.recoveredValue = math.Round(float64(h.recoveredCount) * unit)
		if lost+rec >= 1 { // total loss: no rounding gap between lost and intended
			h.failedValue = h.affectedValue - h.recoveredValue
		}
		if h.failedValue+h.recoveredValue > h.affectedValue {
			h.failedValue = h.affectedValue - h.recoveredValue
		}
		h.extraAttempts = int(math.Round(affected * (perIntent - 1)))
	}
	return out
}

// impairment memoises Impair per incident.
func (r *Run) impairment(inc *spec.Incident) map[string]float64 {
	if r.impairments == nil {
		r.impairments = map[string]map[string]float64{}
	}
	if m, ok := r.impairments[inc.ID]; ok {
		return m
	}
	m := Impair(r.World, inc.Fault)
	r.impairments[inc.ID] = m
	return m
}

// incidentsAt returns every incident whose window touches the hour, in spec
// order. Validate forbids overlapping windows, so their shares of the hour
// are disjoint and their losses add.
func (r *Run) incidentsAt(b int) []*spec.Incident {
	var out []*spec.Incident
	for i := range r.World.Incidents {
		if r.World.Incidents[i].Window.Overlap(r.Buckets[b]) > 0 {
			out = append(out, &r.World.Incidents[i])
		}
	}
	return out
}

func (r *Run) truthFor(inc spec.Incident) {
	impair := r.impairment(&inc)
	s := truth.Summary{
		Incident: inc.ID, Title: inc.Title, Window: [2]time.Time{inc.Window.Start, inc.Window.End},
		TimeMode: TimeMode, Impairment: impair,
	}
	depth := map[int]*truth.DepthTotal{}
	for _, u := range r.Units {
		dt := depth[u.Depth]
		if dt == nil {
			dt = &truth.DepthTotal{Depth: u.Depth, Lost: map[string]float64{}}
			depth[u.Depth] = dt
		}
		dt.Parties++
		anyLoss := false
		for _, pid := range u.Products {
			prod := productOf(r.World.Party(u.Provider), pid)
			us := truth.UnitSummary{Party: u.ID, Depth: u.Depth, Product: pid, Metric: prod.Metric}
			for b := range r.Buckets {
				incs := r.incidentsAt(b)
				idx := -1
				for i, c := range incs {
					if c.ID == inc.ID {
						idx = i
					}
				}
				if idx < 0 {
					continue
				}
				h := r.hourSplits(u, pid, b, incs)[idx]
				us.Intended += h.affectedValue
				us.Lost += h.failedValue
				us.Recovered += h.recoveredValue
				us.Attempts += h.affectedCount + h.extraAttempts
				us.Failed += h.failedCount
			}
			if us.Lost > 0 {
				anyLoss = true
			}
			dt.Lost[prod.Metric] += us.Lost
			s.Units = append(s.Units, us)
		}
		if anyLoss {
			dt.Affected++
		}
	}
	depths := make([]int, 0, len(depth))
	for d := range depth {
		depths = append(depths, d)
	}
	sort.Ints(depths)
	for _, d := range depths {
		s.ByDepth = append(s.ByDepth, *depth[d])
	}
	r.Truth = append(r.Truth, s)
}

// records writes the level-0 truth log: per unit, product and hour, one
// record per outcome that occurred, per incident where one applies.
func (r *Run) records() []truth.Record {
	var out []truth.Record
	for b, t := range r.Buckets {
		incs := r.incidentsAt(b)
		for _, u := range r.Units {
			full := r.World.Personas[u.Persona].Retries + 1
			for _, pid := range u.Products {
				prod := productOf(r.World.Party(u.Provider), pid)
				n, v := u.Attempts[pid][b], u.Volume[pid][b]
				okCount, okValue, okAttempts := n, v, n
				var failed []truth.Record
				for i, h := range r.hourSplits(u, pid, b, incs) {
					// Every given-up or recovered intent used all its
					// attempts; the rest of the hour's attempts belong to the
					// intents that got through, retries included.
					failedAttempts := h.failedCount * full
					recoveredAttempts := h.recoveredCount * full
					okCount -= h.failedCount + h.recoveredCount
					okValue -= h.failedValue + h.recoveredValue
					okAttempts += h.extraAttempts - (failedAttempts - h.failedCount) - (recoveredAttempts - h.recoveredCount) - h.failedCount - h.recoveredCount
					if h.recoveredCount > 0 {
						failed = append(failed, truth.Record{T: t, Party: u.ID, Kind: pid, Metric: prod.Metric, Count: h.recoveredCount, Value: h.recoveredValue, Outcome: truth.OutcomeRecovered,
							Attempts: recoveredAttempts, Incident: incs[i].ID})
					}
					if h.failedCount > 0 {
						failed = append(failed, truth.Record{T: t, Party: u.ID, Kind: pid, Metric: prod.Metric, Count: h.failedCount, Value: h.failedValue, Outcome: truth.OutcomeFailed,
							Attempts: failedAttempts, GaveUp: true, Incident: incs[i].ID})
					}
				}
				if okAttempts < okCount {
					okAttempts = okCount
				}
				if okCount > 0 {
					out = append(out, truth.Record{T: t, Party: u.ID, Kind: pid, Metric: prod.Metric, Count: okCount, Value: okValue, Outcome: truth.OutcomeOK, Attempts: okAttempts})
				}
				out = append(out, failed...)
			}
		}
	}
	return out
}
