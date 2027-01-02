package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/spec"
)

type cityFile struct {
	Towns     []town         `json:"towns"`
	Companies []company      `json:"companies"`
	Incidents []cityIncident `json:"incidents"`
}

func loadCity(t *testing.T) cityFile {
	t.Helper()
	a, err := dumpCity("../../spec/worlds")
	if err != nil {
		t.Fatal(err)
	}
	b, err := dumpCity("../../spec/worlds")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("the same seed drew two different cities")
	}
	var c cityFile
	if err := json.Unmarshal(a, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// Every party of every world is on the map once, with a name and an address
// of its own, something it sells, and links that lead somewhere.
func TestEveryPartyHasAPlaceOnTheMap(t *testing.T) {
	c := loadCity(t)
	ids, names, addrs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, x := range c.Companies {
		if ids[x.ID] || names[x.Name] || addrs[x.Address] {
			t.Errorf("%s: id, name %q or address %q is used twice", x.ID, x.Name, x.Address)
		}
		ids[x.ID], names[x.Name], addrs[x.Address] = true, true, true
		if x.Name == "" || x.Address == "" || x.Trade == "" || len(x.Sells) == 0 {
			t.Errorf("%s is missing something: %+v", x.ID, x)
		}
	}
	for _, p := range []string{"toy-gateway", "tenancy-saas", "vet-clinic"} {
		w, err := spec.Load("../../spec/worlds/" + p + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		want := len(w.Parties)
		for _, pop := range w.Populations {
			want += pop.Count
		}
		got := 0
		for _, x := range c.Companies {
			if x.World == p {
				got++
			}
		}
		if got != want {
			t.Errorf("%s: %d on the map, %d in the world", p, got, want)
		}
	}
	for _, x := range c.Companies {
		for _, l := range append(append([]link{}, x.Buys...), x.Depends...) {
			if !ids[l.To] || l.To == x.ID {
				t.Errorf("%s links to %q", x.ID, l.To)
			}
		}
		if x.Provider != "" && !ids[x.Provider] {
			t.Errorf("%s runs on %q, which is not on the map", x.ID, x.Provider)
		}
	}
	for _, i := range c.Incidents {
		if !ids[i.At] || !ids[i.Hits] || i.End <= i.Start || i.Start < 0 || i.End > cityHours {
			t.Errorf("incident %+v", i)
		}
	}
}

// The map runs each world for a full week; the hours the world declares must
// come out exactly as the world itself generates them.
func TestTheWeekContinuesTheWorld(t *testing.T) {
	c := loadCity(t)
	w, err := spec.Load("../../spec/worlds/toy-gateway.yaml")
	if err != nil {
		t.Fatal(err)
	}
	run, err := gen.Generate(w, w.Seed)
	if err != nil {
		t.Fatal(err)
	}
	vol := map[string][]int64{}
	for _, x := range c.Companies {
		vol[x.ID] = x.Volume
	}
	for _, u := range run.Units {
		got := vol["toy-gateway/"+u.ID]
		if len(got) != cityHours {
			t.Fatalf("%s: %d hours", u.ID, len(got))
		}
		for h, v := range u.Volume[u.Products[0]] {
			if d := float64(got[h]) - v; d > 0.5 || d < -0.5 {
				t.Fatalf("%s hour %d: map %d, world %f", u.ID, h, got[h], v)
			}
		}
	}
}

// Two companies never stand on the same ground.
func TestBuildingsDoNotOverlap(t *testing.T) {
	c := loadCity(t)
	for i, a := range c.Companies {
		for _, b := range c.Companies[i+1:] {
			if a.Town == b.Town && a.X < b.X+b.W-.01 && b.X < a.X+a.W-.01 && a.Y < b.Y+b.D-.01 && b.Y < a.Y+a.D-.01 {
				t.Errorf("%s and %s overlap", a.ID, b.ID)
			}
		}
	}
}

// Worlds passed with -specs can be larger or emptier than the examples.
func TestAnUnusualWorldStillDraws(t *testing.T) {
	load := func(name string) *spec.World {
		w, err := spec.Load("../../spec/worlds/" + name + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	draw := func(w *spec.World) cityFile {
		t.Helper()
		b, err := drawCity([]*spec.World{w})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), `"incidents":null`) {
			t.Error("incidents is null; the page needs a list")
		}
		var c cityFile
		if err := json.Unmarshal(b, &c); err != nil {
			t.Fatal(err)
		}
		return c
	}

	big := load("tenancy-saas") // more companies than made-up words, more blocks than street names
	big.Populations[0].Count = 1500
	names, addrs := map[string]bool{}, map[string]bool{}
	crowded := draw(big)
	for i, a := range crowded.Towns {
		for _, b := range crowded.Towns[i+1:] {
			if need := float64(a.N+b.N) / 2 * (blockSize + roadWidth); math.Abs(a.X-b.X) < need && math.Abs(a.Y-b.Y) < need {
				t.Errorf("%s and %s overlap", a.Name, b.Name)
			}
		}
	}
	for _, x := range crowded.Companies {
		if names[x.Name] || addrs[x.Address] {
			t.Errorf("name %q or address %q is used twice", x.Name, x.Address)
		}
		names[x.Name], addrs[x.Address] = true, true
	}

	none := load("tenancy-saas") // some customers that take nothing, and no incidents
	for i := range none.Populations[0].Products {
		none.Populations[0].Products[i].Probability = 0.5
	}
	none.Incidents, none.Degradations = nil, nil
	for _, x := range draw(none).Companies {
		if x.Persona != "" && len(x.Volume) != cityHours {
			t.Errorf("%s has %d hours of volume, want %d", x.ID, len(x.Volume), cityHours)
		}
	}
	b, err := dump(none)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"incidents":null`, `"degradations":null`, `"Products":null`} {
		if strings.Contains(string(b), k) {
			t.Errorf("the replay file has %s; the page needs a list", k)
		}
	}

	// the order products are listed in does not change what volume means
	a, r := load("toy-gateway"), load("toy-gateway")
	ps := r.Populations[0].Products
	ps[0], ps[1] = ps[1], ps[0]
	want := map[string]int64{}
	for _, x := range draw(a).Companies {
		if x.Persona != "" {
			want[x.ID] = x.Volume[0]
		}
	}
	for _, x := range draw(r).Companies {
		if w := want[x.ID]; x.Persona != "" && w > 0 && x.Volume[0] < w/100 {
			t.Errorf("%s: first hour is %d, was %d before reordering products", x.ID, x.Volume[0], w)
		}
	}
}

func TestAWorldCannotTakeThePagesOwnFileNames(t *testing.T) {
	b, err := os.ReadFile("../../spec/worlds/tenancy-saas.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"city", "index"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "w.yaml"), []byte(strings.Replace(string(b), "name: tenancy-saas", "name: "+n, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := build(dir); err == nil || !strings.Contains(err.Error(), "cannot be called") {
			t.Errorf("a world named %s: got error %v", n, err)
		}
	}
}

func TestTwoWorldsCannotShareAName(t *testing.T) {
	b, err := os.ReadFile("../../spec/worlds/tenancy-saas.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range []string{"a.yaml", "b.yaml"} {
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := build(dir); err == nil || !strings.Contains(err.Error(), "already used") {
		t.Errorf("got error %v", err)
	}
}

// An outage that stops one of two products fails that product's share of the
// volume, not all or none of it.
func TestAnOutageCountsEveryProduct(t *testing.T) {
	w, err := spec.Load("../../spec/worlds/toy-gateway.yaml")
	if err != nil {
		t.Fatal(err)
	}
	obs := w.Party(w.Observer)
	for i := range obs.Products {
		obs.Products[i].Metric = w.Metric
	}
	w.Incidents = w.Incidents[:1]
	w.Incidents[0].Fault = spec.Fault{Kind: "stop", Target: obs.ID + "/reporting"}
	_, incs, err := cityWorld(w)
	if err != nil {
		t.Fatal(err)
	}
	if f := incs[0].Fails; f <= 0 || f >= 1 {
		t.Errorf("stopping reporting fails %v of attempts, want some but not all", f)
	}
}

func TestTwoSystemsCannotShareARegisterName(t *testing.T) {
	w, err := spec.Load("../../spec/worlds/tenancy-saas.yaml")
	if err != nil {
		t.Fatal(err)
	}
	obs := w.Party(w.Observer)
	obs.Systems = append(obs.Systems, spec.System{ID: "idp.sso", Name: "Shadow"})
	if _, err := dump(w); err == nil || !strings.Contains(err.Error(), "rename one") {
		t.Errorf("got error %v", err)
	}
}

// Cities stand where they are on the globe, in order of their time zones, and
// the globe grows when a town would not fit.
func TestCitiesStandOnTheGlobe(t *testing.T) {
	b, err := dumpCity("../../spec/worlds")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Globe float64 `json:"globe"`
		Towns []town  `json:"towns"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if c.Globe != globeWidth {
		t.Errorf("the example towns should fit: the globe is %.0f wide, not %.0f", c.Globe, globeWidth)
	}
	west := math.Inf(-1)
	for _, x := range c.Towns {
		across, down := x.X-x.Y, (x.X+x.Y)/2
		if e := math.Hypot(across/(c.Globe/2), down/(c.Globe/4)); e >= 1 {
			t.Errorf("%s is off the globe", x.Name)
		}
		if across <= west {
			t.Errorf("%s is not east of the zone before it", x.Name)
		}
		if (down < 0) != (x.Lat > 0) {
			t.Errorf("%s is on the wrong side of the equator", x.Name)
		}
		west = across
	}
	big := []town{{N: 20}, {N: 20}}
	big[0].X, big[0].Y = onGlobe(0, 0)
	big[1].X, big[1].Y = onGlobe(0, 15)
	if spread(big) <= globeWidth {
		t.Error("two big towns an hour apart did not make the globe grow")
	}
}

// Zones a day apart share a meridian but not a spot.
func TestZonesADayApartDoNotCollide(t *testing.T) {
	for _, off := range [][2]int{{-12, 12}, {-11, 13}, {-10, 14}} {
		w, err := spec.Load("../../spec/worlds/tenancy-saas.yaml")
		if err != nil {
			t.Fatal(err)
		}
		for i := range w.Parties {
			w.Parties[i].UTCOffsetHours = off[i%2]
		}
		if _, err := drawCity([]*spec.World{w}); err != nil {
			t.Errorf("%d and %d: %v", off[0], off[1], err)
		}
	}
}

// Every trade has names, and none is left with its blanks showing.
func TestCompanyNamesAreFilledIn(t *testing.T) {
	for persona, list := range trades {
		for _, tr := range list {
			if len(tradeNames[tr.name]) == 0 {
				t.Errorf("%s: no names for %q", persona, tr.name)
			}
		}
	}
	for _, c := range loadCity(t).Companies {
		if strings.ContainsAny(c.Name+c.Owner, "{}") {
			t.Errorf("%s is called %q, run by %q", c.ID, c.Name, c.Owner)
		}
	}
}
