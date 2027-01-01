---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-699"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #699 · Some actors missed termination events during a planned shutdown"
summary: "A user reported that active actors did not receive termination events when a cluster node shut down gracefully. Closed on 2023-01-23. Related PR #700 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/699"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/699"
evidence_links:
  - {label: "Issue #699 · Actors not terminated on graceful shutdown", url: "https://github.com/asynkron/protoactor-go/issues/699"}
  - {label: "GitHub Issue #699 · 2022 · record 699", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #699 · Some actors missed termination events during a planned shutdown

## Observation

A user reported that active actors did not receive termination events when a cluster node shut down gracefully. Closed on 2023-01-23. Related PR #700 merged.

- Status: closed
- State reason: completed
- Created at: 2022-07-31T22:41:03Z
- Updated at: 2023-01-23T08:14:59Z
- Closed at: 2023-01-23T08:14:59Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#700](https://github.com/asynkron/protoactor-go/pull/700): timeline cross reference

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/699)
- [Structured observation](github-issue-699.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/699
- Snapshot observed at: 2026-12-24T13:58:42Z
