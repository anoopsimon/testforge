package directives

func Definitions() []Definition {
	return []Definition{
		{
			Kind:        KindFixed,
			Description: "Set exact value at path.",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{"value": map[string]any{"description": "Any JSON value"}}, "required": []string{"value"}},
			Example:     map[string]any{"path": "$.userId", "kind": "fixed", "value": "ABC"},
		},
		{
			Kind:        KindOneOf,
			Description: "Pick one value from list deterministically.",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{"values": map[string]any{"type": "array"}}, "required": []string{"values"}},
			Example:     map[string]any{"path": "$.status", "kind": "oneOf", "values": []string{"ACTIVE", "PENDING"}},
		},
		{
			Kind:        KindWeightedOneOf,
			Description: "Pick from weighted choices deterministically.",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{"choices": map[string]any{"type": "array", "items": map[string]any{"type": "object", "required": []string{"value", "weight"}}}}, "required": []string{"choices"}},
			Example:     map[string]any{"path": "$.tier", "kind": "weightedOneOf", "choices": []map[string]any{{"value": "gold", "weight": 0.7}, {"value": "silver", "weight": 0.3}}},
		},
		{
			Kind:        KindUnique,
			Description: "Ensure value at path is unique within current generation batch.",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Example:     map[string]any{"path": "$.email", "kind": "unique"},
		},
		{
			Kind:        KindPrefix,
			Description: "Add prefix to string field.",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{"value": map[string]any{"type": "string"}}, "required": []string{"value"}},
			Example:     map[string]any{"path": "$.customerId", "kind": "prefix", "value": "ANZ-"},
		},
		{
			Kind:        KindSuffix,
			Description: "Add suffix to string field.",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{"value": map[string]any{"type": "string"}}, "required": []string{"value"}},
			Example:     map[string]any{"path": "$.email", "kind": "suffix", "value": "@anz.com"},
		},
		{
			Kind:        KindWildcard,
			Description: "Apply one '*' wildcard pattern to generated string.",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{"pattern": map[string]any{"type": "string"}}, "required": []string{"pattern"}},
			Example:     map[string]any{"path": "$.email", "kind": "wildcard", "pattern": "*@anz.com"},
		},
		{
			Kind:        KindTemplate,
			Description: "Render string from sibling tokens, e.g. {firstName}.{lastName}@anz.com.",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{"template": map[string]any{"type": "string"}}, "required": []string{"template"}},
			Example:     map[string]any{"path": "$.email", "kind": "template", "template": "{firstName}.{lastName}@anz.com"},
		},
		{
			Kind:        KindRegex,
			Description: "Generate value from limited regex patterns.",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{"pattern": map[string]any{"type": "string"}, "maxAttempts": map[string]any{"type": "integer"}}, "required": []string{"pattern"}},
			Example:     map[string]any{"path": "$.bsb", "kind": "regex", "pattern": "^\\\\d{6}$"},
		},
		{
			Kind:        KindRange,
			Description: "Generate deterministic number in [min,max].",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{"min": map[string]any{"type": "number"}, "max": map[string]any{"type": "number"}, "integerOnly": map[string]any{"type": "boolean"}}, "required": []string{"min", "max"}},
			Example:     map[string]any{"path": "$.amount", "kind": "range", "min": 10, "max": 2000},
		},
		{
			Kind:        KindStep,
			Description: "Generate sequence using start + (index * step).",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{"start": map[string]any{"type": "number"}, "step": map[string]any{"type": "number"}}, "required": []string{"start", "step"}},
			Example:     map[string]any{"path": "$.sequence", "kind": "step", "start": 1000, "step": 1},
		},
		{
			Kind:        KindDateRelative,
			Description: "Generate date/date-time in relative past/future window.",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{"direction": map[string]any{"enum": []string{"future", "past"}}, "minDays": map[string]any{"type": "integer"}, "maxDays": map[string]any{"type": "integer"}, "format": map[string]any{"enum": []string{"date", "date-time"}}, "now": map[string]any{"type": "string"}}, "required": []string{"direction", "minDays", "maxDays"}},
			Example:     map[string]any{"path": "$.startDate", "kind": "dateRelative", "direction": "future", "minDays": 1, "maxDays": 90, "format": "date"},
		},
		{
			Kind:        KindExclude,
			Description: "Remove field at path if present.",
			ParamsSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Example:     map[string]any{"path": "$.middleName", "kind": "exclude"},
		},
	}
}
