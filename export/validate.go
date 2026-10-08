package export

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"reflect"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schema/blastradius/*.json
var schemaFS embed.FS

const schemaBase = "https://example.invalid/blast-radius/schema/"

// compiler loads every vendored schema once per call.
func compiler() (*jsonschema.Compiler, error) {
	c := jsonschema.NewCompiler()
	entries, err := fs.ReadDir(schemaFS, "schema/blastradius")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		data, err := schemaFS.ReadFile("schema/blastradius/" + e.Name())
		if err != nil {
			return nil, err
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("schema %s: %w", e.Name(), err)
		}
		if err := c.AddResource(schemaBase+e.Name(), doc); err != nil {
			return nil, fmt.Errorf("schema %s: %w", e.Name(), err)
		}
	}
	return c, nil
}

// ValidateDoc checks one document against the consumer's schema for that
// file name ("incidents.json" is checked against incidents.schema.json).
func ValidateDoc(file string, v any) error {
	c, err := compiler()
	if err != nil {
		return err
	}
	return validateWith(c, file, v)
}

func validateWith(c *jsonschema.Compiler, file string, v any) error {
	name := file[:len(file)-len(".json")] + ".schema.json"
	sch, err := c.Compile(schemaBase + name)
	if err != nil {
		return fmt.Errorf("compile %s: %w", name, err)
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if err := sch.Validate(doc); err != nil {
		return fmt.Errorf("%s does not match %s: %w", file, name, err)
	}
	return nil
}

// Validate checks every register file against the consumer's schemas. A
// bundle is written only if this passes (docs/bundle.md).
func Validate(regs *Registers) error {
	c, err := compiler()
	if err != nil {
		return err
	}
	rv := reflect.ValueOf(regs).Elem()
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		if err := validateWith(c, rt.Field(i).Tag.Get("file"), rv.Field(i).Interface()); err != nil {
			return err
		}
	}
	return nil
}
