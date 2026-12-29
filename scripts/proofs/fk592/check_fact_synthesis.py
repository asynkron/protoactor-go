"""Validate saved architecture file-growth claims without executing repository code."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
IDENTITY = "level-1-architecture-file-growth-composition"
INPUTS = ["architecture-20261227t231717z", "architecture-20261228t195807z"]
CONTEXT = [
    "level-1-architecture-count-comparability",
    "level-1-git-activity-composition",
    "level-2-architecture-retained-actor-growth",
]


def require(condition, message):
    """Reject a claim unsupported by the saved source records."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read(path):
    """Read tracked data as JSON, never as executable code."""
    return json.loads(path.read_text(encoding="utf-8"))


def change(before, after):
    """Keep both endpoints and their arithmetic difference."""
    return {"before": before, "after": after, "delta": after - before}


def main():
    """Check identities, citations, adjacent lineage, provenance and arithmetic."""
    facts = {}
    paths = {}
    identities = []
    for path in FACTS.rglob("*.json"):
        item = read(path)
        identity = item["id"]
        require(identity == path.stem, "filename identity")
        identities.append(identity)
        facts[identity] = item
        paths[identity] = path.relative_to(ROOT).as_posix()
    for path in FACTS.rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            identities.extend(re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE))
    require(len(identities) == len(set(identities)), "unique fact IDs including Markdown")
    require(IDENTITY in facts, "missing file-growth synthesis")
    fact = facts[IDENTITY]
    require(fact["schema_version"] == "fact.v2" and fact["level"] == 1, "fact.v2 level 1")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison", "comparison metadata")
    require(fact["derived_from"] == INPUTS, "exactly two named direct level-0 inputs")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and fact[field].strip(), "missing " + field)
    visited = set()

    def visit(identity, active):
        require(identity in facts and identity not in active, "resolving acyclic lineage")
        if identity in visited:
            return
        item = facts[identity]
        require(item["schema_version"] == "fact.v2", "lineage schema")
        citations = [entry["path"] for entry in item["evidence"]]
        require(len(citations) == len(set(citations)), "unique citations")
        for entry in item["evidence"]:
            target = (ROOT / entry["path"]).resolve()
            require(ROOT in target.parents and target.is_file() and entry["label"].strip(), "contained resolving citation")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct parents")
        require(bool(parents) == (item["level"] > 0), "raw observation boundary")
        for parent in parents:
            require(parent in facts and facts[parent]["level"] == item["level"] - 1, "adjacent-level promotion")
            require(paths[parent] in citations, "cited direct parent")
            visit(parent, active | {identity})
        visited.add(identity)

    visit(IDENTITY, set())
    citations = [entry["path"] for entry in fact["evidence"]]
    require(all(paths[identity] in citations for identity in CONTEXT), "closest novelty context citations")
    snapshots = []
    records = []
    for identity in INPUTS:
        reference = "docs/control-center/evidence/architecture/" + identity + ".json"
        require(reference in citations, "cited original receipt")
        raw = facts[identity]
        require(raw["state"] == "observed" and raw["kind"] == "observation" and raw["source_type"] == "architecture", "observed architecture parent")
        require(reference in [entry["path"] for entry in raw["evidence"]], "raw receipt linkage")
        receipt = read(ROOT / reference)
        require(receipt["schema_version"] == "architecture.v1" and receipt["source"] == "architecture", "original receipt identity")
        data = receipt["data"]
        records.append(data)
        ranked = {row["path"]: row for row in data["ranked"]}
        require(len(ranked) == len(data["ranked"]) == data["total"] == 24, "24 unique ranked paths")
        groups = data["edge_groups"]
        edges = {
            "returned": sum(row["edges"] for row in groups),
            "static": sum(row["edges"] for row in groups if row["has_static"]),
            "observed": sum(row["edges"] for row in groups if row["has_observation"]),
        }
        expected_raw = {
            "observed_at": receipt["observed_at"], "revision": data["snapshot"]["code_revision"],
            "score": data["root_score"], "returned_edges": edges["returned"],
            "static_edges": edges["static"], "observed_edges": edges["observed"],
        }
        for key in ("cycle_pressure", "internal_dependencies", "model_relations", "production_files"):
            expected_raw[key] = data["root_metrics"][key]
        require(raw["observation"] == expected_raw, "raw observation agrees with receipt")
        require(data["map"]["revision"] == data["map"]["current_revision"] == data["snapshot"]["code_revision"] and data["map"]["state"] == "ok", "fresh map at measured revision")
        snapshots.append({
            "fact_id": identity, "receipt": reference, "observed_at": receipt["observed_at"],
            "query": receipt["query"], "limitations": receipt["limitations"],
            "snapshot": data["snapshot"], "map": data["map"], "sources": data["sources"],
            "coverage": {key: data[key] for key in ("state", "total", "traversal_complete", "page_complete", "root_partial", "truncated", "warning_count")},
            "root_metrics": data["root_metrics"], "root_score": data["root_score"],
            "ranked_focus": [ranked[key] for key in ("scripts", "actor", "examples")],
            "edge_groups": groups, "edge_counts": edges,
        })
    before, after = records
    old = {row["path"]: row for row in before["ranked"]}
    new = {row["path"]: row for row in after["ranked"]}
    require(set(old) == set(new), "same ranked population")
    changed = sorted(key for key in old if old[key] != new[key])
    unchanged = sorted(key for key in old if old[key] == new[key])
    require(changed == ["scripts"] and len(unchanged) == 23, "scripts alone changes among ranked entries")
    root = {key: change(value, after["root_metrics"][key]) for key, value in before["root_metrics"].items()}
    root["score"] = change(before["root_score"], after["root_score"])
    scripts = {key: change(value, new["scripts"]["metrics"][key]) for key, value in old["scripts"]["metrics"].items()}
    require(root["production_files"] == {"before": 492, "after": 505, "delta": 13}, "root +13 files")
    require(scripts["production_files"] == {"before": 7, "after": 20, "delta": 13}, "scripts +13 files")
    require(all(row["delta"] == 0 for key, row in root.items() if key != "production_files"), "unchanged root coupling indicators")
    require(before["snapshot"]["spec_revision"] == after["snapshot"]["spec_revision"] and snapshots[0]["query"] == snapshots[1]["query"], "equal spec and query")
    require(before["snapshot"]["code_revision"] != after["snapshot"]["code_revision"] and before["snapshot"]["mapping_revision"] != after["snapshot"]["mapping_revision"], "changed measured code and mapping")
    require([row["snapshot"]["observed_span_count"] for row in snapshots] == [0, 1197], "span population change")
    for row in snapshots:
        require(row["coverage"]["traversal_complete"] is True and row["coverage"]["page_complete"] is False, "distinct completeness boundaries")
        require(row["edge_counts"] == {"returned": 50, "static": 50, "observed": 0}, "returned static-only relation support")
        scripts_row = row["ranked_focus"][0]
        require(scripts_row["partial"] is True and scripts_row["state"] == "unavailable" and scripts_row["score"] is None, "retain scripts unavailable score")
    require(fact["comparison"] == {
        "observations": snapshots, "root": root, "scripts_metrics": scripts,
        "changed_ranked_paths": changed, "unchanged_ranked_paths": unchanged,
    }, "published structured claims independently agree with original receipts")
    print("PASS: fk592-architecture-file-growth-lineage; root/scripts +13 files; 23 unchanged ranked entries; exact provenance, local citations and adjacent acyclic lineage")


if __name__ == "__main__":
    main()
