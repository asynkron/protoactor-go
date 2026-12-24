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
level: 1
derived_from: [
  github-issue-374, github-issue-377, github-issue-379, github-issue-396, github-issue-402,
  github-issue-407, github-issue-409, github-issue-413, github-issue-452, github-issue-453,
  github-issue-473, github-issue-475, github-issue-477, github-issue-480, github-issue-500,
  github-issue-519, github-issue-522, github-issue-546, github-issue-599, github-issue-639,
  github-issue-648, github-issue-652, github-issue-653, github-issue-654, github-issue-681,
  github-issue-699, github-issue-701, github-issue-703, github-issue-755, github-issue-758,
  github-issue-808, github-issue-826, github-issue-829, github-issue-851, github-issue-977,
  github-issue-980, github-issue-994, github-issue-1012, github-issue-1108, github-issue-1131,
  github-issue-1133, github-issue-1139, github-issue-1142, github-issue-1145, github-issue-1275,
  github-issue-1277, github-issue-1279, github-issue-1327, github-pr-375, github-pr-378,
  github-pr-380, github-pr-412, github-pr-418, github-pr-421, github-pr-423,
  github-pr-424, github-pr-435, github-pr-454, github-pr-474, github-pr-481,
  github-pr-494, github-pr-504, github-pr-506, github-pr-520, github-pr-521,
  github-pr-523, github-pr-529, github-pr-550, github-pr-655, github-pr-668,
  github-pr-671, github-pr-682, github-pr-700, github-pr-704, github-pr-759,
  github-pr-775, github-pr-783, github-pr-809, github-pr-830, github-pr-852,
  github-pr-983, github-pr-993, github-pr-1038, github-pr-1130, github-pr-1140,
  github-pr-1258, github-pr-1276, github-pr-1278, github-pr-1280, github-pr-1354,
  github-pr-1355, github-pr-1356, github-pr-1357, github-pr-1389, github-pr-1405]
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
