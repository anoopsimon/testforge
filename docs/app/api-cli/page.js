export default function ApiCliPage() {
  const sample = `{
  "openapi": "3.0.3",
  "info": {"title": "Customer API", "version": "1.0.0"},
  "paths": {
    "/v1/customers": {
      "post": {
        "operationId": "createCustomer",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "type": "object",
                "required": ["email"],
                "properties": {"email": {"type": "string", "format": "email"}}
              }
            }
          }
        },
        "responses": {"201": {"description": "Created"}}
      }
    }
  }
}`;

  return (
    <>
      <section className="card">
        <h2>API / CLI Usage</h2>
        <p>Common automation flow is two calls:</p>
        <ol>
          <li>Import spec and capture <code>specId</code>.</li>
          <li>Generate using <code>specId</code> and <code>operationId</code> (or method+path).</li>
        </ol>
      </section>

      <section className="card">
        <h3>1) Import spec</h3>
        <pre><code>{`curl -sS -X POST http://localhost:8089/api/v1/specs \\
  -H 'Content-Type: application/json' \\
  --data-binary @- <<'JSON'
{
  "name": "customer-api",
  "spec": ${JSON.stringify(sample)}
}
JSON`}</code></pre>
      </section>

      <section className="card">
        <h3>2) Generate with directives</h3>
        <pre><code>{`curl -sS -X POST http://localhost:8089/api/v1/generate \\
  -H 'Content-Type: application/json' \\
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
  ]
}
JSON`}</code></pre>
      </section>
    </>
  );
}
