---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-758"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #758 · Pointer check failure during actor system creation"
summary: "The report described a fatal pointer check failure when creating an actor system under the Go race detector and asked whether switching to murmur3.Sum64 could help. Closed on 2023-01-18. Related PR #759 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/758"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/758"
evidence_links:
  - {label: "Issue #758 · Pointer check failure during actor system creation", url: "https://github.com/asynkron/protoactor-go/issues/758"}
  - {label: "GitHub Issue #758 · 2022 · record 758", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #758 · Pointer check failure during actor system creation

## Observation

The report described a fatal pointer check failure when creating an actor system under the Go race detector and asked whether switching to murmur3.Sum64 could help. Closed on 2023-01-18. Related PR #759 merged.

- Status: closed
- State reason: completed
- Created at: 2022-11-21T18:19:02Z
- Updated at: 2023-01-18T08:27:19Z
- Closed at: 2023-01-18T08:27:19Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#759](https://github.com/asynkron/protoactor-go/pull/759): timeline cross reference, pr description

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/758)
- [Structured observation](github-issue-758.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/758
- Snapshot observed at: 2026-12-24T13:58:42Z
