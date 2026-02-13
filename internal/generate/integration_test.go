package generate

import (
	"os"
	"reflect"
	"testing"
	"time"

	"testforge/internal/openapi"
)

func TestIntegrationDeterministicOutputFromSampleSpec(t *testing.T) {
	raw, err := os.ReadFile("../../samples/customer-api.yaml")
	if err != nil {
		t.Fatalf("read sample spec: %v", err)
	}
	mgr := openapi.NewManager(30 * time.Minute)
	spec, err := mgr.PutFromBytes("sample", raw)
	if err != nil {
		t.Fatalf("put spec: %v", err)
	}

	_, _, schema, err := mgr.ResolveRequestSchema(spec.ID, "createCustomer", "", "", "application/json")
	if err != nil {
		t.Fatalf("resolve schema: %v", err)
	}

	one, err := Generate(schema, Options{Count: 5, Seed: 12345, Strict: true, Locale: "en-AU"})
	if err != nil {
		t.Fatalf("generate #1 failed: %v", err)
	}
	two, err := Generate(schema, Options{Count: 5, Seed: 12345, Strict: true, Locale: "en-AU"})
	if err != nil {
		t.Fatalf("generate #2 failed: %v", err)
	}

	if !reflect.DeepEqual(one.Payloads, two.Payloads) {
		t.Fatalf("expected deterministic payload sequence")
	}
	if len(one.Payloads) != 5 {
		t.Fatalf("expected 5 payloads, got %d", len(one.Payloads))
	}
}
