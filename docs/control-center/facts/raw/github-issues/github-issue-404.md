---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-404"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #404 · How can a cluster keep actor state during a rolling upgrade?"
summary: "A user reported losing the state of virtual actors, known as grains, even when nodes shut down cleanly. They asked how to upgrade the cluster without losing that state. Closed on 2026-01-16."
dedupe_key: "asynkron/protoactor-go/github-issues/404"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/404"
evidence_links:
  - {label: "Issue #404 · How to rolling update protoactor cluster without losing states?", url: "https://github.com/asynkron/protoactor-go/issues/404"}
  - {label: "GitHub Issue #404 · 2020 · record 404", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2020-20261224t135842z.json"}
---

# Issue #404 · How can a cluster keep actor state during a rolling upgrade?

## Observation

A user reported losing the state of virtual actors, known as grains, even when nodes shut down cleanly. They asked how to upgrade the cluster without losing that state. Closed on 2026-01-16.

- Status: closed
- State reason: completed
- Created at: 2020-10-14T05:22:11Z
- Updated at: 2026-01-16T18:43:30Z
- Closed at: 2026-01-16T18:43:30Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/404)
- [Structured observation](github-issue-404.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/404
- Snapshot observed at: 2026-12-24T13:58:42Z
