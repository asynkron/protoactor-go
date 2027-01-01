---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-399"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #399 · Why did RootContext lack AwaitFuture?"
summary: "A user asked whether the omission was intentional. Without that method, RootContext did not satisfy the actor.Context interface. Closed on 2020-10-06."
dedupe_key: "asynkron/protoactor-go/github-issues/399"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/399"
evidence_links:
  - {label: "Issue #399 · RootContext and actor.Context compatibility", url: "https://github.com/asynkron/protoactor-go/issues/399"}
  - {label: "GitHub Issue #399 · 2020 · record 399", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2020-20261224t135842z.json"}
---

# Issue #399 · Why did RootContext lack AwaitFuture?

## Observation

A user asked whether the omission was intentional. Without that method, RootContext did not satisfy the actor.Context interface. Closed on 2020-10-06.

- Status: closed
- State reason: completed
- Created at: 2020-10-06T10:01:06Z
- Updated at: 2020-10-06T12:51:16Z
- Closed at: 2020-10-06T12:51:16Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/399)
- [Structured observation](github-issue-399.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/399
- Snapshot observed at: 2026-12-24T13:58:42Z
