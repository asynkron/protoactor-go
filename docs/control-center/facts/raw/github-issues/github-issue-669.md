---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-669"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #669 · An undefined name in the persistence code broke the dev build"
summary: "A user reported that the protocb persistence provider referred to cbState, which the compiler could not find. Closed on 2023-01-21."
dedupe_key: "asynkron/protoactor-go/github-issues/669"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/669"
evidence_links:
  - {label: "Issue #669 · branch dev cannot build", url: "https://github.com/asynkron/protoactor-go/issues/669"}
  - {label: "GitHub Issue #669 · 2022 · record 669", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #669 · An undefined name in the persistence code broke the dev build

## Observation

A user reported that the protocb persistence provider referred to cbState, which the compiler could not find. Closed on 2023-01-21.

- Status: closed
- State reason: completed
- Created at: 2022-05-15T04:44:56Z
- Updated at: 2023-01-21T14:12:22Z
- Closed at: 2023-01-21T14:12:22Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/669)
- [Structured observation](github-issue-669.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/669
- Snapshot observed at: 2026-12-24T13:58:42Z
