---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-504"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #504 merged · Imported files without services"
summary: "The PR aimed to make both Go grain generators skip imported files that declare no services. It merged into dev on August 15, 2021. GitHub linked the PR to issue #500."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/504"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/504"
evidence_links:
  - {label: "PR #504 · Skip imported files without services in both Go grain generators", url: "https://github.com/asynkron/protoactor-go/pull/504"}
  - {label: "GitHub PR #504 · 2021 · record 504", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2021-20261224t135842z.json"}
---

# PR #504 merged · Imported files without services

## Observation

The PR aimed to make both Go grain generators skip imported files that declare no services. It merged into dev on August 15, 2021. GitHub linked the PR to issue #500.

- Status: merged
- Created at: 2021-08-14T14:00:25Z
- Updated at: 2021-08-15T14:29:21Z
- Closed at: 2021-08-15T14:29:21Z
- Merged at: 2021-08-15T14:29:21Z
- Base branch: dev
- Changed files: 2
- Observed at: 2026-12-24T13:58:42Z
- Related issue [#500](https://github.com/asynkron/protoactor-go/issues/500)

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/504)
- [Structured observation](github-pr-504.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/504
- Snapshot observed at: 2026-12-24T13:58:42Z
