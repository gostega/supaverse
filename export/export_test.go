package export

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/spec"
)

func toyRun(t *testing.T) *gen.Run {
	t.Helper()
	w, err := spec.Load("../spec/worlds/toy-gateway.yaml")
	if err != nil {
		t.Fatal(err)
	}
	run, err := gen.Generate(w, w.Seed)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func TestRegistersValidateAgainstConsumerSchemas(t *testing.T) {
	run := toyRun(t)
	regs, incidents, err := Build(run)
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(regs); err != nil {
		t.Fatal(err)
	}
	observed, _, applied := Degrade(run.World, run.Seed, regs, incidents)
	if err := Validate(observed); err != nil {
		t.Fatal(err)
	}
	if len(applied) != len(run.World.Degradations) {
		t.Fatalf("%d degradations applied of %d", len(applied), len(run.World.Degradations))
	}
	for _, a := range applied {
		if a.Changed == 0 {
			t.Errorf("degradation %s changed nothing", a.Kind)
		}
	}
	if len(observed.Dependencies) >= len(regs.Dependencies) {
		t.Error("drop_edges dropped nothing")
	}
}

func TestValidateRejectsBadRows(t *testing.T) {
	regs := &Registers{Services: []ServiceRow{{ID: "Bad Id", Name: "x", Category: "api", Source: "manual"}}}
	if err := Validate(regs); err == nil {
		t.Fatal("an id with a space must fail the services schema")
	}
}

func TestBoundaryAndObserverView(t *testing.T) {
	run := toyRun(t)
	regs, incidents, _ := Build(run)
	var boundary *ServiceRow
	for i := range regs.Services {
		if regs.Services[i].ID == "scheme.network" {
			boundary = &regs.Services[i]
		}
	}
	if boundary == nil || !boundary.IsExternalBoundary {
		t.Fatal("the scheme should appear as a boundary node")
	}
	for _, d := range regs.Dependencies {
		if d.ServiceID == "scheme.network" {
			t.Fatal("boundary nodes have no outgoing edges")
		}
	}
	if incidents[3].Service != "scheme.network" {
		t.Errorf("a fault beyond the boundary is named by the boundary node, got %q", incidents[3].Service)
	}
	if incidents[0].Service != "auth" || incidents[0].Impaired["api-edge"] != 0.65 {
		t.Errorf("inc-0001: %+v", incidents[0])
	}
}

func TestWriteIsByteStable(t *testing.T) {
	run := toyRun(t)
	a, b := t.TempDir(), t.TempDir()
	if err := Write(run, a, false); err != nil {
		t.Fatal(err)
	}
	if err := Write(toyRun(t), b, false); err != nil {
		t.Fatal(err)
	}
	compareTrees(t, a, b)
	if err := Write(run, a, false); err == nil {
		t.Fatal("rewriting a bundle without --force must be refused")
	}
}

// The committed fixture is what consumers read; regenerating it must give
// the same bytes. If this fails after a deliberate change to generation,
// bump internal/version and run `make bundles`.
func TestCommittedBundleIsCurrent(t *testing.T) {
	fixture := "../bundles/toy-gateway"
	if _, err := os.Stat(fixture); err != nil {
		t.Skip("no committed bundle yet")
	}
	dir := t.TempDir()
	if err := Write(toyRun(t), dir, false); err != nil {
		t.Fatal(err)
	}
	compareTrees(t, fixture, dir)
}

func compareTrees(t *testing.T, a, b string) {
	t.Helper()
	seen := map[string]bool{}
	for _, root := range []string{a, b} {
		filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				rel, _ := filepath.Rel(root, path)
				seen[rel] = true
			}
			return nil
		})
	}
	for rel := range seen {
		x, errA := os.ReadFile(filepath.Join(a, rel))
		y, errB := os.ReadFile(filepath.Join(b, rel))
		if errA != nil || errB != nil {
			t.Errorf("%s: present in only one bundle", rel)
			continue
		}
		if !bytes.Equal(x, y) {
			t.Errorf("%s differs", rel)
		}
	}
}

func TestIncidentFileUsesSpecFieldNames(t *testing.T) {
	run := toyRun(t)
	_, incidents, _ := Build(run)
	data, _ := json.Marshal(incidents[1])
	var m map[string]any
	json.Unmarshal(data, &m)
	fault := m["fault"].(map[string]any)
	if fault["kind"] != "starve" || fault["by"] != "gateway/reporting" {
		t.Fatalf("fault: %v", fault)
	}
}
