---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-374"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #374 · Cluster: consul provider writes to service-meta but reads from node-meta"
summary: "The report said the Consul provider wrote member status to service metadata but read node metadata, passing an empty value to the serializer. Closed on 2020-02-21. Related PR #375 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/374"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/374"
evidence_links:
  - {label: "Issue #374 · Cluster: consul provider writes to service-meta but reads from node-meta", url: "https://github.com/asynkron/protoactor-go/issues/374"}
  - {label: "GitHub Issue #374 · 2020 · record 374", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2020-20261224t135842z.json"}
---

# Issue #374 · Cluster: consul provider writes to service-meta but reads from node-meta

## Observation

The report said the Consul provider wrote member status to service metadata but read node metadata, passing an empty value to the serializer. Closed on 2020-02-21. Related PR #375 merged.

- Status: closed
- State reason: completed
- Created at: 2020-02-20T16:22:40Z
- Updated at: 2020-02-21T10:20:59Z
- Closed at: 2020-02-21T10:20:59Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#375](https://github.com/asynkron/protoactor-go/pull/375): referenced merge commit, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/374)
- [Structured observation](github-issue-374.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/374
- Snapshot observed at: 2026-12-24T13:58:42Z
