---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-453"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #453 · Stack overflow in remote endpoint connection handling"
summary: "The report described a one-time stack overflow during a cluster test, with the remote endpoint manager's ensureConnected method in the trace. Closed on 2021-08-15. GitHub linked the closing commit to merged PR #506."
dedupe_key: "asynkron/protoactor-go/github-issues/453"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/453"
evidence_links:
  - {label: "Issue #453 · Stack overflow in remote endpoint connection handling", url: "https://github.com/asynkron/protoactor-go/issues/453"}
  - {label: "GitHub Issue #453 · 2021 · record 453", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2021-20261224t135842z.json"}
---

# Issue #453 · Stack overflow in remote endpoint connection handling

## Observation

The report described a one-time stack overflow during a cluster test, with the remote endpoint manager's ensureConnected method in the trace. Closed on 2021-08-15. GitHub linked the closing commit to merged PR #506.

- Status: closed
- State reason: completed
- Created at: 2021-01-22T05:31:04Z
- Updated at: 2021-08-15T19:17:52Z
- Closed at: 2021-08-15T19:17:52Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#506](https://github.com/asynkron/protoactor-go/pull/506): timeline cross reference, closing commit

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/453)
- [Structured observation](github-issue-453.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/453
- Snapshot observed at: 2026-12-24T13:58:42Z
