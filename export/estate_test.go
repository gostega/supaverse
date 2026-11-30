package export

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/spec"
)

func clinicRun(t *testing.T) *gen.Run {
	t.Helper()
	w, err := spec.Load("../spec/worlds/vet-clinic.yaml")
	if err != nil {
		t.Fatal(err)
	}
	run, err := gen.Generate(w, w.Seed)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// estateOf builds an estate from a small world written inline: one party
// "o" with the given systems (each with rule down_at 0.5 unless the body
// says otherwise), dependencies, products and incidents.
func estateOf(t *testing.T, body string) *Estate {
	t.Helper()
	src := "version: 1\nname: e\nseed: 7\nhorizon: { start: 2026-01-05T00:00:00Z, hours: 24 }\nmetric: request_count\nobserver: o\n" + body
	w, err := spec.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	run, err := gen.Generate(w, w.Seed)
	if err != nil {
		t.Fatal(err)
	}
	e, err := BuildEstate(run)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestEstateIsByteStable(t *testing.T) {
	a, err := BuildEstate(clinicRun(t))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := BuildEstate(clinicRun(t))
	x, _ := MarshalEstate(a)
	y, _ := MarshalEstate(b)
	if !bytes.Equal(x, y) {
		t.Fatal("two builds of the same world and seed differ")
	}
}

func TestClinicEstateMatchesTheTicket(t *testing.T) {
	e, err := BuildEstate(clinicRun(t))
	if err != nil {
		t.Fatal(err)
	}
	wantPaths := map[string][]string{
		"wifi-login": {"radius"}, "email-out": {"mail-out"}, "email-in": {"mail-in"},
		"booking": {"booking"}, "domain-login": {"dc"},
	}
	if len(e.Paths) != 5 || len(e.Nodes) != 6 {
		t.Fatalf("%d paths, %d nodes; want 5 and 6", len(e.Paths), len(e.Nodes))
	}
	for _, p := range e.Paths {
		if !reflect.DeepEqual(p.Spine, wantPaths[p.ID]) || !reflect.DeepEqual(p.Substrate, []string{"dns"}) {
			t.Errorf("%s: spine %v substrate %v", p.ID, p.Spine, p.Substrate)
		}
	}
	byID := map[string]EstateTruth{}
	for _, tr := range e.Truth {
		byID[tr.ID] = tr
	}
	if got := byID["inc-0003"].PathsImpaired; len(got) != 5 {
		t.Errorf("DNS stopped impairs %v, want every path", got)
	}
	if got := byID["inc-0002"]; len(got.Failed) != 0 || len(got.PathsImpaired) != 0 {
		t.Errorf("a degrade below down_at reports %v / %v, want nothing", got.Failed, got.PathsImpaired)
	}
	if got := byID["inc-0008"]; !reflect.DeepEqual(got.Failed, []string{"mail-in"}) || !reflect.DeepEqual(got.PathsImpaired, []string{"email-in"}) {
		t.Errorf("a degrade above down_at: %v / %v", got.Failed, got.PathsImpaired)
	}
	for _, c := range e.Schedule {
		if c.State == spec.StateDegraded {
			t.Errorf("%s reported degraded with no degraded_at declared", c.Node)
		}
		if c.Node == "booking" && c.T == "2026-11-03T13:00:00Z" {
			t.Error("the soft degrade changed the booking node's state")
		}
	}
	// Every stopped single service impairs exactly its own path.
	stopped := map[string]bool{}
	for _, tr := range e.Truth {
		if len(tr.Failed) == 1 && tr.Failed[0] != "dns" && len(tr.PathsImpaired) == 1 {
			stopped[tr.Failed[0]] = true
		}
	}
	for _, sys := range []string{"dc", "radius", "mail-out", "mail-in", "booking"} {
		if !stopped[sys] {
			t.Errorf("no incident fails %s alone and impairs only its own path", sys)
		}
	}
}

func TestSpineIsTopologicalAndSubstrateShared(t *testing.T) {
	e := estateOf(t, `parties:
  - id: o
    kind: org
    systems:
      - { id: db,    rule: { down_at: 0.5 }, expect_every: 60 }
      - { id: cache, rule: { down_at: 0.5 }, expect_every: 60 }
      - { id: app,   rule: { down_at: 0.5 }, expect_every: 60 }
      - { id: auth,  rule: { down_at: 0.5 }, expect_every: 60 }
      - { id: web,   rule: { down_at: 0.5 }, expect_every: 60 }
      - { id: net,   rule: { down_at: 0.5 }, expect_every: 60 }
      - { id: admin, rule: { down_at: 0.5 }, expect_every: 60 }
    dependencies:
      - { from: web,   on: app,   kind: service_call, loss: 0.3 }
      - { from: web,   on: auth,  kind: auth }
      - { from: app,   on: db,    kind: data }
      - { from: auth,  on: db,    kind: data }
      - { from: app,   on: cache, kind: shared_infrastructure }
      - { from: cache, on: net,   kind: service_call }
      - { from: admin, on: cache, kind: shared_infrastructure }
    products:
      - { id: shop,  entry: web }
      - { id: admin, entry: admin }
`)
	shop, admin := e.Paths[0], e.Paths[1]
	// web first; app before auth by spec order; db after both that call it.
	if want := []string{"web", "app", "auth", "db"}; !reflect.DeepEqual(shop.Spine, want) {
		t.Errorf("spine %v, want %v", shop.Spine, want)
	}
	// The substrate takes what the shared component needs, in spec order.
	if want := []string{"cache", "net"}; !reflect.DeepEqual(shop.Substrate, want) {
		t.Errorf("substrate %v, want %v", shop.Substrate, want)
	}
	if want := []string{"cache", "net"}; !reflect.DeepEqual(admin.Substrate, want) {
		t.Errorf("admin substrate %v, want %v", admin.Substrate, want)
	}
	// A system used by both paths is one node.
	seen := map[string]int{}
	for _, n := range e.Nodes {
		seen[n.ID]++
	}
	if seen["cache"] != 1 || len(e.Nodes) != 7 {
		t.Errorf("nodes %v", seen)
	}
	// Loss is dropped from the file: no edge, no partial state.
	data, _ := MarshalEstate(e)
	if strings.Contains(string(data), "loss") || strings.Contains(string(data), "0.3") {
		t.Error("an edge's loss leaked into estate.json")
	}
}

func TestRuleThresholds(t *testing.T) {
	half := 0.25
	r := spec.Rule{DownAt: 0.5}
	for f, want := range map[float64]string{0: "up", 0.3: "up", 0.49: "up", 0.5: "down", 1: "down"} {
		if got := r.State(f); got != want {
			t.Errorf("no degraded_at, %v: %s, want %s", f, got, want)
		}
	}
	r.DegradedAt = &half
	for f, want := range map[float64]string{0.1: "up", 0.25: "degraded", 0.4: "degraded", 0.5: "down"} {
		if got := r.State(f); got != want {
			t.Errorf("degraded_at 0.25, %v: %s, want %s", f, got, want)
		}
	}

	e := estateOf(t, `parties:
  - id: o
    kind: org
    systems:
      - { id: a, rule: { down_at: 0.5, degraded_at: 0.2 }, expect_every: 60 }
      - { id: b, rule: { down_at: 0.9 }, expect_every: 60 }
    dependencies:
      - { from: b, on: a, kind: service_call, loss: 0.8 }
    products:
      - { id: pa, entry: a }
      - { id: pb, entry: b }
incidents:
  - { id: i1, fault: { kind: degrade, target: a, severity: 0.3 }, window: { start: 2026-01-05T01:00:00Z, end: 2026-01-05T02:00:00Z } }
  - { id: i2, fault: { kind: stop, target: a },                   window: { start: 2026-01-05T02:00:00Z, end: 2026-01-05T03:00:00Z } }
  - { id: i3, fault: { kind: degrade, target: b, severity: 0.5 }, window: { start: 2026-01-05T05:00:00Z, end: 2026-01-05T06:00:00Z } }
`)
	want := []EstateChange{
		{"2026-01-05T01:00:00Z", "a", "degraded"},
		{"2026-01-05T02:00:00Z", "a", "down"}, // adjacent windows: one change, no up between
		{"2026-01-05T03:00:00Z", "a", "up"},
	}
	if !reflect.DeepEqual(e.Schedule, want) {
		t.Errorf("schedule %+v, want %+v", e.Schedule, want)
	}
	// i2: a stopped; b's requests fail at 0.8 through the edge, below its
	// own 0.9, so only pa is impaired. b's own degrade at 0.5 never reaches
	// its reporter's threshold either.
	if got := e.Truth[1]; !reflect.DeepEqual(got.Failed, []string{"a"}) || !reflect.DeepEqual(got.PathsImpaired, []string{"pa"}) {
		t.Errorf("i2: %+v", got)
	}
	if got := e.Truth[0]; !reflect.DeepEqual(got.Failed, []string{"a"}) || len(got.PathsImpaired) != 0 {
		t.Errorf("i1 (degraded, not down): %+v", got)
	}
	if got := e.Truth[2]; len(got.Failed) != 0 || len(got.PathsImpaired) != 0 {
		t.Errorf("i3: %+v", got)
	}
	data, _ := MarshalEstate(e)
	var m map[string]any
	json.Unmarshal(data, &m)
	if r := m["nodes"].([]any)[1].(map[string]any)["rule"].(map[string]any); r["degraded_at"] != nil {
		t.Errorf("an undeclared degraded_at must be null, got %v", r["degraded_at"])
	}
}

func TestEstateNeedsDeclaredRules(t *testing.T) {
	src := "version: 1\nname: e\nseed: 7\nhorizon: { start: 2026-01-05T00:00:00Z, hours: 24 }\nmetric: request_count\nobserver: o\nparties:\n  - id: o\n    kind: org\n    systems: [{ id: a }]\n    products: [{ id: p, entry: a }]\n"
	w, err := spec.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	run, _ := gen.Generate(w, w.Seed)
	if _, err := BuildEstate(run); err == nil || !strings.Contains(err.Error(), "no rule") {
		t.Fatalf("want a missing-rule error, got %v", err)
	}
	if err := Write(run, t.TempDir(), false); err == nil || !strings.Contains(err.Error(), "no populations") {
		t.Fatalf("an estate-only world must not write a bundle, got %v", err)
	}
}
