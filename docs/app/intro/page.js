export default function IntroPage() {
  return (
    <section className="card">
      <h2>Introduction</h2>
      <p>
        TestForge is an API testing utility that reads OpenAPI/Swagger specs and generates realistic payloads
        directly from request schemas.
      </p>
      <h3>Why teams use it</h3>
      <ul>
        <li>Deterministic output for CI stability (same seed, same result).</li>
        <li>Schema-valid payload generation with validation before output.</li>
        <li>Directive-based control without building a full rules engine.</li>
        <li>Canonical JSON formatting aligned with Postman-style pretty output.</li>
      </ul>
    </section>
  );
}
