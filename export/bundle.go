package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"gopkg.in/yaml.v3"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/internal/version"
	"github.com/gostega/supaverse/spec"
	"github.com/gostega/supaverse/truth"
)

// WorldFile is world.yaml: what identifies the bundle and the full
// normalised spec it was generated from.
type WorldFile struct {
	SupaverseVersion string        `yaml:"supaverse_version"`
	Seed             uint64        `yaml:"seed"`
	Observer         string        `yaml:"observer"`
	Depth            int           `yaml:"depth"`
	Fidelity         spec.Fidelity `yaml:"fidelity"`
	TimeMode         string        `yaml:"time_mode"`
	Spec             *spec.World   `yaml:"spec"`
}

// bundleEntries is everything a bundle directory holds.
var bundleEntries = []string{"world.yaml", "registers", "observed", "incidents", "truth", "artifacts"}

// Write writes a bundle directory. dir must not exist or must be empty
// unless force is set: a bundle is immutable once written.
func Write(run *gen.Run, dir string, force bool) error {
	if len(run.World.Populations) == 0 {
		return fmt.Errorf("world %q has no populations: no customers, so no bundle (an estate-only world exports with `supaverse estate`)", run.World.Name)
	}
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		if !force {
			return fmt.Errorf("%s is not empty; bundles are immutable (pass --force to rewrite)", dir)
		}
		// A rewritten bundle is a whole bundle, never a mix of two runs.
		for _, name := range bundleEntries {
			if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
				return err
			}
		}
	}
	regs, incidents, err := Build(run)
	if err != nil {
		return err
	}
	if err := Validate(regs); err != nil {
		return fmt.Errorf("registers: %w", err)
	}
	observed, obsIncidents, applied, err := observe(run, regs, incidents)
	if err != nil {
		return err
	}
	key, obs, err := Harness(run, incidents, obsIncidents)
	if err != nil {
		return err
	}
	if key == nil {
		key, obs = []HarnessIncident{}, []HarnessIncident{}
	}
	if err := ValidateDoc("incidents.json", key); err != nil {
		return fmt.Errorf("registers: %w", err)
	}
	if err := ValidateDoc("incidents.json", obs); err != nil {
		return fmt.Errorf("observed: %w", err)
	}
	if b := run.World.Backtest; b != nil {
		if err := ValidateDoc("backtest_tolerance.json", b); err != nil {
			return err
		}
		if err := CheckTolerance(b, key); err != nil {
			return fmt.Errorf("the world cannot meet its own tolerance: %w", err)
		}
	}
	docs, err := Artifacts(run, observed, obsIncidents, applied)
	if err != nil {
		return err
	}
	for _, sub := range []string{"registers", "observed", "observed/incidents", "incidents", "truth"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return err
		}
	}
	wf := WorldFile{
		SupaverseVersion: version.Version, Seed: run.Seed, Observer: run.World.Observer, Depth: run.World.Depth,
		Fidelity: run.World.Fidelity, TimeMode: gen.TimeMode, Spec: run.World,
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(wf); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "world.yaml"), buf.Bytes(), 0o644); err != nil {
		return err
	}
	if err := writeRegisters(filepath.Join(dir, "registers"), regs); err != nil {
		return err
	}
	if err := writeRegisters(filepath.Join(dir, "observed"), observed); err != nil {
		return err
	}
	// The consumer's harness inputs, beside the registers on both sides:
	// incidents.json with the truth as `actual`, and the tolerance the world
	// declared (validated, and checked against the rows, above).
	for _, h := range []struct {
		side string
		rows []HarnessIncident
	}{{"registers", key}, {"observed", obs}} {
		if err := writeRows(filepath.Join(dir, h.side, "incidents.json"), h.rows); err != nil {
			return err
		}
		if run.World.Backtest != nil {
			if err := writeJSON(filepath.Join(dir, h.side, "backtest_tolerance.json"), run.World.Backtest); err != nil {
				return err
			}
		}
	}
	if err := writeJSON(filepath.Join(dir, "observed", "degradations.json"), applied); err != nil {
		return err
	}
	for i, inc := range incidents {
		if err := writeJSON(filepath.Join(dir, "incidents", inc.ID+".json"), inc); err != nil {
			return err
		}
		if err := writeJSON(filepath.Join(dir, "observed", "incidents", inc.ID+".json"), obsIncidents[i]); err != nil {
			return err
		}
	}
	f, err := os.Create(filepath.Join(dir, "truth", "log.jsonl"))
	if err != nil {
		return err
	}
	if err := truth.Write(f, run.Records); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	for _, s := range run.Truth {
		if err := writeJSON(filepath.Join(dir, "truth", s.Incident+".summary.json"), s); err != nil {
			return err
		}
	}
	for _, path := range sortedPaths(docs) {
		full := filepath.Join(dir, "artifacts", filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(docs[path]), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func observe(run *gen.Run, regs *Registers, incidents []Incident) (*Registers, []Incident, []Applied, error) {
	observed, obsIncidents, applied, err := Degrade(run.World, run.Seed, regs, incidents)
	if err != nil {
		return nil, nil, nil, err
	}
	if applied == nil {
		applied = []Applied{}
	}
	if err := Validate(observed); err != nil {
		return nil, nil, nil, fmt.Errorf("observed: %w", err)
	}
	return observed, obsIncidents, applied, nil
}

func writeRegisters(dir string, regs *Registers) error {
	rv := reflect.ValueOf(regs).Elem()
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		v := rv.Field(i).Interface()
		if rv.Field(i).IsNil() {
			v = []struct{}{}
		}
		if err := writeRows(filepath.Join(dir, rt.Field(i).Tag.Get("file")), v); err != nil {
			return err
		}
	}
	return nil
}

// writeRows writes a register as a JSON array with one row per line, the
// way blast-radius's own examples are written: a register has thousands of
// rows and a reader (or a diff) wants one row per line, not one field.
func writeRows(path string, v any) error {
	rv := reflect.ValueOf(v)
	var buf bytes.Buffer
	buf.WriteString("[")
	for i := 0; i < rv.Len(); i++ {
		if i > 0 {
			buf.WriteString(",")
		}
		buf.WriteString("\n  ")
		row, err := marshalCompact(rv.Index(i).Interface())
		if err != nil {
			return err
		}
		buf.Write(row)
	}
	if rv.Len() > 0 {
		buf.WriteString("\n")
	}
	buf.WriteString("]\n")
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func marshalCompact(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// writeJSON writes indented JSON with a trailing newline. encoding/json
// writes struct fields in declaration order and map keys sorted, so the
// output is byte-stable.
func writeJSON(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
