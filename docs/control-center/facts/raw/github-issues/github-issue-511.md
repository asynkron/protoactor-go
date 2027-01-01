---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-511"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #511 · Moving actor identities as the cluster scaled generated heavy traffic"
summary: "A design review flagged how much data nodes exchanged when transferring responsibility for actor identities. Nodes also forwarded the same messages about starting and stopping actors repeatedly. Closed on 2022-05-08."
dedupe_key: "asynkron/protoactor-go/github-issues/511"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/511"
evidence_links:
  - {label: "Issue #511 · Cluster scaling and identity handover", url: "https://github.com/asynkron/protoactor-go/issues/511"}
  - {label: "GitHub Issue #511 · 2021 · record 511", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2021-20261224t135842z.json"}
---

# Issue #511 · Moving actor identities as the cluster scaled generated heavy traffic

## Observation

A design review flagged how much data nodes exchanged when transferring responsibility for actor identities. Nodes also forwarded the same messages about starting and stopping actors repeatedly. Closed on 2022-05-08.

- Status: closed
- State reason: completed
- Created at: 2021-09-26T08:06:56Z
- Updated at: 2023-04-12T10:25:49Z
- Closed at: 2022-05-08T14:14:05Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/511)
- [Structured observation](github-issue-511.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/511
- Snapshot observed at: 2026-12-24T13:58:42Z
