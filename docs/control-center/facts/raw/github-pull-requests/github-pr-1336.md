---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-1336"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #1336 merged · Propagating actor settings and closing spans"
summary: "The PR aimed to prevent repeated changes to Props in the propagator and close leaked OpenTelemetry and OpenTracing spans. It merged into dev on December 20, 2026."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/1336"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/1336"
evidence_links:
  - {label: "PR #1336 · Prevent Props mutation amplification in propagator and fix OTel/OpenTracing span leaks", url: "https://github.com/asynkron/protoactor-go/pull/1336"}
  - {label: "GitHub PR #1336 · 2026 · record 1336", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2026-20261224t135842z.json"}
---

# PR #1336 merged · Propagating actor settings and closing spans

## Observation

The PR aimed to prevent repeated changes to Props in the propagator and close leaked OpenTelemetry and OpenTracing spans. It merged into dev on December 20, 2026.

- Status: merged
- Created at: 2026-12-15T12:04:03Z
- Updated at: 2026-12-20T09:00:27Z
- Closed at: 2026-12-20T09:00:27Z
- Merged at: 2026-12-20T09:00:27Z
- Base branch: dev
- Changed files: 19
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/1336)
- [Structured observation](github-pr-1336.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/1336
- Snapshot observed at: 2026-12-24T13:58:42Z
