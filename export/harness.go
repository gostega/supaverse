package export

import (
	"fmt"
	"sort"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/spec"
	"github.com/gostega/supaverse/truth"
)

// HarnessIncident is one row of incidents.json, the input to blast-radius's
// backtest harness (schema/blastradius/incidents.schema.json): the service
// that broke as the registers name it, the window, the mechanism, and what
// actually happened per exposure unit. The harness runs retrospective
// exposure over the registers beside it and scores the result against
// Actual.
type HarnessIncident struct {
	ID              string `json:"id"`
	ImpairedService string `json:"impaired_service"`
	WindowStart     string `json:"window_start"`
	WindowEnd       string `json:"window_end"`
	// Severity is the fraction of the impaired service's own function lost,
	// measured as value lost after retries (ADR 0007). Omitted for a stop or
	// a starve, which the schema reads as 1 (a total outage).
	Severity  float64       `json:"severity,omitempty"`
	Mechanism string        `json:"mechanism"`
	Actual    HarnessActual `json:"actual"`
	Notes     string        `json:"notes,omitempty"`
}

// HarnessActual is the truth in the harness's shape: lost volume per
// exposure unit in one metric. Units with no loss are listed as 0, which the
// schema allows and which says so explicitly.
type HarnessActual struct {
	Metric string             `json:"metric"`
	Units  map[string]float64 `json:"units"`
	Source string             `json:"source,omitempty"`
}

// Harness builds incidents.json rows for both sides of a bundle: the answer
// key (true windows) and the observed copy (the windows as the organisation
// recorded them, after degradations). Actual is the same truth on both
// sides; only the window differs, because the truth of what was lost does
// not depend on what anyone wrote down.
func Harness(run *gen.Run, incidents, observed []Incident) (key, obs []HarnessIncident, err error) {
	w := run.World
	m := newMeter(run)
	byID := map[string]*truth.Summary{}
	for i := range run.Truth {
		byID[run.Truth[i].Incident] = &run.Truth[i]
	}
	for i, inc := range incidents {
		if inc.Service == "" {
			// A fault the observer's registers cannot name is not a harness
			// incident: there is no service to query. The truth still records
			// it (truth/<id>.summary.json).
			continue
		}
		var specInc spec.Incident
		for _, si := range w.Incidents {
			if si.ID == inc.ID {
				specInc = si
			}
		}
		sev, err := degradeSeverity(m, w, specInc.Fault)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", inc.ID, err)
		}
		row := HarnessIncident{
			ID: inc.ID, ImpairedService: inc.Service, Mechanism: mechanism(w, specInc, inc),
			Severity: sev,
			Actual:   HarnessActual{Metric: w.Metric, Units: map[string]float64{}, Source: "supaverse truth log, level 0 (computed)"},
			Notes:    inc.Title,
		}
		if t := byID[inc.ID]; t != nil {
			for _, us := range t.Units {
				if us.Depth > w.Depth || us.Metric != w.Metric {
					continue
				}
				row.Actual.Units[us.Party] += us.Lost
			}
		}
		k := row
		k.WindowStart, k.WindowEnd = inc.Window.Start, inc.Window.End
		o := row
		o.Actual.Units = make(map[string]float64, len(row.Actual.Units))
		for party, lost := range row.Actual.Units {
			o.Actual.Units[party] = lost
		}
		o.WindowStart, o.WindowEnd = observed[i].Window.Start, observed[i].Window.End
		if o.WindowStart != k.WindowStart {
			o.Notes = inc.Title + ". Window as recorded by the organisation; see observed/degradations.json."
		}
		key = append(key, k)
		obs = append(obs, o)
	}
	return key, obs, nil
}

// CheckTolerance refuses a tolerance the world cannot meet: more incidents
// than produce a harness row, or a mechanism no row exercises. Those are
// claims about the world, and a bundle that fails by construction would
// otherwise be reported as a finding about the estimator. A zero field means
// the harness's default and is not checked.
func CheckTolerance(b *spec.Backtest, rows []HarnessIncident) error {
	if b == nil {
		return nil
	}
	if b.MinIncidents > len(rows) {
		return fmt.Errorf("backtest.min_incidents is %d but only %d incident(s) reach the observer's registers", b.MinIncidents, len(rows))
	}
	covered := map[string]bool{}
	for _, r := range rows {
		covered[r.Mechanism] = true
	}
	for _, m := range b.RequiredMechanisms {
		if !covered[m] {
			return fmt.Errorf("backtest.required_mechanisms names %q but no incident exercises it", m)
		}
	}
	return nil
}

// degradeSeverity is a partial degrade's severity as a post-incident review
// would measure it at the target: the value-weighted share of value lost
// after retries (ADR 0007), not the per-attempt share the spec declares. A
// stop or a starve is total and returns 0 so the field is omitted, which the
// schema reads as 1.
func degradeSeverity(m *meter, w *spec.World, f spec.Fault) (float64, error) {
	if f.Kind == spec.FaultDegrade && f.Severity > 0 && f.Severity < 1 {
		return m.fraction(w, f.Target, f.Severity)
	}
	return 0, nil
}

// mechanism names the failure mechanism in the harness's vocabulary. The
// spec may say; otherwise it is read off the fault and the graph: a starve
// is shared_infrastructure; a fault beyond the observer's boundary is
// boundary; a fault that reaches the entry systems only partly (a soft edge
// or a degrade) is partial; a total failure of a system the customers enter
// at directly is single_hop; any other total failure is total.
func mechanism(w *spec.World, si spec.Incident, inc Incident) string {
	if si.Mechanism != "" {
		return si.Mechanism
	}
	if si.Fault.Kind == spec.FaultStarve {
		return "shared_infrastructure"
	}
	if party, _ := spec.Ref(si.Fault.Target); party != w.Observer {
		return "boundary"
	}
	obs := w.Party(w.Observer)
	entries := map[string]bool{}
	for _, pr := range obs.Products {
		entries[ServiceID(w.Observer, pr.Entry)] = true
	}
	ids := make([]string, 0, len(inc.Impaired))
	for id := range inc.Impaired {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if entries[id] && inc.Impaired[id] < 1 {
			return "partial"
		}
	}
	if entries[inc.Service] {
		return "single_hop"
	}
	return "total"
}
