package directives

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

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

func ApplyDirectives(payload any, directives []Directive, ctx ApplyCtx) (any, int, []string, error) {
	if ctx.RNG == nil {
		return payload, 0, nil, fmt.Errorf("apply context RNG is required")
	}
	if ctx.BatchState == nil {
		ctx.BatchState = NewBatchState()
	}
	if ctx.Now.IsZero() {
		ctx.Now = time.Now()
	}

	out := payload
	applied := 0
	warnings := make([]string, 0)

	for i, d := range directives {
		if err := Validate(d); err != nil {
			if ctx.Strict {
				return out, applied, warnings, fmt.Errorf("directive[%d] invalid: %w", i, err)
			}
			warnings = append(warnings, fmt.Sprintf("directive[%d] skipped: %v", i, err))
			continue
		}

		steps, err := parsePath(d.Path)
		if err != nil {
			if ctx.Strict {
				return out, applied, warnings, fmt.Errorf("directive[%d] invalid path: %w", i, err)
			}
			warnings = append(warnings, fmt.Sprintf("directive[%d] skipped: invalid path: %v", i, err))
			continue
		}

		if d.Kind == KindExclude {
			updated, removed, err := removeAtPath(out, steps)
			if err != nil {
				if ctx.Strict {
					return out, applied, warnings, fmt.Errorf("directive[%d] exclude failed: %w", i, err)
				}
				warnings = append(warnings, fmt.Sprintf("directive[%d] exclude warning: %v", i, err))
				continue
			}
			if !removed {
				if ctx.Strict {
					return out, applied, warnings, fmt.Errorf("directive[%d] path not found: %s", i, d.Path)
				}
				warnings = append(warnings, fmt.Sprintf("directive[%d] skipped: path not found %s", i, d.Path))
				continue
			}
			out = updated
			applied++
			continue
		}

		current, ok, err := getAtPath(out, d.Path)
		if err != nil {
			if ctx.Strict {
				return out, applied, warnings, fmt.Errorf("directive[%d] resolve failed: %w", i, err)
			}
			warnings = append(warnings, fmt.Sprintf("directive[%d] skipped: %v", i, err))
			continue
		}
		if !ok {
			if ctx.Strict {
				return out, applied, warnings, fmt.Errorf("directive[%d] path not found: %s", i, d.Path)
			}
			warnings = append(warnings, fmt.Sprintf("directive[%d] skipped: path not found %s", i, d.Path))
			continue
		}

		parent, _, _ := getParentAndKey(out, steps)
		next, ws, err := applyOne(d, current, parent, out, ctx)
		if len(ws) > 0 {
			warnings = append(warnings, ws...)
		}
		if err != nil {
			if ctx.Strict {
				return out, applied, warnings, fmt.Errorf("directive[%d] apply failed: %w", i, err)
			}
			warnings = append(warnings, fmt.Sprintf("directive[%d] warning: %v", i, err))
			continue
		}

		updated, err := setAtPath(out, steps, next)
		if err != nil {
			if ctx.Strict {
				return out, applied, warnings, fmt.Errorf("directive[%d] set failed: %w", i, err)
			}
			warnings = append(warnings, fmt.Sprintf("directive[%d] warning: %v", i, err))
			continue
		}
		out = updated
		applied++
	}

	return out, applied, warnings, nil
}

func applyOne(d Directive, current any, parent any, root any, ctx ApplyCtx) (any, []string, error) {
	switch d.Kind {
	case KindFixed:
		return cloneJSON(d.Value), nil, nil
	case KindOneOf:
		idx := ctx.RNG.Intn(len(d.Values))
		return cloneJSON(d.Values[idx]), nil, nil
	case KindWeightedOneOf:
		total := 0.0
		for _, c := range d.Choices {
			total += c.Weight
		}
		pick := ctx.RNG.Float64() * total
		acc := 0.0
		for _, c := range d.Choices {
			acc += c.Weight
			if pick <= acc {
				return cloneJSON(c.Value), nil, nil
			}
		}
		return cloneJSON(d.Choices[len(d.Choices)-1].Value), nil, nil
	case KindUnique:
		next, err := ensureUnique(d.Path, current, ctx.BatchState, ctx.RNG)
		if err != nil {
			return nil, nil, err
		}
		return next, nil, nil
	case KindPrefix:
		prefix, _ := d.Value.(string)
		s, ok := current.(string)
		if !ok {
			return nil, nil, fmt.Errorf("prefix requires string target")
		}
		return prefix + s, nil, nil
	case KindSuffix:
		suffix, _ := d.Value.(string)
		s, ok := current.(string)
		if !ok {
			return nil, nil, fmt.Errorf("suffix requires string target")
		}
		return s + suffix, nil, nil
	case KindWildcard:
		s, err := wildcardValue(d.Pattern, current, ctx.RNG)
		if err != nil {
			return nil, nil, err
		}
		return s, nil, nil
	case KindTemplate:
		s, warnings, err := templateValue(d.Template, parent, root, ctx.Strict)
		if err != nil {
			return nil, warnings, err
		}
		return s, warnings, nil
	case KindRegex:
		maxAttempts := d.MaxAttempts
		if maxAttempts <= 0 {
			maxAttempts = 20
		}
		s, err := regexLiteValue(d.Pattern, maxAttempts, ctx.RNG)
		if err != nil {
			return nil, nil, err
		}
		re, compErr := regexp.Compile(d.Pattern)
		if compErr != nil {
			return nil, nil, compErr
		}
		if !re.MatchString(s) {
			return nil, nil, fmt.Errorf("regex generation failed to satisfy pattern")
		}
		return s, nil, nil
	case KindRange:
		min, max := *d.Min, *d.Max
		if d.IntegerOnly {
			imin := int64(math.Ceil(min))
			imax := int64(math.Floor(max))
			if imax < imin {
				imax = imin
			}
			return imin + int64(ctx.RNG.Intn(int(imax-imin+1))), nil, nil
		}
		return min + ctx.RNG.Float64()*(max-min), nil, nil
	case KindStep:
		v := *d.Start + float64(ctx.PayloadIndex)*(*d.Step)
		if isIntegerLike(current) {
			return int64(math.Round(v)), nil, nil
		}
		return v, nil, nil
	case KindDateRelative:
		s, err := dateRelativeValue(d, ctx.Now, ctx.RNG)
		if err != nil {
			return nil, nil, err
		}
		return s, nil, nil
	default:
		return nil, nil, fmt.Errorf("unsupported directive kind: %s", d.Kind)
	}
}

func isIntegerLike(v any) bool {
	switch v.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, json.Number:
		return true
	case float64:
		f := v.(float64)
		return math.Mod(f, 1) == 0
	default:
		return false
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

func getAtPath(root any, path string) (any, bool, error) {
	steps, err := parsePath(path)
	if err != nil {
		return nil, false, err
	}
	return getBySteps(root, steps)
}

func getBySteps(node any, steps []pathStep) (any, bool, error) {
	if len(steps) == 0 {
		return node, true, nil
	}
	head := steps[0]
	tail := steps[1:]

	switch head.kind {
	case stepField:
		m, ok := node.(map[string]any)
		if !ok {
			return nil, false, nil
		}
		child, exists := m[head.field]
		if !exists {
			return nil, false, nil
		}
		return getBySteps(child, tail)
	case stepIndex:
		arr, ok := node.([]any)
		if !ok {
			return nil, false, nil
		}
		if head.index < 0 || head.index >= len(arr) {
			return nil, false, nil
		}
		return getBySteps(arr[head.index], tail)
	default:
		return nil, false, fmt.Errorf("unknown path step")
	}
}

func setAtPath(root any, steps []pathStep, value any) (any, error) {
	if len(steps) == 0 {
		return value, nil
	}
	head := steps[0]
	tail := steps[1:]

	switch head.kind {
	case stepField:
		m, ok := root.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("expected object at field %s", head.field)
		}
		child, exists := m[head.field]
		if !exists {
			return nil, fmt.Errorf("path not found at %s", head.field)
		}
		updated, err := setAtPath(child, tail, value)
		if err != nil {
			return nil, err
		}
		m[head.field] = updated
		return m, nil
	case stepIndex:
		arr, ok := root.([]any)
		if !ok {
			return nil, fmt.Errorf("expected array at index %d", head.index)
		}
		if head.index < 0 || head.index >= len(arr) {
			return nil, fmt.Errorf("path index out of range %d", head.index)
		}
		updated, err := setAtPath(arr[head.index], tail, value)
		if err != nil {
			return nil, err
		}
		arr[head.index] = updated
		return arr, nil
	default:
		return nil, fmt.Errorf("unknown path step")
	}
}

func removeAtPath(root any, steps []pathStep) (any, bool, error) {
	if len(steps) == 0 {
		return nil, true, nil
	}
	if len(steps) == 1 {
		head := steps[0]
		switch head.kind {
		case stepField:
			m, ok := root.(map[string]any)
			if !ok {
				return root, false, nil
			}
			if _, exists := m[head.field]; !exists {
				return root, false, nil
			}
			delete(m, head.field)
			return m, true, nil
		case stepIndex:
			arr, ok := root.([]any)
			if !ok {
				return root, false, nil
			}
			if head.index < 0 || head.index >= len(arr) {
				return root, false, nil
			}
			arr = append(arr[:head.index], arr[head.index+1:]...)
			return arr, true, nil
		default:
			return root, false, fmt.Errorf("unknown path step")
		}
	}

	head := steps[0]
	tail := steps[1:]
	switch head.kind {
	case stepField:
		m, ok := root.(map[string]any)
		if !ok {
			return root, false, nil
		}
		child, exists := m[head.field]
		if !exists {
			return root, false, nil
		}
		updated, removed, err := removeAtPath(child, tail)
		if err != nil {
			return root, false, err
		}
		if removed {
			m[head.field] = updated
		}
		return m, removed, nil
	case stepIndex:
		arr, ok := root.([]any)
		if !ok {
			return root, false, nil
		}
		if head.index < 0 || head.index >= len(arr) {
			return root, false, nil
		}
		updated, removed, err := removeAtPath(arr[head.index], tail)
		if err != nil {
			return root, false, err
		}
		if removed {
			arr[head.index] = updated
		}
		return arr, removed, nil
	default:
		return root, false, fmt.Errorf("unknown path step")
	}
}

func getParentAndKey(root any, steps []pathStep) (any, pathStep, bool) {
	if len(steps) == 0 {
		return nil, pathStep{}, false
	}
	if len(steps) == 1 {
		return root, steps[0], true
	}
	cur := root
	for _, s := range steps[:len(steps)-1] {
		switch s.kind {
		case stepField:
			m, ok := cur.(map[string]any)
			if !ok {
				return nil, pathStep{}, false
			}
			next, ok := m[s.field]
			if !ok {
				return nil, pathStep{}, false
			}
			cur = next
		case stepIndex:
			arr, ok := cur.([]any)
			if !ok {
				return nil, pathStep{}, false
			}
			if s.index < 0 || s.index >= len(arr) {
				return nil, pathStep{}, false
			}
			cur = arr[s.index]
		}
	}
	return cur, steps[len(steps)-1], true
}

func isIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
}

func cloneJSON(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return v
	}
	return out
}
