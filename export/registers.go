// Package export writes a world run as a bundle (docs/bundle.md): the
// registers a consumer reads, the degraded copy it is tested on, the
// incidents, and the truth. The observer and depth decide who the customers
// are; nothing else about the consumer is known here.
package export

import (
	"fmt"
	"sort"
	"time"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/spec"
)

// Register rows in blast-radius's shape (export/schema/blastradius). Field
// order is the JSON order; pointers are optional fields a degradation may
// remove.

type ServiceRow struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Category           string `json:"category"`
	IsExternalBoundary bool   `json:"is_external_boundary,omitempty"`
	Owner              string `json:"owner,omitempty"`
	Source             string `json:"source"`
	Notes              string `json:"notes,omitempty"`
}

type DependencyRow struct {
	ServiceID      string   `json:"service_id"`
	DependsOnID    string   `json:"depends_on_id"`
	Kind           string   `json:"kind"`
	ImpactFactor   *float64 `json:"impact_factor,omitempty"`
	Source         string   `json:"source"`
	Confidence     string   `json:"confidence"`
	LastVerifiedAt string   `json:"last_verified_at"`
	Notes          string   `json:"notes,omitempty"`
}

type UsageRow struct {
	ExposureUnitID string   `json:"exposure_unit_id"`
	ServiceID      string   `json:"service_id"`
	Confidence     string   `json:"confidence"`
	Source         string   `json:"source"`
	LastVerifiedAt string   `json:"last_verified_at"`
	ImpactFactor   *float64 `json:"impact_factor,omitempty"`
	Notes          string   `json:"notes,omitempty"`
}

type VolumeRow struct {
	ExposureUnitID string  `json:"exposure_unit_id"`
	Metric         string  `json:"metric"`
	Value          float64 `json:"value"`
	PeriodStart    string  `json:"period_start"`
	PeriodEnd      string  `json:"period_end"`
	Scope          string  `json:"scope"`
	Source         string  `json:"source"`
}

type ProcessRow struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	StatedTier         int      `json:"stated_tier"`
	DependsOn          []string `json:"depends_on"`
	FrameworkReference string   `json:"framework_reference,omitempty"`
	Source             string   `json:"source"`
}

type StatedTierRow struct {
	ServiceID  string `json:"service_id"`
	StatedTier int    `json:"stated_tier"`
	Source     string `json:"source"`
}

// Registers is the set of register files. File names are blast-radius's.
type Registers struct {
	Services     []ServiceRow    `file:"services.json"`
	Dependencies []DependencyRow `file:"service_dependencies.json"`
	Usage        []UsageRow      `file:"exposure_unit_usage.json"`
	Volume       []VolumeRow     `file:"exposure_unit_volume.json"`
	Processes    []ProcessRow    `file:"critical_processes.json"`
	StatedTiers  []StatedTierRow `file:"stated_service_tiers.json"`
}

// Incident is incidents/<id>.json: what was injected, as the observer's
// registers name it, plus the world's impairment so a reader can see how far
// the fault reached without opening the truth.
type Incident struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Fault    spec.Fault `json:"fault"`
	Window   Window     `json:"window"`
	TimeMode string     `json:"time_mode"`
	// Impaired is the register id of every service of the observer's that
	// fails some requests, with the fraction. The one to pass to a consumer
	// as "the service that broke" is Service: the fault's target when the
	// observer owns it, else the boundary node it is reached through.
	Service  string             `json:"service"`
	Impaired map[string]float64 `json:"impaired"`
}

// Window is a UTC window in a file.
type Window struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// ServiceID maps a fully qualified system reference to the id it has in the
// observer's registers: bare for the observer's own systems, "<party>.<system>"
// for anything beyond its boundary.
func ServiceID(observer, ref string) string {
	party, sys := spec.Ref(ref)
	if party == observer {
		return sys
	}
	return party + "." + sys
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// Build makes the answer-key registers for the run's observer and depth.
func Build(run *gen.Run) (*Registers, []Incident, error) {
	w := run.World
	obs := w.Party(w.Observer)
	if obs == nil {
		return nil, nil, fmt.Errorf("observer %q not found", w.Observer)
	}
	ix := w.Index()
	verified := ts(w.Horizon.Start)
	regs := &Registers{}
	m := newMeter(run)

	for _, s := range obs.Systems {
		regs.Services = append(regs.Services, ServiceRow{
			ID: s.ID, Name: s.Name, Category: s.Category, Owner: s.Owner, Source: "adapter_query",
		})
	}
	// Foreign systems the observer depends on are boundary nodes: present so
	// a traversal can reach them, with no outgoing edges by construction.
	boundary := map[string]bool{}
	for _, d := range obs.Dependencies {
		if party, _ := spec.Ref(d.On); party != obs.ID && !boundary[d.On] {
			boundary[d.On] = true
			sys := ix.Systems[d.On]
			owner := ix.Parties[party]
			regs.Services = append(regs.Services, ServiceRow{
				ID: ServiceID(obs.ID, d.On), Name: owner.Name + ": " + sys.Name, Category: "third_party",
				IsExternalBoundary: true, Source: "manual",
				Notes: "Beyond " + obs.Name + "'s boundary. No outgoing edges by construction.",
			})
		}
	}
	for _, d := range obs.Dependencies {
		// The world's measured outcome through this edge, after retries: what
		// a post-incident review would record (ADR 0007). The spec's per-attempt
		// loss stays in world.yaml.
		loss, err := m.fraction(w, d.From, d.Loss)
		if err != nil {
			return nil, nil, fmt.Errorf("dependency %s -> %s: %w", d.From, d.On, err)
		}
		regs.Dependencies = append(regs.Dependencies, DependencyRow{
			ServiceID: ServiceID(obs.ID, d.From), DependsOnID: ServiceID(obs.ID, d.On), Kind: d.Kind,
			ImpactFactor: &loss, Source: "observed_traffic", Confidence: "observed", LastVerifiedAt: verified, Notes: d.Notes,
		})
	}

	for _, u := range run.Units {
		if u.Depth > w.Depth {
			continue
		}
		provider := w.Party(u.Provider)
		for _, pid := range u.Products {
			prod := productOf(provider, pid)
			row := UsageRow{
				ExposureUnitID: u.ID, ServiceID: ServiceID(obs.ID, prod.Entry), Confidence: "observed",
				Source: "observed_traffic", LastVerifiedAt: verified,
			}
			if u.Fallback != nil {
				f := 1 - u.Fallback.Keeps
				row.ImpactFactor = &f
				row.Notes = u.Fallback.Note
			}
			regs.Usage = append(regs.Usage, row)
			// Volume rows at the world's bucket length (horizon.bucket_hours);
			// the hourly series underneath is what the truth is computed on.
			bh := w.Horizon.Bucket()
			for b := 0; b < len(run.Buckets); b += bh {
				var v float64
				for h := b; h < b+bh && h < len(run.Buckets); h++ {
					v += u.Volume[pid][h]
				}
				t := run.Buckets[b]
				regs.Volume = append(regs.Volume, VolumeRow{
					ExposureUnitID: u.ID, Metric: prod.Metric, Value: v,
					PeriodStart: ts(t), PeriodEnd: ts(t.Add(time.Duration(bh) * time.Hour)), Scope: "owned", Source: "adapter_query",
				})
			}
		}
	}

	for _, pc := range obs.Processes {
		deps := make([]string, len(pc.DependsOn))
		for i, ref := range pc.DependsOn {
			deps[i] = ServiceID(obs.ID, ref)
		}
		regs.Processes = append(regs.Processes, ProcessRow{
			ID: pc.ID, Name: pc.Name, StatedTier: pc.Tier, DependsOn: deps, FrameworkReference: pc.Reference, Source: "document",
		})
	}
	tiers := make([]string, 0, len(obs.StatedTiers))
	for sys := range obs.StatedTiers {
		tiers = append(tiers, sys)
	}
	sort.Strings(tiers)
	for _, sys := range tiers {
		regs.StatedTiers = append(regs.StatedTiers, StatedTierRow{ServiceID: sys, StatedTier: obs.StatedTiers[sys], Source: "document"})
	}

	var incidents []Incident
	for _, inc := range w.Incidents {
		impair := gen.Impair(w, inc.Fault)
		out := Incident{
			ID: inc.ID, Title: inc.Title, Fault: inc.Fault,
			Window:   Window{Start: ts(inc.Window.Start), End: ts(inc.Window.End)},
			TimeMode: gen.TimeMode, Impaired: map[string]float64{},
		}
		for ref, f := range impair {
			party, _ := spec.Ref(ref)
			if party == obs.ID || boundary[ref] {
				out.Impaired[ServiceID(obs.ID, ref)] = f
			}
		}
		if party, _ := spec.Ref(inc.Fault.Target); party == obs.ID || boundary[inc.Fault.Target] {
			out.Service = ServiceID(obs.ID, inc.Fault.Target)
		} else {
			// The fault is somewhere the observer cannot see; the nearest
			// thing in its registers is the boundary node it reaches it
			// through, if any.
			refs := make([]string, 0, len(boundary))
			for ref := range boundary {
				refs = append(refs, ref)
			}
			sort.Strings(refs)
			for _, ref := range refs {
				if impair[ref] > 0 {
					out.Service = ServiceID(obs.ID, ref)
					break
				}
			}
		}
		incidents = append(incidents, out)
	}
	return regs, incidents, nil
}

func productOf(p *spec.Party, id string) spec.Product {
	for _, pr := range p.Products {
		if pr.ID == id {
			return pr
		}
	}
	return spec.Product{}
}

// EdgeID names an edge for the degradation record.
func EdgeID(d DependencyRow) string { return d.ServiceID + "->" + d.DependsOnID }
