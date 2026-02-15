export default function SupportMatrixPage() {
  return (
    <>
      <section className="card">
        <h2>Supported</h2>
        <table className="table">
          <thead>
            <tr><th>Area</th><th>Status</th></tr>
          </thead>
          <tbody>
            <tr><td>Swagger 2.0</td><td>Supported</td></tr>
            <tr><td>OpenAPI 3.0.x</td><td>Supported</td></tr>
            <tr><td>OpenAPI 3.1.x</td><td>Supported</td></tr>
            <tr><td>JSON request body generation</td><td>Supported</td></tr>
            <tr><td>Deterministic seed + count</td><td>Supported</td></tr>
            <tr><td>Directives + JSONPath overrides</td><td>Supported</td></tr>
            <tr><td>Persistent history (SQLite)</td><td>Supported</td></tr>
          </tbody>
        </table>
      </section>

      <section className="card">
        <h2>Not Supported (Current Version)</h2>
        <table className="table">
          <thead>
            <tr><th>Area</th><th>Status</th></tr>
          </thead>
          <tbody>
            <tr><td>XML payload generation</td><td>Not supported</td></tr>
            <tr><td>Protobuf payload generation</td><td>Not supported</td></tr>
            <tr><td>Full rules engine / schema patching</td><td>Not supported</td></tr>
            <tr><td>Directive include (schema-node regeneration)</td><td>Roadmap</td></tr>
          </tbody>
        </table>
      </section>
    </>
  );
}
