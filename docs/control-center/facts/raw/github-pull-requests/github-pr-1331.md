---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-1331"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #1331 closed without merging · Routers with no recipients"
summary: "The PR aimed to restore the check for an empty list of recipients in round-robin and random routers. It targeted dev and closed without merging on December 23, 2026."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/1331"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/1331"
evidence_links:
  - {label: "PR #1331 · Restore the empty routee guard in the round robin and random routers", url: "https://github.com/asynkron/protoactor-go/pull/1331"}
  - {label: "GitHub PR #1331 · 2026 · record 1331", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2026-20261224t135842z.json"}
---

# PR #1331 closed without merging · Routers with no recipients

## Observation

The PR aimed to restore the check for an empty list of recipients in round-robin and random routers. It targeted dev and closed without merging on December 23, 2026.

- Status: closed_unmerged
- Created at: 2026-11-07T19:55:22Z
- Updated at: 2026-12-23T22:28:52Z
- Closed at: 2026-12-23T20:45:17Z
- Base branch: dev
- Changed files: 3
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/1331)
- [Structured observation](github-pr-1331.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/1331
- Snapshot observed at: 2026-12-24T13:58:42Z
