package directives

import (
	"math/rand"
	"time"
)

type Kind string

const (
	KindFixed         Kind = "fixed"
	KindOneOf         Kind = "oneOf"
	KindWeightedOneOf Kind = "weightedOneOf"
	KindUnique        Kind = "unique"
	KindPrefix        Kind = "prefix"
	KindSuffix        Kind = "suffix"
	KindWildcard      Kind = "wildcard"
	KindTemplate      Kind = "template"
	KindRegex         Kind = "regex"
	KindRange         Kind = "range"
	KindStep          Kind = "step"
	KindDateRelative  Kind = "dateRelative"
	KindExclude       Kind = "exclude"
)

type WeightedChoice struct {
	Value  any     `json:"value"`
	Weight float64 `json:"weight"`
}

type Directive struct {
	Path string `json:"path"`
	Kind Kind   `json:"kind"`

	Value any   `json:"value,omitempty"`
	Values []any `json:"values,omitempty"`
	Choices []WeightedChoice `json:"choices,omitempty"`

	Pattern  string `json:"pattern,omitempty"`
	Template string `json:"template,omitempty"`

	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	IntegerOnly bool     `json:"integerOnly,omitempty"`

	Start *float64 `json:"start,omitempty"`
	Step  *float64 `json:"step,omitempty"`

	Direction string `json:"direction,omitempty"`
	MinDays   int    `json:"minDays,omitempty"`
	MaxDays   int    `json:"maxDays,omitempty"`
	Format    string `json:"format,omitempty"`
	Now       string `json:"now,omitempty"`

	MaxAttempts int `json:"maxAttempts,omitempty"`
}

type ApplyCtx struct {
	Strict       bool
	RNG          *rand.Rand
	PayloadIndex int
	BatchState   *BatchState
	Now          time.Time
}

type BatchState struct {
	uniqueSeen map[string]map[string]struct{}
	counters   map[string]int
}

func NewBatchState() *BatchState {
	return &BatchState{
		uniqueSeen: make(map[string]map[string]struct{}),
		counters:   make(map[string]int),
	}
}

type Definition struct {
	Kind        Kind           `json:"kind"`
	Description string         `json:"description"`
	ParamsSchema map[string]any `json:"paramsSchema"`
	Example     map[string]any `json:"example"`
}
