package generate

import (
	"reflect"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func TestDeterministicSeedBehavior(t *testing.T) {
	schema := &openapi3.SchemaRef{Value: &openapi3.Schema{
		Type: &openapi3.Types{"object"},
		Properties: map[string]*openapi3.SchemaRef{
			"firstName": {Value: &openapi3.Schema{Type: &openapi3.Types{"string"}}},
			"lastName":  {Value: &openapi3.Schema{Type: &openapi3.Types{"string"}}},
			"email":     {Value: &openapi3.Schema{Type: &openapi3.Types{"string"}, Format: "email"}},
			"amount":    {Value: &openapi3.Schema{Type: &openapi3.Types{"number"}}},
		},
		Required: []string{"firstName", "lastName", "email", "amount"},
	}}

	run := func() []string {
		res, err := Generate(schema, Options{Count: 3, Seed: 12345, Strict: true, Locale: "en-AU"})
		if err != nil {
			t.Fatalf("Generate failed: %v", err)
		}
		return res.Payloads
	}

	first := run()
	second := run()
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("payloads differ for same seed\nfirst=%v\nsecond=%v", first, second)
	}
}

func TestEnumSelectionDeterminism(t *testing.T) {
	schema := &openapi3.SchemaRef{Value: &openapi3.Schema{
		Type: &openapi3.Types{"object"},
		Properties: map[string]*openapi3.SchemaRef{
			"currency": {Value: &openapi3.Schema{Type: &openapi3.Types{"string"}, Enum: []any{"AUD", "NZD", "USD"}}},
		},
		Required: []string{"currency"},
	}}

	res1, err := Generate(schema, Options{Count: 5, Seed: 777, Strict: true, Locale: "en-AU"})
	if err != nil {
		t.Fatalf("Generate #1 failed: %v", err)
	}
	res2, err := Generate(schema, Options{Count: 5, Seed: 777, Strict: true, Locale: "en-AU"})
	if err != nil {
		t.Fatalf("Generate #2 failed: %v", err)
	}

	if !reflect.DeepEqual(res1.Payloads, res2.Payloads) {
		t.Fatalf("enum selection is not deterministic")
	}
}
