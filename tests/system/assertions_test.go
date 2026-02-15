//go:build system

package system_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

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

func assertOverrideAppliedField(t *testing.T, payload any, fieldName, expected string) {
	t.Helper()
	m, ok := payload.(map[string]any)
	if !ok {
		t.Fatalf("payload root is not object")
	}
	v, ok := m[fieldName].(string)
	if !ok {
		t.Fatalf("payload %s missing or not string", fieldName)
	}
	if v != expected {
		t.Fatalf("override not applied, expected %s=%q got=%q", fieldName, expected, v)
	}
}

func assertStringFieldEndsWith(t *testing.T, payload any, fieldName, suffix string) string {
	t.Helper()
	m, ok := payload.(map[string]any)
	if !ok {
		t.Fatalf("payload root is not object")
	}
	v, ok := m[fieldName].(string)
	if !ok {
		t.Fatalf("payload %s missing or not string", fieldName)
	}
	if !strings.HasSuffix(v, suffix) {
		t.Fatalf("expected %s suffix %q, got %q", fieldName, suffix, v)
	}
	return v
}

func assertStringFieldOneOf(t *testing.T, payload any, fieldName string, allowed []string) {
	t.Helper()
	m, ok := payload.(map[string]any)
	if !ok {
		t.Fatalf("payload root is not object")
	}
	v, ok := m[fieldName].(string)
	if !ok {
		t.Fatalf("payload %s missing or not string", fieldName)
	}
	for _, candidate := range allowed {
		if v == candidate {
			return
		}
	}
	t.Fatalf("field %s=%q not in allowed set %v", fieldName, v, allowed)
}

func assertDateTimeFieldWithinDays(t *testing.T, payload any, fieldName string, now time.Time, minDays, maxDays int) {
	t.Helper()
	m, ok := payload.(map[string]any)
	if !ok {
		t.Fatalf("payload root is not object")
	}
	raw, ok := m[fieldName].(string)
	if !ok {
		t.Fatalf("payload %s missing or not string", fieldName)
	}
	got, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		t.Fatalf("field %s not RFC3339: %q", fieldName, raw)
	}
	minBound := now.AddDate(0, 0, minDays)
	maxBound := now.AddDate(0, 0, maxDays)
	if got.Before(minBound) || got.After(maxBound) {
		t.Fatalf("field %s=%s out of bounds [%s, %s]", fieldName, got.Format(time.RFC3339), minBound.Format(time.RFC3339), maxBound.Format(time.RFC3339))
	}
}

func assertMeaningfulPayloadForProfile(t *testing.T, payload any, profile string) {
	t.Helper()
	assertNoLorem(t, payload)

	obj, ok := payload.(map[string]any)
	if !ok {
		t.Fatalf("payload root expected object")
	}

	switch profile {
	case "customer":
		assertMeaningfulCustomerPayload(t, obj)
	case "petstore":
		assertMeaningfulPetstorePayload(t, obj)
	default:
		t.Fatalf("unknown meaningful profile: %s", profile)
	}
}

func assertMeaningfulCustomerPayload(t *testing.T, obj map[string]any) {
	t.Helper()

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

func assertMeaningfulPetstorePayload(t *testing.T, obj map[string]any) {
	t.Helper()

	name, ok := obj["name"].(string)
	if !ok || len(strings.TrimSpace(name)) < 2 {
		t.Fatalf("pet name not meaningful: %#v", obj["name"])
	}

	photoURLs, ok := obj["photoUrls"].([]any)
	if !ok || len(photoURLs) == 0 {
		t.Fatalf("photoUrls should be a non-empty array: %#v", obj["photoUrls"])
	}
	for i, raw := range photoURLs {
		s, ok := raw.(string)
		if !ok || strings.TrimSpace(s) == "" {
			t.Fatalf("photoUrls[%d] not meaningful: %#v", i, raw)
		}
	}

	if statusRaw, exists := obj["status"]; exists {
		status, ok := statusRaw.(string)
		if !ok {
			t.Fatalf("status should be a string: %#v", statusRaw)
		}
		switch status {
		case "available", "pending", "sold":
		default:
			t.Fatalf("status not in expected enum values: %q", status)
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
