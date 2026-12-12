package manifest

import (
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type schemaNode struct {
	ID                   string                `json:"$id"`
	Properties           map[string]schemaNode `json:"properties"`
	AdditionalProperties *schemaNode           `json:"additionalProperties"`
}

func (n *schemaNode) UnmarshalJSON(data []byte) error {
	if string(data) == "false" || string(data) == "true" {
		return nil
	}
	type plain schemaNode
	return json.Unmarshal(data, (*plain)(n))
}

func TestSchemaMatchesManifest(t *testing.T) {
	data, err := os.ReadFile("../../schema/ply.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var root schemaNode
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("schema isn't valid JSON: %v", err)
	}
	if root.ID != SchemaURL {
		t.Errorf("$id = %q, want SchemaURL %q", root.ID, SchemaURL)
	}
	same := func(what string, got map[string]schemaNode, want []string) {
		t.Helper()
		if g := slices.Sorted(maps.Keys(got)); !slices.Equal(g, slices.Sorted(slices.Values(want))) {
			t.Errorf("%s: schema has %v, code has %v", what, g, slices.Sorted(slices.Values(want)))
		}
	}
	same("top-level keys", root.Properties, slices.Collect(maps.Keys(knownKeys)))
	same("catalogue server", root.Properties["catalogue"].AdditionalProperties.Properties, jsonFields(Server{}))
	same("marketplace", root.Properties["marketplaces"].AdditionalProperties.Properties, jsonFields(Marketplace{}))
}

func jsonFields(v any) []string {
	var names []string
	for f := range reflect.TypeOf(v).Fields() {
		names = append(names, strings.Split(f.Tag.Get("json"), ",")[0])
	}
	return names
}
