# Use Cases

## API contract testing

Generate request payloads directly from request schema and validate before hitting downstream services.

## Deterministic CI fixtures

Use fixed `seed` and `count` to get repeatable payload sequences.

## Directive-controlled test data

Examples:

- force email domain (`suffix`)
- bounded future dates (`dateRelative`)
- enum subsets (`oneOf`)
- uniqueness in batch (`unique`)

## History and replay

Persist jobs and payload outputs for debugging and audit.
