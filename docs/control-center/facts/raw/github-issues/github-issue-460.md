---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-460"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #460 · Switching reflection libraries exposed incompatible types"
summary: "A contributor trying to replace Go’s reflect package with go-reflect reported type mismatches in Couchbase storage and in the code that encodes remote messages. Closed on 2026-01-16."
dedupe_key: "asynkron/protoactor-go/github-issues/460"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/460"
evidence_links:
  - {label: "Issue #460 · Migrating the reflection API", url: "https://github.com/asynkron/protoactor-go/issues/460"}
  - {label: "GitHub Issue #460 · 2021 · record 460", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2021-20261224t135842z.json"}
---

# Issue #460 · Switching reflection libraries exposed incompatible types

## Observation

A contributor trying to replace Go’s reflect package with go-reflect reported type mismatches in Couchbase storage and in the code that encodes remote messages. Closed on 2026-01-16.

- Status: closed
- State reason: completed
- Created at: 2021-03-15T01:38:25Z
- Updated at: 2026-01-16T18:43:27Z
- Closed at: 2026-01-16T18:43:27Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/460)
- [Structured observation](github-issue-460.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/460
- Snapshot observed at: 2026-12-24T13:58:42Z
