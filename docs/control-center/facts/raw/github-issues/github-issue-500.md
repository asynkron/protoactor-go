---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-500"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #500 · The grain generator created empty files for some imports"
summary: "A user reported that the generator wrote empty output files when an imported protobuf file defined no RPC services. Closed on 2021-08-15. Related PR #504 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/500"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/500"
evidence_links:
  - {label: "Issue #500 · Proto Grain generator generates code for imported files", url: "https://github.com/asynkron/protoactor-go/issues/500"}
  - {label: "GitHub Issue #500 · 2021 · record 500", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2021-20261224t135842z.json"}
---

# Issue #500 · The grain generator created empty files for some imports

## Observation

A user reported that the generator wrote empty output files when an imported protobuf file defined no RPC services. Closed on 2021-08-15. Related PR #504 merged.

- Status: closed
- State reason: completed
- Created at: 2021-07-30T14:58:18Z
- Updated at: 2021-08-15T14:42:02Z
- Closed at: 2021-08-15T14:42:02Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#504](https://github.com/asynkron/protoactor-go/pull/504): timeline cross reference, referenced merge commit, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/500)
- [Structured observation](github-issue-500.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/500
- Snapshot observed at: 2026-12-24T13:58:42Z
