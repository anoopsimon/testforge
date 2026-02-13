package validate

import (
	"fmt"

	"github.com/getkin/kin-openapi/openapi3"
)

func PayloadAgainstSchema(schema *openapi3.SchemaRef, payload any) error {
	if schema == nil || schema.Value == nil {
		return fmt.Errorf("nil schema")
	}
	if err := schema.Value.VisitJSON(payload); err != nil {
		return fmt.Errorf("schema validation failed: %w", err)
	}
	return nil
}
