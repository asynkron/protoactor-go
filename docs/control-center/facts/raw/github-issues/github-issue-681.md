---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-681"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #681 · Cluster heartbeat messages kept growing"
summary: "A user reported that protobuf Any messages were nesting inside one another in cluster gossip. The heartbeat packets grew as a result. Closed on 2022-06-16. Related PR #682 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/681"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/681"
evidence_links:
  - {label: "Issue #681 · Nested heartbeat payloads in gossip state", url: "https://github.com/asynkron/protoactor-go/issues/681"}
  - {label: "GitHub Issue #681 · 2022 · record 681", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #681 · Cluster heartbeat messages kept growing

## Observation

A user reported that protobuf Any messages were nesting inside one another in cluster gossip. The heartbeat packets grew as a result. Closed on 2022-06-16. Related PR #682 merged.

- Status: closed
- State reason: completed
- Created at: 2022-06-12T14:01:16Z
- Updated at: 2022-06-16T14:25:48Z
- Closed at: 2022-06-16T14:25:48Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#682](https://github.com/asynkron/protoactor-go/pull/682): timeline cross reference, pr description

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/681)
- [Structured observation](github-issue-681.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/681
- Snapshot observed at: 2026-12-24T13:58:42Z
