package gen

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/gostega/supaverse/spec"
)

func toy(t *testing.T) *spec.World {
	t.Helper()
	w, err := spec.Load("../spec/worlds/toy-gateway.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestGenerateIsDeterministic(t *testing.T) {
	w := toy(t)
	a, err := Generate(w, w.Seed)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Generate(toy(t), w.Seed)
	if !reflect.DeepEqual(a.Units, b.Units) || !reflect.DeepEqual(a.Truth, b.Truth) || !reflect.DeepEqual(a.Records, b.Records) {
		t.Fatal("same seed, different run")
	}
	c, _ := Generate(toy(t), w.Seed+1)
	if reflect.DeepEqual(a.Units, c.Units) {
		t.Fatal("different seed, same population")
	}
}

func TestUnitIsIndependentOfPopulationSize(t *testing.T) {
	// A party's draws depend on (seed, population, id) only, so growing the
	// population leaves the existing parties exactly as they were.
	w := toy(t)
	small, _ := Generate(w, w.Seed)
	w2 := toy(t)
	w2.Populations[0].Count = 500
	big, _ := Generate(w2, w2.Seed)
	for i := range small.Units {
		if !reflect.DeepEqual(small.Units[i], big.Units[i]) {
			t.Fatalf("unit %s changed when the population grew", small.Units[i].ID)
		}
	}
}

func TestImpairMechanics(t *testing.T) {
	w := toy(t)
	// Stop of ledger: router needs it (loss 1), api-edge needs router (1),
	// reporting needs it (1). auth, shared-cache and the scheme are untouched.
	f := Impair(w, spec.Fault{Kind: spec.FaultStop, Target: "gateway/ledger"})
	for ref, want := range map[string]float64{"gateway/ledger": 1, "gateway/router": 1, "gateway/api-edge": 1, "gateway/reporting": 1} {
		if f[ref] != want {
			t.Errorf("%s: got %v want %v", ref, f[ref], want)
		}
	}
	for _, ref := range []string{"gateway/auth", "gateway/shared-cache", "scheme/network"} {
		if _, ok := f[ref]; ok {
			t.Errorf("%s should be unaffected, got %v", ref, f[ref])
		}
	}
	// Stop of auth reaches api-edge through the 0.65 edge only.
	f = Impair(w, spec.Fault{Kind: spec.FaultStop, Target: "gateway/auth"})
	if f["gateway/api-edge"] != 0.65 || len(f) != 2 {
		t.Errorf("auth stop: %v", f)
	}
	// Degrade of the scheme at 0.3 multiplies along the chain.
	f = Impair(w, spec.Fault{Kind: spec.FaultDegrade, Target: "scheme/network", Severity: 0.3})
	if f["gateway/router"] != 0.3 || f["gateway/api-edge"] != 0.3 {
		t.Errorf("scheme degrade: %v", f)
	}
}

func TestImpairCompoundsIndependentPaths(t *testing.T) {
	// a needs x (0.5) and b (1); b needs x (0.5). Two half-broken paths to
	// x compound: 1 - (1-0.5)(1-0.5) = 0.75, where a strongest-path model
	// would say 0.5. The world and the estimator differ here on purpose.
	w := &spec.World{
		Version: 1, Name: "w", Metric: "m", Observer: "p",
		Parties: []spec.Party{{ID: "p", Kind: "gateway", Systems: []spec.System{{ID: "a"}, {ID: "b"}, {ID: "x"}},
			Dependencies: []spec.Dependency{{From: "a", On: "x", Loss: 0.5}, {From: "a", On: "b"}, {From: "b", On: "x", Loss: 0.5}}}},
	}
	w.Normalize()
	f := Impair(w, spec.Fault{Kind: spec.FaultStop, Target: "p/x"})
	if math.Abs(f["p/a"]-0.75) > 1e-9 || f["p/b"] != 0.5 {
		t.Fatalf("got %v", f)
	}
}

func TestImpairTerminatesOnCycles(t *testing.T) {
	w := &spec.World{
		Version: 1, Name: "w", Metric: "m", Observer: "p",
		Parties: []spec.Party{{ID: "p", Kind: "gateway", Systems: []spec.System{{ID: "a"}, {ID: "b"}},
			Dependencies: []spec.Dependency{{From: "a", On: "b", Loss: 0.5}, {From: "b", On: "a", Loss: 0.5}}}},
	}
	w.Normalize()
	f := Impair(w, spec.Fault{Kind: spec.FaultDegrade, Target: "p/a", Severity: 0.4})
	if f["p/a"] != 0.4 || math.Abs(f["p/b"]-0.2) > 1e-9 {
		t.Fatalf("got %v", f)
	}
}

func TestLossShare(t *testing.T) {
	lost, rec, att := lossShare(1, 2, nil)
	if lost != 1 || rec != 0 || att != 3 {
		t.Errorf("total failure, 2 retries: %v %v %v", lost, rec, att)
	}
	lost, rec, att = lossShare(0.5, 1, &spec.Fallback{Keeps: 0.5})
	if lost != 0.125 || rec != 0.125 || att != 1.5 {
		t.Errorf("half failure, 1 retry, half kept: %v %v %v", lost, rec, att)
	}
	if lost, _, att := lossShare(0, 3, nil); lost != 0 || att != 1 {
		t.Errorf("no failure: %v %v", lost, att)
	}
}

// The hand-calculated control (blast-radius's own first test): under a
// total outage of the whole payment path, a party with no fallback loses
// exactly what it intended inside the window.
func TestControlCaseLedgerStop(t *testing.T) {
	w := toy(t)
	run, _ := Generate(w, w.Seed)
	var s = run.Truth[2]
	if s.Incident != "inc-0003" {
		t.Fatal("expected inc-0003 third")
	}
	checked := 0
	for _, us := range s.Units {
		u := unitByID(run, us.Party)
		if u.Fallback != nil || us.Product != "card-payments" {
			continue
		}
		if us.Lost != us.Intended || us.Recovered != 0 {
			t.Errorf("%s: lost %v of %v intended", us.Party, us.Lost, us.Intended)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no units checked")
	}
	// And the retry-free formula: a 0.65 edge with r retries loses 0.65^(r+1)
	// of the affected intents, which is far less than 0.65. The estimator
	// does not know about retries; this is the gap the backtest measures.
	auth := run.Truth[0]
	var lost, intended float64
	for _, us := range auth.Units {
		if us.Product == "card-payments" {
			lost += us.Lost + us.Recovered
			intended += us.Intended
		}
	}
	share := lost / intended
	if share < math.Pow(0.65, 4) || share > math.Pow(0.65, 2) {
		t.Errorf("auth incident lost share %.3f outside [0.65^4, 0.65^2]", share)
	}
}

func unitByID(run *Run, id string) Unit {
	for _, u := range run.Units {
		if u.ID == id {
			return u
		}
	}
	return Unit{}
}

func TestLogAndSummaryAgree(t *testing.T) {
	w := toy(t)
	run, _ := Generate(w, w.Seed)
	for _, s := range run.Truth {
		var lost float64
		for _, r := range run.Records {
			if r.Incident == s.Incident && r.Outcome == "failed" && r.Metric == w.Metric {
				lost += r.Value
			}
		}
		if lost != s.ByDepth[0].Lost[w.Metric] {
			t.Errorf("%s: log says %v lost, summary says %v", s.Incident, lost, s.ByDepth[0].Lost[w.Metric])
		}
	}
}

func TestHigherFidelityIsRefusedHonestly(t *testing.T) {
	w := toy(t)
	w.Fidelity.Overrides = map[string]int{"gateway": 1}
	if _, err := Generate(w, w.Seed); err == nil {
		t.Fatal("level 1 should be refused until it exists")
	}
}

// Two incidents in one hour bucket that do not overlap each other: every
// intent in the hour belongs to one of them or to neither, and the log must
// carry both (the review of PR 1 found the second one dropped).
func TestTwoIncidentsInOneHourBothReachTheLog(t *testing.T) {
	w := toy(t)
	w.Incidents = append(w.Incidents, spec.Incident{
		ID: "inc-0005", Title: "Ledger unavailable again",
		Fault:  spec.Fault{Kind: spec.FaultStop, Target: "gateway/ledger"},
		Window: spec.Window{Start: w.Incidents[2].Window.End.Add(5 * time.Minute), End: w.Incidents[2].Window.End.Add(25 * time.Minute)},
	})
	w.Normalize()
	if err := w.Validate(); err != nil {
		t.Fatal(err)
	}
	run, err := Generate(w, w.Seed)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range run.Truth {
		var lost float64
		for _, r := range run.Records {
			if r.Incident == s.Incident && r.Outcome == "failed" && r.Metric == w.Metric {
				lost += r.Value
			}
		}
		if lost == 0 || lost != s.ByDepth[0].Lost[w.Metric] {
			t.Errorf("%s: log says %v lost, summary says %v", s.Incident, lost, s.ByDepth[0].Lost[w.Metric])
		}
	}
	// And the hour still adds up: ok + failed + recovered == intended.
	hour := w.Incidents[2].Window.Start.Truncate(time.Hour)
	for _, u := range run.Units {
		b := int(hour.Sub(w.Horizon.Start).Hours())
		var count int
		var value float64
		for _, r := range run.Records {
			if r.Party == u.ID && r.Kind == "card-payments" && r.T.Equal(hour) {
				count += r.Count
				value += r.Value
			}
		}
		if count != u.Attempts["card-payments"][b] || value != u.Volume["card-payments"][b] {
			t.Fatalf("%s: hour splits to %d/%v, intended %d/%v", u.ID, count, value, u.Attempts["card-payments"][b], u.Volume["card-payments"][b])
		}
	}
}
