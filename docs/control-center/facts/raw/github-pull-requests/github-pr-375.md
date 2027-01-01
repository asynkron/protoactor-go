---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-375"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #375 merged · Consul member status lookup"
summary: "The PR aimed to read member status from Consul service metadata instead of node metadata. It merged into dev on February 21, 2020. GitHub linked the PR to issue #374."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/375"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/375"
evidence_links:
  - {label: "PR #375 · Read Consul member status from the correct metadata field", url: "https://github.com/asynkron/protoactor-go/pull/375"}
  - {label: "GitHub PR #375 · 2020 · record 375", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2020-20261224t135842z.json"}
---

# PR #375 merged · Consul member status lookup

## Observation

The PR aimed to read member status from Consul service metadata instead of node metadata. It merged into dev on February 21, 2020. GitHub linked the PR to issue #374.

- Status: merged
- Created at: 2020-02-20T16:30:00Z
- Updated at: 2020-02-21T10:20:15Z
- Closed at: 2020-02-21T10:18:13Z
- Merged at: 2020-02-21T10:18:13Z
- Base branch: dev
- Changed files: 1
- Observed at: 2026-12-24T13:58:42Z
- Related issue [#374](https://github.com/asynkron/protoactor-go/issues/374)

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/375)
- [Structured observation](github-pr-375.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/375
- Snapshot observed at: 2026-12-24T13:58:42Z
