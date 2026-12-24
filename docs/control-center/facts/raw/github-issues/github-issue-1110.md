---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1110"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1110 · Growing memory use on idle cluster nodes"
summary: "The report described rising memory use and ConcurrentMap allocations on idle Consul cluster nodes and suggested a possible memory leak in gossip. Closed on 2026-01-16."
dedupe_key: "asynkron/protoactor-go/github-issues/1110"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1110"
evidence_links:
  - {label: "Issue #1110 · Growing memory use on idle cluster nodes", url: "https://github.com/asynkron/protoactor-go/issues/1110"}
  - {label: "GitHub Issue #1110 · 2024 · record 1110", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2024-20261224t135842z.json"}
---

# Issue #1110 · Growing memory use on idle cluster nodes

## Observation

The report described rising memory use and ConcurrentMap allocations on idle Consul cluster nodes and suggested a possible memory leak in gossip. Closed on 2026-01-16.

- Status: closed
- State reason: completed
- Created at: 2024-05-07T09:54:36Z
- Updated at: 2026-01-16T18:42:39Z
- Closed at: 2026-01-16T18:42:39Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1110)
- [Structured observation](github-issue-1110.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2024-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1110
- Snapshot observed at: 2026-12-24T13:58:42Z
