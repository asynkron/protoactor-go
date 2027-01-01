---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1139"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1139 · Two handlers could stop an idle actor’s timer at once"
summary: "A user reported a race when an idle actor was about to become inactive. The timeout handler canceled a timer while the code handling a message tried to stop it. Closed on 2026-12-23. Related PR #1354 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/1139"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1139"
evidence_links:
  - {label: "Issue #1139 · Data Race bug in Actor passivation logic", url: "https://github.com/asynkron/protoactor-go/issues/1139"}
  - {label: "GitHub Issue #1139 · 2025 · record 1139", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2025-20261224t135842z.json"}
---

# Issue #1139 · Two handlers could stop an idle actor’s timer at once

## Observation

A user reported a race when an idle actor was about to become inactive. The timeout handler canceled a timer while the code handling a message tried to stop it. Closed on 2026-12-23. Related PR #1354 merged.

- Status: closed
- State reason: completed
- Created at: 2025-01-31T19:05:35Z
- Updated at: 2026-12-23T09:09:48Z
- Closed at: 2026-12-23T09:09:48Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#1354](https://github.com/asynkron/protoactor-go/pull/1354): timeline cross reference, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1139)
- [Structured observation](github-issue-1139.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2025-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1139
- Snapshot observed at: 2026-12-24T13:58:42Z
