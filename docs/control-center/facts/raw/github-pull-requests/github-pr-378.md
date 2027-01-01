---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-378"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #378 merged · Consul registration after shutdown"
summary: "The PR aimed to stop cluster members from registering with Consul again after shutdown. It merged into dev on July 29, 2020. GitHub linked the PR to issue #377."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/378"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/378"
evidence_links:
  - {label: "PR #378 · Prevent Consul member re-registration after shutdown", url: "https://github.com/asynkron/protoactor-go/pull/378"}
  - {label: "GitHub PR #378 · 2020 · record 378", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2020-20261224t135842z.json"}
---

# PR #378 merged · Consul registration after shutdown

## Observation

The PR aimed to stop cluster members from registering with Consul again after shutdown. It merged into dev on July 29, 2020. GitHub linked the PR to issue #377.

- Status: merged
- Created at: 2020-02-24T12:21:10Z
- Updated at: 2020-07-29T14:24:32Z
- Closed at: 2020-07-29T12:07:18Z
- Merged at: 2020-07-29T12:07:18Z
- Base branch: dev
- Changed files: 2
- Observed at: 2026-12-24T13:58:42Z
- Related issue [#377](https://github.com/asynkron/protoactor-go/issues/377)

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/378)
- [Structured observation](github-pr-378.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/378
- Snapshot observed at: 2026-12-24T13:58:42Z
