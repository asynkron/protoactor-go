---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-371"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #371 merged · Deadlocks when event subscriptions change"
summary: "The PR aimed to prevent the event stream from deadlocking when someone subscribes or unsubscribes. It merged into dev on February 21, 2020."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/371"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/371"
evidence_links:
  - {label: "PR #371 · Prevent deadlocks when subscribing to or unsubscribing from the event stream", url: "https://github.com/asynkron/protoactor-go/pull/371"}
  - {label: "GitHub PR #371 · 2020 · record 371", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2020-20261224t135842z.json"}
---

# PR #371 merged · Deadlocks when event subscriptions change

## Observation

The PR aimed to prevent the event stream from deadlocking when someone subscribes or unsubscribes. It merged into dev on February 21, 2020.

- Status: merged
- Created at: 2020-01-21T15:50:01Z
- Updated at: 2020-02-26T15:25:09Z
- Closed at: 2020-02-21T11:08:12Z
- Merged at: 2020-02-21T11:08:12Z
- Base branch: dev
- Changed files: 3
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/371)
- [Structured observation](github-pr-371.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/371
- Snapshot observed at: 2026-12-24T13:58:42Z
