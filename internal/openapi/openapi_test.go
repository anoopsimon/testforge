package openapi

import (
	"os"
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
