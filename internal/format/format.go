package format

import (
	"bytes"
	"encoding/json"
	"errors"
)

// CanonicalJSON renders JSON with stable key ordering, 2-space indentation,
// UTF-8 encoding, expanded objects/arrays, and a trailing newline.
func CanonicalJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return CanonicalizeBytes(b)
}

// CanonicalizeBytes reformats raw JSON bytes into TestForge canonical output.
func CanonicalizeBytes(raw []byte) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "", errors.New("empty JSON")
	}

	var value any
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return "", err
	}

	pretty, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "", err
	}

	if len(pretty) == 0 || pretty[len(pretty)-1] != '\n' {
		pretty = append(pretty, '\n')
	}

	return string(pretty), nil
}
