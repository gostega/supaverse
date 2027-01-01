package main

import (
	"bytes"
	"encoding/json"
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
