package directives

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestDirectiveKindsDeterministic(t *testing.T) {
	t.Parallel()

	min := 10.0
	max := 99.0
	start := 100.0
	step := 5.0

	cases := []struct {
		name      string
		payload   any
		directive Directive
		now       time.Time
	}{
		{
			name:      "fixed",
			payload:   map[string]any{"v": "x"},
			directive: Directive{Path: "$.v", Kind: KindFixed, Value: "ABC"},
		},
		{
			name:      "oneOf",
			payload:   map[string]any{"status": "x"},
			directive: Directive{Path: "$.status", Kind: KindOneOf, Values: []any{"ACTIVE", "PENDING"}},
		},
		{
			name:    "weightedOneOf",
			payload: map[string]any{"tier": "x"},
			directive: Directive{
				Path: "$.tier",
				Kind: KindWeightedOneOf,
				Choices: []WeightedChoice{
					{Value: "gold", Weight: 0.7},
					{Value: "silver", Weight: 0.3},
				},
			},
		},
		{
			name:      "unique",
			payload:   map[string]any{"email": "customer@anz.com"},
			directive: Directive{Path: "$.email", Kind: KindUnique},
		},
		{
			name:      "prefix",
			payload:   map[string]any{"id": "123"},
			directive: Directive{Path: "$.id", Kind: KindPrefix, Value: "ANZ-"},
		},
		{
			name:      "suffix",
			payload:   map[string]any{"email": "core"},
			directive: Directive{Path: "$.email", Kind: KindSuffix, Value: "@anz.com"},
		},
		{
			name:      "wildcard",
			payload:   map[string]any{"email": "alice"},
			directive: Directive{Path: "$.email", Kind: KindWildcard, Pattern: "*@anz.com"},
		},
		{
			name:      "template",
			payload:   map[string]any{"email": "x", "firstName": "Anoop", "lastName": "Simon"},
			directive: Directive{Path: "$.email", Kind: KindTemplate, Template: "{firstName}.{lastName}@anz.com"},
		},
		{
			name:      "regex",
			payload:   map[string]any{"bsb": "x"},
			directive: Directive{Path: "$.bsb", Kind: KindRegex, Pattern: "^\\d{6}$"},
		},
		{
			name:      "range",
			payload:   map[string]any{"amount": float64(0)},
			directive: Directive{Path: "$.amount", Kind: KindRange, Min: &min, Max: &max},
		},
		{
			name:      "step",
			payload:   map[string]any{"seq": int64(0)},
			directive: Directive{Path: "$.seq", Kind: KindStep, Start: &start, Step: &step},
		},
		{
			name:      "dateRelative",
			payload:   map[string]any{"startDate": "x"},
			directive: Directive{Path: "$.startDate", Kind: KindDateRelative, Direction: "future", MinDays: 1, MaxDays: 30, Format: "date-time"},
			now:       time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC),
		},
		{
			name:      "exclude",
			payload:   map[string]any{"dropMe": "x", "keepMe": "y"},
			directive: Directive{Path: "$.dropMe", Kind: KindExclude},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			first, warningsA, err := applySingle(tc.payload, tc.directive, 12345, 0, true, tc.now, nil)
			if err != nil {
				t.Fatalf("apply #1 failed: %v", err)
			}
			second, warningsB, err := applySingle(tc.payload, tc.directive, 12345, 0, true, tc.now, nil)
			if err != nil {
				t.Fatalf("apply #2 failed: %v", err)
			}

			if !reflect.DeepEqual(first, second) {
				t.Fatalf("determinism failure for %s: first=%#v second=%#v", tc.name, first, second)
			}
			if !reflect.DeepEqual(warningsA, warningsB) {
				t.Fatalf("warning determinism failure for %s", tc.name)
			}
		})
	}
}

func TestOneOfAndWeightedOneOfDeterminism(t *testing.T) {
	t.Parallel()

	oneOf := Directive{
		Path:   "$.status",
		Kind:   KindOneOf,
		Values: []any{"ACTIVE", "PENDING", "SUSPENDED"},
	}
	payload := map[string]any{"status": "x"}
	outA, _, err := applySingle(payload, oneOf, 77, 0, true, time.Time{}, nil)
	if err != nil {
		t.Fatalf("oneOf apply failed: %v", err)
	}
	outB, _, err := applySingle(payload, oneOf, 77, 0, true, time.Time{}, nil)
	if err != nil {
		t.Fatalf("oneOf apply failed: %v", err)
	}
	if !reflect.DeepEqual(outA, outB) {
		t.Fatalf("oneOf is not deterministic")
	}

	weighted := Directive{
		Path: "$.status",
		Kind: KindWeightedOneOf,
		Choices: []WeightedChoice{
			{Value: "ACTIVE", Weight: 0.8},
			{Value: "PENDING", Weight: 0.2},
		},
	}
	outC, _, err := applySingle(payload, weighted, 99, 0, true, time.Time{}, nil)
	if err != nil {
		t.Fatalf("weighted apply failed: %v", err)
	}
	outD, _, err := applySingle(payload, weighted, 99, 0, true, time.Time{}, nil)
	if err != nil {
		t.Fatalf("weighted apply failed: %v", err)
	}
	if !reflect.DeepEqual(outC, outD) {
		t.Fatalf("weightedOneOf is not deterministic")
	}
}

func TestSuffixForcesEmailDomain(t *testing.T) {
	t.Parallel()

	payload := map[string]any{"email": "customer"}
	out, _, err := applySingle(payload, Directive{
		Path:  "$.email",
		Kind:  KindSuffix,
		Value: "@anz.com",
	}, 1, 0, true, time.Time{}, nil)
	if err != nil {
		t.Fatalf("suffix apply failed: %v", err)
	}
	email := out.(map[string]any)["email"].(string)
	if !strings.HasSuffix(email, "@anz.com") {
		t.Fatalf("expected @anz.com suffix, got %q", email)
	}
}

func TestDateRelativeWithinBounds(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 15, 10, 0, 0, 0, time.UTC)
	payload := map[string]any{"startDate": "x"}
	out, _, err := applySingle(payload, Directive{
		Path:      "$.startDate",
		Kind:      KindDateRelative,
		Direction: "future",
		MinDays:   1,
		MaxDays:   3,
		Format:    "date",
	}, 42, 0, true, now, nil)
	if err != nil {
		t.Fatalf("dateRelative apply failed: %v", err)
	}

	parsed, err := time.Parse("2006-01-02", out.(map[string]any)["startDate"].(string))
	if err != nil {
		t.Fatalf("parse dateRelative output: %v", err)
	}
	if !parsed.After(now.Add(-24 * time.Hour)) {
		t.Fatalf("expected date in the future, got %s", parsed)
	}
	max := now.AddDate(0, 0, 3)
	if parsed.After(max) {
		t.Fatalf("expected date <= %s, got %s", max.Format("2006-01-02"), parsed.Format("2006-01-02"))
	}
}

func TestRangeDeterminismAndBounds(t *testing.T) {
	t.Parallel()

	min := 10.0
	max := 20.0
	d := Directive{
		Path:        "$.amount",
		Kind:        KindRange,
		Min:         &min,
		Max:         &max,
		IntegerOnly: true,
	}
	payload := map[string]any{"amount": int64(0)}

	outA, _, err := applySingle(payload, d, 9, 0, true, time.Time{}, nil)
	if err != nil {
		t.Fatalf("range apply failed: %v", err)
	}
	outB, _, err := applySingle(payload, d, 9, 0, true, time.Time{}, nil)
	if err != nil {
		t.Fatalf("range apply failed: %v", err)
	}
	if !reflect.DeepEqual(outA, outB) {
		t.Fatalf("range should be deterministic")
	}

	v := outA.(map[string]any)["amount"].(int64)
	if v < 10 || v > 20 {
		t.Fatalf("range value out of bounds: %d", v)
	}
}

func TestStepDirectiveSequenceByPayloadIndex(t *testing.T) {
	t.Parallel()

	start := 100.0
	step := 5.0
	d := Directive{
		Path:  "$.sequence",
		Kind:  KindStep,
		Start: &start,
		Step:  &step,
	}
	payload := map[string]any{"sequence": int64(0)}

	want := []int64{100, 105, 110, 115}
	for i := 0; i < len(want); i++ {
		out, _, err := applySingle(payload, d, 123, i, true, time.Time{}, nil)
		if err != nil {
			t.Fatalf("step apply failed: %v", err)
		}
		got := out.(map[string]any)["sequence"].(int64)
		if got != want[i] {
			t.Fatalf("index=%d got=%d want=%d", i, got, want[i])
		}
	}
}

func TestWildcardBehavior(t *testing.T) {
	t.Parallel()

	out, _, err := applySingle(map[string]any{"email": "user"}, Directive{
		Path:    "$.email",
		Kind:    KindWildcard,
		Pattern: "*@anz.com",
	}, 11, 0, true, time.Time{}, nil)
	if err != nil {
		t.Fatalf("wildcard apply failed: %v", err)
	}
	email := out.(map[string]any)["email"].(string)
	if !strings.HasSuffix(email, "@anz.com") {
		t.Fatalf("wildcard output missing domain suffix: %q", email)
	}

	_, warnings, err := applySingle(map[string]any{"email": "user"}, Directive{
		Path:    "$.email",
		Kind:    KindWildcard,
		Pattern: "*-*-value",
	}, 11, 0, false, time.Time{}, nil)
	if err != nil {
		t.Fatalf("relaxed wildcard should warn, not fail: %v", err)
	}
	if len(warnings) == 0 {
		t.Fatalf("expected relaxed warning for invalid wildcard")
	}
}

func TestTemplateReplacement(t *testing.T) {
	t.Parallel()

	payload := map[string]any{
		"email":     "x",
		"firstName": "Anoop",
		"lastName":  "Simon",
		"profile": map[string]any{
			"given": "Neo",
		},
	}
	out, _, err := applySingle(payload, Directive{
		Path:     "$.email",
		Kind:     KindTemplate,
		Template: "{firstName}.{lastName}.{path:$.profile.given}@anz.com",
	}, 8, 0, true, time.Time{}, nil)
	if err != nil {
		t.Fatalf("template apply failed: %v", err)
	}
	got := out.(map[string]any)["email"].(string)
	if got != "Anoop.Simon.Neo@anz.com" {
		t.Fatalf("unexpected template output: %q", got)
	}
}

func TestRegexLiteSuccessAndComplexFailure(t *testing.T) {
	t.Parallel()

	out, _, err := applySingle(map[string]any{"bsb": "x"}, Directive{
		Path:        "$.bsb",
		Kind:        KindRegex,
		Pattern:     "^\\d{6}$",
		MaxAttempts: 20,
	}, 88, 0, true, time.Time{}, nil)
	if err != nil {
		t.Fatalf("regex-lite simple pattern should succeed: %v", err)
	}
	bsb := out.(map[string]any)["bsb"].(string)
	if len(bsb) != 6 {
		t.Fatalf("expected six digits, got %q", bsb)
	}

	_, _, err = applySingle(map[string]any{"v": "x"}, Directive{
		Path:        "$.v",
		Kind:        KindRegex,
		Pattern:     `^(foo|bar){2,4}[A-Z]+$`,
		MaxAttempts: 5,
	}, 88, 0, true, time.Time{}, nil)
	if err == nil {
		t.Fatalf("expected complex regex-lite failure in strict mode")
	}
}

func TestUniqueEnsuresNoDuplicatesWithinBatch(t *testing.T) {
	t.Parallel()

	state := NewBatchState()
	emailDirective := Directive{Path: "$.email", Kind: KindUnique}
	emailSeen := map[string]struct{}{}
	for i := 0; i < 5; i++ {
		out, _, err := applySingle(map[string]any{"email": "customer@anz.com"}, emailDirective, 1, i, true, time.Time{}, state)
		if err != nil {
			t.Fatalf("unique email apply failed: %v", err)
		}
		email := out.(map[string]any)["email"].(string)
		if _, exists := emailSeen[email]; exists {
			t.Fatalf("duplicate email detected: %q", email)
		}
		emailSeen[email] = struct{}{}
	}

	uuidState := NewBatchState()
	uuidDirective := Directive{Path: "$.id", Kind: KindUnique}
	uuidSeed := "11111111-2222-3333-4444-555555555555"
	uuidSeen := map[string]struct{}{}
	for i := 0; i < 5; i++ {
		out, _, err := applySingle(map[string]any{"id": uuidSeed}, uuidDirective, 2, i, true, time.Time{}, uuidState)
		if err != nil {
			t.Fatalf("unique uuid apply failed: %v", err)
		}
		id := out.(map[string]any)["id"].(string)
		if _, exists := uuidSeen[id]; exists {
			t.Fatalf("duplicate uuid detected: %q", id)
		}
		uuidSeen[id] = struct{}{}
	}
}

func applySingle(payload any, directive Directive, seed int64, payloadIndex int, strict bool, now time.Time, state *BatchState) (any, []string, error) {
	in := cloneJSON(payload)
	out, _, warnings, err := ApplyDirectives(in, []Directive{directive}, ApplyCtx{
		Strict:       strict,
		RNG:          rand.New(rand.NewSource(seed)),
		PayloadIndex: payloadIndex,
		BatchState:   state,
		Now:          now,
	})
	return out, warnings, err
}
