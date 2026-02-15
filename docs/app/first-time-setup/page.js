export default function FirstTimeSetupPage() {
  return (
    <section className="card">
      <h2>First-Time Setup</h2>
      <ol>
        <li>Start Docker container.</li>
        <li>Open <code>http://localhost:8089</code>.</li>
        <li>Import first OpenAPI/Swagger spec from Upload, Paste, or URL.</li>
        <li>Select an operation that has JSON request body.</li>
        <li>Generate payloads and save API snippets from Code panel.</li>
      </ol>
      <p>
        Persistence is always enabled. Specs and generation history are stored in SQLite
        (<code>./data/testforge.db</code> via volume) across restarts.
      </p>
    </section>
  );
}
