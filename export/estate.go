package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/internal/version"
	"github.com/gostega/supaverse/spec"
)

// EstateVersion is the estate.json format version (docs/estate.md).
const EstateVersion = 1

// Estate is estate.json: one organisation's systems as a monitoring tool
// sees them (nodes), the journeys its users take through them (paths), the
// state each system's own reporter would report over the horizon
// (schedule), and which journeys really suffered (truth, the answer key).
type Estate struct {
	EstateVersion    int            `json:"estate_version"`
	World            string         `json:"world"`
	Seed             uint64         `json:"seed"`
	SupaverseVersion string         `json:"supaverse_version"`
	Horizon          EstateHorizon  `json:"horizon"`
	Nodes            []EstateNode   `json:"nodes"`
	Paths            []EstatePath   `json:"paths"`
	Schedule         []EstateChange `json:"schedule"`
	Truth            []EstateTruth  `json:"truth"`
}

type EstateHorizon struct {
	Start string `json:"start"`
	Hours int    `json:"hours"`
}

type EstateNode struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	ConfigID    string     `json:"config_id,omitempty"`
	Host        string     `json:"host,omitempty"`
	Address     string     `json:"address,omitempty"`
	Rule        EstateRule `json:"rule"`
	ExpectEvery int        `json:"expect_every"`
}

type EstateRule struct {
	DownAt     float64  `json:"down_at"`
	DegradedAt *float64 `json:"degraded_at"`
}

type EstatePath struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Spine     []string `json:"spine"`
	Substrate []string `json:"substrate"`
}

type EstateChange struct {
	T     string `json:"t"`
	Node  string `json:"node"`
	State string `json:"state"`
}

type EstateTruth struct {
	ID            string   `json:"id"`
	WindowStart   string   `json:"window_start"`
	WindowEnd     string   `json:"window_end"`
	Failed        []string `json:"failed"`
	PathsImpaired []string `json:"paths_impaired"`
}

func utc(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// BuildEstate maps a generated run onto the estate shape: the observer
// party's systems are the nodes, each of its products is a path, and the
// truth is the run's own propagation (gen.Impair through the world's edges,
// loss included) judged against each entry system's declared rule.
func BuildEstate(run *gen.Run) (*Estate, error) {
	w := run.World
	p := w.Party(w.Observer)
	if p == nil {
		return nil, fmt.Errorf("observer %q is not a declared party", w.Observer)
	}
	ix := w.Index()
	order := map[string]int{} // qualified ref -> spec order within the party
	e := &Estate{
		EstateVersion: EstateVersion, World: w.Name, Seed: run.Seed, SupaverseVersion: version.Version,
		Horizon:  EstateHorizon{Start: utc(w.Horizon.Start), Hours: w.Horizon.Hours},
		Nodes:    []EstateNode{},
		Paths:    []EstatePath{},
		Schedule: []EstateChange{},
		Truth:    []EstateTruth{},
	}
	for i, s := range p.Systems {
		ref := p.ID + "/" + s.ID
		order[ref] = i
		if s.Rule == nil {
			return nil, fmt.Errorf("system %q declares no rule; an estate's reporters decide down and degraded, so every system needs rule.down_at", ref)
		}
		if s.ExpectEvery <= 0 {
			return nil, fmt.Errorf("system %q declares no expect_every", ref)
		}
		e.Nodes = append(e.Nodes, EstateNode{
			ID: s.ID, Name: s.Name, ConfigID: s.ConfigID, Host: s.Host, Address: s.Address,
			Rule: EstateRule{DownAt: s.Rule.DownAt, DegradedAt: s.Rule.DegradedAt}, ExpectEvery: s.ExpectEvery,
		})
	}

	for _, pr := range p.Products {
		spine, substrate, err := estatePath(w, pr.Entry, order)
		if err != nil {
			return nil, fmt.Errorf("product %q: %w", pr.ID, err)
		}
		e.Paths = append(e.Paths, EstatePath{ID: pr.ID, Name: pr.Name, Spine: spine, Substrate: substrate})
	}

	// The schedule: each system's own fault only, as its reporter sees it.
	// Every boundary of a window on a system is a moment its state may
	// change; evaluate the state there and keep the changes.
	own := func(ref string, t time.Time) string {
		for _, inc := range w.Incidents {
			if inc.Fault.Target != ref || t.Before(inc.Window.Start) || !t.Before(inc.Window.End) {
				continue
			}
			return ix.Systems[ref].Rule.State(faultFraction(inc.Fault))
		}
		return spec.StateUp
	}
	for _, s := range p.Systems {
		ref := p.ID + "/" + s.ID
		var ts []time.Time
		for _, inc := range w.Incidents {
			if inc.Fault.Target == ref {
				ts = append(ts, inc.Window.Start, inc.Window.End)
			}
		}
		sort.Slice(ts, func(i, j int) bool { return ts[i].Before(ts[j]) })
		prev := spec.StateUp
		for i, t := range ts {
			if i > 0 && t.Equal(ts[i-1]) {
				continue
			}
			if st := own(ref, t); st != prev {
				e.Schedule = append(e.Schedule, EstateChange{T: utc(t), Node: s.ID, State: st})
				prev = st
			}
		}
	}
	sort.SliceStable(e.Schedule, func(i, j int) bool {
		if e.Schedule[i].T != e.Schedule[j].T {
			return e.Schedule[i].T < e.Schedule[j].T
		}
		return e.Schedule[i].Node < e.Schedule[j].Node
	})

	// The answer key, from the run's truth: the impairment the generator
	// reached at each product's entry system.
	impairment := map[string]map[string]float64{}
	for _, s := range run.Truth {
		impairment[s.Incident] = s.Impairment
	}
	for _, inc := range w.Incidents {
		imp, ok := impairment[inc.ID]
		if !ok {
			return nil, fmt.Errorf("incident %q has no truth in the run", inc.ID)
		}
		tr := EstateTruth{ID: inc.ID, WindowStart: utc(inc.Window.Start), WindowEnd: utc(inc.Window.End), Failed: []string{}, PathsImpaired: []string{}}
		if ix.SystemParty[inc.Fault.Target] == p.ID {
			if ix.Systems[inc.Fault.Target].Rule.State(faultFraction(inc.Fault)) != spec.StateUp {
				_, sys := spec.Ref(inc.Fault.Target)
				tr.Failed = append(tr.Failed, sys)
			}
		}
		for _, pr := range p.Products {
			if imp[pr.Entry] >= ix.Systems[pr.Entry].Rule.DownAt {
				tr.PathsImpaired = append(tr.PathsImpaired, pr.ID)
			}
		}
		e.Truth = append(e.Truth, tr)
	}
	sort.SliceStable(e.Truth, func(i, j int) bool {
		if e.Truth[i].WindowStart != e.Truth[j].WindowStart {
			return e.Truth[i].WindowStart < e.Truth[j].WindowStart
		}
		return e.Truth[i].ID < e.Truth[j].ID
	})
	return e, nil
}

// faultFraction is the fraction of the target's own requests a fault fails:
// a stop or a starve fails all of them, a degrade its declared severity.
func faultFraction(f spec.Fault) float64 {
	if f.Kind == spec.FaultDegrade {
		return f.Severity
	}
	return 1
}

// estatePath is a product's spine and substrate. The spine is the entry and
// everything it reaches through service_call, auth and data edges, in
// topological order (a system before what it calls; ties in spec order).
// The substrate is what the spine reaches through shared_infrastructure
// edges, and everything that in turn needs, less the spine, in spec order.
// An edge's loss plays no part: the estate has no partial edges.
func estatePath(w *spec.World, entry string, order map[string]int) (spine, substrate []string, err error) {
	byFrom := map[string][]spec.Dependency{}
	for _, d := range w.AllDependencies() {
		byFrom[d.From] = append(byFrom[d.From], d)
	}
	inSpine := map[string]bool{entry: true}
	queue := []string{entry}
	for len(queue) > 0 {
		ref := queue[0]
		queue = queue[1:]
		for _, d := range byFrom[ref] {
			if d.Kind != "shared_infrastructure" && !inSpine[d.On] {
				inSpine[d.On] = true
				queue = append(queue, d.On)
			}
		}
	}
	var under []string
	reached := map[string]bool{}
	for ref := range inSpine {
		for _, d := range byFrom[ref] {
			if d.Kind == "shared_infrastructure" && !reached[d.On] {
				reached[d.On] = true
				under = append(under, d.On)
			}
		}
	}
	for len(under) > 0 {
		ref := under[0]
		under = under[1:]
		for _, d := range byFrom[ref] {
			if !reached[d.On] {
				reached[d.On] = true
				under = append(under, d.On)
			}
		}
	}
	for ref := range inSpine {
		if _, ok := order[ref]; !ok {
			return nil, nil, fmt.Errorf("reaches %q, beyond the observer; an estate is one organisation's systems", ref)
		}
	}
	for ref := range reached {
		if _, ok := order[ref]; !ok {
			return nil, nil, fmt.Errorf("reaches %q, beyond the observer; an estate is one organisation's systems", ref)
		}
	}

	// Kahn's algorithm over the spine's own edges, smallest spec index first.
	indeg := map[string]int{}
	for ref := range inSpine {
		for _, d := range byFrom[ref] {
			if d.Kind != "shared_infrastructure" {
				indeg[d.On]++
			}
		}
	}
	var ready []string
	for ref := range inSpine {
		if indeg[ref] == 0 {
			ready = append(ready, ref)
		}
	}
	for len(ready) > 0 {
		sort.Slice(ready, func(i, j int) bool { return order[ready[i]] < order[ready[j]] })
		ref := ready[0]
		ready = ready[1:]
		_, sys := spec.Ref(ref)
		spine = append(spine, sys)
		for _, d := range byFrom[ref] {
			if d.Kind == "shared_infrastructure" {
				continue
			}
			if indeg[d.On]--; indeg[d.On] == 0 {
				ready = append(ready, d.On)
			}
		}
	}
	if len(spine) != len(inSpine) {
		return nil, nil, fmt.Errorf("the dependencies from %q form a cycle; a spine is a chain", entry)
	}
	if _, first := spec.Ref(entry); spine[0] != first {
		return nil, nil, fmt.Errorf("a system the path reaches also calls its entry %q; the entry must head the chain", entry)
	}
	var subs []string
	for ref := range reached {
		if !inSpine[ref] {
			subs = append(subs, ref)
		}
	}
	sort.Slice(subs, func(i, j int) bool { return order[subs[i]] < order[subs[j]] })
	substrate = []string{}
	for _, ref := range subs {
		_, sys := spec.Ref(ref)
		substrate = append(substrate, sys)
	}
	return spine, substrate, nil
}

// MarshalEstate is the file's bytes: indented JSON with a trailing newline,
// byte-identical for the same world, seed and version.
func MarshalEstate(e *Estate) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(e); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteEstate builds and writes estate.json.
func WriteEstate(run *gen.Run, path string) error {
	e, err := BuildEstate(run)
	if err != nil {
		return err
	}
	data, err := MarshalEstate(e)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
