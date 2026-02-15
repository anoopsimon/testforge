//go:build system

package system_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"testforge/internal/openapi"
)

type importSpecResponse struct {
	SpecID     string              `json:"specId"`
	Name       string              `json:"name"`
	Version    string              `json:"version"`
	Operations []openapi.Operation `json:"operations"`
}

type generateResponse struct {
	Payloads []string `json:"payloads"`
	Warnings []string `json:"warnings"`
	Meta     struct {
		GeneratedAt       string   `json:"generatedAt"`
		DirectivesApplied int      `json:"directivesApplied"`
		DirectiveWarnings []string `json:"directiveWarnings"`
		OverridesApplied  int      `json:"overridesApplied"`
	} `json:"meta"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func importSpecViaAPI(t *testing.T, name, rawSpec string) importSpecResponse {
	t.Helper()
	respBody := postJSON(t, "/api/v1/specs", map[string]any{"name": name, "spec": rawSpec}, http.StatusCreated)
	var out importSpecResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		t.Fatalf("decode import spec response: %v", err)
	}
	return out
}

func generateViaAPI(t *testing.T, req map[string]any) generateResponse {
	t.Helper()
	respBody := postJSON(t, "/api/v1/generate", req, http.StatusOK)
	var out generateResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		t.Fatalf("decode generate response: %v", err)
	}
	return out
}

func postJSON(t *testing.T, path string, payload any, wantStatus int) []byte {
	t.Helper()
	return doJSON(t, http.MethodPost, path, payload, wantStatus)
}

func getJSON(t *testing.T, method, path string, payload any, wantStatus int) []byte {
	t.Helper()
	return doJSON(t, method, path, payload, wantStatus)
}

func doJSON(t *testing.T, method, path string, payload any, wantStatus int) []byte {
	t.Helper()
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, testBaseURL+path, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("request failed (%s %s): %v", method, path, err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		t.Fatalf("unexpected status for %s %s: got=%d want=%d body=%s", method, path, resp.StatusCode, wantStatus, string(respBody))
	}
	return respBody
}

func resolveSchemaFromLocalSpec(t *testing.T, name string, raw []byte, operationID string) *openapi3.SchemaRef {
	t.Helper()
	mgr := openapi.NewManager(30 * time.Minute)
	spec, err := mgr.PutFromBytes(name, raw)
	if err != nil {
		t.Fatalf("local spec parse failed: %v", err)
	}
	_, _, schema, err := mgr.ResolveRequestSchema(spec.ID, operationID, "", "", "application/json")
	if err != nil {
		t.Fatalf("local schema resolve failed: %v", err)
	}
	return schema
}

func parsePayload(t *testing.T, payloadText string) any {
	t.Helper()
	var payload any
	if err := json.Unmarshal([]byte(payloadText), &payload); err != nil {
		t.Fatalf("invalid payload json: %v\n%s", err, payloadText)
	}
	return payload
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if nested, ok := v.(map[string]any); ok {
			out[k] = cloneMap(nested)
			continue
		}
		if list, ok := v.([]map[string]any); ok {
			copyList := make([]map[string]any, 0, len(list))
			for _, row := range list {
				copyList = append(copyList, cloneMap(row))
			}
			out[k] = copyList
			continue
		}
		if listAny, ok := v.([]any); ok {
			copyList := make([]any, len(listAny))
			copy(copyList, listAny)
			out[k] = copyList
			continue
		}
		out[k] = v
	}
	return out
}
