---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-519"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #519 · Applications had no public setting for cluster log levels"
summary: "A user reported that the automanaged, Consul, etcd and ZooKeeper providers gave applications no way to set the log level through their public APIs. Closed on 2021-11-18. Related PR #520 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/519"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/519"
evidence_links:
  - {label: "Issue #519 · Configurable log levels in cluster providers", url: "https://github.com/asynkron/protoactor-go/issues/519"}
  - {label: "GitHub Issue #519 · 2021 · record 519", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2021-20261224t135842z.json"}
---

# Issue #519 · Applications had no public setting for cluster log levels

## Observation

A user reported that the automanaged, Consul, etcd and ZooKeeper providers gave applications no way to set the log level through their public APIs. Closed on 2021-11-18. Related PR #520 merged.

- Status: closed
- State reason: completed
- Created at: 2021-11-18T14:49:44Z
- Updated at: 2021-11-18T20:23:51Z
- Closed at: 2021-11-18T20:23:51Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#520](https://github.com/asynkron/protoactor-go/pull/520): timeline cross reference, referenced merge commit, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/519)
- [Structured observation](github-issue-519.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/519
- Snapshot observed at: 2026-12-24T13:58:42Z
