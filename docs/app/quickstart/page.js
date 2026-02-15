export default function QuickstartPage() {
  return (
    <>
      <section className="card">
        <h2>Quickstart (Docker)</h2>
        <p>Start container first. All usage assumes TestForge is running.</p>
        <pre><code>{`docker compose up --build -d
make infra-health`}</code></pre>
        <p>Open UI: <a href="http://localhost:8089" target="_blank">http://localhost:8089</a></p>
      </section>

      <section className="card">
        <h2>Quick API Smoke</h2>
        <pre><code>{`curl -sS http://localhost:8089/healthz
curl -sS http://localhost:8089/readyz`}</code></pre>
      </section>
    </>
  );
}
