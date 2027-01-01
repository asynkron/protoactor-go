---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-772"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #772 · Could RequestFuture report errors before a timeout?"
summary: "The proposal would let a reply carry both a value and an error. Callers could then learn about a failure without waiting for the request to time out. Closed on 2026-01-16."
dedupe_key: "asynkron/protoactor-go/github-issues/772"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/772"
evidence_links:
  - {label: "Issue #772 · Error handling in RequestFuture responses", url: "https://github.com/asynkron/protoactor-go/issues/772"}
  - {label: "GitHub Issue #772 · 2023 · record 772", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2023-20261224t135842z.json"}
---

# Issue #772 · Could RequestFuture report errors before a timeout?

## Observation

The proposal would let a reply carry both a value and an error. Callers could then learn about a failure without waiting for the request to time out. Closed on 2026-01-16.

- Status: closed
- State reason: completed
- Created at: 2023-01-03T07:51:56Z
- Updated at: 2026-01-16T18:43:01Z
- Closed at: 2026-01-16T18:43:01Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/772)
- [Structured observation](github-issue-772.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/772
- Snapshot observed at: 2026-12-24T13:58:42Z
