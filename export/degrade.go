package export

import (
	"fmt"
	"time"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/spec"
)

// Applied is one entry of observed/degradations.json: the degradation as the
// spec named it and exactly what it did, so a score can be plotted against
// it and a reader can see which rows differ from the answer key.
type Applied struct {
	Kind     string         `json:"kind"`
	Fraction float64        `json:"fraction,omitempty"`
	Days     int            `json:"days,omitempty"`
	Hours    int            `json:"hours,omitempty"`
	Note     string         `json:"note,omitempty"`
	Changed  int            `json:"changed"`
	Details  map[string]any `json:"details,omitempty"`
}

// Degrade applies the world's degradations to a copy of the registers and
// incidents. Each degradation draws from its own stream, so adding one does
// not change what the others do.
func Degrade(w *spec.World, seed uint64, regs *Registers, incidents []Incident) (*Registers, []Incident, []Applied, error) {
	out := clone(regs)
	incs := make([]Incident, len(incidents))
	copy(incs, incidents)
	var applied []Applied
	for i, d := range w.Degradations {
		rs := gen.NewStream(seed, "degrade", fmt.Sprint(i), d.Kind)
		a := Applied{Kind: d.Kind, Fraction: d.Fraction, Days: d.Days, Hours: d.Hours, Note: d.Note, Details: map[string]any{}}
		switch d.Kind {
		case spec.DegradeDropEdges:
			var kept []DependencyRow
			var dropped []string
			for _, e := range out.Dependencies {
				if rs.Chance(d.Fraction) {
					dropped = append(dropped, EdgeID(e))
					continue
				}
				kept = append(kept, e)
			}
			out.Dependencies = kept
			a.Changed = len(dropped)
			a.Details["dropped"] = dropped
		case spec.DegradeImpactUnknown:
			var edges []string
			for j := range out.Dependencies {
				e := &out.Dependencies[j]
				if e.ImpactFactor != nil && *e.ImpactFactor != 1 && rs.Chance(d.Fraction) {
					e.ImpactFactor = nil
					e.Confidence = "asserted"
					e.Source = "interview"
					edges = append(edges, EdgeID(*e))
				}
			}
			a.Changed = len(edges)
			a.Details["edges"] = edges
		case spec.DegradeProvisionedOnly:
			var units []string
			for j := range out.Usage {
				if rs.Chance(d.Fraction) {
					out.Usage[j].Confidence = "provisioned"
					out.Usage[j].Source = "config_flag"
					units = append(units, out.Usage[j].ExposureUnitID+"/"+out.Usage[j].ServiceID)
				}
			}
			a.Changed = len(units)
			a.Details["rows"] = units
		case spec.DegradeSkewVerified:
			for j := range out.Usage {
				t, err := parseTS(out.Usage[j].LastVerifiedAt)
				if err != nil {
					return nil, nil, nil, err
				}
				out.Usage[j].LastVerifiedAt = ts(t.AddDate(0, 0, -d.Days))
			}
			for j := range out.Dependencies {
				t, err := parseTS(out.Dependencies[j].LastVerifiedAt)
				if err != nil {
					return nil, nil, nil, err
				}
				out.Dependencies[j].LastVerifiedAt = ts(t.AddDate(0, 0, -d.Days))
			}
			a.Changed = len(out.Usage) + len(out.Dependencies)
		case spec.DegradeWrongScope:
			n := 0
			for j := range out.Volume {
				if rs.Chance(d.Fraction) {
					out.Volume[j].Scope = "unknown"
					n++
				}
			}
			a.Changed = n
		case spec.DegradeShiftIncident:
			for j := range incs {
				s, err := parseTS(incs[j].Window.Start)
				if err != nil {
					return nil, nil, nil, err
				}
				e, err := parseTS(incs[j].Window.End)
				if err != nil {
					return nil, nil, nil, err
				}
				shift := time.Duration(d.Hours) * time.Hour
				incs[j].Window = Window{Start: ts(s.Add(shift)), End: ts(e.Add(shift))}
			}
			a.Changed = len(incs)
		}
		if len(a.Details) == 0 {
			a.Details = nil
		}
		applied = append(applied, a)
	}
	return out, incs, applied, nil
}

func parseTS(v string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, fmt.Errorf("degrade: bad timestamp %q: %w", v, err)
	}
	return t, nil
}

func clone(r *Registers) *Registers {
	out := &Registers{
		Services:     append([]ServiceRow(nil), r.Services...),
		Dependencies: append([]DependencyRow(nil), r.Dependencies...),
		Usage:        append([]UsageRow(nil), r.Usage...),
		Volume:       append([]VolumeRow(nil), r.Volume...),
		Processes:    append([]ProcessRow(nil), r.Processes...),
		StatedTiers:  append([]StatedTierRow(nil), r.StatedTiers...),
	}
	for i := range out.Dependencies {
		if f := out.Dependencies[i].ImpactFactor; f != nil {
			v := *f
			out.Dependencies[i].ImpactFactor = &v
		}
	}
	for i := range out.Usage {
		if f := out.Usage[i].ImpactFactor; f != nil {
			v := *f
			out.Usage[i].ImpactFactor = &v
		}
	}
	for i := range out.Processes {
		out.Processes[i].DependsOn = append([]string(nil), out.Processes[i].DependsOn...)
	}
	return out
}
