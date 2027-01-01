---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1145"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1145 · Two actors raced while one waited for the other’s reply"
summary: "A user reported a data race on an actor.Future when one actor waited for the result while the other supplied it. Closed on 2026-12-23. Related PR #1389 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/1145"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1145"
evidence_links:
  - {label: "Issue #1145 · Data Race on actor.Future", url: "https://github.com/asynkron/protoactor-go/issues/1145"}
  - {label: "GitHub Issue #1145 · 2025 · record 1145", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2025-20261224t135842z.json"}
---

# Issue #1145 · Two actors raced while one waited for the other’s reply

## Observation

A user reported a data race on an actor.Future when one actor waited for the result while the other supplied it. Closed on 2026-12-23. Related PR #1389 merged.

- Status: closed
- State reason: completed
- Created at: 2025-07-01T14:55:00Z
- Updated at: 2026-12-23T14:41:43Z
- Closed at: 2026-12-23T14:41:43Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#1389](https://github.com/asynkron/protoactor-go/pull/1389): timeline cross reference, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1145)
- [Structured observation](github-issue-1145.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2025-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1145
- Snapshot observed at: 2026-12-24T13:58:42Z
