---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-1045"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #1045 merged · Starting two clusters in memory"
summary: "The PR aimed to prevent one cluster from overwriting data when two clusters start in memory. It merged into dev on March 31, 2024."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/1045"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/1045"
evidence_links:
  - {label: "PR #1045 · Prevent overwrites when starting two clusters in memory", url: "https://github.com/asynkron/protoactor-go/pull/1045"}
  - {label: "GitHub PR #1045 · 2024 · record 1045", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2024-20261224t135842z.json"}
---

# PR #1045 merged · Starting two clusters in memory

## Observation

The PR aimed to prevent one cluster from overwriting data when two clusters start in memory. It merged into dev on March 31, 2024.

- Status: merged
- Created at: 2024-03-30T05:24:33Z
- Updated at: 2024-03-31T07:52:02Z
- Closed at: 2024-03-31T07:52:02Z
- Merged at: 2024-03-31T07:52:02Z
- Base branch: dev
- Changed files: 1
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/1045)
- [Structured observation](github-pr-1045.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2024-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/1045
- Snapshot observed at: 2026-12-24T13:58:42Z
