---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1007"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1007 · A proposal would keep topic actors from starting without storage"
summary: "A contributor wanted nodes to register topic actors explicitly. The goal was to stop nodes with no storage configured from silently starting actors that couldn’t save their data. Closed on 2026-01-16."
dedupe_key: "asynkron/protoactor-go/github-issues/1007"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1007"
evidence_links:
  - {label: "Issue #1007 · ensureTopicKindRegistered is not a good idea", url: "https://github.com/asynkron/protoactor-go/issues/1007"}
  - {label: "GitHub Issue #1007 · 2023 · record 1007", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2023-20261224t135842z.json"}
---

# Issue #1007 · A proposal would keep topic actors from starting without storage

## Observation

A contributor wanted nodes to register topic actors explicitly. The goal was to stop nodes with no storage configured from silently starting actors that couldn’t save their data. Closed on 2026-01-16.

- Status: closed
- State reason: completed
- Created at: 2023-12-28T07:07:32Z
- Updated at: 2026-01-16T18:42:48Z
- Closed at: 2026-01-16T18:42:48Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1007)
- [Structured observation](github-issue-1007.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1007
- Snapshot observed at: 2026-12-24T13:58:42Z
