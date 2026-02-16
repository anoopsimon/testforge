# Supported vs Not Supported

## Supported

- Swagger 2.0
- OpenAPI 3.0.x
- OpenAPI 3.1.x
- JSON request body generation
- Deterministic seed/count behavior
- Directives + JSONPath overrides
- Persistent SQLite-backed history

## Not Supported (current)

- XML payload generation
- Protobuf payload generation
- Full rules engine / schema patching
- Directive `include` (roadmap)

## Media type behavior

JSON-compatible request media types are accepted, including patterns like:

- `application/json`
- `application/json; v=1.0`
- `application/*+json; v=1.0`
- `text/json; v=1.0`
