# Feature inventory

This is a deliberately bounded inventory, initially covering only Kubernetes
provider namespace resolution from merged change `bd223170`. It is not a list
of every Proto.Actor capability.

The owning feature document is [Kubernetes namespace resolution](kubernetes-namespace.md).
Its stable feature identity is `F1`, with story `F1-US1` in the
[story inventory](user-stories/README.md).

## Manifest structure

The native `faktorial_workspace_validate_features({})` operation validates these
three files together. Its schema versions are:

| File | Schema |
| --- | --- |
| `features.json` | `docs.features.v2` |
| `user-stories/features.json` | `docs.feature-user-stories.v2` |
| `backend-entry-points.json` | `docs.feature-entry-points.v1` |

The shared inventory has `schema_version`, `generated_from` (this README),
and `features`. Each feature records `name`, `description`, `document`,
`reviewed_against_source` (YYYY-MM-DD), `route_scope`, `routes`,
`code_paths` (objects with `path` and `description`), `slice_refs`, and
`entry_point_refs`.

The backend manifest has `schema_version`, `slices`, and `entry_points`.
A slice declares its `id`, repository-relative `root`, and `module`: an
existing source file within that root. An entry point declares `id`,
`protocol`, `method`, `path`, `profiles`, `owner`, and `source`.
This library slice uses protocol `go`, a slice owner (`kind: slice` and
the slice `id`), and a source `path` plus `symbol`. These are Go APIs,
so the shared feature has no HTTP routes.

All paths must stay within the repository and refer to existing files or
directories as required by the native schema. Entry point and slice references
must resolve in the backend manifest; story features join this inventory through
their exact `document` path. Empty reference arrays are supported.

## Maintenance and identities

No prior feature manifests or published identities were found in the tracked
checkout or available Git history when this foundation was created. `F1` and
`F1-US1` are newly authored identities, not recovered historical assignments.
Keep published IDs stable when renaming prose, moving documentation, or changing
implementation. Never renumber to close gaps, reuse a removed ID, or resurrect a
removed record. Consult Git history before allocating the next unused positive
feature/story number. Preserve backend entry point and slice IDs while their
public API and owner remain the same.

No maintained feature generator was found. Edit only affected records and their
documents, and validate all three manifests with the native operation. That
operation checks metadata, paths, joins, and ownership; it does not prove that
symbols exist, behavior is correct, tests executed, or IDs were never reused.
Review the owning source and classify test references separately. Native quality
execution and acceptance validation belong to Faktorial's verifier.
