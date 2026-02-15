package generate

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/getkin/kin-openapi/openapi3"

	"testforge/internal/directives"
	"testforge/internal/format"
	"testforge/internal/override"
	"testforge/internal/validate"
)

type Options struct {
	Count      int                    `json:"count"`
	Seed       int64                  `json:"seed"`
	Strict     bool                   `json:"strict"`
	Locale     string                 `json:"locale"`
	Directives []directives.Directive `json:"directives"`
	Overrides  []override.Override    `json:"overrides"`
}

type Meta struct {
	GeneratedAt       time.Time `json:"generatedAt"`
	DirectivesApplied int       `json:"directivesApplied"`
	OverridesApplied  int       `json:"overridesApplied"`
	DirectiveWarnings []string  `json:"directiveWarnings"`
}

type Result struct {
	Payloads []string `json:"payloads"`
	Warnings []string `json:"warnings"`
	Meta     Meta     `json:"meta"`
}

var (
	auOnce sync.Once
	au     *auData
	auErr  error
)

type genContext struct {
	rng   *rand.Rand
	faker *gofakeit.Faker
	seed  int64
	au    *auData
}

func Generate(schema *openapi3.SchemaRef, opts Options) (Result, error) {
	if schema == nil || schema.Value == nil {
		return Result{}, fmt.Errorf("nil schema")
	}
	if opts.Count == 0 {
		opts.Count = 1
	}
	if opts.Count < 1 || opts.Count > 100 {
		return Result{}, fmt.Errorf("count must be between 1 and 100")
	}
	if opts.Locale == "" {
		opts.Locale = "en-AU"
	}

	auOnce.Do(func() {
		au, auErr = loadAUData()
	})
	if auErr != nil {
		return Result{}, fmt.Errorf("failed to load datasets: %w", auErr)
	}

	res := Result{
		Payloads: make([]string, 0, opts.Count),
		Warnings: make([]string, 0),
		Meta: Meta{
			GeneratedAt: time.Now().UTC(),
			DirectiveWarnings: make([]string, 0),
		},
	}
	batchState := directives.NewBatchState()

	attemptLimit := 1
	if !opts.Strict {
		attemptLimit = 5
	}

	for i := 0; i < opts.Count; i++ {
		var (
			generated          any
			lastErr            error
			overridesApplied   int
			directivesApplied  int
			directiveWarnings  []string
			success            bool
		)

		for attempt := 0; attempt < attemptLimit; attempt++ {
			ctx := newContext(opts.Seed, i, attempt)
			generated = generateFromSchema(schema, "", ctx)

			if len(opts.Directives) > 0 {
				updated, appliedCount, warnings, err := directives.ApplyDirectives(generated, opts.Directives, directives.ApplyCtx{
					Strict:       opts.Strict,
					RNG:          ctx.rng,
					PayloadIndex: i,
					BatchState:   batchState,
					Now:          time.Now(),
				})
				directiveWarnings = warnings
				if err != nil {
					lastErr = fmt.Errorf("directive failure: %w", err)
					if opts.Strict {
						break
					}
					continue
				}
				generated = updated
				directivesApplied = appliedCount
			}

			if len(opts.Overrides) > 0 {
				updated, appliedCount, err := override.Apply(generated, opts.Overrides)
				if err != nil {
					lastErr = fmt.Errorf("override failure: %w", err)
					if opts.Strict {
						break
					}
					continue
				}
				generated = updated
				overridesApplied = appliedCount
			}

			if err := validate.PayloadAgainstSchema(schema, generated); err != nil {
				lastErr = err
				if opts.Strict {
					break
				}
				continue
			}

			payload, err := format.CanonicalJSON(generated)
			if err != nil {
				lastErr = err
				if opts.Strict {
					break
				}
				continue
			}

			res.Payloads = append(res.Payloads, payload)
			res.Meta.DirectivesApplied += directivesApplied
			res.Meta.OverridesApplied += overridesApplied
			if len(directiveWarnings) > 0 {
				res.Meta.DirectiveWarnings = append(res.Meta.DirectiveWarnings, directiveWarnings...)
			}
			success = true
			break
		}

		if !success {
			if opts.Strict {
				if lastErr == nil {
					lastErr = fmt.Errorf("generation failed")
				}
				return Result{}, fmt.Errorf("payload %d generation failed: %w", i, lastErr)
			}
			payload, err := format.CanonicalJSON(generated)
			if err != nil {
				return Result{}, fmt.Errorf("payload %d formatting failed after relaxed retries: %w", i, err)
			}
			res.Payloads = append(res.Payloads, payload)
			if lastErr != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("payload %d validation warning: %v", i, lastErr))
			}
		}
	}

	if opts.Locale != "en-AU" {
		res.Warnings = append(res.Warnings, "locale fallback applied: only en-AU dataset is available in v1")
	}

	return res, nil
}

func newContext(seed int64, payloadIndex, attempt int) *genContext {
	derived := seed + int64(payloadIndex)*1000003 + int64(attempt)*7001
	rng := rand.New(rand.NewSource(derived))
	seedU64 := uint64(derived)
	return &genContext{
		rng:   rng,
		faker: gofakeit.New(seedU64),
		seed:  seed,
		au:    au,
	}
}

func generateFromSchema(schemaRef *openapi3.SchemaRef, fieldName string, ctx *genContext) any {
	if schemaRef == nil || schemaRef.Value == nil {
		return nil
	}
	schema := schemaRef.Value

	if schema.Example != nil {
		return cloneJSONCompatible(schema.Example)
	}
	if schema.Default != nil {
		return cloneJSONCompatible(schema.Default)
	}

	if schema.Nullable && ctx.rng.Intn(10) == 0 {
		return nil
	}

	if len(schema.OneOf) > 0 {
		idx := ctx.rng.Intn(len(schema.OneOf))
		return generateFromSchema(schema.OneOf[idx], fieldName, ctx)
	}
	if len(schema.AnyOf) > 0 {
		idx := ctx.rng.Intn(len(schema.AnyOf))
		return generateFromSchema(schema.AnyOf[idx], fieldName, ctx)
	}
	if len(schema.AllOf) > 0 {
		merged := make(map[string]any)
		for _, sub := range schema.AllOf {
			v := generateFromSchema(sub, fieldName, ctx)
			if mv, ok := v.(map[string]any); ok {
				for k, val := range mv {
					merged[k] = val
				}
			}
		}
		if len(merged) > 0 {
			return merged
		}
	}

	t := normalizeType(schema)
	switch t {
	case "object":
		return generateObject(schema, ctx)
	case "array":
		return generateArray(schema, fieldName, ctx)
	case "integer":
		return generateInteger(schema, fieldName, ctx)
	case "number":
		return generateNumber(schema, fieldName, ctx)
	case "boolean":
		if len(schema.Enum) > 0 {
			if b, ok := schema.Enum[ctx.rng.Intn(len(schema.Enum))].(bool); ok {
				return b
			}
		}
		return ctx.rng.Intn(2) == 0
	case "string":
		return generateString(schema, fieldName, ctx)
	default:
		if len(schema.Properties) > 0 {
			return generateObject(schema, ctx)
		}
		if schema.Items != nil {
			return generateArray(schema, fieldName, ctx)
		}
		return map[string]any{}
	}
}

func generateObject(schema *openapi3.Schema, ctx *genContext) map[string]any {
	out := make(map[string]any)
	keys := make([]string, 0, len(schema.Properties))
	for k := range schema.Properties {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	required := make(map[string]struct{}, len(schema.Required))
	for _, r := range schema.Required {
		required[r] = struct{}{}
	}

	for _, key := range keys {
		_, isRequired := required[key]
		if !isRequired && ctx.rng.Intn(100) >= 70 {
			continue
		}
		out[key] = generateFromSchema(schema.Properties[key], key, ctx)
	}
	return out
}

func generateArray(schema *openapi3.Schema, fieldName string, ctx *genContext) []any {
	minItems := int(schema.MinItems)
	if minItems < 1 {
		minItems = 1
	}
	maxItems := minItems
	if schema.MaxItems != nil {
		maxItems = int(*schema.MaxItems)
	}
	if maxItems < minItems {
		maxItems = minItems
	}
	if maxItems > minItems+2 {
		maxItems = minItems + 2
	}
	if maxItems < 1 {
		maxItems = 1
	}
	count := minItems
	if maxItems > minItems {
		count = minItems + ctx.rng.Intn(maxItems-minItems+1)
	}

	items := make([]any, 0, count)
	for i := 0; i < count; i++ {
		items = append(items, generateFromSchema(schema.Items, fieldName, ctx))
	}
	return items
}

func generateInteger(schema *openapi3.Schema, fieldName string, ctx *genContext) int64 {
	if len(schema.Enum) > 0 {
		sel := schema.Enum[ctx.rng.Intn(len(schema.Enum))]
		switch n := sel.(type) {
		case int:
			return int64(n)
		case int64:
			return n
		case float64:
			return int64(n)
		}
	}
	min, max := int64(0), int64(1000)
	if schema.Min != nil {
		min = int64(math.Ceil(*schema.Min))
	}
	if schema.Max != nil {
		max = int64(math.Floor(*schema.Max))
	}
	if min > max {
		max = min
	}

	heuristic := strings.ToLower(fieldName)
	if strings.Contains(heuristic, "postcode") {
		row := ctx.au.SuburbRows[ctx.rng.Intn(len(ctx.au.SuburbRows))]
		if i, err := strconv.Atoi(row.Postcode); err == nil {
			return int64(i)
		}
	}

	return min + int64(ctx.rng.Intn(int(max-min+1)))
}

func generateNumber(schema *openapi3.Schema, fieldName string, ctx *genContext) float64 {
	if len(schema.Enum) > 0 {
		sel := schema.Enum[ctx.rng.Intn(len(schema.Enum))]
		switch n := sel.(type) {
		case float64:
			return n
		case int:
			return float64(n)
		case int64:
			return float64(n)
		}
	}
	min, max := 1.0, 1000.0
	if schema.Min != nil {
		min = *schema.Min
	}
	if schema.Max != nil {
		max = *schema.Max
	}
	if min > max {
		max = min
	}

	if strings.Contains(strings.ToLower(fieldName), "amount") {
		v := min + ctx.rng.Float64()*(max-min)
		return math.Round(v*100) / 100
	}

	return min + ctx.rng.Float64()*(max-min)
}

func generateString(schema *openapi3.Schema, fieldName string, ctx *genContext) string {
	if len(schema.Enum) > 0 {
		sel := schema.Enum[ctx.rng.Intn(len(schema.Enum))]
		if s, ok := sel.(string); ok {
			return s
		}
	}
	if s := fromPattern(schema.Pattern, ctx); s != "" {
		return clampLen(s, schema)
	}
	if s := fromFormat(schema.Format, fieldName, ctx); s != "" {
		return clampLen(s, schema)
	}
	if s := fromFieldHeuristic(fieldName, ctx); s != "" {
		return clampLen(s, schema)
	}

	fallback := fmt.Sprintf("%s-%04d", nonEmpty(fieldName, "value"), ctx.rng.Intn(10000))
	return clampLen(fallback, schema)
}

func fromPattern(pattern string, ctx *genContext) string {
	if pattern == "" {
		return ""
	}
	reEscaped := regexp.MustCompile(`\\\\d\{(\d+)\}`)
	if m := reEscaped.FindStringSubmatch(pattern); len(m) == 2 {
		n, err := strconv.Atoi(m[1])
		if err == nil && n > 0 && n <= 64 {
			return `\` + strings.Repeat("d", n)
		}
	}
	if pattern == "^[0-9]{6}$" || pattern == "^\\d{6}$" {
		return fmt.Sprintf("%06d", ctx.rng.Intn(1000000))
	}
	re := regexp.MustCompile(`\\d\{(\d+)\}`)
	if m := re.FindStringSubmatch(pattern); len(m) == 2 {
		n, err := strconv.Atoi(m[1])
		if err == nil && n > 0 && n <= 64 {
			var b strings.Builder
			for i := 0; i < n; i++ {
				b.WriteByte(byte('0' + ctx.rng.Intn(10)))
			}
			return b.String()
		}
	}
	reClass := regexp.MustCompile(`\[0-9\]\{(\d+)\}`)
	if m := reClass.FindStringSubmatch(pattern); len(m) == 2 {
		n, err := strconv.Atoi(m[1])
		if err == nil && n > 0 && n <= 64 {
			var b strings.Builder
			for i := 0; i < n; i++ {
				b.WriteByte(byte('0' + ctx.rng.Intn(10)))
			}
			return b.String()
		}
	}
	return ""
}

func fromFormat(formatName, fieldName string, ctx *genContext) string {
	switch strings.ToLower(formatName) {
	case "email":
		first := strings.ToLower(ctx.au.FirstNames[ctx.rng.Intn(len(ctx.au.FirstNames))])
		last := strings.ToLower(ctx.au.LastNames[ctx.rng.Intn(len(ctx.au.LastNames))])
		domain := ctx.au.EmailDomains[ctx.rng.Intn(len(ctx.au.EmailDomains))]
		return fmt.Sprintf("%s.%s@%s", first, last, domain)
	case "uuid":
		return deterministicUUID(ctx.rng)
	case "date":
		t := time.Unix(ctx.rng.Int63n(2000000000), 0).UTC()
		return t.Format("2006-01-02")
	case "date-time":
		t := time.Unix(ctx.rng.Int63n(2000000000), 0).UTC()
		return t.Format(time.RFC3339)
	case "uri", "url":
		resource := strings.ToLower(nonEmpty(fieldName, "resource"))
		return fmt.Sprintf("https://api.example.com/%s/%d", resource, 1000+ctx.rng.Intn(9000))
	default:
		return ""
	}
}

func fromFieldHeuristic(fieldName string, ctx *genContext) string {
	f := strings.ToLower(fieldName)
	switch {
	case strings.Contains(f, "firstname") || strings.Contains(f, "first_name"):
		return ctx.au.FirstNames[ctx.rng.Intn(len(ctx.au.FirstNames))]
	case strings.Contains(f, "lastname") || strings.Contains(f, "last_name"):
		return ctx.au.LastNames[ctx.rng.Intn(len(ctx.au.LastNames))]
	case strings.Contains(f, "email"):
		first := strings.ToLower(ctx.au.FirstNames[ctx.rng.Intn(len(ctx.au.FirstNames))])
		last := strings.ToLower(ctx.au.LastNames[ctx.rng.Intn(len(ctx.au.LastNames))])
		domain := ctx.au.EmailDomains[ctx.rng.Intn(len(ctx.au.EmailDomains))]
		return fmt.Sprintf("%s.%s@%s", first, last, domain)
	case strings.Contains(f, "mobile") || strings.Contains(f, "phone"):
		return fmt.Sprintf("04%08d", ctx.rng.Intn(100000000))
	case strings.Contains(f, "street"):
		street := ctx.au.Streets[ctx.rng.Intn(len(ctx.au.Streets))]
		return fmt.Sprintf("%d %s", 1+ctx.rng.Intn(220), street)
	case strings.Contains(f, "suburb"):
		row := ctx.au.SuburbRows[ctx.rng.Intn(len(ctx.au.SuburbRows))]
		return row.Suburb
	case strings.Contains(f, "postcode"):
		row := ctx.au.SuburbRows[ctx.rng.Intn(len(ctx.au.SuburbRows))]
		return row.Postcode
	case strings.Contains(f, "state"):
		row := ctx.au.SuburbRows[ctx.rng.Intn(len(ctx.au.SuburbRows))]
		return row.State
	case strings.Contains(f, "currency"):
		return "AUD"
	case strings.Contains(f, "uuid") || strings.HasSuffix(f, "id"):
		return deterministicUUID(ctx.rng)
	case strings.Contains(f, "bsb"):
		return fmt.Sprintf("%06d", ctx.rng.Intn(1000000))
	case strings.Contains(f, "account"):
		return fmt.Sprintf("%09d", ctx.rng.Intn(1000000000))
	case strings.Contains(f, "card"):
		return generateLuhnCard(ctx.rng)
	default:
		return ""
	}
}

func normalizeType(schema *openapi3.Schema) string {
	if schema == nil {
		return ""
	}
	if schema.Type != nil {
		switch {
		case schema.Type.Is("object"):
			return "object"
		case schema.Type.Is("array"):
			return "array"
		case schema.Type.Is("string"):
			return "string"
		case schema.Type.Is("integer"):
			return "integer"
		case schema.Type.Is("number"):
			return "number"
		case schema.Type.Is("boolean"):
			return "boolean"
		default:
			if values := schema.Type.Slice(); len(values) > 0 {
				return strings.ToLower(values[0])
			}
		}
	}
	if len(schema.Properties) > 0 {
		return "object"
	}
	if schema.Items != nil {
		return "array"
	}
	return ""
}

func clampLen(value string, schema *openapi3.Schema) string {
	if schema == nil {
		return value
	}
	minLen := int(schema.MinLength)
	if minLen > 0 && len(value) < minLen {
		value = value + strings.Repeat("x", minLen-len(value))
	}
	if schema.MaxLength != nil {
		maxLen := int(*schema.MaxLength)
		if maxLen >= 0 && len(value) > maxLen {
			value = value[:maxLen]
		}
	}
	return value
}

func deterministicUUID(rng *rand.Rand) string {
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

func generateLuhnCard(rng *rand.Rand) string {
	digits := make([]int, 15)
	for i := range digits {
		digits[i] = rng.Intn(10)
	}
	checksum := luhnChecksum(digits)
	var b strings.Builder
	for _, d := range digits {
		b.WriteByte(byte('0' + d))
	}
	b.WriteByte(byte('0' + checksum))
	return b.String()
}

func luhnChecksum(digits []int) int {
	sum := 0
	parity := (len(digits) + 1) % 2
	for i, d := range digits {
		if i%2 == parity {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return (10 - (sum % 10)) % 10
}

func cloneJSONCompatible(in any) any {
	b, err := json.Marshal(in)
	if err != nil {
		return in
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return in
	}
	return out
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
