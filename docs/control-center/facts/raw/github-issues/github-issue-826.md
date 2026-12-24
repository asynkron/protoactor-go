---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-826"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #826 · protoc-gen-gograinv2 fail to generate complete code if reference an imported message"
summary: "The report described how protoc-gen-gograinv2 stopped midway through a method signature when the service used an imported google.protobuf.Empty parameter. Closed on 2023-12-16. Related PR #983 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/826"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/826"
evidence_links:
  - {label: "Issue #826 · protoc-gen-gograinv2 fail to generate complete code if reference an imported message", url: "https://github.com/asynkron/protoactor-go/issues/826"}
  - {label: "GitHub Issue #826 · 2023 · record 826", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2023-20261224t135842z.json"}
---

# Issue #826 · protoc-gen-gograinv2 fail to generate complete code if reference an imported message

## Observation

The report described how protoc-gen-gograinv2 stopped midway through a method signature when the service used an imported google.protobuf.Empty parameter. Closed on 2023-12-16. Related PR #983 merged.

- Status: closed
- State reason: completed
- Created at: 2023-03-09T01:38:57Z
- Updated at: 2023-12-16T15:45:42Z
- Closed at: 2023-12-16T15:45:42Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#983](https://github.com/asynkron/protoactor-go/pull/983): timeline cross reference, pr description

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/826)
- [Structured observation](github-issue-826.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/826
- Snapshot observed at: 2026-12-24T13:58:42Z
