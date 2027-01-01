---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1016"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1016 · Could the mailbox deliver each message in a batch twice?"
summary: "A user asked whether the mailbox should stop after queuing each message in a batch. Continuing might also queue the whole batch. Closed on 2024-01-16."
dedupe_key: "asynkron/protoactor-go/github-issues/1016"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1016"
evidence_links:
  - {label: "Issue #1016 · Batch message sent twice?", url: "https://github.com/asynkron/protoactor-go/issues/1016"}
  - {label: "GitHub Issue #1016 · 2024 · record 1016", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2024-20261224t135842z.json"}
---

# Issue #1016 · Could the mailbox deliver each message in a batch twice?

## Observation

A user asked whether the mailbox should stop after queuing each message in a batch. Continuing might also queue the whole batch. Closed on 2024-01-16.

- Status: closed
- State reason: completed
- Created at: 2024-01-10T12:17:39Z
- Updated at: 2024-01-16T16:12:27Z
- Closed at: 2024-01-16T16:12:27Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1016)
- [Structured observation](github-issue-1016.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2024-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1016
- Snapshot observed at: 2026-12-24T13:58:42Z
