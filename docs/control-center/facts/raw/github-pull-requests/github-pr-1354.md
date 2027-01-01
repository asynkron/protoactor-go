---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-1354"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #1354 merged · Concurrent access to actor passivation timers"
summary: "The PR aimed to address a race between stopping and canceling an actor’s passivation timer. It merged into dev on December 23, 2026. GitHub linked the PR to issue #1139."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/1354"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/1354"
evidence_links:
  - {label: "PR #1354 · Address concurrent access to passivation timers", url: "https://github.com/asynkron/protoactor-go/pull/1354"}
  - {label: "GitHub PR #1354 · 2026 · record 1354", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2026-20261224t135842z.json"}
---

# PR #1354 merged · Concurrent access to actor passivation timers

## Observation

The PR aimed to address a race between stopping and canceling an actor’s passivation timer. It merged into dev on December 23, 2026. GitHub linked the PR to issue #1139.

- Status: merged
- Created at: 2026-12-22T22:49:24Z
- Updated at: 2026-12-23T09:09:39Z
- Closed at: 2026-12-23T09:09:39Z
- Merged at: 2026-12-23T09:09:39Z
- Base branch: dev
- Changed files: 13
- Observed at: 2026-12-24T13:58:42Z
- Related issue [#1139](https://github.com/asynkron/protoactor-go/issues/1139)

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/1354)
- [Structured observation](github-pr-1354.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/1354
- Snapshot observed at: 2026-12-24T13:58:42Z
