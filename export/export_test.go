package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/spec"
	"github.com/gostega/supaverse/truth"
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
	observed, _, applied, err := Degrade(run.World, run.Seed, regs, incidents)
	if err != nil {
		t.Fatal(err)
	}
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
	// --force rewrites the whole bundle: nothing a bundle owns survives from
	// before. What a bundle does not own (a stray file beside world.yaml) is
	// left alone; --force never deletes what Write did not write.
	os.WriteFile(filepath.Join(a, "incidents", "inc-9999.json"), []byte("{}"), 0o644)
	os.WriteFile(filepath.Join(a, "registers", "notes.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(a, "stray.txt"), []byte("x"), 0o644)
	if err := Write(run, a, true); err != nil {
		t.Fatal(err)
	}
	for _, stale := range []string{"incidents/inc-9999.json", "registers/notes.txt"} {
		if _, err := os.Stat(filepath.Join(a, stale)); err == nil {
			t.Errorf("%s survived --force", stale)
		}
	}
	if _, err := os.Stat(filepath.Join(a, "stray.txt")); err != nil {
		t.Error("--force deleted a file the bundle does not own")
	}
	os.Remove(filepath.Join(a, "stray.txt"))
	compareTrees(t, a, b)
}

func TestObservedWindowsStayOnTheData(t *testing.T) {
	run := toyRun(t)
	regs, incidents, _ := Build(run)
	_, obs, _, err := Degrade(run.World, run.Seed, regs, incidents)
	if err != nil {
		t.Fatal(err)
	}
	h := run.World.Horizon
	for _, inc := range obs {
		s, _ := time.Parse(time.RFC3339, inc.Window.Start)
		e, _ := time.Parse(time.RFC3339, inc.Window.End)
		if s.Before(h.Start) || e.After(h.End()) {
			t.Errorf("%s observed window %s..%s leaves the horizon", inc.ID, inc.Window.Start, inc.Window.End)
		}
	}
}

func TestBoundaryNodeNamedWhenPartyHasNoName(t *testing.T) {
	w, _ := spec.Load("../spec/worlds/toy-gateway.yaml")
	w.Parties[1].Name = ""
	w.Normalize()
	run, _ := gen.Generate(w, w.Seed)
	regs, _, _ := Build(run)
	for _, s := range regs.Services {
		if s.ID == "scheme.network" && !strings.HasPrefix(s.Name, "scheme: ") {
			t.Errorf("boundary node name %q", s.Name)
		}
	}
}

// The committed fixtures are what consumers read; regenerating each from
// spec/worlds/<name>.yaml must give the same bytes. If this fails after a
// deliberate change to generation, bump internal/version and run `make
// bundles`.
func TestCommittedBundlesAreCurrent(t *testing.T) {
	entries, err := os.ReadDir("../bundles")
	if err != nil {
		t.Skip("no committed bundles")
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		n++
		t.Run(e.Name(), func(t *testing.T) {
			w, err := spec.Load("../spec/worlds/" + e.Name() + ".yaml")
			if err != nil {
				t.Fatalf("bundles/%s has no world spec: %v", e.Name(), err)
			}
			run, err := gen.Generate(w, w.Seed)
			if err != nil {
				t.Fatal(err)
			}
			// A directory holds what its world exports: a bundle when the
			// world has customers, estate.json when it is an estate. Each
			// is regenerated and compared; nothing else may be there.
			dir := t.TempDir()
			if len(w.Populations) > 0 {
				if err := Write(run, dir, false); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := os.Stat("../bundles/" + e.Name() + "/estate.json"); err == nil {
				if err := WriteEstate(run, filepath.Join(dir, "estate.json")); err != nil {
					t.Fatal(err)
				}
			}
			if entries, _ := os.ReadDir(dir); len(entries) == 0 {
				t.Fatalf("bundles/%s holds neither a bundle nor an estate.json", e.Name())
			}
			compareTrees(t, "../bundles/"+e.Name(), dir)
		})
	}
	if n < 3 {
		t.Errorf("%d committed fixtures, want every example world", n)
	}
}

// Daily buckets aggregate the hourly series: each row is the sum of its 24
// hours, rows tile the horizon, and the truth underneath is unchanged.
func TestDailyBucketsSumTheHourlySeries(t *testing.T) {
	w, err := spec.Load("../spec/worlds/tenancy-saas.yaml")
	if err != nil {
		t.Fatal(err)
	}
	run, _ := gen.Generate(w, w.Seed)
	regs, _, _ := Build(run)
	if got, want := len(regs.Volume), len(run.Units)*w.Horizon.Hours/24; got != want {
		t.Fatalf("%d volume rows, want %d (one per tenant per day)", got, want)
	}
	u := run.Units[0]
	var day0 float64
	for h := 0; h < 24; h++ {
		day0 += u.Volume["workspace"][h]
	}
	row := regs.Volume[0]
	if row.ExposureUnitID != u.ID || row.Value != day0 || row.PeriodStart != "2026-10-05T00:00:00Z" || row.PeriodEnd != "2026-10-06T00:00:00Z" {
		t.Errorf("first row %+v, want %s day 0 = %v", row, u.ID, day0)
	}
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

func TestHarnessRowsMatchTruthAndSchema(t *testing.T) {
	run := toyRun(t)
	regs, incidents, _ := Build(run)
	_, obsInc, _, err := Degrade(run.World, run.Seed, regs, incidents)
	if err != nil {
		t.Fatal(err)
	}
	key, obs, err := Harness(run, incidents, obsInc)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateDoc("incidents.json", key); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDoc("incidents.json", obs); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDoc("backtest_tolerance.json", run.World.Backtest); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"inc-0001": "partial", "inc-0002": "shared_infrastructure", "inc-0003": "total", "inc-0004": "boundary", "inc-0005": "single_hop"}
	if len(key) != len(want) {
		t.Fatalf("%d harness rows, want %d", len(key), len(want))
	}
	summaries := map[string]truth.Summary{}
	for _, s := range run.Truth {
		summaries[s.Incident] = s
	}
	for i, row := range key {
		if row.Mechanism != want[row.ID] {
			t.Errorf("%s: mechanism %q, want %q", row.ID, row.Mechanism, want[row.ID])
		}
		// Severity rides only on a partial degrade; a stop is total and the
		// schema's default says so, so the key must be absent from the JSON.
		raw, _ := json.Marshal(row)
		// A 0.3 per-attempt degrade, measured after retries (1 to 3 by
		// persona), loses between 0.3^4 and 0.3^2 of value (ADR 0007).
		if row.ID == "inc-0004" && (row.Severity < math.Pow(0.3, 4) || row.Severity > math.Pow(0.3, 2) || !strings.Contains(string(raw), `"severity":`)) {
			t.Errorf("inc-0004: severity %v, json %s", row.Severity, raw)
		}
		if row.ID != "inc-0004" && strings.Contains(string(raw), `"severity"`) {
			t.Errorf("%s: severity serialised on a non-degrade: %s", row.ID, raw)
		}
		var total float64
		for _, v := range row.Actual.Units {
			total += v
		}
		if total != summaries[row.ID].ByDepth[0].Lost[run.World.Metric] {
			t.Errorf("%s: actual total %v, truth summary %v", row.ID, total, summaries[row.ID].ByDepth[0].Lost[run.World.Metric])
		}
		if len(row.Actual.Units) != len(run.Units) {
			t.Errorf("%s: %d units listed, want every depth-1 party (%d)", row.ID, len(row.Actual.Units), len(run.Units))
		}
		// Observed rows carry the organisation's window and the same truth.
		if obs[i].WindowStart == row.WindowStart {
			t.Errorf("%s: observed window not shifted", row.ID)
		}
		if obs[i].Actual.Units[run.Units[0].ID] != row.Actual.Units[run.Units[0].ID] {
			t.Errorf("%s: observed truth differs from the answer key's", row.ID)
		}
		// The two sides hold their own maps: a change to one never reaches
		// the other.
		obs[i].Actual.Units[run.Units[0].ID]++
		if obs[i].Actual.Units[run.Units[0].ID] == row.Actual.Units[run.Units[0].ID] {
			t.Errorf("%s: observed and key rows share one Units map", row.ID)
		}
		obs[i].Actual.Units[run.Units[0].ID]--
	}
}

// A tolerance the world cannot meet is a spec error, not a finding: the
// bundle is refused before anything is written.
func TestUnmeetableToleranceIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(b *spec.Backtest)
		want string
	}{
		{"too many incidents", func(b *spec.Backtest) { b.MinIncidents = 6 }, "min_incidents"},
		{"mechanism nobody exercises", func(b *spec.Backtest) { b.RequiredMechanisms = append(b.RequiredMechanisms, "other") }, `"other"`},
	} {
		w, _ := spec.Load("../spec/worlds/toy-gateway.yaml")
		tc.edit(w.Backtest)
		run, _ := gen.Generate(w, w.Seed)
		dir := t.TempDir()
		err := Write(run, dir, false)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want refusal mentioning %s, got %v", tc.name, tc.want, err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("%s: a refused bundle left %d entries behind", tc.name, len(entries))
		}
	}
}

func TestExplicitMechanismWins(t *testing.T) {
	w, _ := spec.Load("../spec/worlds/toy-gateway.yaml")
	w.Incidents[0].Mechanism = "other"
	run, _ := gen.Generate(w, w.Seed)
	_, incidents, _ := Build(run)
	key, _, err := Harness(run, incidents, incidents)
	if err != nil {
		t.Fatal(err)
	}
	if key[0].Mechanism != "other" {
		t.Fatalf("got %q", key[0].Mechanism)
	}
}

// The registers carry value lost after retries, never the spec's per-attempt
// share (ADR 0007). The effective fraction for an edge is the value-weighted
// mean of loss^(retries+1) over the parties whose traffic crosses it; a
// total failure (loss 1) stays 1 because retries cannot beat it.
func TestEdgeFactorsAreMeasuredAfterRetries(t *testing.T) {
	run := toyRun(t)
	regs, _, _ := Build(run)
	factor := map[string]float64{}
	for _, d := range regs.Dependencies {
		factor[EdgeID(d)] = *d.ImpactFactor
	}
	// By hand: every merchant enters at api-edge, so every merchant's value
	// weighs on api-edge->auth.
	var num, den float64
	for _, u := range run.Units {
		r := run.World.Personas[u.Persona].Retries
		var v float64
		for _, x := range u.Volume["card-payments"] {
			v += x
		}
		num += v * math.Pow(0.65, float64(r+1))
		den += v
	}
	want := math.Round(num/den*1e6) / 1e6
	if got := factor["api-edge->auth"]; got != want {
		t.Errorf("api-edge->auth: got %v, want %v (per-attempt loss was 0.65)", got, want)
	}
	if got := factor["api-edge->router"]; got != 1 {
		t.Errorf("a total-loss edge must stay 1, got %v", got)
	}
	if got := factor["api-edge->shared-cache"]; got <= math.Pow(0.8, 4) || got >= math.Pow(0.8, 2) {
		t.Errorf("api-edge->shared-cache: %v not between 0.8^4 and 0.8^2", got)
	}
	// The per-attempt value is still the world's: world.yaml carries it.
	if run.World.Parties[0].Dependencies[0].Loss != 0.65 {
		t.Error("the spec's per-attempt loss must not be rewritten")
	}
}

// An edge that only a product in another metric crosses is weighted by that
// product's own traffic, so the register never mixes a per-attempt value in
// among post-retry ones. The toy reporting product counts requests, not
// value, and is the only traffic through reporting's edges.
func TestSoftEdgeCrossedOnlyInAnotherMetricIsMeasured(t *testing.T) {
	w, _ := spec.Load("../spec/worlds/toy-gateway.yaml")
	deps := w.Parties[0].Dependencies
	found := false
	for i := range deps {
		if strings.HasSuffix(deps[i].From, "reporting") && strings.HasSuffix(deps[i].On, "shared-cache") {
			deps[i].Loss, found = 0.5, true
		}
	}
	if !found {
		t.Fatal("toy world has no reporting -> shared-cache edge")
	}
	run, err := gen.Generate(w, w.Seed)
	if err != nil {
		t.Fatal(err)
	}
	regs, _, err := Build(run)
	if err != nil {
		t.Fatal(err)
	}
	var num, den float64
	for _, u := range run.Units {
		var v float64
		for _, x := range u.Volume["reporting"] {
			v += x
		}
		num += v * math.Pow(0.5, float64(w.Personas[u.Persona].Retries+1))
		den += v
	}
	want := math.Round(num/den*1e6) / 1e6
	for _, d := range regs.Dependencies {
		if EdgeID(d) == "reporting->shared-cache" {
			if *d.ImpactFactor != want {
				t.Fatalf("reporting->shared-cache: got %v, want %v weighted by reporting requests (per-attempt 0.5)", *d.ImpactFactor, want)
			}
			return
		}
	}
	t.Fatal("no reporting->shared-cache row")
}

// A soft edge no traffic crosses cannot be measured after retries, and the
// exporter says so rather than writing the per-attempt share.
func TestUnmeasurableSoftEdgeIsAnError(t *testing.T) {
	w, _ := spec.Load("../spec/worlds/toy-gateway.yaml")
	gw := &w.Parties[0]
	ledger := ""
	for _, d := range gw.Dependencies {
		if strings.HasSuffix(d.On, "ledger") {
			ledger = d.On
		}
	}
	from := strings.TrimSuffix(ledger, "ledger") + "batch"
	gw.Systems = append(gw.Systems, spec.System{ID: "batch", Name: "Nightly batch", Category: "api", Owner: "data-team"})
	gw.Dependencies = append(gw.Dependencies, spec.Dependency{From: from, On: ledger, Kind: "data", Loss: 0.5})
	run, err := gen.Generate(w, w.Seed)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Build(run); err == nil || !strings.Contains(err.Error(), "cannot be measured") {
		t.Fatalf("want an unmeasurable-edge error, got %v", err)
	}
}

func toyArtifacts(t *testing.T) (*gen.Run, *Registers, []Incident, []Applied, map[string]string) {
	t.Helper()
	run := toyRun(t)
	regs, incidents, _ := Build(run)
	observed, obsInc, applied, err := Degrade(run.World, run.Seed, regs, incidents)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := Artifacts(run, observed, obsInc, applied)
	if err != nil {
		t.Fatal(err)
	}
	return run, observed, obsInc, applied, docs
}

// Nothing in the documents is ahead of observed/: a dependency the
// drop_edges degradation removed is missing from its team's page, and an
// edge whose impact factor was lost says so.
func TestWikiFollowsTheObservedRegisters(t *testing.T) {
	_, observed, _, applied, docs := toyArtifacts(t)
	var dropped []string
	for _, a := range applied {
		if a.Kind == spec.DegradeDropEdges {
			for _, e := range a.Details["dropped"].([]string) {
				dropped = append(dropped, e)
			}
		}
	}
	if len(dropped) == 0 {
		t.Fatal("the toy world should drop at least one edge")
	}
	names := map[string]string{}
	owner := map[string]string{}
	for _, s := range observed.Services {
		names[s.ID], owner[s.ID] = s.Name, s.Owner
	}
	for _, e := range dropped {
		parts := strings.SplitN(e, "->", 2)
		page := docs["wiki/"+owner[parts[0]]+".md"]
		section := page[strings.Index(page, "## "+names[parts[0]]):]
		if next := strings.Index(section[3:], "\n## "); next >= 0 {
			section = section[:next+3]
		}
		if strings.Contains(section, "- "+names[parts[1]]+" (") {
			t.Errorf("dropped edge %s still on the wiki:\n%s", e, section)
		}
	}
	unmeasured := 0
	for _, d := range observed.Dependencies {
		if d.ImpactFactor == nil {
			unmeasured++
		}
	}
	got := 0
	for _, p := range docs {
		got += strings.Count(p, "impact not measured")
	}
	if got != unmeasured {
		t.Errorf("%d edges without an impact factor, %d say so on the wiki", unmeasured, got)
	}
}

func TestExactlyOneDisputedEndTime(t *testing.T) {
	_, _, _, _, docs := toyArtifacts(t)
	n := 0
	for path, body := range docs {
		if strings.HasPrefix(path, "pirs/") && strings.Contains(body, "end time is disputed") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d PIRs dispute their end time, want 1", n)
	}
}

func TestArtifactsAreLinted(t *testing.T) {
	if err := spec.LintText("x", "see the status page at status.somewhere.com"); err == nil {
		t.Fatal("LintText should reject a hostname")
	}
	_, _, _, _, docs := toyArtifacts(t)
	for _, want := range []string{"README.md", "severity.md", "config/provisioning.csv", "pirs/inc-0001.md", "chat/inc-0001.md"} {
		if docs[want] == "" {
			t.Errorf("artifacts/%s missing", want)
		}
	}
}

type worldDocs struct {
	path     string
	run      *gen.Run
	key      *Registers
	observed *Registers
	obsInc   []Incident
	docs     map[string]string
}

// everyWorldsArtifacts generates the documents for every example world, so a
// new world meets the document tests the day it is added.
func everyWorldsArtifacts(t *testing.T) []worldDocs {
	t.Helper()
	paths, _ := filepath.Glob("../spec/worlds/*.yaml")
	if len(paths) < 2 {
		t.Fatalf("%d example worlds, want both", len(paths))
	}
	var out []worldDocs
	for _, p := range paths {
		w, err := spec.Load(p)
		if err != nil {
			t.Fatal(err)
		}
		if len(w.Populations) == 0 {
			continue // an estate-only world writes no documents
		}
		run, err := gen.Generate(w, w.Seed)
		if err != nil {
			t.Fatal(err)
		}
		key, incidents, err := Build(run)
		if err != nil {
			t.Fatal(err)
		}
		observed, obsInc, applied, err := Degrade(w, run.Seed, key, incidents)
		if err != nil {
			t.Fatal(err)
		}
		docs, err := Artifacts(run, observed, obsInc, applied)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		out = append(out, worldDocs{p, run, key, observed, obsInc, docs})
	}
	return out
}

// In every world, a review's times read in the zone it names are the
// observed window, and the label matches the mistake the world's
// shift_incident note describes.
func TestEveryPIRRecordsTheObservedWindowUnderItsOwnLabel(t *testing.T) {
	label := map[string]string{"toy-gateway": "UTC+10", "tenancy-saas": "UTC"}
	for _, wd := range everyWorldsArtifacts(t) {
		name := wd.run.World.Name
		for _, inc := range wd.obsInc {
			pir := wd.docs["pirs/"+inc.ID+".md"]
			i := strings.Index(pir, "All times ")
			if i < 0 {
				t.Fatalf("%s %s: no zone label", name, inc.ID)
			}
			got := strings.TrimSuffix(strings.SplitN(pir[i+len("All times "):], "\n", 2)[0], ".")
			if want, ok := label[name]; ok && got != want {
				t.Errorf("%s %s: labelled %s, want %s", name, inc.ID, got, want)
			}
			off := 0
			if got != "UTC" {
				fmt.Sscanf(strings.TrimPrefix(got, "UTC"), "%d", &off)
			}
			start, _ := time.Parse(time.RFC3339, inc.Window.Start)
			local := start.Add(time.Duration(off) * time.Hour)
			want := local.Format("Monday 2 January 2006") + ", between " + local.Format("15:04")
			if !strings.Contains(pir, want) {
				t.Errorf("%s %s: does not convert to the observed window (%s):\n%s", name, inc.ID, want, pir)
			}
		}
	}
}

// The documents speak the world's vocabulary: a world whose products and
// customers have nothing to do with payments gets no payments wording.
func TestArtifactsUseTheWorldsVocabulary(t *testing.T) {
	for _, wd := range everyWorldsArtifacts(t) {
		w := wd.run.World
		own := strings.ToLower(w.Party(w.Observer).Name)
		for _, p := range w.Party(w.Observer).Products {
			own += " " + strings.ToLower(p.Name)
		}
		for _, p := range w.Populations {
			own += " " + strings.ToLower(p.Kind)
		}
		for _, word := range []string{"payment", "merchant", "finance"} {
			if strings.Contains(own, word) {
				continue
			}
			for _, path := range sortedPaths(wd.docs) {
				if strings.Contains(strings.ToLower(wd.docs[path]), word) {
					t.Errorf("%s artifacts/%s says %q, which nothing in the world does", w.Name, path, word)
				}
			}
		}
	}
}

// A review quotes what monitoring saw, per attempt, on the world's real
// graph; the register carries the outcome after retries (ADR 0007, 0008).
// The two must never coincide, or the review becomes a copy of the answer
// key: every soft edge's register factor differs from its per-attempt loss
// even rounded to the percent a review prints, and every review's share is
// the per-attempt figure.
func TestReviewShareIsNotTheRegisterFactor(t *testing.T) {
	checked := 0
	for _, wd := range everyWorldsArtifacts(t) {
		w := wd.run.World
		obs := w.Party(w.Observer)
		factor := map[string]float64{}
		for _, d := range wd.key.Dependencies {
			factor[EdgeID(d)] = *d.ImpactFactor
		}
		for _, d := range obs.Dependencies {
			if d.Loss <= 0 || d.Loss >= 1 {
				continue
			}
			id := ServiceID(obs.ID, d.From) + "->" + ServiceID(obs.ID, d.On)
			f, ok := factor[id]
			if !ok {
				t.Fatalf("%s: no register row for %s", w.Name, id)
			}
			if math.Round(f*100) == math.Round(d.Loss*100) {
				t.Errorf("%s %s: register factor %v reads as the per-attempt loss %v", w.Name, id, f, d.Loss)
			}
			checked++
		}
		var entry string
		for _, p := range obs.Products {
			if p.Metric == w.Metric {
				entry = p.Entry
				break
			}
		}
		for _, inc := range wd.obsInc {
			share := gen.Impair(w, inc.Fault)[entry]
			pir := wd.docs["pirs/"+inc.ID+".md"]
			if share <= 0 {
				continue
			}
			want := fmt.Sprintf("about %d%% of requests to", int(math.Round(share*100)))
			if !strings.Contains(pir, want) {
				t.Errorf("%s %s: review does not quote the per-attempt share (%q):\n%s", w.Name, inc.ID, want, pir)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no soft edge in any example world")
	}
}
