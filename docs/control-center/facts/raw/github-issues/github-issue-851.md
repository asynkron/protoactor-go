---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-851"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #851 · An OpenTelemetry upgrade left the actor package missing dependencies"
summary: "A user reported that importing the actor package failed because some metrics packages were missing after the upgrade to OpenTelemetry v1.16.0. Closed as not planned on 2023-07-04. Related PR #852 closed without merging."
dedupe_key: "asynkron/protoactor-go/github-issues/851"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/851"
evidence_links:
  - {label: "Issue #851 · Compatibility issues with opentelemetry-go v1.16.0", url: "https://github.com/asynkron/protoactor-go/issues/851"}
  - {label: "GitHub Issue #851 · 2023 · record 851", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2023-20261224t135842z.json"}
---

# Issue #851 · An OpenTelemetry upgrade left the actor package missing dependencies

## Observation

A user reported that importing the actor package failed because some metrics packages were missing after the upgrade to OpenTelemetry v1.16.0. Closed as not planned on 2023-07-04. Related PR #852 closed without merging.

- Status: closed
- State reason: not_planned
- Created at: 2023-05-29T04:48:54Z
- Updated at: 2023-07-04T15:30:31Z
- Closed at: 2023-07-04T15:30:31Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#852](https://github.com/asynkron/protoactor-go/pull/852): timeline cross reference

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/851)
- [Structured observation](github-issue-851.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/851
- Snapshot observed at: 2026-12-24T13:58:42Z
