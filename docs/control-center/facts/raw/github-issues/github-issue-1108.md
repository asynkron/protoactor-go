---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1108"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1108 · The cluster could read the actor count while it was changing"
summary: "A user reported a data race. The gossip loop read the actor count while the actor responsible for hash-based placement was updating it. Closed on 2024-08-22. Related PR #1130 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/1108"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1108"
evidence_links:
  - {label: "Issue #1108 · Concurrent reads and writes to gossip actor counts", url: "https://github.com/asynkron/protoactor-go/issues/1108"}
  - {label: "GitHub Issue #1108 · 2024 · record 1108", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2024-20261224t135842z.json"}
---

# Issue #1108 · The cluster could read the actor count while it was changing

## Observation

A user reported a data race. The gossip loop read the actor count while the actor responsible for hash-based placement was updating it. Closed on 2024-08-22. Related PR #1130 merged.

- Status: closed
- State reason: completed
- Created at: 2024-05-02T13:14:19Z
- Updated at: 2024-08-22T20:23:47Z
- Closed at: 2024-08-22T20:23:47Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#1130](https://github.com/asynkron/protoactor-go/pull/1130): timeline cross reference, pr description

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1108)
- [Structured observation](github-issue-1108.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2024-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1108
- Snapshot observed at: 2026-12-24T13:58:42Z
