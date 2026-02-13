//go:build system

package system_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"testforge/internal/format"
	"testforge/internal/openapi"
	"testforge/internal/validate"
)

func assertCanonicalJSON(t *testing.T, payload string) {
	t.Helper()
	got, err := format.CanonicalizeBytes([]byte(payload))
	if err != nil {
		t.Fatalf("canonicalize payload failed: %v", err)
	}
	if got != payload {
		t.Fatalf("payload formatting does not match canonical formatter")
	}
}

func assertOperationExists(t *testing.T, operations []openapi.Operation, operationID string) {
	t.Helper()
	for _, op := range operations {
		if op.OperationID == operationID {
			return
		}
	}
	t.Fatalf("operationId %s not found in imported spec operations", operationID)
}

func assertPayloadMatchesSchema(t *testing.T, schema *openapi3.SchemaRef, payload any, idx int, payloadText string) {
	t.Helper()
	if err := validate.PayloadAgainstSchema(schema, payload); err != nil {
		t.Fatalf("payload[%d] schema mismatch: %v\npayload=%s", idx, err, payloadText)
	}
}

func assertOverrideApplied(t *testing.T, payload any, expected string) {
	t.Helper()
	m, ok := payload.(map[string]any)
	if !ok {
		t.Fatalf("payload root is not object")
	}
	v, ok := m["userId"].(string)
	if !ok {
		t.Fatalf("payload userId missing or not string")
	}
	if v != expected {
		t.Fatalf("override not applied, expected userId=%q got=%q", expected, v)
	}
}

func assertMeaningfulPayload(t *testing.T, payload any) {
	t.Helper()
	assertNoLorem(t, payload)

	obj, ok := payload.(map[string]any)
	if !ok {
		t.Fatalf("payload root expected object")
	}

	if v, ok := obj["email"]; ok {
		s, ok := v.(string)
		if !ok || !regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`).MatchString(s) {
			t.Fatalf("email is not meaningful: %#v", v)
		}
	}
	if v, ok := obj["mobile"]; ok {
		s, ok := v.(string)
		if !ok || !regexp.MustCompile(`^04\d{8}$`).MatchString(s) {
			t.Fatalf("mobile is not meaningful AU format: %#v", v)
		}
	}
	if v, ok := obj["postcode"]; ok {
		s, ok := v.(string)
		if !ok || !regexp.MustCompile(`^\d{4}$`).MatchString(s) {
			t.Fatalf("postcode is not meaningful AU format: %#v", v)
		}
	}
	if v, ok := obj["state"]; ok {
		s, ok := v.(string)
		if !ok || !isAUState(s) {
			t.Fatalf("state is not meaningful AU code: %#v", v)
		}
	}
	if v, ok := obj["currency"]; ok {
		s, ok := v.(string)
		if !ok || !regexp.MustCompile(`^[A-Z]{3}$`).MatchString(s) {
			t.Fatalf("currency is not meaningful ISO-style code: %#v", v)
		}
	}
	if v, ok := obj["amount"]; ok {
		switch n := v.(type) {
		case float64:
			if n <= 0 {
				t.Fatalf("amount must be positive: %#v", v)
			}
		case int:
			if n <= 0 {
				t.Fatalf("amount must be positive: %#v", v)
			}
		default:
			t.Fatalf("amount should be numeric, got %#v", v)
		}
	}
	if v, ok := obj["firstName"]; ok {
		s, ok := v.(string)
		if !ok || len(strings.TrimSpace(s)) < 2 {
			t.Fatalf("firstName not meaningful: %#v", v)
		}
	}
	if v, ok := obj["lastName"]; ok {
		s, ok := v.(string)
		if !ok || len(strings.TrimSpace(s)) < 2 {
			t.Fatalf("lastName not meaningful: %#v", v)
		}
	}
}

func assertNoLorem(t *testing.T, v any) {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		for _, child := range x {
			assertNoLorem(t, child)
		}
	case []any:
		for _, child := range x {
			assertNoLorem(t, child)
		}
	case string:
		lower := strings.ToLower(x)
		if strings.Contains(lower, "lorem") || strings.Contains(lower, "ipsum") {
			t.Fatalf("placeholder text detected in payload: %q", x)
		}
	}
}

func isAUState(v string) bool {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "NSW", "VIC", "QLD", "WA", "SA", "TAS", "ACT", "NT":
		return true
	default:
		return false
	}
}
