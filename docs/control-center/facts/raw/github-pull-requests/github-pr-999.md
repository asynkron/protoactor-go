---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-999"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #999 merged · Receive timeouts under one millisecond"
summary: "The PR to treat receive timeouts shorter than a millisecond as zero merged into dev on December 21, 2023."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/999"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/999"
evidence_links:
  - {label: "PR #999 · Treat receive timeouts shorter than a millisecond as zero", url: "https://github.com/asynkron/protoactor-go/pull/999"}
  - {label: "GitHub PR #999 · 2023 · record 999", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2023-20261224t135842z.json"}
---

# PR #999 merged · Receive timeouts under one millisecond

## Observation

The PR to treat receive timeouts shorter than a millisecond as zero merged into dev on December 21, 2023.

- Status: merged
- Created at: 2023-12-21T01:23:10Z
- Updated at: 2023-12-21T07:02:13Z
- Closed at: 2023-12-21T07:02:13Z
- Merged at: 2023-12-21T07:02:13Z
- Base branch: dev
- Changed files: 1
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/999)
- [Structured observation](github-pr-999.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/999
- Snapshot observed at: 2026-12-24T13:58:42Z
