---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-745"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #745 · Memory leaked when actors stopped with metrics enabled"
summary: "A user reported a memory leak when actors stopped while the system was collecting actor metrics. Closed on 2026-01-16."
dedupe_key: "asynkron/protoactor-go/github-issues/745"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/745"
evidence_links:
  - {label: "Issue #745 · Memory leak when actor metrics are enabled", url: "https://github.com/asynkron/protoactor-go/issues/745"}
  - {label: "GitHub Issue #745 · 2022 · record 745", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #745 · Memory leaked when actors stopped with metrics enabled

## Observation

A user reported a memory leak when actors stopped while the system was collecting actor metrics. Closed on 2026-01-16.

- Status: closed
- State reason: completed
- Created at: 2022-10-18T10:15:18Z
- Updated at: 2026-01-16T18:43:03Z
- Closed at: 2026-01-16T18:43:03Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/745)
- [Structured observation](github-issue-745.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/745
- Snapshot observed at: 2026-12-24T13:58:42Z
