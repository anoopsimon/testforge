package directives

import (
	"fmt"
	"strings"
)

func Validate(d Directive) error {
	if strings.TrimSpace(d.Path) == "" {
		return fmt.Errorf("path is required")
	}
	switch d.Kind {
	case KindFixed:
		return nil
	case KindOneOf:
		if len(d.Values) == 0 {
			return fmt.Errorf("oneOf requires non-empty values")
		}
		return nil
	case KindWeightedOneOf:
		if len(d.Choices) == 0 {
			return fmt.Errorf("weightedOneOf requires choices")
		}
		total := 0.0
		for i, c := range d.Choices {
			if c.Weight <= 0 {
				return fmt.Errorf("choices[%d].weight must be > 0", i)
			}
			total += c.Weight
		}
		if total <= 0 {
			return fmt.Errorf("weightedOneOf total weight must be > 0")
		}
		return nil
	case KindUnique:
		return nil
	case KindPrefix, KindSuffix:
		if _, ok := d.Value.(string); !ok {
			return fmt.Errorf("%s requires string value", d.Kind)
		}
		return nil
	case KindWildcard:
		if strings.TrimSpace(d.Pattern) == "" {
			return fmt.Errorf("wildcard requires pattern")
		}
		return nil
	case KindTemplate:
		if strings.TrimSpace(d.Template) == "" {
			return fmt.Errorf("template requires template value")
		}
		return nil
	case KindRegex:
		if strings.TrimSpace(d.Pattern) == "" {
			return fmt.Errorf("regex requires pattern")
		}
		if d.MaxAttempts < 0 {
			return fmt.Errorf("regex maxAttempts must be >= 0")
		}
		return nil
	case KindRange:
		if d.Min == nil || d.Max == nil {
			return fmt.Errorf("range requires min and max")
		}
		if *d.Min > *d.Max {
			return fmt.Errorf("range min must be <= max")
		}
		return nil
	case KindStep:
		if d.Start == nil || d.Step == nil {
			return fmt.Errorf("step requires start and step")
		}
		return nil
	case KindDateRelative:
		if d.Direction != "future" && d.Direction != "past" {
			return fmt.Errorf("dateRelative direction must be future or past")
		}
		if d.MinDays < 0 || d.MaxDays < 0 {
			return fmt.Errorf("dateRelative minDays/maxDays must be >= 0")
		}
		if d.MinDays > d.MaxDays {
			return fmt.Errorf("dateRelative minDays must be <= maxDays")
		}
		if d.Format != "" && d.Format != "date" && d.Format != "date-time" {
			return fmt.Errorf("dateRelative format must be date or date-time")
		}
		return nil
	case KindExclude:
		return nil
	default:
		return fmt.Errorf("unsupported directive kind: %s", d.Kind)
	}
}
