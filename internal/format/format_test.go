package format

import "testing"

func TestCanonicalJSONSortsKeysAndNewline(t *testing.T) {
	in := map[string]any{
		"z": 1,
		"a": map[string]any{
			"b": 2,
			"a": 1,
		},
	}

	got, err := CanonicalJSON(in)
	if err != nil {
		t.Fatalf("CanonicalJSON error: %v", err)
	}

	want := "{\n  \"a\": {\n    \"a\": 1,\n    \"b\": 2\n  },\n  \"z\": 1\n}\n"
	if got != want {
		t.Fatalf("unexpected canonical JSON\nwant:\n%s\ngot:\n%s", want, got)
	}
}
