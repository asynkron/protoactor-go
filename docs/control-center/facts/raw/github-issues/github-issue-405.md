---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-405"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #405 · Generated logging code could stop every actor in the process"
summary: "A user questioned why the generated code for virtual actors called log.Fatalf. That call could exit the entire process. Closed on 2021-01-08."
dedupe_key: "asynkron/protoactor-go/github-issues/405"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/405"
evidence_links:
  - {label: "Issue #405 · Process exits from generated grain logging", url: "https://github.com/asynkron/protoactor-go/issues/405"}
  - {label: "GitHub Issue #405 · 2020 · record 405", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2020-20261224t135842z.json"}
---

# Issue #405 · Generated logging code could stop every actor in the process

## Observation

A user questioned why the generated code for virtual actors called log.Fatalf. That call could exit the entire process. Closed on 2021-01-08.

- Status: closed
- State reason: completed
- Created at: 2020-10-15T05:44:19Z
- Updated at: 2021-01-08T09:54:37Z
- Closed at: 2021-01-08T09:54:37Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/405)
- [Structured observation](github-issue-405.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/405
- Snapshot observed at: 2026-12-24T13:58:42Z
