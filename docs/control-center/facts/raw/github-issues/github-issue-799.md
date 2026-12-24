---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-799"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #799 · When adding nodes, actors with the same id may be activated in multiple places"
summary: "The report described actors with the same identity sometimes becoming active on two nodes after a new node joined the cluster. Closed on 2024-04-06."
dedupe_key: "asynkron/protoactor-go/github-issues/799"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/799"
evidence_links:
  - {label: "Issue #799 · When adding nodes, actors with the same id may be activated in multiple places", url: "https://github.com/asynkron/protoactor-go/issues/799"}
  - {label: "GitHub Issue #799 · 2023 · record 799", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2023-20261224t135842z.json"}
---

# Issue #799 · When adding nodes, actors with the same id may be activated in multiple places

## Observation

The report described actors with the same identity sometimes becoming active on two nodes after a new node joined the cluster. Closed on 2024-04-06.

- Status: closed
- State reason: completed
- Created at: 2023-02-02T11:33:10Z
- Updated at: 2024-04-06T04:43:35Z
- Closed at: 2024-04-06T04:43:35Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/799)
- [Structured observation](github-issue-799.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/799
- Snapshot observed at: 2026-12-24T13:58:42Z
