import Image from 'next/image';

export default function Page() {
  return (
    <>
      <section className="card">
        <h2>What TestForge Achieves</h2>
        <p>
          TestForge converts OpenAPI/Swagger specs into deterministic, schema-valid JSON request payloads.
          It is built for API testing workflows where reproducibility and realism matter.
        </p>
        <p>
          <span className="badge">Setup once, run many</span>
        </p>
      </section>

      <section className="card">
        <h2>UI Screenshot</h2>
        <p>This is the TestForge home/setup interface you will use after starting the container.</p>
        <Image
          className="screenshot"
          src="/images/testforge-home.png"
          alt="TestForge UI Home"
          width={1440}
          height={2200}
          priority
        />
      </section>

      <section className="card">
        <h2>Core Flow</h2>
        <ol>
          <li>Start TestForge with Docker.</li>
          <li>Import a spec (upload/paste/url).</li>
          <li>Select an operation with JSON request body.</li>
          <li>Generate payloads with <code>seed</code>, <code>count</code>, directives and overrides.</li>
          <li>Use API snippets from UI Code panel for your test code.</li>
        </ol>
      </section>
    </>
  );
}
