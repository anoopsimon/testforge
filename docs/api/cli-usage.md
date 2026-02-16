# CLI Usage (cURL)

## Before code examples: get `specId` and `operationId`

You must configure/import a spec first.

### Option A (recommended): use UI setup

1. Open `http://localhost:8089`
2. Import your spec (Upload/Paste/URL)
3. Open operation selector
4. Copy:
   - `specId` (from URL/query or API)
   - `operationId` (from operation row)

### Option B: use API only

```bash
# list configured specs
curl -sS http://localhost:8089/api/v1/specs

# list operations for one spec
curl -sS http://localhost:8089/api/v1/specs/<SPEC_ID>/operations
```

## Step 1: Import a spec

```bash
curl -sS -X POST http://localhost:8089/api/v1/specs \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "name": "customer-api",
  "spec": "openapi: 3.0.3\ninfo:\n  title: Customer API\n  version: 1.0.0\npaths:\n  /v1/customers:\n    post:\n      operationId: createCustomer\n      requestBody:\n        required: true\n        content:\n          application/json:\n            schema:\n              type: object\n              required: [email]\n              properties:\n                email: { type: string, format: email }\n      responses:\n        '201': { description: created }\n"
}
JSON
```

Capture `specId` from response.

## Step 2: Find operation id (if needed)

```bash
curl -sS http://localhost:8089/api/v1/specs/<SPEC_ID>/operations
```

Pick an operation that supports JSON request body, for example `createCustomer`.

## Step 3: Generate payloads

```bash
curl -sS -X POST http://localhost:8089/api/v1/generate \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "specId": "<SPEC_ID>",
  "operationId": "createCustomer",
  "method": "POST",
  "path": "/v1/customers",
  "contentType": "application/json",
  "count": 5,
  "seed": 12345,
  "strict": true,
  "locale": "en-AU",
  "save": true,
  "directives": [
    {"path":"$.email","kind":"fixed","value":"customer"},
    {"path":"$.email","kind":"suffix","value":"@anz.com"},
    {"path":"$.email","kind":"unique"}
  ],
  "overrides": [
    {"path":"$.requestId","type":"string","value":"REQ-001"}
  ]
}
JSON
```
