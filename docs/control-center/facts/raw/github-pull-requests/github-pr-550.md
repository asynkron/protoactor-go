---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-550"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #550 merged · A data race in actor metrics"
summary: "The PR to address concurrent access in actor_metrics.go merged into dev on January 21, 2022. GitHub linked the PR to issue #546."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/550"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/550"
evidence_links:
  - {label: "PR #550 · Fix race condition in actor_metrics.go scope", url: "https://github.com/asynkron/protoactor-go/pull/550"}
  - {label: "GitHub PR #550 · 2022 · record 550", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2022-20261224t135842z.json"}
---

# PR #550 merged · A data race in actor metrics

## Observation

The PR to address concurrent access in actor_metrics.go merged into dev on January 21, 2022. GitHub linked the PR to issue #546.

- Status: merged
- Created at: 2022-01-21T12:55:07Z
- Updated at: 2022-01-21T18:52:29Z
- Closed at: 2022-01-21T18:34:17Z
- Merged at: 2022-01-21T18:34:17Z
- Base branch: dev
- Changed files: 3
- Observed at: 2026-12-24T13:58:42Z
- Related issue [#546](https://github.com/asynkron/protoactor-go/issues/546)

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/550)
- [Structured observation](github-pr-550.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/550
- Snapshot observed at: 2026-12-24T13:58:42Z
