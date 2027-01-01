---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-380"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #380 closed without merging · A priority mailbox with no size limit"
summary: "The PR aimed to add the UnboundedPriority mailbox. It targeted dev and closed without merging on August 15, 2020. GitHub linked the PR to issue #379."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/380"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/380"
evidence_links:
  - {label: "PR #380 · Add UnboundedPriority mailbox type", url: "https://github.com/asynkron/protoactor-go/pull/380"}
  - {label: "GitHub PR #380 · 2020 · record 380", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2020-20261224t135842z.json"}
---

# PR #380 closed without merging · A priority mailbox with no size limit

## Observation

The PR aimed to add the UnboundedPriority mailbox. It targeted dev and closed without merging on August 15, 2020. GitHub linked the PR to issue #379.

- Status: closed_unmerged
- Created at: 2020-02-27T16:26:57Z
- Updated at: 2020-08-15T18:40:35Z
- Closed at: 2020-08-15T18:40:34Z
- Base branch: dev
- Changed files: 4
- Observed at: 2026-12-24T13:58:42Z
- Related issue [#379](https://github.com/asynkron/protoactor-go/issues/379)

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/380)
- [Structured observation](github-pr-380.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/380
- Snapshot observed at: 2026-12-24T13:58:42Z
