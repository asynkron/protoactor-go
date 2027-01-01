---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-1431"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #1431 merged · Actors waiting for themselves to stop"
summary: "The PR aimed to detect when an actor blocks in Receive waiting for its own stop or poison future. It merged into dev on December 24, 2026."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/1431"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/1431"
evidence_links:
  - {label: "PR #1431 · Detect actors blocking on their own stop or poison futures in Receive", url: "https://github.com/asynkron/protoactor-go/pull/1431"}
  - {label: "GitHub PR #1431 · 2026 · record 1431", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2026-20261224t135842z.json"}
---

# PR #1431 merged · Actors waiting for themselves to stop

## Observation

The PR aimed to detect when an actor blocks in Receive waiting for its own stop or poison future. It merged into dev on December 24, 2026.

- Status: merged
- Created at: 2026-12-24T07:44:26Z
- Updated at: 2026-12-24T08:43:55Z
- Closed at: 2026-12-24T08:43:55Z
- Merged at: 2026-12-24T08:43:55Z
- Base branch: dev
- Changed files: 11
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/1431)
- [Structured observation](github-pr-1431.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/1431
- Snapshot observed at: 2026-12-24T13:58:42Z
