---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1012"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1012 · A contributor proposed recording log values in separate fields"
summary: "The change would store values as named fields in the log entry instead of combining them into one message with fmt.Sprintf. Closed on 2024-04-06. Related PR #1038 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/1012"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1012"
evidence_links:
  - {label: "Issue #1012 · Remove sprintf logging", url: "https://github.com/asynkron/protoactor-go/issues/1012"}
  - {label: "GitHub Issue #1012 · 2023 · record 1012", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2023-20261224t135842z.json"}
---

# Issue #1012 · A contributor proposed recording log values in separate fields

## Observation

The change would store values as named fields in the log entry instead of combining them into one message with fmt.Sprintf. Closed on 2024-04-06. Related PR #1038 merged.

- Status: closed
- State reason: completed
- Created at: 2023-12-31T13:58:19Z
- Updated at: 2024-04-06T04:31:48Z
- Closed at: 2024-04-06T04:31:47Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#1038](https://github.com/asynkron/protoactor-go/pull/1038): timeline cross reference

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1012)
- [Structured observation](github-issue-1012.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1012
- Snapshot observed at: 2026-12-24T13:58:42Z
