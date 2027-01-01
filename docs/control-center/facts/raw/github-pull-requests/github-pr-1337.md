---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-1337"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #1337 closed without merging · Panics during remote calls and races at shutdown"
summary: "The PR aimed to prevent panics in gRPC and deserialization and address races during shutdown. It targeted dev and closed without merging on December 24, 2026."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/1337"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/1337"
evidence_links:
  - {label: "PR #1337 · Prevent gRPC/deserialization panics and shutdown races", url: "https://github.com/asynkron/protoactor-go/pull/1337"}
  - {label: "GitHub PR #1337 · 2026 · record 1337", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2026-20261224t135842z.json"}
---

# PR #1337 closed without merging · Panics during remote calls and races at shutdown

## Observation

The PR aimed to prevent panics in gRPC and deserialization and address races during shutdown. It targeted dev and closed without merging on December 24, 2026.

- Status: closed_unmerged
- Created at: 2026-12-20T12:06:40Z
- Updated at: 2026-12-24T00:31:47Z
- Closed at: 2026-12-24T00:31:47Z
- Base branch: dev
- Changed files: 12
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/1337)
- [Structured observation](github-pr-1337.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/1337
- Snapshot observed at: 2026-12-24T13:58:42Z
