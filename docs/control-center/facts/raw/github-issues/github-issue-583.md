---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-583"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #583 · realtimemap-go showed gossip warnings and panicked at startup"
summary: "A user reported warnings about unknown gossip messages as realtimemap-go started. Informer.SendState panicked when it tried to access an index outside the valid range. Closed on 2022-04-15."
dedupe_key: "asynkron/protoactor-go/github-issues/583"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/583"
evidence_links:
  - {label: "Issue #583 · gossip warnings and errors", url: "https://github.com/asynkron/protoactor-go/issues/583"}
  - {label: "GitHub Issue #583 · 2022 · record 583", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #583 · realtimemap-go showed gossip warnings and panicked at startup

## Observation

A user reported warnings about unknown gossip messages as realtimemap-go started. Informer.SendState panicked when it tried to access an index outside the valid range. Closed on 2022-04-15.

- Status: closed
- State reason: completed
- Created at: 2022-03-19T13:27:04Z
- Updated at: 2022-04-15T18:08:46Z
- Closed at: 2022-04-15T18:08:46Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/583)
- [Structured observation](github-issue-583.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/583
- Snapshot observed at: 2026-12-24T13:58:42Z
