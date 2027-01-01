---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-412"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #412 merged · ActorSystem and separate sets of actors"
summary: "The PR aimed to introduce ActorSystem and let each system manage its own actors. It merged into dev on November 8, 2020. GitHub linked the PR to issue #407."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/412"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/412"
evidence_links:
  - {label: "PR #412 · Introduce ActorSystem and update callers to use system-scoped actors", url: "https://github.com/asynkron/protoactor-go/pull/412"}
  - {label: "GitHub PR #412 · 2020 · record 412", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2020-20261224t135842z.json"}
---

# PR #412 merged · ActorSystem and separate sets of actors

## Observation

The PR aimed to introduce ActorSystem and let each system manage its own actors. It merged into dev on November 8, 2020. GitHub linked the PR to issue #407.

- Status: merged
- Created at: 2020-11-02T22:11:48Z
- Updated at: 2021-04-27T10:50:37Z
- Closed at: 2020-11-08T11:32:04Z
- Merged at: 2020-11-08T11:32:04Z
- Base branch: dev
- Changed files: 248
- Observed at: 2026-12-24T13:58:42Z
- Related issue [#407](https://github.com/asynkron/protoactor-go/issues/407)

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/412)
- [Structured observation](github-pr-412.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/412
- Snapshot observed at: 2026-12-24T13:58:42Z
