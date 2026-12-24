---
schema_version: "fact.v1"
id: "fact:synthesized:github-history-issue-closure-lineage"
source_type: "synthesized_fact"
provider_id: "control-center/synthesized"
kind: "github_history_summary"
title: "GitHub issue references and closing commits"
summary: "The snapshot records explicit pull-request references for 48 issues. Four issue closure events point to commits that GitHub associates with merged pull requests."
dedupe_key: "asynkron/protoactor-go/github-history/20261224t135842z/github-history-issue-closure-lineage"
state: "synthesized"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-history/20261224t135842z/github-history-issue-closure-lineage"
evidence_links:
  - {label: "GitHub history index", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fgithub-history.md"}
  - {label: "Issue #453", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-issues%2Fgithub-issue-453.md"}
  - {label: "PR #506", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-pull-requests%2Fgithub-pr-506.md"}
  - {label: "Issue #654", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-issues%2Fgithub-issue-654.md"}
  - {label: "PR #671", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-pull-requests%2Fgithub-pr-671.md"}
  - {label: "Issue #829", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-issues%2Fgithub-issue-829.md"}
  - {label: "PR #830", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-pull-requests%2Fgithub-pr-830.md"}
  - {label: "Issue #1275", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-issues%2Fgithub-issue-1275.md"}
  - {label: "PR #1276", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-pull-requests%2Fgithub-pr-1276.md"}
---

# GitHub issue references and closing commits

## Observation

The snapshot records explicit pull-request references for 48 issues. Four issue closure events point to commits that GitHub associates with merged pull requests.

The recorded closing-commit pairs are issue #453 and PR #506, issue #654 and PR #671, issue #829 and PR #830, and issue #1275 and PR #1276. Other references establish a relationship only.

## Evidence

- [GitHub history index](/api/docs/content?path=docs%2Fcontrol-center%2Fgithub-history.md)
- [Issue #453](/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-issues%2Fgithub-issue-453.md)
- [PR #506](/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-pull-requests%2Fgithub-pr-506.md)
- [Issue #654](/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-issues%2Fgithub-issue-654.md)
- [PR #671](/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-pull-requests%2Fgithub-pr-671.md)
- [Issue #829](/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-issues%2Fgithub-issue-829.md)
- [PR #830](/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-pull-requests%2Fgithub-pr-830.md)
- [Issue #1275](/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-issues%2Fgithub-issue-1275.md)
- [PR #1276](/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-pull-requests%2Fgithub-pr-1276.md)

## Source Lineage

- Snapshot: asynkron/protoactor-go/github-history/20261224t135842z/github-history-issue-closure-lineage
