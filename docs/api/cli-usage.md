# CLI Usage (cURL)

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

## Step 2: Generate payloads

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
