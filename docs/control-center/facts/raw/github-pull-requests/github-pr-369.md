---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-369"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #369 closed without merging · Repeated remote endpoint crashes"
summary: "The PR aimed to prevent the remote endpoint actor from repeatedly crashing. It targeted dev and closed without merging on March 30, 2022."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/369"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/369"
evidence_links:
  - {label: "PR #369 · Prevent the remote endpoint actor from repeatedly crashing", url: "https://github.com/asynkron/protoactor-go/pull/369"}
  - {label: "GitHub PR #369 · 2020 · record 369", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2020-20261224t135842z.json"}
---

# PR #369 closed without merging · Repeated remote endpoint crashes

## Observation

The PR aimed to prevent the remote endpoint actor from repeatedly crashing. It targeted dev and closed without merging on March 30, 2022.

- Status: closed_unmerged
- Created at: 2020-01-18T22:19:47Z
- Updated at: 2022-03-30T20:02:54Z
- Closed at: 2022-03-30T20:02:54Z
- Base branch: dev
- Changed files: 2
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/369)
- [Structured observation](github-pr-369.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/369
- Snapshot observed at: 2026-12-24T13:58:42Z
