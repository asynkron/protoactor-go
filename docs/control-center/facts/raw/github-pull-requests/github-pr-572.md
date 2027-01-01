---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-572"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #572 merged · Unexpected cancellation of receive timeouts"
summary: "The PR aimed to prevent the timer for receive timeouts from being canceled unintentionally. It merged into dev on March 28, 2022."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/572"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/572"
evidence_links:
  - {label: "PR #572 · Prevent unintended cancellation of the receive timeout timer", url: "https://github.com/asynkron/protoactor-go/pull/572"}
  - {label: "GitHub PR #572 · 2022 · record 572", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2022-20261224t135842z.json"}
---

# PR #572 merged · Unexpected cancellation of receive timeouts

## Observation

The PR aimed to prevent the timer for receive timeouts from being canceled unintentionally. It merged into dev on March 28, 2022.

- Status: merged
- Created at: 2022-02-21T13:48:08Z
- Updated at: 2022-03-28T19:18:37Z
- Closed at: 2022-03-28T19:18:37Z
- Merged at: 2022-03-28T19:18:37Z
- Base branch: dev
- Changed files: 1
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/572)
- [Structured observation](github-pr-572.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/572
- Snapshot observed at: 2026-12-24T13:58:42Z
