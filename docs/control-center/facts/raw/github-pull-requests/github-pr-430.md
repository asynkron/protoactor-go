---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-430"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #430 merged · Remote server tests and map ordering"
summary: "The PR aimed to remove the assumption that a Go map returns entries in a fixed order. It merged into dev on November 28, 2020."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/430"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/430"
evidence_links:
  - {label: "PR #430 · Remove map iteration order assumptions from remote server tests", url: "https://github.com/asynkron/protoactor-go/pull/430"}
  - {label: "GitHub PR #430 · 2020 · record 430", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2020-20261224t135842z.json"}
---

# PR #430 merged · Remote server tests and map ordering

## Observation

The PR aimed to remove the assumption that a Go map returns entries in a fixed order. It merged into dev on November 28, 2020.

- Status: merged
- Created at: 2020-11-26T12:10:33Z
- Updated at: 2020-11-30T05:11:12Z
- Closed at: 2020-11-28T11:46:32Z
- Merged at: 2020-11-28T11:46:32Z
- Base branch: dev
- Changed files: 1
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/430)
- [Structured observation](github-pr-430.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/430
- Snapshot observed at: 2026-12-24T13:58:42Z
