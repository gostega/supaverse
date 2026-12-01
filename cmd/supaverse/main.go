// Command supaverse checks world specs and writes bundles.
//
//	supaverse check <world.yaml>
//	supaverse bundle <world.yaml> --out <dir> [--seed N] [--force]
//	supaverse estate <world.yaml> --out <file> [--seed N]
//	supaverse version
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/gostega/supaverse/export"
	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/internal/version"
	"github.com/gostega/supaverse/spec"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "check":
		err = check(os.Args[2:])
	case "bundle":
		err = bundle(os.Args[2:])
	case "estate":
		err = estate(os.Args[2:])
	case "version":
		fmt.Println(version.Version)
	case "-h", "--help", "help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "supaverse:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `supaverse — a seedable world generator and emulator

  supaverse check  <world.yaml>                            validate a world spec
  supaverse bundle <world.yaml> --out <dir> [--seed N] [--force]
                                                           generate (level 0) and write a bundle
  supaverse estate <world.yaml> --out <file> [--seed N]    write the observer's estate.json (docs/estate.md)
  supaverse version
`)
}

func check(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("check takes one world file")
	}
	w, err := spec.Load(args[0])
	if err != nil {
		return err
	}
	units := 0
	for _, p := range w.Populations {
		units += p.Count
	}
	fmt.Printf("%s: ok — %d parties, %d generated, %d incidents, observer %s depth %d, fidelity default %d\n",
		args[0], len(w.Parties), units, len(w.Incidents), w.Observer, w.Depth, w.Fidelity.Default)
	return nil
}

func bundle(args []string) error {
	fs := flag.NewFlagSet("bundle", flag.ContinueOnError)
	out := fs.String("out", "", "bundle directory to write (required)")
	seed := fs.Uint64("seed", 0, "world seed; defaults to the spec's (0 is a valid seed when given)")
	force := fs.Bool("force", false, "rewrite a non-empty bundle directory")
	var path string
	// Accept the world file before or after the flags.
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		path, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if path == "" && fs.NArg() == 1 {
		path = fs.Arg(0)
	}
	if path == "" || *out == "" {
		return fmt.Errorf("bundle needs a world file and --out")
	}
	w, err := spec.Load(path)
	if err != nil {
		return err
	}
	s := w.Seed
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "seed" {
			s = *seed
		}
	})
	run, err := gen.Generate(w, s)
	if err != nil {
		return err
	}
	if err := export.Write(run, *out, *force); err != nil {
		return err
	}
	fmt.Printf("wrote %s: seed %d, %d units, %d incidents, %d truth records\n", *out, s, len(run.Units), len(run.Truth), len(run.Records))
	return nil
}

func estate(args []string) error {
	fs := flag.NewFlagSet("estate", flag.ContinueOnError)
	out := fs.String("out", "", "estate.json to write (required)")
	seed := fs.Uint64("seed", 0, "world seed; defaults to the spec's (0 is a valid seed when given)")
	var path string
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		path, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if path == "" && fs.NArg() == 1 {
		path = fs.Arg(0)
	}
	if path == "" || *out == "" {
		return fmt.Errorf("estate needs a world file and --out")
	}
	w, err := spec.Load(path)
	if err != nil {
		return err
	}
	s := w.Seed
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "seed" {
			s = *seed
		}
	})
	run, err := gen.Generate(w, s)
	if err != nil {
		return err
	}
	if err := export.WriteEstate(run, *out); err != nil {
		return err
	}
	fmt.Printf("wrote %s: seed %d, %d incidents\n", *out, s, len(run.Truth))
	return nil
}
