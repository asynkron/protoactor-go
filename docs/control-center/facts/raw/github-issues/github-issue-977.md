---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-977"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #977 · The grain generator stopped early when both messages used Empty"
summary: "A user reported incomplete code for a remote call that used google.protobuf.Empty for both its request and reply. They suggested switching the generator to protogen. Closed on 2023-12-16. Related PR #983 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/977"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/977"
evidence_links:
  - {label: "Issue #977 · protoc-gen-gograinv2 cannot recognize google.protobuf.Empty", url: "https://github.com/asynkron/protoactor-go/issues/977"}
  - {label: "GitHub Issue #977 · 2023 · record 977", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2023-20261224t135842z.json"}
---

# Issue #977 · The grain generator stopped early when both messages used Empty

## Observation

A user reported incomplete code for a remote call that used google.protobuf.Empty for both its request and reply. They suggested switching the generator to protogen. Closed on 2023-12-16. Related PR #983 merged.

- Status: closed
- State reason: completed
- Created at: 2023-11-29T06:55:45Z
- Updated at: 2023-12-16T15:45:41Z
- Closed at: 2023-12-16T15:45:41Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#983](https://github.com/asynkron/protoactor-go/pull/983): timeline cross reference, pr description

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/977)
- [Structured observation](github-issue-977.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/977
- Snapshot observed at: 2026-12-24T13:58:42Z
