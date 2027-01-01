---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1131"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1131 · Actor lookup may have raced with cluster updates at startup"
summary: "A user reported a possible race just after a Consul cluster started. The cluster could be updating its view of the network while cluster.Get looked up an actor’s PID. Closed on 2026-01-16. Related PR #1140 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/1131"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1131"
evidence_links:
  - {label: "Issue #1131 · Race during cluster PID lookup", url: "https://github.com/asynkron/protoactor-go/issues/1131"}
  - {label: "GitHub Issue #1131 · 2024 · record 1131", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2024-20261224t135842z.json"}
---

# Issue #1131 · Actor lookup may have raced with cluster updates at startup

## Observation

A user reported a possible race just after a Consul cluster started. The cluster could be updating its view of the network while cluster.Get looked up an actor’s PID. Closed on 2026-01-16. Related PR #1140 merged.

- Status: closed
- State reason: completed
- Created at: 2024-11-11T23:17:33Z
- Updated at: 2026-01-16T18:42:28Z
- Closed at: 2026-01-16T18:42:28Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#1140](https://github.com/asynkron/protoactor-go/pull/1140): pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1131)
- [Structured observation](github-issue-1131.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2024-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1131
- Snapshot observed at: 2026-12-24T13:58:42Z
