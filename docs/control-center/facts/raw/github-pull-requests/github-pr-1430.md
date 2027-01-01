---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-1430"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #1430 was open · Retry delays on 32-bit Go"
summary: "The PR aimed to correct the time units for supervisor retry jitter and prevent backoff overflow on 32-bit Go. It targeted dev and was still open on December 24, 2026."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/1430"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/1430"
evidence_links:
  - {label: "PR #1430 · Fix supervisor retry jitter units and prevent backoff overflow on 32-bit Go", url: "https://github.com/asynkron/protoactor-go/pull/1430"}
  - {label: "GitHub PR #1430 · 2026 · record 1430", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2026-20261224t135842z.json"}
---

# PR #1430 was open · Retry delays on 32-bit Go

## Observation

The PR aimed to correct the time units for supervisor retry jitter and prevent backoff overflow on 32-bit Go. It targeted dev and was still open on December 24, 2026.

- Status: open
- Created at: 2026-12-24T07:42:59Z
- Updated at: 2026-12-24T13:20:32Z
- Base branch: dev
- Changed files: 6
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/1430)
- [Structured observation](github-pr-1430.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/1430
- Snapshot observed at: 2026-12-24T13:58:42Z
