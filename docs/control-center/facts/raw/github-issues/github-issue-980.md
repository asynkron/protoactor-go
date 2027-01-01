---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-980"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #980 · Could a grain handle a callback while waiting for a reply?"
summary: "A user asked how one grain could take a call from a second grain while still waiting for that second grain to answer an earlier call. Closed on 2023-12-24. Related PR #983 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/980"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/980"
evidence_links:
  - {label: "Issue #980 · How to do grain reentrance", url: "https://github.com/asynkron/protoactor-go/issues/980"}
  - {label: "GitHub Issue #980 · 2023 · record 980", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2023-20261224t135842z.json"}
---

# Issue #980 · Could a grain handle a callback while waiting for a reply?

## Observation

A user asked how one grain could take a call from a second grain while still waiting for that second grain to answer an earlier call. Closed on 2023-12-24. Related PR #983 merged.

- Status: closed
- State reason: completed
- Created at: 2023-12-11T02:21:24Z
- Updated at: 2023-12-24T07:44:50Z
- Closed at: 2023-12-24T07:44:50Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#983](https://github.com/asynkron/protoactor-go/pull/983): timeline cross reference

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/980)
- [Structured observation](github-issue-980.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/980
- Snapshot observed at: 2026-12-24T13:58:42Z
