export default function SDKExamplesPage() {
  const body = `{
  "specId": "<SPEC_ID>",
  "operationId": "createCustomer",
  "method": "POST",
  "path": "/v1/customers",
  "contentType": "application/json",
  "count": 3,
  "seed": 12345,
  "strict": true,
  "locale": "en-AU",
  "save": false
}`;

  return (
    <>
      <section className="card">
        <h2>Programming Language Examples</h2>
        <p>Always start TestForge container before running these requests.</p>
      </section>

      <section className="card">
        <h3>Node.js (native fetch)</h3>
        <pre><code>{`const endpoint = 'http://localhost:8089/api/v1/generate';
const payload = ${body};

const res = await fetch(endpoint, {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(payload)
});
const data = await res.json();
console.log(res.status, data.payloads?.length);`}</code></pre>
      </section>

      <section className="card">
        <h3>Java (Rest Assured)</h3>
        <pre><code>{`import io.restassured.RestAssured;
import io.restassured.response.Response;

String body = ${JSON.stringify(body)};

Response response = RestAssured.given()
  .contentType("application/json")
  .body(body)
  .post("http://localhost:8089/api/v1/generate");

System.out.println(response.getStatusCode());
System.out.println(response.asPrettyString());`}</code></pre>
      </section>
    </>
  );
}
