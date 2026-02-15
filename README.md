# TestForge

TestForge is a deterministic, schema-driven API test payload engine.

It ingests OpenAPI/Swagger specs, extracts operation request-body schemas, and generates realistic JSON payloads with deterministic seeds for CI-stable API testing.

## Quickstart

### Local

```bash
go mod tidy
make run
```

Server starts on `http://localhost:8089`.

### Docker

```bash
docker compose up --build
```

## Features (v1)

- Supports Swagger 2.0, OpenAPI 3.0.x, OpenAPI 3.1.x
- Normalizes all specs internally to a unified OpenAPI 3 model
- Supports `application/json` request bodies
- Deterministic generation with request-scoped seed
- Count-based payload generation (`1-100`)
- Directive-driven payload shaping (fixed, oneOf, weighted, unique, suffix/template/regex/range/step/dateRelative/exclude)
- Schema-valid JSONPath subset overrides
- Canonical Postman-Pretty-like payload formatting
- SQLite persistence for specs/jobs/payloads (always enabled)
- Server-rendered UI (no SPA)
- Prometheus metrics + health/readiness

## Supported Spec Versions

- Swagger 2.0 (`swagger: "2.0"`)
- OpenAPI 3.0.x
- OpenAPI 3.1.x

## API Endpoints

### Spec import

- `POST /api/v1/specs`
- `POST /api/v1/specs/import-url`
- `GET /api/v1/specs/{specId}/operations`

### Payload generation

- `POST /api/v1/generate`
- `GET /api/v1/directives`

### History

- `GET /api/v1/jobs`
- `GET /api/v1/jobs/{jobId}`
- `GET /api/v1/jobs/{jobId}/payloads`
- `DELETE /api/v1/jobs/{jobId}`

### Ops/health

- `GET /healthz`
- `GET /readyz`
- `GET /metrics`

## curl Examples

### 1) Import spec text

```bash
curl -sS -X POST http://localhost:8089/api/v1/specs \
  -H 'Content-Type: application/json' \
  -d @- <<'JSON'
{
  "name": "customer-api",
  "spec": "openapi: 3.0.3\ninfo:\n  title: Customer API\n  version: 1.0.0\npaths:\n  /v1/customers:\n    post:\n      operationId: createCustomer\n      requestBody:\n        required: true\n        content:\n          application/json:\n            schema:\n              type: object\n              required: [userId, email]\n              properties:\n                userId: { type: string, format: uuid }\n                email: { type: string, format: email }\n      responses:\n        '201': { description: created }\n"
}
JSON
```

### 2) Generate payloads

```bash
curl -sS -X POST http://localhost:8089/api/v1/generate \
  -H 'Content-Type: application/json' \
  -d @- <<'JSON'
{
  "specId": "<SPEC_ID>",
  "operationId": "createCustomer",
  "contentType": "application/json",
  "count": 5,
  "seed": 12345,
  "strict": true,
  "locale": "en-AU",
  "save": false,
  "directives": [
    { "path": "$.email", "kind": "fixed", "value": "customer" },
    { "path": "$.email", "kind": "suffix", "value": "@anz.com" },
    { "path": "$.status", "kind": "oneOf", "values": ["ACTIVE", "PENDING"] },
    { "path": "$.startDate", "kind": "dateRelative", "direction": "future", "minDays": 1, "maxDays": 30, "format": "date-time" },
    { "path": "$.email", "kind": "unique" }
  ],
  "overrides": [
    { "path": "$.userId", "type": "string", "value": "anoop" }
  ]
}
JSON
```

### 3) Discover directive kinds

```bash
curl -sS http://localhost:8089/api/v1/directives
```

### 4) URL import with SSRF guardrails

```bash
curl -sS -X POST http://localhost:8089/api/v1/specs/import-url \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://raw.githubusercontent.com/.../openapi.yaml"}'
```

## Example Generated Payload

```json
{
  "amount": 7067.95,
  "currency": "AUD",
  "email": "olivia.martin@example.com.au",
  "firstName": "Olivia",
  "lastName": "Jones",
  "payment": {
    "cardNumber": "6395208340018634"
  },
  "postcode": "2000",
  "state": "NSW",
  "street": "91 Collins St",
  "suburb": "Sydney",
  "tags": [
    "silver"
  ],
  "userId": "anoop"
}
```

## JSON Formatting Contract

Generated payload JSON is canonicalized via `internal/format`:

- 2-space indentation
- Sorted keys (stable order)
- Expanded objects/arrays
- UTF-8
- No trailing spaces
- Final newline

Applied to:

- UI display
- REST API payload output
- Download output
- Persisted payloads

## Directives

Directives are request-scoped payload instructions applied before overrides:

1. Generate base payload from schema
2. Apply directives in order (later directive wins for same path)
3. Apply overrides (overrides always win)
4. Validate payload against schema
5. Canonical pretty JSON formatting

Supported directive kinds in v1:

- `fixed`
- `oneOf`
- `weightedOneOf`
- `unique` (batch-scoped)
- `prefix`
- `suffix`
- `wildcard` (`*` once)
- `template` (`{field}` and `{path:$.x.y}`)
- `regex` (regex-lite)
- `range`
- `step`
- `dateRelative`
- `exclude`

### UI usage

- Open the Generator page for an operation.
- Enable `Use directives`.
- Add one or more directives via path + kind + generated param inputs.
- Review `Config Preview` (exact JSON snippet for API clients).
- Use `Generate Preview` to run one schema-validated sample with directive warnings.
- Run full generation with `Generate`.

### Strict vs relaxed

- `strict=true`: directive failures fail the request immediately.
- `strict=false`: directive/path failures become warnings; generation retries up to 5 times when validation fails.
- `POST /api/v1/generate` response `meta` includes:
  - `directivesApplied`
  - `directiveWarnings`
  - `overridesApplied`

### Determinism notes

- Same `spec + seed + count + directives + overrides` produces stable payloads.
- Directive randomness (`oneOf`, `weightedOneOf`, `range`, `dateRelative`, regex-lite generation, unique uuid regeneration) comes from the same request-scoped RNG.
- `unique` is enforced only within the current generation batch.

## Architecture

```text
                  +----------------------+
                  |  Server (net/http)   |
                  |  UI + REST + metrics |
                  +----------+-----------+
                             |
            +----------------+----------------+
            |                                 |
     +------+-------+                 +-------+------+
     | OpenAPI mgr  |                 |   Store      |
     | parse/normalize/cache          | sqlite/noop  |
     +------+-------+                 +-------+------+
            |                                 |
            +---------------+-----------------+
                            |
                     +------+------+
                     | Generator   |
                     | schema walk |
                     | faker+AU    |
                     +------+------+
                            |
                +-----------+-----------+
                | directives + override |
                | + validate + format   |
                | canonical formatter   |
                +-----------------------+
```

## Security Notes

- URL imports accept only `http`/`https`
- URL import timeout: 5 seconds
- URL/import size limit: 5MB
- Rejects internal/private IP ranges for SSRF mitigation:
  - `127.*`
  - `10.*`
  - `192.168.*`
  - `172.16.*` to `172.31.*`
  - `169.254.*`
- Rejects HTML pages (e.g. Swagger UI pages)
- Validates imported body contains OpenAPI/Swagger markers

## Persistence

Always enabled.

- SQLite path default: `./data/testforge.db`
- TTL cleanup default: 7 days

## Tests

```bash
make test
```

Included coverage:

- Schema resolution
- Deterministic seed behavior
- Override correctness
- Canonical JSON sorting match
- Enum selection determinism
- Integration: sample spec + count=5 + fixed seed determinism
- Directive unit tests (determinism, oneOf/weighted, suffix, wildcard, template, regex-lite, range, step, dateRelative, unique)
- Integration: 10 payloads with directives (`suffix`, `oneOf`, `dateRelative`, `unique`) with schema validation and formatting assertions

### System Tests (E2E API)

System tests are data-driven and run against multiple spec versions:

- `samples/customer-api.yaml` (OpenAPI 3.0.x)
- `samples/customer-api-3.1.yaml` (OpenAPI 3.1.x)
- `samples/customer-api-swagger2.yaml` (Swagger 2.0)
- `samples/petstore-swagger-v2.json` (official Swagger Petstore 2.0 JSON)

They verify:

- Infra readiness hooks (`/healthz`, `/readyz`) before execution
- Spec import via REST endpoints
- Payload generation via REST endpoints
- Schema conformance of every generated payload against request schema
- Determinism (same seed => identical sequence)
- Variability (different seed => different sequence)
- Meaningful data checks (no lorem/ipsum, email/mobile/postcode/state/currency sanity)
- Canonical formatting contract of generated JSON
- XML-only operation rejection (`UNSUPPORTED_CONTENT_TYPE`)

Run prerequisites:

```bash
docker compose up --build -d
```

Run system tests:

```bash
make test-system
```

Optional base URL override:

```bash
TESTFORGE_BASE_URL=http://localhost:8089 make test-system
```

## Project Structure

```text
cmd/testforge/main.go
internal/server
internal/openapi
internal/generate
internal/validate
internal/override
internal/format
internal/store
web/templates
web/static
samples/
Dockerfile
docker-compose.yml
Makefile
README.md
```

## Limitations (v1)

- Only `application/json` request bodies are generated
- If operation supports only XML, API returns:
  ```json
  { "error": "UNSUPPORTED_CONTENT_TYPE" }
  ```
- Pattern support is intentionally basic
- Only a JSONPath subset is supported for overrides
- Directive `include` is not implemented in v1 (roadmap)

## Roadmap

- API mocking
- XML support
- Protobuf support
- Rule editor
- Directive `include` and reusable directive profiles
- Postgres backend
