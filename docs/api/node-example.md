# Node.js Example

Before running this, do first-time setup in UI (`http://localhost:8089`) and capture:

- `specId` from imported spec
- `operationId` from operations list

API-only lookup alternative:

```bash
curl -sS http://localhost:8089/api/v1/specs
curl -sS http://localhost:8089/api/v1/specs/<SPEC_ID>/operations
```

```js
const endpoint = 'http://localhost:8089/api/v1/generate';

const payload = {
  specId: '<SPEC_ID>',
  operationId: 'createCustomer',
  method: 'POST',
  path: '/v1/customers',
  contentType: 'application/json',
  count: 3,
  seed: 12345,
  strict: true,
  locale: 'en-AU',
  save: false,
  directives: [
    { path: '$.email', kind: 'fixed', value: 'customer' },
    { path: '$.email', kind: 'suffix', value: '@anz.com' },
    { path: '$.email', kind: 'unique' }
  ]
};

const res = await fetch(endpoint, {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(payload)
});

const data = await res.json();
console.log(res.status, data.payloads?.length, data.meta);
```
