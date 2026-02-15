package directives

import (
	"fmt"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	tokenPattern = regexp.MustCompile(`\{([^{}]+)\}`)
	uuidPattern  = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
	emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

func wildcardValue(pattern string, current any, rng *rand.Rand) (string, error) {
	count := strings.Count(pattern, "*")
	switch {
	case count == 0:
		return pattern, nil
	case count > 1:
		return "", fmt.Errorf("wildcard supports at most one '*' token")
	}

	core := ""
	if s, ok := current.(string); ok {
		core = s
	}
	if strings.TrimSpace(core) == "" {
		core = randomToken(rng, 8)
	}
	core = sanitizeToken(core)
	if core == "" {
		core = randomToken(rng, 8)
	}
	return strings.Replace(pattern, "*", core, 1), nil
}

func templateValue(tpl string, parent any, root any, strict bool) (string, []string, error) {
	warnings := make([]string, 0)
	out := tokenPattern.ReplaceAllStringFunc(tpl, func(raw string) string {
		token := strings.TrimSuffix(strings.TrimPrefix(raw, "{"), "}")
		token = strings.TrimSpace(token)

		if strings.HasPrefix(token, "path:") {
			path := strings.TrimSpace(strings.TrimPrefix(token, "path:"))
			value, ok, err := getAtPath(root, path)
			if err != nil || !ok {
				if strict {
					warnings = append(warnings, fmt.Sprintf("missing template token %s", raw))
					return raw
				}
				warnings = append(warnings, fmt.Sprintf("missing template token %s", raw))
				return ""
			}
			return scalarToString(value)
		}

		if m, ok := parent.(map[string]any); ok {
			if value, ok := m[token]; ok {
				return scalarToString(value)
			}
		}

		if strict {
			warnings = append(warnings, fmt.Sprintf("missing template token %s", raw))
			return raw
		}
		warnings = append(warnings, fmt.Sprintf("missing template token %s", raw))
		return ""
	})

	if strict {
		for _, w := range warnings {
			if strings.Contains(w, "missing template token") {
				return "", warnings, fmt.Errorf("%s", w)
			}
		}
	}

	return out, warnings, nil
}

func regexLiteValue(pattern string, maxAttempts int, rng *rand.Rand) (string, error) {
	if maxAttempts <= 0 {
		maxAttempts = 20
	}

	if m := regexp.MustCompile(`^\^\\d\{(\d+)\}\$$`).FindStringSubmatch(pattern); len(m) == 2 {
		n, _ := strconv.Atoi(m[1])
		return randomDigits(rng, n), nil
	}
	if m := regexp.MustCompile(`^\^\[0-9\]\{(\d+)\}\$$`).FindStringSubmatch(pattern); len(m) == 2 {
		n, _ := strconv.Atoi(m[1])
		return randomDigits(rng, n), nil
	}
	if m := regexp.MustCompile(`^\^\[A-Za-z\]\{(\d+)(,(\d+))?\}\$$`).FindStringSubmatch(pattern); len(m) >= 2 {
		min, _ := strconv.Atoi(m[1])
		max := min
		if len(m) >= 4 && m[3] != "" {
			max, _ = strconv.Atoi(m[3])
		}
		if max < min {
			max = min
		}
		n := min
		if max > min {
			n = min + rng.Intn(max-min+1)
		}
		return randomLetters(rng, n), nil
	}
	if m := regexp.MustCompile(`^\^\[A-Za-z0-9\._%\+\-\]\+@([A-Za-z0-9\.-]+)\\\.([A-Za-z]{2,})\$$`).FindStringSubmatch(pattern); len(m) == 3 {
		domain := fmt.Sprintf("%s.%s", m[1], m[2])
		return fmt.Sprintf("%s@%s", strings.ToLower(randomToken(rng, 10)), domain), nil
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return "", err
	}
	for i := 0; i < maxAttempts; i++ {
		candidate := randomToken(rng, 10)
		if re.MatchString(candidate) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("regex-lite unsupported or too complex")
}

func dateRelativeValue(d Directive, baseNow time.Time, rng *rand.Rand) (string, error) {
	now := baseNow
	if strings.TrimSpace(d.Now) != "" {
		if parsed, err := time.Parse(time.RFC3339, d.Now); err == nil {
			now = parsed
		} else if parsedDate, errDate := time.Parse("2006-01-02", d.Now); errDate == nil {
			now = parsedDate
		} else {
			return "", fmt.Errorf("invalid now override: %s", d.Now)
		}
	}

	delta := d.MinDays
	if d.MaxDays > d.MinDays {
		delta = d.MinDays + rng.Intn(d.MaxDays-d.MinDays+1)
	}
	if d.Direction == "past" {
		delta = -delta
	}
	result := now.AddDate(0, 0, delta).UTC()
	format := d.Format
	if format == "" {
		format = "date-time"
	}
	if format == "date" {
		return result.Format("2006-01-02"), nil
	}
	return result.Format(time.RFC3339), nil
}

func ensureUnique(path string, value any, state *BatchState, rng *rand.Rand) (any, error) {
	if state == nil {
		return value, nil
	}
	seen := state.uniqueSeen[path]
	if seen == nil {
		seen = make(map[string]struct{})
		state.uniqueSeen[path] = seen
	}

	key := valueKey(value)
	if _, exists := seen[key]; !exists {
		seen[key] = struct{}{}
		return value, nil
	}

	for attempts := 0; attempts < 1000; attempts++ {
		state.counters[path]++
		idx := state.counters[path]
		mutated, ok, err := mutateUnique(value, idx, rng)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("cannot enforce unique for type %T", value)
		}
		mk := valueKey(mutated)
		if _, exists := seen[mk]; exists {
			continue
		}
		seen[mk] = struct{}{}
		return mutated, nil
	}
	return nil, fmt.Errorf("failed to produce unique value for %s", path)
}

func mutateUnique(value any, idx int, rng *rand.Rand) (any, bool, error) {
	switch v := value.(type) {
	case string:
		if emailPattern.MatchString(v) {
			parts := strings.SplitN(v, "@", 2)
			return fmt.Sprintf("%s+%d@%s", parts[0], idx, parts[1]), true, nil
		}
		if uuidPattern.MatchString(v) {
			return randomUUID(rng), true, nil
		}
		return fmt.Sprintf("%s-%d", v, idx), true, nil
	case float64:
		return v + float64(idx), true, nil
	case int:
		return v + idx, true, nil
	case int64:
		return v + int64(idx), true, nil
	default:
		return nil, false, nil
	}
}

func randomUUID(rng *rand.Rand) string {
	hex := "0123456789abcdef"
	parts := []int{8, 4, 4, 4, 12}
	out := make([]string, len(parts))
	for i, p := range parts {
		var b strings.Builder
		for j := 0; j < p; j++ {
			b.WriteByte(hex[rng.Intn(len(hex))])
		}
		out[i] = b.String()
	}
	return strings.Join(out, "-")
}

func randomDigits(rng *rand.Rand, n int) string {
	if n <= 0 {
		n = 1
	}
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteByte(byte('0' + rng.Intn(10)))
	}
	return b.String()
}

func randomLetters(rng *rand.Rand, n int) string {
	if n <= 0 {
		n = 1
	}
	letters := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteByte(letters[rng.Intn(len(letters))])
	}
	return b.String()
}

func randomToken(rng *rand.Rand, n int) string {
	if n <= 0 {
		n = 1
	}
	chars := "abcdefghijklmnopqrstuvwxyz0123456789"
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteByte(chars[rng.Intn(len(chars))])
	}
	return b.String()
}

func sanitizeToken(in string) string {
	in = strings.TrimSpace(in)
	if in == "" {
		return ""
	}
	in = strings.ToLower(in)
	replacer := strings.NewReplacer(" ", "", "@", "", ".", "", "+", "", "/", "", "\\", "")
	return replacer.Replace(in)
}

func scalarToString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}

func valueKey(v any) string {
	return fmt.Sprintf("%T:%v", v, v)
}
