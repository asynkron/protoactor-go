---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-1389"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #1389 merged · Concurrent access to actor.Future results"
summary: "The PR aimed to address a race between waiting for an actor.Future result and supplying it. It merged into dev on December 23, 2026. GitHub linked the PR to issue #1145."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/1389"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/1389"
evidence_links:
  - {label: "PR #1389 · Address concurrent access to actor.Future results", url: "https://github.com/asynkron/protoactor-go/pull/1389"}
  - {label: "GitHub PR #1389 · 2026 · record 1389", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2026-20261224t135842z.json"}
---

# PR #1389 merged · Concurrent access to actor.Future results

## Observation

The PR aimed to address a race between waiting for an actor.Future result and supplying it. It merged into dev on December 23, 2026. GitHub linked the PR to issue #1145.

- Status: merged
- Created at: 2026-12-23T13:01:25Z
- Updated at: 2026-12-23T14:41:34Z
- Closed at: 2026-12-23T14:41:34Z
- Merged at: 2026-12-23T14:41:34Z
- Base branch: dev
- Changed files: 3
- Observed at: 2026-12-24T13:58:42Z
- Related issue [#1145](https://github.com/asynkron/protoactor-go/issues/1145)

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/1389)
- [Structured observation](github-pr-1389.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/1389
- Snapshot observed at: 2026-12-24T13:58:42Z
