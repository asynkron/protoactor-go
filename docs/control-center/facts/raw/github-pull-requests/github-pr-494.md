---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-494"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #494 closed without merging · Proposed etcd and gRPC upgrades"
summary: "The PR aimed to upgrade etcd to v3.5 and gRPC to v1.38.0. It targeted dev and closed without merging on June 23, 2021. GitHub linked the PR to issue #475."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/494"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/494"
evidence_links:
  - {label: "PR #494 · Bump etcd to v3.5, grpc to v1.38.0", url: "https://github.com/asynkron/protoactor-go/pull/494"}
  - {label: "GitHub PR #494 · 2021 · record 494", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2021-20261224t135842z.json"}
---

# PR #494 closed without merging · Proposed etcd and gRPC upgrades

## Observation

The PR aimed to upgrade etcd to v3.5 and gRPC to v1.38.0. It targeted dev and closed without merging on June 23, 2021. GitHub linked the PR to issue #475.

- Status: closed_unmerged
- Created at: 2021-06-22T12:42:21Z
- Updated at: 2022-02-08T09:20:14Z
- Closed at: 2021-06-23T10:55:31Z
- Base branch: dev
- Observed at: 2026-12-24T13:58:42Z
- Related issue [#475](https://github.com/asynkron/protoactor-go/issues/475)

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/494)
- [Structured observation](github-pr-494.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/494
- Snapshot observed at: 2026-12-24T13:58:42Z
