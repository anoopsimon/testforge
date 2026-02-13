//go:build system

package system_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSystem_API_Generate_DataDrivenSpecs(t *testing.T) {
	for _, tc := range systemSpecCases() {
		tc := tc
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			infraUpHook(t)

			specPath := filepath.Join(repoRoot, tc.File)
			specBytes, err := os.ReadFile(specPath)
			if err != nil {
				t.Fatalf("read spec file %s: %v", specPath, err)
			}

			imported := importSpecViaAPI(t, tc.Name, string(specBytes))
			if imported.SpecID == "" {
				t.Fatalf("expected non-empty specId")
			}
			assertOperationExists(t, imported.Operations, tc.OperationID)

			operationsResp := getJSON(t, http.MethodGet, fmt.Sprintf("/api/v1/specs/%s/operations", imported.SpecID), nil, http.StatusOK)
			if !bytes.Contains(operationsResp, []byte(tc.OperationID)) {
				t.Fatalf("operations response missing operationId=%s", tc.OperationID)
			}

			localSchema := resolveSchemaFromLocalSpec(t, tc.Name, specBytes, tc.OperationID)

			baseReq := map[string]any{
				"specId":      imported.SpecID,
				"operationId": tc.OperationID,
				"method":      tc.Method,
				"path":        tc.Path,
				"contentType": "application/json",
				"count":       tc.ExpectedCount,
				"seed":        tc.Seed,
				"strict":      true,
				"locale":      "en-AU",
				"save":        false,
				"overrides": []map[string]any{
					{"path": tc.OverridePath, "type": "string", "value": tc.OverrideValue},
				},
			}

			genA := generateViaAPI(t, baseReq)
			if len(genA.Payloads) != tc.ExpectedCount {
				t.Fatalf("expected %d payloads, got %d", tc.ExpectedCount, len(genA.Payloads))
			}
			if len(genA.Warnings) != 0 {
				t.Fatalf("expected zero warnings in strict mode, got: %#v", genA.Warnings)
			}
			if genA.Meta.OverridesApplied != tc.ExpectedCount {
				t.Fatalf("expected overridesApplied=%d, got %d", tc.ExpectedCount, genA.Meta.OverridesApplied)
			}

			for idx, payloadText := range genA.Payloads {
				payload := parsePayload(t, payloadText)
				assertCanonicalJSON(t, payloadText)
				assertPayloadMatchesSchema(t, localSchema, payload, idx, payloadText)
				assertMeaningfulPayloadForProfile(t, payload, tc.MeaningfulProfile)
				assertOverrideAppliedField(t, payload, tc.OverrideField, tc.OverrideValue)
			}

			genB := generateViaAPI(t, baseReq)
			if !reflect.DeepEqual(genA.Payloads, genB.Payloads) {
				t.Fatalf("same seed should produce identical payload sequence")
			}

			fallbackReq := cloneMap(baseReq)
			fallbackReq["operationId"] = ""
			fallbackReq["method"] = tc.Method
			fallbackReq["path"] = tc.Path
			genByPath := generateViaAPI(t, fallbackReq)
			if !reflect.DeepEqual(genA.Payloads, genByPath.Payloads) {
				t.Fatalf("method+path fallback should match operationId-based generation for same seed")
			}

			variantReq := cloneMap(baseReq)
			variantReq["seed"] = tc.Seed + 1
			genC := generateViaAPI(t, variantReq)
			if reflect.DeepEqual(genA.Payloads, genC.Payloads) {
				t.Fatalf("different seed should produce different payload sequence")
			}

			if tc.XMLOnlyOpID != "" {
				xmlReq := map[string]any{
					"specId":      imported.SpecID,
					"operationId": tc.XMLOnlyOpID,
					"contentType": "application/json",
					"count":       1,
					"seed":        tc.Seed,
					"strict":      true,
				}
				respBody := postJSON(t, "/api/v1/generate", xmlReq, http.StatusBadRequest)
				var errResp errorResponse
				if err := json.Unmarshal(respBody, &errResp); err != nil {
					t.Fatalf("decode xml-only error response failed: %v", err)
				}
				if errResp.Error != "UNSUPPORTED_CONTENT_TYPE" {
					t.Fatalf("expected UNSUPPORTED_CONTENT_TYPE, got %q", errResp.Error)
				}
			}
		})
	}
}
