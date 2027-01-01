---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1036"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1036 · Cluster placement seemed to ignore a preference for the local node"
summary: "A user configured a custom rule to favor the local node. They reported that cluster.Get appeared to ignore the rule when choosing where to place an actor. Closed on 2026-01-16."
dedupe_key: "asynkron/protoactor-go/github-issues/1036"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1036"
evidence_links:
  - {label: "Issue #1036 · Custom cluster member strategy ignored during placement", url: "https://github.com/asynkron/protoactor-go/issues/1036"}
  - {label: "GitHub Issue #1036 · 2024 · record 1036", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2024-20261224t135842z.json"}
---

# Issue #1036 · Cluster placement seemed to ignore a preference for the local node

## Observation

A user configured a custom rule to favor the local node. They reported that cluster.Get appeared to ignore the rule when choosing where to place an actor. Closed on 2026-01-16.

- Status: closed
- State reason: completed
- Created at: 2024-02-22T05:42:47Z
- Updated at: 2026-01-16T18:42:43Z
- Closed at: 2026-01-16T18:42:43Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1036)
- [Structured observation](github-issue-1036.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2024-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1036
- Snapshot observed at: 2026-12-24T13:58:42Z
