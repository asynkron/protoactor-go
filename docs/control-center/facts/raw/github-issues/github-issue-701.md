---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-701"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #701 · Inconsistent address assignment in cluster.Rendezvous"
summary: "The report described two Rendezvous lookup methods returning different addresses for the same identity when cluster members supported different grain kinds. Closed on 2023-01-23. Related PR #775 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/701"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/701"
evidence_links:
  - {label: "Issue #701 · Inconsistent address assignment in cluster.Rendezvous", url: "https://github.com/asynkron/protoactor-go/issues/701"}
  - {label: "GitHub Issue #701 · 2022 · record 701", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #701 · Inconsistent address assignment in cluster.Rendezvous

## Observation

The report described two Rendezvous lookup methods returning different addresses for the same identity when cluster members supported different grain kinds. Closed on 2023-01-23. Related PR #775 merged.

- Status: closed
- State reason: completed
- Created at: 2022-08-01T10:10:06Z
- Updated at: 2023-01-23T08:14:30Z
- Closed at: 2023-01-23T08:14:29Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#775](https://github.com/asynkron/protoactor-go/pull/775): timeline cross reference

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/701)
- [Structured observation](github-issue-701.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/701
- Snapshot observed at: 2026-12-24T13:58:42Z
