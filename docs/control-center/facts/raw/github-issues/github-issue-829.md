---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-829"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #829 · Cloning Props dropped the actor’s startup callback"
summary: "A user reported that copying Props lost the onInit callback. The cluster actor then started without running the callback. Closed on 2023-03-22. GitHub linked the closing commit to merged PR #830."
dedupe_key: "asynkron/protoactor-go/github-issues/829"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/829"
evidence_links:
  - {label: "Issue #829 · Lost `onInit` property when clone a `Props`", url: "https://github.com/asynkron/protoactor-go/issues/829"}
  - {label: "GitHub Issue #829 · 2023 · record 829", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2023-20261224t135842z.json"}
---

# Issue #829 · Cloning Props dropped the actor’s startup callback

## Observation

A user reported that copying Props lost the onInit callback. The cluster actor then started without running the callback. Closed on 2023-03-22. GitHub linked the closing commit to merged PR #830.

- Status: closed
- State reason: completed
- Created at: 2023-03-22T01:56:48Z
- Updated at: 2023-03-22T05:38:20Z
- Closed at: 2023-03-22T05:38:20Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#830](https://github.com/asynkron/protoactor-go/pull/830): closing commit, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/829)
- [Structured observation](github-issue-829.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/829
- Snapshot observed at: 2026-12-24T13:58:42Z
