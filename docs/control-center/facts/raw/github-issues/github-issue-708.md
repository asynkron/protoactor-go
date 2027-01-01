---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-708"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #708 · Could a faulty check leave departed nodes eligible for work?"
summary: "A user asked whether MemberList.memberLeave checked for nil the wrong way around, leaving departed members in the lists used to select nodes for each actor kind. Closed on 2023-11-26."
dedupe_key: "asynkron/protoactor-go/github-issues/708"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/708"
evidence_links:
  - {label: "Issue #708 · Member cannot be removed when member leaved", url: "https://github.com/asynkron/protoactor-go/issues/708"}
  - {label: "GitHub Issue #708 · 2022 · record 708", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #708 · Could a faulty check leave departed nodes eligible for work?

## Observation

A user asked whether MemberList.memberLeave checked for nil the wrong way around, leaving departed members in the lists used to select nodes for each actor kind. Closed on 2023-11-26.

- Status: closed
- State reason: completed
- Created at: 2022-08-17T02:27:35Z
- Updated at: 2023-11-26T16:47:43Z
- Closed at: 2023-11-26T16:47:43Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/708)
- [Structured observation](github-issue-708.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/708
- Snapshot observed at: 2026-12-24T13:58:42Z
