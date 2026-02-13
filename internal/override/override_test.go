package override

import "testing"

func TestApplyNestedOverride(t *testing.T) {
	payload := map[string]any{
		"items": []any{map[string]any{"sku": "old"}},
	}
	overrides := []Override{{Path: "$.items[0].sku", Type: "string", Value: "anoop"}}

	out, applied, err := Apply(payload, overrides)
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}
	if applied != 1 {
		t.Fatalf("expected 1 applied override, got %d", applied)
	}

	m := out.(map[string]any)
	items := m["items"].([]any)
	row := items[0].(map[string]any)
	if row["sku"] != "anoop" {
		t.Fatalf("expected sku anoop, got %#v", row["sku"])
	}
}

func TestApplyRootOverride(t *testing.T) {
	out, applied, err := Apply(map[string]any{"a": 1}, []Override{{Path: "$", Type: "json", Value: map[string]any{"b": 2}}})
	if err != nil {
		t.Fatalf("Apply error: %v", err)
	}
	if applied != 1 {
		t.Fatalf("expected 1 applied override, got %d", applied)
	}
	m := out.(map[string]any)
	if m["b"] != 2 {
		t.Fatalf("expected b=2, got %#v", m["b"])
	}
}
