---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-481"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #481 merged · Closing gRPC connections on shutdown"
summary: "The PR to close the gRPC connection when the endpoint writer stops merged into dev on May 2, 2021. GitHub linked the PR to issue #480."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/481"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/481"
evidence_links:
  - {label: "PR #481 · Close the gRPC connection when the endpoint writer stops", url: "https://github.com/asynkron/protoactor-go/pull/481"}
  - {label: "GitHub PR #481 · 2021 · record 481", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2021-20261224t135842z.json"}
---

# PR #481 merged · Closing gRPC connections on shutdown

## Observation

The PR to close the gRPC connection when the endpoint writer stops merged into dev on May 2, 2021. GitHub linked the PR to issue #480.

- Status: merged
- Created at: 2021-05-02T10:36:28Z
- Updated at: 2021-05-02T12:08:40Z
- Closed at: 2021-05-02T12:03:02Z
- Merged at: 2021-05-02T12:03:02Z
- Base branch: dev
- Changed files: 1
- Observed at: 2026-12-24T13:58:42Z
- Related issue [#480](https://github.com/asynkron/protoactor-go/issues/480)

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/481)
- [Structured observation](github-pr-481.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/481
- Snapshot observed at: 2026-12-24T13:58:42Z
