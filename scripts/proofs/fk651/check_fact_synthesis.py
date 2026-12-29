"""Recompute the saved architecture comparison without executing project code."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-architecture-growth-freshness-comparison"
PARENTS = ["architecture-20261228t195807z", "architecture-20261229t164345z"]
# Publication objects were inspected against task base 9e5fea9123401f6959ccb49d1b5f6fb7fa101bdb.
# These identify saved inputs, never measured code or a deployed process.
PROVENANCE = [
    {
        "fact_id": PARENTS[0],
        "publication_commit": "3a04048c49cc1331ee023e8676e399c8ce07d67b",
        "raw_blob": "b90fc882a7b2622fc45553082a36d882b2213de7",
        "receipt_blob": "a73c11cee51c920c1c61883b4bd6875038fea155",
    },
    {
        "fact_id": PARENTS[1],
        "publication_commit": "279ab4be8c9ea847a6976febb2706af05193ea68",
        "raw_blob": "77b90330d24065490cd5ec992465881ceed6d48d",
        "receipt_blob": "22df07ea3c860a470cae3b95aa4227cab979db7e",
    },
]
CONTEXT = [
    BASE + "facts/synthesized/level-1-architecture-file-growth-composition.json",
    BASE + "facts/synthesized/level-2-tooling-measurement-reconciliation.json",
]


def require(condition, message):
    """Reject unsupported source-state claims."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve a regular input confined to the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Read JSON as data without importing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(fact):
    """Check resolving, unique, labeled evidence paths."""
    paths = []
    for entry in fact["evidence"]:
        contained(entry["path"])
        require(bool(entry["label"].strip()), "nonempty evidence label")
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations")
    return paths


def differences(before, after):
    """Recompute all metrics, including unchanged indicators."""
    require(set(before) == set(after), "same metric keys")
    return {key: {"before": value, "after": after[key], "delta": after[key] - value} for key, value in before.items()}


def observation(identity, receipt, rows):
    """Retain measurement identities separately from publication provenance."""
    data = receipt["data"]
    groups = data["edge_groups"]
    return {
        "fact_id": identity,
        "receipt": BASE + "evidence/architecture/" + identity + ".json",
        "observed_at": receipt["observed_at"],
        "query": receipt["query"],
        "limitations": receipt["limitations"],
        "snapshot": data["snapshot"],
        "map": data["map"],
        "sources": data["sources"],
        "coverage": {key: data[key] for key in ("state", "total", "traversal_complete", "page_complete", "root_partial", "truncated", "warning_count")},
        "root_metrics": data["root_metrics"],
        "root_score": data["root_score"],
        "ranked_focus": [rows[path] for path in ("actor", "scripts", "examples")],
        "edge_groups": groups,
        "edge_counts": {
            "returned": sum(group["edges"] for group in groups),
            "static": sum(group["edges"] for group in groups if group["has_static"]),
            "observed": sum(group["edges"] for group in groups if group["has_observation"]),
        },
    }


def main():
    """Validate hierarchy, citations, provenance and independently computed claims."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["schema_version"] == "fact.v2" and fact["id"] == IDENTITY, "fact identity/schema")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison" and fact["level"] == 1, "level-1 comparison")
    require(fact["derived_from"] == PARENTS, "exactly two named distinct direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)

    # Resolve the three lineage IDs across both saved JSON and legacy Markdown.
    # Direct parents are level-0 leaves, so they cannot introduce a cycle.
    counts = {identity: 0 for identity in [IDENTITY] + PARENTS}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        item = read(path.relative_to(ROOT).as_posix())
        if item.get("id") in counts:
            counts[item["id"]] += 1
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = contained(path.relative_to(ROOT).as_posix()).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                if identity in counts:
                    counts[identity] += 1
    require(all(count == 1 for count in counts.values()), "unique resolving lineage IDs")

    expected_paths = list(CONTEXT)
    receipts = []
    ranked = []
    observations = []
    for identity in PARENTS:
        raw_path = BASE + "facts/raw/architecture/" + identity + ".json"
        receipt_path = BASE + "evidence/architecture/" + identity + ".json"
        raw = read(raw_path)
        receipt = read(receipt_path)
        require(raw["schema_version"] == "fact.v2" and raw["id"] == identity, "direct input identity/schema")
        require(raw["level"] == fact["level"] - 1 and not raw.get("derived_from"), "exactly one promotion from leaves")
        require(raw["state"] == "observed" and raw["kind"] == "observation" and raw["source_type"] == "architecture", "observed architecture parent")
        require(citations(raw) == [receipt_path], "original receipt linkage")
        require(receipt["schema_version"] == "architecture.v1" and receipt["source"] == "architecture", "receipt schema/source")
        data = receipt["data"]
        rows = {row["path"]: row for row in data["ranked"]}
        require(len(rows) == len(data["ranked"]) == data["total"] == 24, "24 unique retained ranked paths")
        current = observation(identity, receipt, rows)
        require(raw["observation"] == {
            "observed_at": receipt["observed_at"],
            "revision": data["snapshot"]["code_revision"],
            "score": data["root_score"],
            "cycle_pressure": data["root_metrics"]["cycle_pressure"],
            "internal_dependencies": data["root_metrics"]["internal_dependencies"],
            "model_relations": data["root_metrics"]["model_relations"],
            "production_files": data["root_metrics"]["production_files"],
            "returned_edges": current["edge_counts"]["returned"],
            "static_edges": current["edge_counts"]["static"],
            "observed_edges": current["edge_counts"]["observed"],
        }, "raw observation agrees with original receipt")
        expected_paths.extend([raw_path, receipt_path])
        receipts.append(receipt)
        ranked.append(rows)
        observations.append(current)
    require(set(citations(fact)) == set(expected_paths), "direct inputs, receipts and novelty context")
    require(fact["input_provenance"] == PROVENANCE, "inspected publication identities")

    before, after = ranked
    require(set(before) == set(after), "same ranked population")
    paths = sorted(before)
    changed = [path for path in paths if before[path]["metrics"] != after[path]["metrics"]]
    root_before = dict(receipts[0]["data"]["root_metrics"], score=receipts[0]["data"]["root_score"])
    root_after = dict(receipts[1]["data"]["root_metrics"], score=receipts[1]["data"]["root_score"])
    expected = {
        "observations": observations,
        "root": differences(root_before, root_after),
        "ranked": {
            "paths": paths,
            "metric_changes": [{"path": path, "metrics": differences(before[path]["metrics"], after[path]["metrics"])} for path in changed],
            "unchanged_metric_paths": [path for path in paths if path not in changed],
            "score_changed_paths": [path for path in paths if before[path]["score"] != after[path]["score"]],
            "state_changed_paths": [path for path in paths if before[path]["state"] != after[path]["state"]],
            "partial_changed_paths": [path for path in paths if before[path]["partial"] != after[path]["partial"]],
            "evidence_changed_paths": [path for path in paths if before[path].get("evidence") != after[path].get("evidence")],
        },
    }
    require(fact["comparison"] == expected, "all structured provenance, arithmetic and freshness claims match receipts")
    require(changed == ["actor", "scripts"], "reported metric-change scope")
    require(root_before["production_files"] == 505 and root_after["production_files"] == 517, "reported root files")
    require(root_before["internal_dependencies"] == 233 and root_after["internal_dependencies"] == 234, "reported root dependencies")
    require(root_before["model_relations"] == 439 and root_after["model_relations"] == 440, "reported root relations")
    require(root_before["score"] == root_after["score"] == 93, "stable contrary root score")
    require(before["actor"]["score"] == after["actor"]["score"] == 97, "stable contrary actor score")
    require(len(expected["ranked"]["state_changed_paths"]) == len(expected["ranked"]["partial_changed_paths"]) == 12, "freshness changes distinct from metric changes")
    require(all(row["partial"] for row in after.values()), "all later ranked entries partial")
    earlier, later = observations
    require(earlier["map"]["state"] == "ok" and later["map"]["state"] == "stale", "freshness boundary")
    require(later["snapshot"]["code_revision"] == later["map"]["revision"] == "fe87b81e3cf710c63c151dc52ff8bbf87da1ebdb", "later measured identity")
    require(later["map"]["current_revision"] == "deba7460a71550de204962c3a5e1c70cf4a98388", "later current identity separate")
    require(earlier["snapshot"]["mapping_revision"] != later["snapshot"]["mapping_revision"], "different mapping identities")
    require(earlier["snapshot"]["spec_revision"] == later["snapshot"]["spec_revision"] and earlier["query"] == later["query"], "unchanged spec and query")
    require(later["coverage"]["state"] == "incomplete" and later["coverage"]["root_partial"] and not later["coverage"]["traversal_complete"], "incomplete later coverage")
    for item in observations:
        require(not item["coverage"]["page_complete"], "incomplete relation pages")
        require(item["edge_counts"] == {"returned": 50, "static": 50, "observed": 0}, "static-only returned support")
    # Novelty context must concern the older interval, not silently duplicate this one.
    previous = read(CONTEXT[0])
    require(previous["derived_from"] == ["architecture-20261227t231717z", PARENTS[0]], "preceding interval context")
    require(read(CONTEXT[1])["derived_from"] == ["level-1-git-activity-composition", previous["id"]], "tooling reconciliation context")
    print("PASS: fk651-architecture-comparison-lineage-accounting; unique adjacent lineage; resolving citations; receipt provenance; 24 paths, actor/scripts metrics, 12 freshness changes; stable scores and incomplete static-only pages")


if __name__ == "__main__":
    main()
