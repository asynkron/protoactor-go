---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1114"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1114 · Error when sending large message to remote actors"
summary: "The report described failed deliveries to remote actors when messages exceeded the gRPC receive limit of 4 MiB. Closed on 2026-01-16."
dedupe_key: "asynkron/protoactor-go/github-issues/1114"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1114"
evidence_links:
  - {label: "Issue #1114 · Error when sending large message to remote actors", url: "https://github.com/asynkron/protoactor-go/issues/1114"}
  - {label: "GitHub Issue #1114 · 2024 · record 1114", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2024-20261224t135842z.json"}
---

# Issue #1114 · Error when sending large message to remote actors

## Observation

The report described failed deliveries to remote actors when messages exceeded the gRPC receive limit of 4 MiB. Closed on 2026-01-16.

- Status: closed
- State reason: completed
- Created at: 2024-05-20T03:22:46Z
- Updated at: 2026-01-16T18:42:37Z
- Closed at: 2026-01-16T18:42:37Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1114)
- [Structured observation](github-issue-1114.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2024-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1114
- Snapshot observed at: 2026-12-24T13:58:42Z
