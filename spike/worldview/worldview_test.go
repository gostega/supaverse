package main

import (
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"testing"
)

// Every example world with customers is dumped, listed and served; an
// estate-only world is left out rather than failing the page.
func TestEveryWorldWithCustomersIsServed(t *testing.T) {
	data, err := build("../../spec/worlds")
	if err != nil {
		t.Fatal(err)
	}
	var index []struct{ Name, Title string }
	if err := json.Unmarshal(data["index.json"], &index); err != nil {
		t.Fatal(err)
	}
	if len(index) == 0 || len(index) != len(data)-2 {
		t.Fatalf("index lists %d worlds, %d data files", len(index), len(data)-2)
	}
	web, err := fs.Sub(webFS, "web")
	if err != nil {
		t.Fatal(err)
	}
	h := handler(web, data)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	for _, w := range index {
		if w.Name == "vet-clinic" {
			t.Error("vet-clinic is estate-only and has nothing to replay")
		}
		var d struct {
			Units     []unitRow `json:"units"`
			Incidents []incRow  `json:"incidents"`
		}
		if err := json.Unmarshal(get("/data/"+w.Name+".json").Body.Bytes(), &d); err != nil {
			t.Fatal(err)
		}
		if len(d.Units) == 0 || len(d.Incidents) == 0 {
			t.Errorf("%s: %d customers, %d incidents", w.Name, len(d.Units), len(d.Incidents))
		}
		for _, i := range d.Incidents {
			if len(i.Impair) == 0 || len(i.Intended) == 0 {
				t.Errorf("%s %s: nothing impaired or nothing attempted", w.Name, i.ID)
			}
		}
	}
	for path, want := range map[string]int{"/": 200, "/data/city.json": 200, "/city.js": 200, "/city.css": 200, "/incidents.html": 200, "/incidents.js": 200, "/incidents.css": 200, "/data/vet-clinic.json": 404} {
		if got := get(path).Code; got != want {
			t.Errorf("GET %s: %d, want %d", path, got, want)
		}
	}
}
