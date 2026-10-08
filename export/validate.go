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

// Validate checks every register file against the consumer's schemas. A
// bundle is written only if this passes (docs/bundle.md).
func Validate(regs *Registers) error {
	c := jsonschema.NewCompiler()
	entries, err := fs.ReadDir(schemaFS, "schema/blastradius")
	if err != nil {
		return err
	}
	for _, e := range entries {
		data, err := schemaFS.ReadFile("schema/blastradius/" + e.Name())
		if err != nil {
			return err
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("schema %s: %w", e.Name(), err)
		}
		if err := c.AddResource(schemaBase+e.Name(), doc); err != nil {
			return fmt.Errorf("schema %s: %w", e.Name(), err)
		}
	}
	rv := reflect.ValueOf(regs).Elem()
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		file := rt.Field(i).Tag.Get("file")
		name := file[:len(file)-len(".json")] + ".schema.json"
		sch, err := c.Compile(schemaBase + name)
		if err != nil {
			return fmt.Errorf("compile %s: %w", name, err)
		}
		data, err := json.Marshal(rv.Field(i).Interface())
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
	}
	return nil
}
