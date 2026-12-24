---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1133"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1133 · Node fails to rejoin the cluster after network reconnect when using etcd for service discovery"
summary: "The report described an active node that remained outside the cluster after reconnecting to etcd and renewing its lease. Closed on 2026-12-23. Related PR #1405 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/1133"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1133"
evidence_links:
  - {label: "Issue #1133 · Node fails to rejoin the cluster after network reconnect when using etcd for service discovery", url: "https://github.com/asynkron/protoactor-go/issues/1133"}
  - {label: "GitHub Issue #1133 · 2024 · record 1133", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2024-20261224t135842z.json"}
---

# Issue #1133 · Node fails to rejoin the cluster after network reconnect when using etcd for service discovery

## Observation

The report described an active node that remained outside the cluster after reconnecting to etcd and renewing its lease. Closed on 2026-12-23. Related PR #1405 merged.

- Status: closed
- State reason: completed
- Created at: 2024-12-23T11:34:01Z
- Updated at: 2026-12-23T20:18:33Z
- Closed at: 2026-12-23T20:18:33Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#1405](https://github.com/asynkron/protoactor-go/pull/1405): timeline cross reference, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1133)
- [Structured observation](github-issue-1133.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2024-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1133
- Snapshot observed at: 2026-12-24T13:58:42Z
