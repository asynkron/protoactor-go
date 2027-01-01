---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1275"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1275 · QuickDup failed on dev because the workflow used an unsupported flag"
summary: "The workflow passed --exclude to a version of QuickDup that did not support that flag. The issue reported that the automated check failed on the dev branch. Closed on 2026-01-16. GitHub linked the closing commit to merged PR #1276."
dedupe_key: "asynkron/protoactor-go/github-issues/1275"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1275"
evidence_links:
  - {label: "Issue #1275 · CI: QuickDup workflow fails on dev (unsupported --exclude flag)", url: "https://github.com/asynkron/protoactor-go/issues/1275"}
  - {label: "GitHub Issue #1275 · 2026 · record 1275", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2026-20261224t135842z.json"}
---

# Issue #1275 · QuickDup failed on dev because the workflow used an unsupported flag

## Observation

The workflow passed --exclude to a version of QuickDup that did not support that flag. The issue reported that the automated check failed on the dev branch. Closed on 2026-01-16. GitHub linked the closing commit to merged PR #1276.

- Status: closed
- State reason: completed
- Created at: 2026-01-16T14:54:10Z
- Updated at: 2026-01-16T15:06:23Z
- Closed at: 2026-01-16T15:06:23Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#1276](https://github.com/asynkron/protoactor-go/pull/1276): timeline cross reference, closing commit

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1275)
- [Structured observation](github-issue-1275.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2026-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1275
- Snapshot observed at: 2026-12-24T13:58:42Z
