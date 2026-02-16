# First-Time Setup

TestForge now follows setup-once architecture.

- Persistence is always enabled.
- Specs and jobs are stored in SQLite (`./data/testforge.db` when running locally).
- On restart, stored specs can be reloaded and reused.

## Setup flow

1. Open `http://localhost:8089`.
2. Import your first OpenAPI/Swagger spec.
3. Use operation selector to choose a JSON request-body operation.
4. Generate and validate payloads.
5. Reuse configured specs in later sessions.

## Where to get IDs used in API calls

- `specId`: returned by `POST /api/v1/specs` or visible after import flow.
- `operationId`: listed in operation selector for the chosen spec.

Programmatic discovery:

```bash
curl -sS http://localhost:8089/api/v1/specs
curl -sS http://localhost:8089/api/v1/specs/<SPEC_ID>/operations
```

## Reset to fresh user state

```bash
docker compose down
rm -f data/testforge.db
docker compose up --build -d
```
