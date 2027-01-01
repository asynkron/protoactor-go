---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-795"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #795 · A callback between two actors caused a deadlock"
summary: "A user reported a deadlock when one actor called back into the actor waiting for its reply. They asked whether an actor can handle another call while waiting. Closed on 2023-02-02."
dedupe_key: "asynkron/protoactor-go/github-issues/795"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/795"
evidence_links:
  - {label: "Issue #795 · The actor is deadlocked in some cases", url: "https://github.com/asynkron/protoactor-go/issues/795"}
  - {label: "GitHub Issue #795 · 2023 · record 795", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2023-20261224t135842z.json"}
---

# Issue #795 · A callback between two actors caused a deadlock

## Observation

A user reported a deadlock when one actor called back into the actor waiting for its reply. They asked whether an actor can handle another call while waiting. Closed on 2023-02-02.

- Status: closed
- State reason: completed
- Created at: 2023-01-31T07:00:22Z
- Updated at: 2023-02-02T11:28:01Z
- Closed at: 2023-02-02T11:28:01Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/795)
- [Structured observation](github-issue-795.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/795
- Snapshot observed at: 2026-12-24T13:58:42Z
