---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-400"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #400 · Messages are lost when doing load testing on simple actor"
summary: "The report described a load test in which a round-robin pool of five workers counted fewer than one million items after one million sends. Closed on 2020-10-07."
dedupe_key: "asynkron/protoactor-go/github-issues/400"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/400"
evidence_links:
  - {label: "Issue #400 · Messages are lost when doing load testing on simple actor", url: "https://github.com/asynkron/protoactor-go/issues/400"}
  - {label: "GitHub Issue #400 · 2020 · record 400", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2020-20261224t135842z.json"}
---

# Issue #400 · Messages are lost when doing load testing on simple actor

## Observation

The report described a load test in which a round-robin pool of five workers counted fewer than one million items after one million sends. Closed on 2020-10-07.

- Status: closed
- State reason: completed
- Created at: 2020-10-06T17:17:30Z
- Updated at: 2020-10-07T08:14:46Z
- Closed at: 2020-10-07T08:14:46Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/400)
- [Structured observation](github-issue-400.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/400
- Snapshot observed at: 2026-12-24T13:58:42Z
