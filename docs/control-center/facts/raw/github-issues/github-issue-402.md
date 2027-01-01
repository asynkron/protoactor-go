---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-402"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #402 · Concurrent connection attempts exposed a data race"
summary: "A report described two operations reading and writing the same data at once in ensureConnected, the method that manages remote connections. Closed on 2021-08-15. Related PR #506 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/402"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/402"
evidence_links:
  - {label: "Issue #402 · Data race remote.ensureConnected()", url: "https://github.com/asynkron/protoactor-go/issues/402"}
  - {label: "GitHub Issue #402 · 2020 · record 402", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2020-20261224t135842z.json"}
---

# Issue #402 · Concurrent connection attempts exposed a data race

## Observation

A report described two operations reading and writing the same data at once in ensureConnected, the method that manages remote connections. Closed on 2021-08-15. Related PR #506 merged.

- Status: closed
- State reason: completed
- Created at: 2020-10-06T21:14:56Z
- Updated at: 2021-08-15T19:19:16Z
- Closed at: 2021-08-15T19:19:16Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#506](https://github.com/asynkron/protoactor-go/pull/506): timeline cross reference

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/402)
- [Structured observation](github-issue-402.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/402
- Snapshot observed at: 2026-12-24T13:58:42Z
