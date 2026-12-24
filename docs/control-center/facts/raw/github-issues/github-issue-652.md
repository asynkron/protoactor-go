---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-652"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #652 · K8s Provider uses a context deadline with 0 second timeout"
summary: "The report described repeated Kubernetes member registration failures when the provider used a zero-second timeout to fetch pod information. Closed on 2023-11-18. Related PR #671 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/652"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/652"
evidence_links:
  - {label: "Issue #652 · K8s Provider uses a context deadline with 0 second timeout", url: "https://github.com/asynkron/protoactor-go/issues/652"}
  - {label: "GitHub Issue #652 · 2022 · record 652", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #652 · K8s Provider uses a context deadline with 0 second timeout

## Observation

The report described repeated Kubernetes member registration failures when the provider used a zero-second timeout to fetch pod information. Closed on 2023-11-18. Related PR #671 merged.

- Status: closed
- State reason: completed
- Created at: 2022-04-21T11:54:42Z
- Updated at: 2023-11-18T14:32:51Z
- Closed at: 2023-11-18T14:32:51Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#671](https://github.com/asynkron/protoactor-go/pull/671): referenced merge commit, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/652)
- [Structured observation](github-issue-652.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/652
- Snapshot observed at: 2026-12-24T13:58:42Z
