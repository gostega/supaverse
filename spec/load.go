package spec

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Load reads, decodes (strictly: unknown fields are errors), normalises and
// validates a world file. A world that Load returns is fully qualified and
// has passed every check in Validate.
func Load(path string) (*World, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	w, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return w, nil
}

// Parse is Load over bytes.
func Parse(data []byte) (*World, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var w World
	if err := dec.Decode(&w); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	w.Normalize()
	if err := w.Validate(); err != nil {
		return nil, err
	}
	return &w, nil
}

// Ref splits a fully qualified system reference "<party>/<system>".
func Ref(ref string) (party, system string) {
	i := strings.IndexByte(ref, '/')
	if i < 0 {
		return "", ref
	}
	return ref[:i], ref[i+1:]
}

// Qualify makes a reference fully qualified within party p.
func Qualify(p, ref string) string {
	if strings.IndexByte(ref, '/') >= 0 {
		return ref
	}
	return p + "/" + ref
}

// Normalize fills defaults and qualifies every system reference. It is
// idempotent and Parse calls it, so callers building a World in code call
// it once before Validate.
func (w *World) Normalize() {
	if w.Depth == 0 {
		w.Depth = 1
	}
	for i := range w.Parties {
		p := &w.Parties[i]
		if p.Name == "" {
			p.Name = p.ID
		}
		for j := range p.Dependencies {
			d := &p.Dependencies[j]
			d.From = Qualify(p.ID, d.From)
			d.On = Qualify(p.ID, d.On)
			if d.Loss == 0 {
				d.Loss = 1
			}
			if d.Kind == "" {
				d.Kind = "service_call"
			}
		}
		for j := range p.Products {
			pr := &p.Products[j]
			pr.Entry = Qualify(p.ID, pr.Entry)
			if pr.Metric == "" {
				pr.Metric = w.Metric
			}
		}
		for j := range p.Processes {
			pc := &p.Processes[j]
			for k := range pc.DependsOn {
				pc.DependsOn[k] = Qualify(p.ID, pc.DependsOn[k])
			}
		}
		for j := range p.Systems {
			s := &p.Systems[j]
			if s.Name == "" {
				s.Name = s.ID
			}
			if s.Category == "" {
				s.Category = "unknown"
			}
		}
	}
	for i := range w.Populations {
		pop := &w.Populations[i]
		if pop.IDPrefix == "" {
			pop.IDPrefix = pop.ID + "-"
		}
		for j := range pop.Products {
			if pop.Products[j].Probability == 0 {
				pop.Products[j].Probability = 1
			}
		}
	}
	for i := range w.Incidents {
		f := &w.Incidents[i].Fault
		if f.Kind == "" {
			f.Kind = FaultStop
		}
		if f.Kind == FaultDegrade && f.Severity == 0 {
			f.Severity = 1
		}
		if f.Target != "" && !strings.Contains(f.Target, "/") && w.Observer != "" {
			f.Target = Qualify(w.Observer, f.Target)
		}
		if f.By != "" && !strings.Contains(f.By, "/") && w.Observer != "" {
			f.By = Qualify(w.Observer, f.By)
		}
	}
}

// Index is the lookup side of a World.
type Index struct {
	Parties map[string]*Party
	Systems map[string]*System // by qualified reference
	// SystemParty maps a qualified reference to its party id.
	SystemParty map[string]string
	Products    map[string]*Product // by "<party>/<product>"
}

// Index builds the lookups. Call on a normalised world.
func (w *World) Index() Index {
	ix := Index{
		Parties:     map[string]*Party{},
		Systems:     map[string]*System{},
		SystemParty: map[string]string{},
		Products:    map[string]*Product{},
	}
	for i := range w.Parties {
		p := &w.Parties[i]
		ix.Parties[p.ID] = p
		for j := range p.Systems {
			ref := p.ID + "/" + p.Systems[j].ID
			ix.Systems[ref] = &p.Systems[j]
			ix.SystemParty[ref] = p.ID
		}
		for j := range p.Products {
			ix.Products[p.ID+"/"+p.Products[j].ID] = &p.Products[j]
		}
	}
	return ix
}

// Party returns the declared party with that id, or nil.
func (w *World) Party(id string) *Party {
	for i := range w.Parties {
		if w.Parties[i].ID == id {
			return &w.Parties[i]
		}
	}
	return nil
}

// AllDependencies is every party's edges in spec order.
func (w *World) AllDependencies() []Dependency {
	var out []Dependency
	for _, p := range w.Parties {
		out = append(out, p.Dependencies...)
	}
	return out
}
