# Getting Started

## Prerequisite

Start TestForge container before using UI/API.

```bash
docker compose up --build -d
make infra-health
```

Open the app:

- `http://localhost:8089`

## First run

1. Import spec (Upload, Paste, or URL).
2. Select operation with JSON request body.
3. Set `count`, `seed`, strict mode, directives/overrides.
4. Generate payloads.
5. Use `Code` panel to copy cURL/Node/Java/Go/XHR examples.

## API health checks

```bash
curl -sS http://localhost:8089/healthz
curl -sS http://localhost:8089/readyz
```
