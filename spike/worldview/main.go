// Command worldview serves the World View, two pages over the example worlds.
// The map (index.html) shows every organisation in every world as a building
// in a town, and how they trade. The incident replay (incidents.html) plays a
// world's incidents over its customers, systems and suppliers, with the
// world's truth beside what the organisation wrote down. The data is computed from the world
// specs at start-up, so the page always shows what this checkout generates.
//
// A spike: see README.md.
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

//go:embed web
var webFS embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8441", "address to serve on; 0.0.0.0:8441 to open it from another device")
	specs := flag.String("specs", "spec/worlds", "directory of world specs")
	out := flag.String("out", "", "write the page and its data to this directory and exit, instead of serving")
	flag.Parse()

	data, err := build(*specs)
	if err != nil {
		log.Fatal(err)
	}
	web, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	if *out != "" {
		if err := write(*out, web, data); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("wrote the page and %d data files to %s\n", len(data), *out)
		return
	}
	fmt.Printf("World View on http://%s\n", *addr)
	log.Fatal(http.ListenAndServe(*addr, handler(web, data)))
}

// build computes every data file the two pages read.
func build(specs string) (map[string][]byte, error) {
	data, err := dumpAll(specs)
	if err != nil {
		return nil, err
	}
	data["city.json"], err = dumpCity(specs)
	return data, err
}

func handler(web fs.FS, data map[string][]byte) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(web)))
	mux.HandleFunc("/data/", func(w http.ResponseWriter, r *http.Request) {
		b, ok := data[strings.TrimPrefix(r.URL.Path, "/data/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	})
	return mux
}

func write(dir string, web fs.FS, data map[string][]byte) error {
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		return err
	}
	entries, err := fs.ReadDir(web, ".")
	if err != nil {
		return err
	}
	for _, e := range entries {
		b, err := fs.ReadFile(web, e.Name())
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644); err != nil {
			return err
		}
	}
	for name, b := range data {
		if err := os.WriteFile(filepath.Join(dir, "data", name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
