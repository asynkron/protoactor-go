---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-480"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #480 · Remote EndpointWriter stopped not close *grpc.ClientConn"
summary: "The report said stopping the remote endpoint writer closed its stream but left the underlying gRPC client connection open. Closed on 2021-05-02. Related PR #481 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/480"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/480"
evidence_links:
  - {label: "Issue #480 · Remote EndpointWriter stopped not close *grpc.ClientConn", url: "https://github.com/asynkron/protoactor-go/issues/480"}
  - {label: "GitHub Issue #480 · 2021 · record 480", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2021-20261224t135842z.json"}
---

# Issue #480 · Remote EndpointWriter stopped not close *grpc.ClientConn

## Observation

The report said stopping the remote endpoint writer closed its stream but left the underlying gRPC client connection open. Closed on 2021-05-02. Related PR #481 merged.

- Status: closed
- State reason: completed
- Created at: 2021-05-02T10:31:44Z
- Updated at: 2021-05-02T12:03:02Z
- Closed at: 2021-05-02T12:03:02Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#481](https://github.com/asynkron/protoactor-go/pull/481): timeline cross reference, pr description

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/480)
- [Structured observation](github-issue-480.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/480
- Snapshot observed at: 2026-12-24T13:58:42Z
