---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-546"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #546 · A race condition has been introduced with the addition of metrics in the last release"
summary: "The report described a data race in PrepareMailboxLengthGauge while actors were being spawned with metrics enabled. Closed on 2022-01-21. Related PR #550 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/546"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/546"
evidence_links:
  - {label: "Issue #546 · A race condition has been introduced with the addition of metrics in the last release", url: "https://github.com/asynkron/protoactor-go/issues/546"}
  - {label: "GitHub Issue #546 · 2022 · record 546", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #546 · A race condition has been introduced with the addition of metrics in the last release

## Observation

The report described a data race in PrepareMailboxLengthGauge while actors were being spawned with metrics enabled. Closed on 2022-01-21. Related PR #550 merged.

- Status: closed
- State reason: completed
- Created at: 2022-01-19T17:23:34Z
- Updated at: 2022-01-21T18:34:17Z
- Closed at: 2022-01-21T18:34:17Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#550](https://github.com/asynkron/protoactor-go/pull/550): timeline cross reference, pr description

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/546)
- [Structured observation](github-issue-546.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/546
- Snapshot observed at: 2026-12-24T13:58:42Z
