package override

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type Override struct {
	Path  string      `json:"path"`
	Type  string      `json:"type"`
	Value interface{} `json:"value"`
}

type stepKind int

const (
	stepField stepKind = iota
	stepIndex
)

type pathStep struct {
	kind  stepKind
	field string
	index int
}

func Apply(payload any, overrides []Override) (any, int, error) {
	out := payload
	applied := 0
	for i, ov := range overrides {
		steps, err := parsePath(ov.Path)
		if err != nil {
			return nil, applied, fmt.Errorf("override[%d] invalid path: %w", i, err)
		}
		coerced, err := coerceValue(ov.Type, ov.Value)
		if err != nil {
			return nil, applied, fmt.Errorf("override[%d] invalid value: %w", i, err)
		}
		out, err = setAt(out, steps, coerced)
		if err != nil {
			return nil, applied, fmt.Errorf("override[%d] apply failed: %w", i, err)
		}
		applied++
	}
	return out, applied, nil
}

func coerceValue(typ string, v any) (any, error) {
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "string":
		s, ok := v.(string)
		if !ok {
			return nil, errors.New("expected string")
		}
		return s, nil
	case "integer":
		switch n := v.(type) {
		case int:
			return n, nil
		case int32:
			return int(n), nil
		case int64:
			return int(n), nil
		case float64:
			return int(n), nil
		case json.Number:
			i, err := n.Int64()
			return int(i), err
		case string:
			i, err := strconv.Atoi(n)
			if err != nil {
				return nil, err
			}
			return i, nil
		default:
			return nil, errors.New("expected integer-compatible value")
		}
	case "number":
		switch n := v.(type) {
		case float64:
			return n, nil
		case float32:
			return float64(n), nil
		case int:
			return float64(n), nil
		case int64:
			return float64(n), nil
		case json.Number:
			f, err := n.Float64()
			return f, err
		case string:
			f, err := strconv.ParseFloat(n, 64)
			if err != nil {
				return nil, err
			}
			return f, nil
		default:
			return nil, errors.New("expected number-compatible value")
		}
	case "boolean":
		b, ok := v.(bool)
		if !ok {
			if s, ok := v.(string); ok {
				p, err := strconv.ParseBool(s)
				if err != nil {
					return nil, err
				}
				return p, nil
			}
			return nil, errors.New("expected boolean")
		}
		return b, nil
	case "null":
		return nil, nil
	case "json":
		if s, ok := v.(string); ok {
			var parsed any
			if err := json.Unmarshal([]byte(s), &parsed); err != nil {
				return nil, err
			}
			return parsed, nil
		}
		return v, nil
	default:
		return nil, fmt.Errorf("unsupported override type: %s", typ)
	}
}

func parsePath(path string) ([]pathStep, error) {
	if path == "$" {
		return nil, nil
	}
	if !strings.HasPrefix(path, "$") {
		return nil, errors.New("path must start with $")
	}

	var steps []pathStep
	i := 1
	for i < len(path) {
		switch path[i] {
		case '.':
			i++
			start := i
			for i < len(path) && isIdentChar(path[i]) {
				i++
			}
			if start == i {
				return nil, errors.New("expected field name after dot")
			}
			steps = append(steps, pathStep{kind: stepField, field: path[start:i]})
		case '[':
			i++
			start := i
			for i < len(path) && path[i] >= '0' && path[i] <= '9' {
				i++
			}
			if start == i || i >= len(path) || path[i] != ']' {
				return nil, errors.New("invalid array index")
			}
			idx, err := strconv.Atoi(path[start:i])
			if err != nil {
				return nil, err
			}
			if idx < 0 {
				return nil, errors.New("negative array index")
			}
			steps = append(steps, pathStep{kind: stepIndex, index: idx})
			i++
		default:
			return nil, fmt.Errorf("unexpected token '%c'", path[i])
		}
	}
	return steps, nil
}

func setAt(node any, steps []pathStep, value any) (any, error) {
	if len(steps) == 0 {
		return value, nil
	}

	head := steps[0]
	tail := steps[1:]

	switch head.kind {
	case stepField:
		var m map[string]any
		switch cur := node.(type) {
		case nil:
			m = make(map[string]any)
		case map[string]any:
			m = cur
		default:
			return nil, fmt.Errorf("expected object at field '%s'", head.field)
		}

		child, err := setAt(m[head.field], tail, value)
		if err != nil {
			return nil, err
		}
		m[head.field] = child
		return m, nil

	case stepIndex:
		var arr []any
		switch cur := node.(type) {
		case nil:
			arr = make([]any, head.index+1)
		case []any:
			arr = cur
		default:
			return nil, fmt.Errorf("expected array at index [%d]", head.index)
		}
		if head.index >= len(arr) {
			extended := make([]any, head.index+1)
			copy(extended, arr)
			arr = extended
		}
		child, err := setAt(arr[head.index], tail, value)
		if err != nil {
			return nil, err
		}
		arr[head.index] = child
		return arr, nil

	default:
		return nil, errors.New("unknown path step")
	}
}

func isIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
}
