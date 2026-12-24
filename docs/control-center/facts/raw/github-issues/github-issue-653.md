---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-653"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #653 · K8S Provider is trying to do an invalid patch operation"
summary: "The report described a failed Kubernetes pod label update when the provider sent a single JSON Patch object instead of an array of operations. Closed on 2023-11-18. Related PR #671 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/653"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/653"
evidence_links:
  - {label: "Issue #653 · K8S Provider is trying to do an invalid patch operation", url: "https://github.com/asynkron/protoactor-go/issues/653"}
  - {label: "GitHub Issue #653 · 2022 · record 653", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #653 · K8S Provider is trying to do an invalid patch operation

## Observation

The report described a failed Kubernetes pod label update when the provider sent a single JSON Patch object instead of an array of operations. Closed on 2023-11-18. Related PR #671 merged.

- Status: closed
- State reason: completed
- Created at: 2022-04-21T13:04:33Z
- Updated at: 2023-11-18T14:47:14Z
- Closed at: 2023-11-18T14:47:14Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#671](https://github.com/asynkron/protoactor-go/pull/671): referenced merge commit, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/653)
- [Structured observation](github-issue-653.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/653
- Snapshot observed at: 2026-12-24T13:58:42Z
