package generate

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"testforge/internal/directives"
	"testforge/internal/format"
	"testforge/internal/openapi"
	"testforge/internal/validate"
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

func TestIntegrationGenerateWithDirectives(t *testing.T) {
	raw, err := os.ReadFile("../../samples/customer-api.yaml")
	if err != nil {
		t.Fatalf("read sample spec: %v", err)
	}
	mgr := openapi.NewManager(30 * time.Minute)
	spec, err := mgr.PutFromBytes("sample-directives", raw)
	if err != nil {
		t.Fatalf("put spec: %v", err)
	}

	_, _, schema, err := mgr.ResolveRequestSchema(spec.ID, "createCustomer", "", "", "application/json")
	if err != nil {
		t.Fatalf("resolve schema: %v", err)
	}

	now := "2026-02-15T00:00:00Z"
	res, err := Generate(schema, Options{
		Count:  10,
		Seed:   12345,
		Strict: true,
		Locale: "en-AU",
		Directives: []directives.Directive{
			{Path: "$.email", Kind: directives.KindFixed, Value: "customer"},
			{Path: "$.email", Kind: directives.KindSuffix, Value: "@anz.com"},
			{Path: "$.status", Kind: directives.KindOneOf, Values: []any{"ACTIVE", "PENDING"}},
			{Path: "$.startDate", Kind: directives.KindDateRelative, Direction: "future", MinDays: 1, MaxDays: 90, Format: "date-time", Now: now},
			{Path: "$.email", Kind: directives.KindUnique},
		},
	})
	if err != nil {
		t.Fatalf("generate with directives failed: %v", err)
	}
	if len(res.Payloads) != 10 {
		t.Fatalf("expected 10 payloads, got %d", len(res.Payloads))
	}

	refNow, err := time.Parse(time.RFC3339, now)
	if err != nil {
		t.Fatalf("parse now: %v", err)
	}
	maxFuture := refNow.AddDate(0, 0, 90)
	seenEmails := map[string]struct{}{}

	for i, payloadText := range res.Payloads {
		var payload any
		if err := json.Unmarshal([]byte(payloadText), &payload); err != nil {
			t.Fatalf("payload[%d] invalid json: %v\n%s", i, err, payloadText)
		}
		if err := validate.PayloadAgainstSchema(schema, payload); err != nil {
			t.Fatalf("payload[%d] schema mismatch: %v\n%s", i, err, payloadText)
		}

		obj, ok := payload.(map[string]any)
		if !ok {
			t.Fatalf("payload[%d] root is not object", i)
		}

		email, ok := obj["email"].(string)
		if !ok {
			t.Fatalf("payload[%d] email missing or invalid", i)
		}
		if !strings.HasSuffix(email, "@anz.com") {
			t.Fatalf("payload[%d] email does not end with @anz.com: %s", i, email)
		}
		if _, exists := seenEmails[email]; exists {
			t.Fatalf("payload[%d] duplicate email in batch: %s", i, email)
		}
		seenEmails[email] = struct{}{}

		status, ok := obj["status"].(string)
		if !ok || (status != "ACTIVE" && status != "PENDING") {
			t.Fatalf("payload[%d] status not in expected oneOf: %#v", i, obj["status"])
		}

		startDate, ok := obj["startDate"].(string)
		if !ok {
			t.Fatalf("payload[%d] startDate missing or invalid", i)
		}
		parsed, err := time.Parse(time.RFC3339, startDate)
		if err != nil {
			t.Fatalf("payload[%d] startDate is not RFC3339: %s", i, startDate)
		}
		if !parsed.After(refNow) || parsed.After(maxFuture) {
			t.Fatalf("payload[%d] startDate out of directive bounds: %s", i, startDate)
		}

		canonical, err := format.CanonicalizeBytes([]byte(payloadText))
		if err != nil {
			t.Fatalf("payload[%d] canonicalize failed: %v", i, err)
		}
		if canonical != payloadText {
			t.Fatalf("payload[%d] does not match canonical formatting", i)
		}
	}
}
