---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-401"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #401 · scheduler 100% CPU usage"
summary: "The report described intermittent, sustained 100% CPU usage when about 2,000 actors used SendRepeatedly at one-minute intervals. Closed on 2020-11-11."
dedupe_key: "asynkron/protoactor-go/github-issues/401"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/401"
evidence_links:
  - {label: "Issue #401 · scheduler 100% CPU usage", url: "https://github.com/asynkron/protoactor-go/issues/401"}
  - {label: "GitHub Issue #401 · 2020 · record 401", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2020-20261224t135842z.json"}
---

# Issue #401 · scheduler 100% CPU usage

## Observation

The report described intermittent, sustained 100% CPU usage when about 2,000 actors used SendRepeatedly at one-minute intervals. Closed on 2020-11-11.

- Status: closed
- State reason: completed
- Created at: 2020-10-06T17:35:17Z
- Updated at: 2020-11-11T22:24:32Z
- Closed at: 2020-11-11T22:24:32Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/401)
- [Structured observation](github-issue-401.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/401
- Snapshot observed at: 2026-12-24T13:58:42Z
