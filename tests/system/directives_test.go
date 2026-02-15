//go:build system

package system_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestSystem_API_Directives_DataDrivenSpecs(t *testing.T) {
	infraUpHook(t)
	assertDirectivesDiscovery(t)

	for _, tc := range directiveSpecCases() {
		tc := tc
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			infraUpHook(t)

			specPath := filepath.Join(repoRoot, tc.File)
			specBytes, err := os.ReadFile(specPath)
			if err != nil {
				t.Fatalf("read spec file %s: %v", specPath, err)
			}

			imported := importSpecViaAPI(t, tc.Name+"-directives", string(specBytes))
			if imported.SpecID == "" {
				t.Fatalf("expected non-empty specId")
			}
			assertOperationExists(t, imported.Operations, tc.OperationID)

			localSchema := resolveSchemaFromLocalSpec(t, tc.Name, specBytes, tc.OperationID)

			const (
				count      = 10
				dateNowRFC = "2026-02-15T00:00:00Z"
			)
			dateNow, err := time.Parse(time.RFC3339, dateNowRFC)
			if err != nil {
				t.Fatalf("parse fixed now value: %v", err)
			}

			directivesBody := []map[string]any{
				{"path": "$.firstName", "kind": "fixed", "value": "DirectiveFirst"},
				{"path": "$.email", "kind": "fixed", "value": "customer"},
				{"path": "$.email", "kind": "suffix", "value": "@anz.com"},
				{"path": "$.status", "kind": "oneOf", "values": []string{"ACTIVE", "PENDING"}},
				{"path": "$.startDate", "kind": "dateRelative", "direction": "future", "minDays": 1, "maxDays": 90, "format": "date-time", "now": dateNowRFC},
				{"path": "$.email", "kind": "unique"},
			}

			baseReq := map[string]any{
				"specId":      imported.SpecID,
				"operationId": tc.OperationID,
				"method":      tc.Method,
				"path":        tc.Path,
				"contentType": "application/json",
				"count":       count,
				"seed":        tc.Seed + 901,
				"strict":      true,
				"locale":      "en-AU",
				"save":        false,
				"directives":  directivesBody,
				"overrides": []map[string]any{
					{"path": "$.firstName", "type": "string", "value": "override-first"},
				},
			}

			genA := generateViaAPI(t, baseReq)
			if len(genA.Payloads) != count {
				t.Fatalf("expected %d payloads, got %d", count, len(genA.Payloads))
			}
			if len(genA.Warnings) != 0 {
				t.Fatalf("expected zero warnings in strict mode, got: %#v", genA.Warnings)
			}
			expectedDirectivesApplied := count * len(directivesBody)
			if genA.Meta.DirectivesApplied != expectedDirectivesApplied {
				t.Fatalf("expected directivesApplied=%d, got %d", expectedDirectivesApplied, genA.Meta.DirectivesApplied)
			}
			if len(genA.Meta.DirectiveWarnings) != 0 {
				t.Fatalf("expected zero directive warnings in strict mode, got: %#v", genA.Meta.DirectiveWarnings)
			}
			if genA.Meta.OverridesApplied != count {
				t.Fatalf("expected overridesApplied=%d, got %d", count, genA.Meta.OverridesApplied)
			}

			emailsSeen := make(map[string]struct{}, count)
			for idx, payloadText := range genA.Payloads {
				payload := parsePayload(t, payloadText)
				assertCanonicalJSON(t, payloadText)
				assertPayloadMatchesSchema(t, localSchema, payload, idx, payloadText)
				assertMeaningfulPayloadForProfile(t, payload, tc.MeaningfulProfile)

				assertOverrideAppliedField(t, payload, "firstName", "override-first")
				email := assertStringFieldEndsWith(t, payload, "email", "@anz.com")
				if _, exists := emailsSeen[email]; exists {
					t.Fatalf("email is not unique in batch: %s", email)
				}
				emailsSeen[email] = struct{}{}

				assertStringFieldOneOf(t, payload, "status", []string{"ACTIVE", "PENDING"})
				assertDateTimeFieldWithinDays(t, payload, "startDate", dateNow, 1, 90)
			}

			genB := generateViaAPI(t, baseReq)
			if !reflect.DeepEqual(genA.Payloads, genB.Payloads) {
				t.Fatalf("same seed+directives should produce identical payload sequence")
			}

			variantReq := cloneMap(baseReq)
			variantReq["seed"] = tc.Seed + 902
			genC := generateViaAPI(t, variantReq)
			if reflect.DeepEqual(genA.Payloads, genC.Payloads) {
				t.Fatalf("different seed should produce different payload sequence")
			}
		})
	}
}

func assertDirectivesDiscovery(t *testing.T) {
	t.Helper()

	body := getJSON(t, http.MethodGet, "/api/v1/directives", nil, http.StatusOK)
	var resp struct {
		Directives []struct {
			Kind string `json:"kind"`
		} `json:"directives"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("decode directives response failed: %v", err)
	}
	if len(resp.Directives) == 0 {
		t.Fatalf("expected directives discovery list to be non-empty")
	}

	seen := make(map[string]struct{}, len(resp.Directives))
	for _, d := range resp.Directives {
		seen[d.Kind] = struct{}{}
	}
	requiredKinds := []string{"fixed", "oneOf", "suffix", "dateRelative", "unique", "exclude"}
	for _, k := range requiredKinds {
		if _, ok := seen[k]; !ok {
			t.Fatalf("directives discovery missing kind: %s", k)
		}
	}

	if len(resp.Directives) < 10 {
		t.Fatalf("expected broader directives coverage, got only %d", len(resp.Directives))
	}
}
