---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-755"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #755 · A negative index caused a panic on 32-bit Go"
summary: "A user reported that converting a hash to an integer could produce a negative bucket index on 32-bit systems. SliceMap.GetBucket then panicked. Closed on 2026-12-23. Related PR #1357 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/755"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/755"
evidence_links:
  - {label: "Issue #755 · Negative SliceMap bucket index on 32-bit Go", url: "https://github.com/asynkron/protoactor-go/issues/755"}
  - {label: "GitHub Issue #755 · 2022 · record 755", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #755 · A negative index caused a panic on 32-bit Go

## Observation

A user reported that converting a hash to an integer could produce a negative bucket index on 32-bit systems. SliceMap.GetBucket then panicked. Closed on 2026-12-23. Related PR #1357 merged.

- Status: closed
- State reason: completed
- Created at: 2022-11-11T15:20:42Z
- Updated at: 2026-12-23T09:47:10Z
- Closed at: 2026-12-23T09:47:10Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#1357](https://github.com/asynkron/protoactor-go/pull/1357): timeline cross reference, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/755)
- [Structured observation](github-issue-755.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/755
- Snapshot observed at: 2026-12-24T13:58:42Z
