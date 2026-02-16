# Java Example (Rest Assured)

Before running this, do first-time setup in UI (`http://localhost:8089`) and capture:

- `specId` from imported spec
- `operationId` from operations list

API-only lookup alternative:

```bash
curl -sS http://localhost:8089/api/v1/specs
curl -sS http://localhost:8089/api/v1/specs/<SPEC_ID>/operations
```

```java
import io.restassured.RestAssured;
import io.restassured.response.Response;

String body = """
{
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
}
""";

Response response = RestAssured.given()
  .contentType("application/json")
  .body(body)
  .post("http://localhost:8089/api/v1/generate");

System.out.println(response.getStatusCode());
System.out.println(response.asPrettyString());
```
