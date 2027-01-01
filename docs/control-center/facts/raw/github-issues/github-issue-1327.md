---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1327"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1327 · Wrapping an internal message caused a panic during remote delivery"
summary: "A user reported that RootContext sender middleware wrapped internal remoteDeliver messages in envelopes. EndpointWriter expected a different type and panicked. Closed on 2026-12-23. Related PR #1356 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/1327"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1327"
evidence_links:
  - {label: "Issue #1327 · Sender middleware wraps remote deliveries and causes an EndpointWriter panic", url: "https://github.com/asynkron/protoactor-go/issues/1327"}
  - {label: "GitHub Issue #1327 · 2026 · record 1327", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2026-20261224t135842z.json"}
---

# Issue #1327 · Wrapping an internal message caused a panic during remote delivery

## Observation

A user reported that RootContext sender middleware wrapped internal remoteDeliver messages in envelopes. EndpointWriter expected a different type and panicked. Closed on 2026-12-23. Related PR #1356 merged.

- Status: closed
- State reason: completed
- Created at: 2026-05-12T03:41:53Z
- Updated at: 2026-12-23T00:37:52Z
- Closed at: 2026-12-23T00:37:52Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#1356](https://github.com/asynkron/protoactor-go/pull/1356): timeline cross reference, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1327)
- [Structured observation](github-issue-1327.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2026-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1327
- Snapshot observed at: 2026-12-24T13:58:42Z
