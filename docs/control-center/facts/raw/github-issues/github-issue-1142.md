---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1142"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1142 · A cluster using a consistent hash router pool panicked during shutdown"
summary: "A user reported a nil pointer panic in the actor that handles placement when the cluster shut down. Closed on 2026-12-23. Related PR #1355 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/1142"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1142"
evidence_links:
  - {label: "Issue #1142 · router.NewConsistentHashPool has error occurred while closing", url: "https://github.com/asynkron/protoactor-go/issues/1142"}
  - {label: "GitHub Issue #1142 · 2025 · record 1142", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2025-20261224t135842z.json"}
---

# Issue #1142 · A cluster using a consistent hash router pool panicked during shutdown

## Observation

A user reported a nil pointer panic in the actor that handles placement when the cluster shut down. Closed on 2026-12-23. Related PR #1355 merged.

- Status: closed
- State reason: completed
- Created at: 2025-04-08T11:49:21Z
- Updated at: 2026-12-23T08:45:20Z
- Closed at: 2026-12-23T08:45:20Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#1355](https://github.com/asynkron/protoactor-go/pull/1355): timeline cross reference, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1142)
- [Structured observation](github-issue-1142.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2025-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1142
- Snapshot observed at: 2026-12-24T13:58:42Z
