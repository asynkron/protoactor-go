---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-452"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #452 · A timer callback could wait forever for initialization"
summary: "The report said the callback checked a local variable with the same name as the shared state. It could miss the update that signaled initialization was complete. Closed on 2022-04-05. Related PR #521 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/452"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/452"
evidence_links:
  - {label: "Issue #452 · Timer initialization and shadowed state", url: "https://github.com/asynkron/protoactor-go/issues/452"}
  - {label: "GitHub Issue #452 · 2021 · record 452", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2021-20261224t135842z.json"}
---

# Issue #452 · A timer callback could wait forever for initialization

## Observation

The report said the callback checked a local variable with the same name as the shared state. It could miss the update that signaled initialization was complete. Closed on 2022-04-05. Related PR #521 merged.

- Status: closed
- State reason: completed
- Created at: 2021-01-21T14:55:52Z
- Updated at: 2022-04-05T14:14:44Z
- Closed at: 2022-04-05T14:14:44Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#521](https://github.com/asynkron/protoactor-go/pull/521): timeline cross reference

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/452)
- [Structured observation](github-issue-452.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/452
- Snapshot observed at: 2026-12-24T13:58:42Z
