package openapi

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestResolveRequestSchema(t *testing.T) {
	raw, err := os.ReadFile("../../samples/customer-api.yaml")
	if err != nil {
		t.Fatalf("read sample spec: %v", err)
	}
	mgr := NewManager(30 * time.Minute)
	spec, err := mgr.PutFromBytes("sample", raw)
	if err != nil {
		t.Fatalf("PutFromBytes failed: %v", err)
	}

	_, op, schema, err := mgr.ResolveRequestSchema(spec.ID, "createCustomer", "", "", "application/json")
	if err != nil {
		t.Fatalf("ResolveRequestSchema failed: %v", err)
	}
	if op.OperationID != "createCustomer" {
		t.Fatalf("unexpected operation: %#v", op)
	}
	if schema == nil || schema.Value == nil {
		t.Fatalf("expected schema")
	}
	if _, ok := schema.Value.Properties["userId"]; !ok {
		t.Fatalf("expected userId property")
	}

	_, op2, _, err := mgr.ResolveRequestSchema(spec.ID, "", "POST", "/v1/customers", "application/json")
	if err != nil {
		t.Fatalf("method/path fallback failed: %v", err)
	}
	if op2.Path != "/v1/customers" {
		t.Fatalf("unexpected path: %s", op2.Path)
	}
}

func TestUnsupportedXMLOnly(t *testing.T) {
	raw, err := os.ReadFile("../../samples/customer-api.yaml")
	if err != nil {
		t.Fatalf("read sample spec: %v", err)
	}
	mgr := NewManager(30 * time.Minute)
	spec, err := mgr.PutFromBytes("sample", raw)
	if err != nil {
		t.Fatalf("PutFromBytes failed: %v", err)
	}

	_, _, _, err = mgr.ResolveRequestSchema(spec.ID, "createXml", "", "", "application/json")
	if err == nil {
		t.Fatalf("expected unsupported content error")
	}
	if !IsCode(err, ErrCodeUnsupportedContent) {
		t.Fatalf("expected unsupported content error code, got %v", err)
	}
}

func TestSwagger2PetstoreStyleJSONParses(t *testing.T) {
	raw := []byte(`{"swagger":"2.0","info":{"title":"Swagger Petstore","version":"1.0.7"},"paths":{"/pet":{"post":{"operationId":"addPet","consumes":["application/json","application/xml"],"produces":["application/json","application/xml"],"parameters":[{"in":"body","name":"body","required":true,"schema":{"$ref":"#/definitions/Pet"}}],"responses":{"200":{"description":"ok"}}}},"/pet/{petId}/uploadImage":{"post":{"operationId":"uploadFile","consumes":["multipart/form-data"],"produces":["application/json"],"parameters":[{"name":"petId","in":"path","required":true,"type":"integer","format":"int64"},{"name":"file","in":"formData","required":false,"type":"file"}],"responses":{"200":{"description":"ok"}}}}},"definitions":{"Pet":{"type":"object","required":["name"],"properties":{"id":{"type":"integer","format":"int64"},"name":{"type":"string"}}}}}`)

	mgr := NewManager(30 * time.Minute)
	spec, err := mgr.PutFromBytes("petstore", raw)
	if err != nil {
		t.Fatalf("PutFromBytes failed for swagger2 json: %v", err)
	}
	if spec.Version != "swagger-2.0" {
		t.Fatalf("expected swagger-2.0 version marker, got %s", spec.Version)
	}

	_, op, schema, err := mgr.ResolveRequestSchema(spec.ID, "addPet", "", "", "application/json")
	if err != nil {
		t.Fatalf("ResolveRequestSchema failed: %v", err)
	}
	if op.OperationID != "addPet" {
		t.Fatalf("unexpected op: %#v", op)
	}
	if schema == nil || schema.Value == nil {
		t.Fatalf("expected request schema")
	}
	if _, ok := schema.Value.Properties["name"]; !ok {
		t.Fatalf("expected Pet.name property in resolved schema")
	}
}

func TestSwagger2PetstoreSampleFileParses(t *testing.T) {
	raw, err := os.ReadFile("../../samples/petstore-swagger-v2.json")
	if err != nil {
		t.Fatalf("read petstore sample: %v", err)
	}

	mgr := NewManager(30 * time.Minute)
	spec, err := mgr.PutFromBytes("petstore-file", raw)
	if err != nil {
		t.Fatalf("PutFromBytes failed for petstore file: %v", err)
	}
	if spec.Version != "swagger-2.0" {
		t.Fatalf("expected swagger-2.0 version marker, got %s", spec.Version)
	}

	_, op, schema, err := mgr.ResolveRequestSchema(spec.ID, "addPet", "", "", "application/json")
	if err != nil {
		t.Fatalf("ResolveRequestSchema(addPet) failed: %v", err)
	}
	if op.OperationID != "addPet" || schema == nil || schema.Value == nil {
		t.Fatalf("expected addPet schema, got op=%#v schema=%#v", op, schema)
	}

	_, _, _, err = mgr.ResolveRequestSchema(spec.ID, "uploadFile", "", "", "application/json")
	if err == nil {
		t.Fatalf("expected unsupported content for uploadFile")
	}
	if !IsCode(err, ErrCodeUnsupportedContent) {
		t.Fatalf("expected unsupported content error code, got %v", err)
	}
}

func TestOperationJSONSupportReasons(t *testing.T) {
	raw, err := os.ReadFile("../../samples/petstore-swagger-v2.json")
	if err != nil {
		t.Fatalf("read petstore sample: %v", err)
	}
	mgr := NewManager(30 * time.Minute)
	spec, err := mgr.PutFromBytes("petstore", raw)
	if err != nil {
		t.Fatalf("PutFromBytes failed: %v", err)
	}

	opsByID := make(map[string]Operation)
	for _, op := range spec.Operations {
		opsByID[op.OperationID] = op
	}

	addPet := opsByID["addPet"]
	if !addPet.HasJSONBody {
		t.Fatalf("expected addPet to support json body")
	}
	if addPet.JSONSupportReason != "" {
		t.Fatalf("expected empty reason for json-supported operation, got %q", addPet.JSONSupportReason)
	}

	upload := opsByID["uploadFile"]
	if upload.HasJSONBody {
		t.Fatalf("expected uploadFile to not support json body")
	}
	if !strings.Contains(upload.JSONSupportReason, "multipart/form-data") {
		t.Fatalf("expected multipart reason, got %q", upload.JSONSupportReason)
	}

	getInv := opsByID["getInventory"]
	if getInv.HasJSONBody {
		t.Fatalf("expected getInventory to not support json body")
	}
	if getInv.JSONSupportReason != "No request body" {
		t.Fatalf("expected no-request-body reason, got %q", getInv.JSONSupportReason)
	}
}

func TestResolveRequestSchema_JSONMediaTypesWithParametersAndSuffix(t *testing.T) {
	raw := []byte(`{
  "openapi": "3.0.1",
  "info": {"title":"Media Type Params","version":"v1"},
  "paths": {
    "/items": {
      "post": {
        "requestBody": {
          "required": true,
          "content": {
            "application/json; v=1.0": {
              "schema": {
                "type":"object",
                "required":["name"],
                "properties":{"name":{"type":"string"}}
              }
            },
            "application/*+json; v=1.0": {
              "schema": {
                "type":"object",
                "required":["name"],
                "properties":{"name":{"type":"string"}}
              }
            },
            "text/json; v=1.0": {
              "schema": {
                "type":"object",
                "required":["name"],
                "properties":{"name":{"type":"string"}}
              }
            }
          }
        },
        "responses": {"200":{"description":"ok"}}
      }
    }
  }
}`)

	mgr := NewManager(30 * time.Minute)
	spec, err := mgr.PutFromBytes("media-types", raw)
	if err != nil {
		t.Fatalf("PutFromBytes failed: %v", err)
	}

	var postOp Operation
	found := false
	for _, op := range spec.Operations {
		if op.Method == "POST" && op.Path == "/items" {
			postOp = op
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("post /items operation not found")
	}
	if !postOp.HasJSONBody {
		t.Fatalf("expected post /items to be recognized as json-compatible, reason=%q contentTypes=%v", postOp.JSONSupportReason, postOp.ContentTypes)
	}
	if postOp.JSONSupportReason != "" {
		t.Fatalf("expected empty reason for json-supported operation, got %q", postOp.JSONSupportReason)
	}

	_, _, schema, err := mgr.ResolveRequestSchema(spec.ID, "", "POST", "/items", "application/json")
	if err != nil {
		t.Fatalf("ResolveRequestSchema failed for application/json fallback: %v", err)
	}
	if schema == nil || schema.Value == nil {
		t.Fatalf("expected request schema")
	}
	if _, ok := schema.Value.Properties["name"]; !ok {
		t.Fatalf("expected name property")
	}
}
