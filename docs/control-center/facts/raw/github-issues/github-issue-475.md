---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-475"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #475 · Undefined types prevented the etcd client from compiling"
summary: "A user reported that go get failed because the etcd client’s resolver and load balancer referenced option types the compiler could not find. Closed on 2022-04-14. Related PR #494 closed without merging. Related PR #668 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/475"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/475"
evidence_links:
  - {label: "Issue #475 · Missing etcd resolver and balancer types", url: "https://github.com/asynkron/protoactor-go/issues/475"}
  - {label: "GitHub Issue #475 · 2021 · record 475", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2021-20261224t135842z.json"}
---

# Issue #475 · Undefined types prevented the etcd client from compiling

## Observation

A user reported that go get failed because the etcd client’s resolver and load balancer referenced option types the compiler could not find. Closed on 2022-04-14. Related PR #494 closed without merging. Related PR #668 merged.

- Status: closed
- State reason: completed
- Created at: 2021-04-25T11:41:31Z
- Updated at: 2022-05-07T03:12:25Z
- Closed at: 2022-04-14T08:36:21Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#494](https://github.com/asynkron/protoactor-go/pull/494): timeline cross reference
- PR [#668](https://github.com/asynkron/protoactor-go/pull/668): timeline cross reference, pr description

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/475)
- [Structured observation](github-issue-475.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/475
- Snapshot observed at: 2026-12-24T13:58:42Z
