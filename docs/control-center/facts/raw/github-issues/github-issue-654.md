---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-654"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #654 · The Kubernetes provider canceled pod watches immediately"
summary: "A user reported that the provider stopped watching for pod changes as soon as it started. It also failed to retry after a watch timed out. Closed on 2022-05-26. GitHub linked the closing commit to merged PR #671."
dedupe_key: "asynkron/protoactor-go/github-issues/654"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/654"
evidence_links:
  - {label: "Issue #654 · K8S Provider cancels watches immediately", url: "https://github.com/asynkron/protoactor-go/issues/654"}
  - {label: "GitHub Issue #654 · 2022 · record 654", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #654 · The Kubernetes provider canceled pod watches immediately

## Observation

A user reported that the provider stopped watching for pod changes as soon as it started. It also failed to retry after a watch timed out. Closed on 2022-05-26. GitHub linked the closing commit to merged PR #671.

- Status: closed
- State reason: completed
- Created at: 2022-04-21T13:34:26Z
- Updated at: 2022-05-26T12:16:26Z
- Closed at: 2022-05-26T12:16:26Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#671](https://github.com/asynkron/protoactor-go/pull/671): closing commit, referenced merge commit, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/654)
- [Structured observation](github-issue-654.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/654
- Snapshot observed at: 2026-12-24T13:58:42Z
