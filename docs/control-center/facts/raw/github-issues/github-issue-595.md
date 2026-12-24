---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-595"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #595 · The dependency 'go.opentelemetry.io/otel/metric/number' is broken"
summary: "The report described a go mod tidy failure on the dev branch when OpenTelemetry metric v0.28.0 lacked the number and sdkapi packages required by the Prometheus exporter. Closed on 2022-04-03."
dedupe_key: "asynkron/protoactor-go/github-issues/595"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/595"
evidence_links:
  - {label: "Issue #595 · The dependency 'go.opentelemetry.io/otel/metric/number' is broken", url: "https://github.com/asynkron/protoactor-go/issues/595"}
  - {label: "GitHub Issue #595 · 2022 · record 595", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #595 · The dependency 'go.opentelemetry.io/otel/metric/number' is broken

## Observation

The report described a go mod tidy failure on the dev branch when OpenTelemetry metric v0.28.0 lacked the number and sdkapi packages required by the Prometheus exporter. Closed on 2022-04-03.

- Status: closed
- State reason: completed
- Created at: 2022-03-31T08:42:23Z
- Updated at: 2022-04-03T05:04:07Z
- Closed at: 2022-04-03T05:04:07Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/595)
- [Structured observation](github-issue-595.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/595
- Snapshot observed at: 2026-12-24T13:58:42Z
