---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-648"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #648 · Imported message types led to invalid grain code"
summary: "A user reported that the grain generator produced invalid code when a service used message types from other protobuf files or packages. Closed on 2022-05-08. Related PR #655 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/648"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/648"
evidence_links:
  - {label: "Issue #648 · Grain protogen generating invalid code", url: "https://github.com/asynkron/protoactor-go/issues/648"}
  - {label: "GitHub Issue #648 · 2022 · record 648", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #648 · Imported message types led to invalid grain code

## Observation

A user reported that the grain generator produced invalid code when a service used message types from other protobuf files or packages. Closed on 2022-05-08. Related PR #655 merged.

- Status: closed
- State reason: completed
- Created at: 2022-04-20T13:03:31Z
- Updated at: 2022-05-08T14:12:43Z
- Closed at: 2022-05-08T14:12:42Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#655](https://github.com/asynkron/protoactor-go/pull/655): timeline cross reference

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/648)
- [Structured observation](github-issue-648.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/648
- Snapshot observed at: 2026-12-24T13:58:42Z
