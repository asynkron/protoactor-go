---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1039"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1039 · How could different goroutines safely update an actor’s map?"
summary: "A user saw different goroutines handle successive calls to Receive and asked what kept their writes to the same map safe. Closed on 2024-04-04."
dedupe_key: "asynkron/protoactor-go/github-issues/1039"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1039"
evidence_links:
  - {label: "Issue #1039 · Goroutine safety in actor Receive calls", url: "https://github.com/asynkron/protoactor-go/issues/1039"}
  - {label: "GitHub Issue #1039 · 2024 · record 1039", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2024-20261224t135842z.json"}
---

# Issue #1039 · How could different goroutines safely update an actor’s map?

## Observation

A user saw different goroutines handle successive calls to Receive and asked what kept their writes to the same map safe. Closed on 2024-04-04.

- Status: closed
- State reason: completed
- Created at: 2024-03-14T09:38:37Z
- Updated at: 2024-04-07T02:29:30Z
- Closed at: 2024-04-04T06:30:50Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1039)
- [Structured observation](github-issue-1039.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2024-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1039
- Snapshot observed at: 2026-12-24T13:58:42Z
