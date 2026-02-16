---
layout: home

title: TestForge Documentation
tagline: Deterministic, schema-driven API payload generation for test automation

hero:
  name: "TestForge"
  text: "Setup once. Generate many."
  tagline: "Import OpenAPI/Swagger specs and generate deterministic, realistic JSON request payloads."
  actions:
    - theme: brand
      text: Getting Started
      link: /guide/getting-started
    - theme: alt
      text: API Usage
      link: /api/cli-usage

features:
  - title: Deterministic
    details: Same spec + seed + count gives stable output for CI.
  - title: Schema-valid
    details: Payloads are generated and validated against request body schema.
  - title: Practical controls
    details: Directives and overrides tune generated values for real test needs.
---

## UI Preview

![TestForge UI Home](/images/testforge-home.png){.ui-shot}

## What this tool achieves

- Converts OpenAPI/Swagger request schemas into ready-to-use JSON payloads.
- Produces canonical pretty JSON output for UI, API and persisted payloads.
- Supports setup-once workflow via persistent SQLite data.
