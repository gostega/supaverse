package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/gostega/supaverse/export"
	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/internal/version"
	"github.com/gostega/supaverse/spec"
)

type sysRow struct {
	ID, Name, Category, Owner, Party string
	Boundary                         bool
}

type edgeRow struct {
	From, On, Kind string
	Loss           float64  // per attempt, the world's mechanics
	Key            *float64 // registers/ impact_factor: value lost after retries
	Present        bool     // the edge is in observed/
	Obs            *float64 // observed/ impact_factor; nil means not measured
	Notes          string
}

type unitRow struct {
	ID, Persona string
	Retries     int
	Keeps       float64 // share of failing volume a fallback keeps; 0 means none
	Products    []string
	Vol         map[string][]float64
	Provisioned bool // observed usage comes from a config flag only
}

type incRow struct {
	ID, Title, Kind, Target, By, Mechanism string
	Severity                               float64
	Start, End, ObsStart, ObsEnd           string
	Impair                                 map[string]float64 // register id -> per-attempt failing fraction
	Lost, Rec                              map[string][]float64
	Intended                               map[string]float64
}

type prodRow struct{ ID, Name, Entry, Metric string }

// dumpAll returns one JSON file per world that has customers, plus index.json
// naming them. An estate-only world has nothing to replay and is left out.
func dumpAll(dir string) (map[string][]byte, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	type entry struct {
		Name  string `json:"name"`
		Title string `json:"title"`
	}
	index := []entry{}
	out := map[string][]byte{}
	from := map[string]string{} // world name to the file it came from
	for _, p := range paths {
		w, err := spec.Load(p)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		if first, ok := from[w.Name]; ok {
			return nil, fmt.Errorf("%s: the name %q is already used by %s", p, w.Name, first)
		}
		from[w.Name] = p
		if len(w.Populations) == 0 {
			continue
		}
		if w.Name == "city" || w.Name == "index" {
			return nil, fmt.Errorf("%s: a world cannot be called %q here: data/%s.json is the page's own file", p, w.Name, w.Name)
		}
		b, err := dump(w)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		out[w.Name+".json"] = b
		index = append(index, entry{w.Name, w.Party(w.Observer).Name})
	}
	if len(index) == 0 {
		return nil, fmt.Errorf("no world with customers in %s; run from the repository root or pass -specs", dir)
	}
	b, err := json.Marshal(index)
	if err != nil {
		return nil, err
	}
	out["index.json"] = b
	return out, nil
}

func dump(w *spec.World) ([]byte, error) {
	run, err := gen.Generate(w, w.Seed)
	if err != nil {
		return nil, err
	}
	regs, incs, err := export.Build(run)
	if err != nil {
		return nil, err
	}
	obsRegs, obsIncs, applied, err := export.Degrade(w, run.Seed, regs, incs)
	if err != nil {
		return nil, err
	}
	key, _, err := export.Harness(run, incs, obsIncs)
	if err != nil {
		return nil, err
	}
	mech := map[string]string{}
	for _, h := range key {
		mech[h.ID] = h.Mechanism
	}
	id := func(ref string) string { return export.ServiceID(w.Observer, ref) }

	systems := []sysRow{}
	edges := []edgeRow{}
	keyF, obsF, obsP := map[string]*float64{}, map[string]*float64{}, map[string]bool{}
	for _, d := range regs.Dependencies {
		keyF[export.EdgeID(d)] = d.ImpactFactor
	}
	for _, d := range obsRegs.Dependencies {
		obsP[export.EdgeID(d)] = true
		obsF[export.EdgeID(d)] = d.ImpactFactor
	}
	seen := map[string]string{}
	for _, p := range w.Parties {
		for _, s := range p.Systems {
			r := id(p.ID + "/" + s.ID)
			if other, ok := seen[r]; ok {
				return nil, fmt.Errorf("systems %s and %s/%s are both called %q in the registers; rename one", other, p.ID, s.ID, r)
			}
			seen[r] = p.ID + "/" + s.ID
			systems = append(systems, sysRow{ID: r, Name: s.Name, Category: s.Category, Owner: s.Owner, Party: p.ID, Boundary: p.ID != w.Observer})
		}
		for _, d := range p.Dependencies {
			e := edgeRow{From: id(d.From), On: id(d.On), Kind: d.Kind, Loss: d.Loss, Notes: d.Notes}
			k := e.From + "->" + e.On
			e.Key, e.Present, e.Obs = keyF[k], obsP[k], obsF[k]
			edges = append(edges, e)
		}
	}

	prov := map[string]bool{}
	for _, u := range obsRegs.Usage {
		if u.Confidence == "provisioned" {
			prov[u.ExposureUnitID] = true
		}
	}
	// A product id is unique only within its party, so one that is not the
	// observer's carries its party's name.
	prodID := func(party, pid string) string {
		if party == w.Observer {
			return pid
		}
		return party + "/" + pid
	}
	units := []unitRow{}
	for _, u := range run.Units {
		x := unitRow{ID: u.ID, Persona: u.Persona, Retries: w.Personas[u.Persona].Retries, Products: []string{}, Vol: map[string][]float64{}, Provisioned: prov[u.ID]}
		if u.Fallback != nil {
			x.Keeps = u.Fallback.Keeps
		}
		for _, pid := range u.Products {
			x.Products = append(x.Products, prodID(u.Provider, pid))
			x.Vol[prodID(u.Provider, pid)] = u.Volume[pid]
		}
		units = append(units, x)
	}

	bucket := map[time.Time]int{}
	for i, t := range run.Buckets {
		bucket[t] = i
	}
	out := []incRow{}
	for i, si := range w.Incidents {
		x := incRow{ID: si.ID, Title: si.Title, Kind: si.Fault.Kind, Target: id(si.Fault.Target), Severity: si.Fault.Severity, Mechanism: mech[si.ID],
			Start: incs[i].Window.Start, End: incs[i].Window.End, ObsStart: obsIncs[i].Window.Start, ObsEnd: obsIncs[i].Window.End,
			Impair: map[string]float64{}, Lost: map[string][]float64{}, Rec: map[string][]float64{}, Intended: map[string]float64{}}
		if si.Fault.By != "" {
			x.By = id(si.Fault.By)
		}
		if si.Fault.Kind != spec.FaultDegrade {
			x.Severity = 1
		}
		for ref, f := range gen.Impair(w, si.Fault) {
			x.Impair[id(ref)] = f
		}
		for _, s := range run.Truth {
			if s.Incident != si.ID {
				continue
			}
			for _, us := range s.Units {
				if us.Metric == w.Metric {
					x.Intended[us.Party] += us.Intended
				}
			}
		}
		for _, r := range run.Records {
			if r.Incident != si.ID || r.Metric != w.Metric {
				continue
			}
			var m map[string][]float64
			switch r.Outcome {
			case "failed":
				m = x.Lost
			case "recovered":
				m = x.Rec
			default:
				continue
			}
			if m[r.Party] == nil {
				m[r.Party] = make([]float64, len(run.Buckets))
			}
			m[r.Party][bucket[r.T]] += r.Value
		}
		out = append(out, x)
	}

	obs := w.Party(w.Observer)
	prods := []prodRow{}
	for _, p := range w.Parties {
		for _, pr := range p.Products {
			prods = append(prods, prodRow{prodID(p.ID, pr.ID), pr.Name, id(pr.Entry), pr.Metric})
		}
	}
	if applied == nil { // the page maps over this, so never null
		applied = []export.Applied{}
	}
	personas := map[string]any{}
	for n, p := range w.Personas {
		personas[n] = map[string]any{"title": p.Title, "retries": p.Retries, "utc": p.UTCOffsetHours}
	}
	return json.Marshal(map[string]any{
		"world": map[string]any{"name": w.Name, "title": strings.TrimSpace(w.Title), "seed": run.Seed, "version": version.Version,
			"start": w.Horizon.Start.UTC().Format(time.RFC3339), "hours": w.Horizon.Hours, "bucket_hours": w.Horizon.Bucket(),
			"metric": w.Metric, "observer": w.Observer, "observer_name": obs.Name},
		"systems": systems, "edges": edges, "products": prods, "personas": personas, "units": units,
		"incidents": out, "degradations": applied,
	})
}
