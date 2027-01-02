"""Validate the saved January architecture comparison without executing code."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
FACTS = "docs/control-center/facts"
FACT_ID = "level-1-architecture-fresh-file-growth"
PARENTS = ["architecture-20270101t122301z", "architecture-20270102t085819z"]


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(path):
    target = (ROOT / path).resolve()
    require(target.is_relative_to(ROOT) and target.is_file(), f"Unresolved citation: {path}")
    return json.loads(target.read_text(encoding="utf-8"))


def delta(before, after):
    require(before.keys() == after.keys(), "Metric populations differ")
    return {key: {"before": value, "after": after[key], "delta": after[key] - value} for key, value in before.items()}


def main():
    fact = read(f"{FACTS}/synthesized/{FACT_ID}.json")
    require(fact["id"] == FACT_ID and fact["schema_version"] == "fact.v2", "Synthesis identity mismatch")
    require(fact["kind"] == "comparison" and fact["state"] == "synthesized", "Synthesis kind/state mismatch")
    require(fact["component"] == "Architecture" and fact["level"] == 1, "Synthesis scope mismatch")
    require(fact["derived_from"] == PARENTS, "Expected the two exact January level-0 parents")
    citations = [item["path"] for item in fact["evidence"]]
    require(len(citations) == len(set(citations)), "Duplicate citations")
    for path in citations:
        read(path)

    observations = []
    receipts = []
    ranked = []
    for parent_id in PARENTS:
        raw_path = f"{FACTS}/raw/architecture/{parent_id}.json"
        receipt_path = f"docs/control-center/evidence/architecture/{parent_id}.json"
        require(raw_path in citations and receipt_path in citations, "Missing original citation")
        raw = read(raw_path)
        receipt = read(receipt_path)
        require(raw["id"] == parent_id and raw["schema_version"] == "fact.v2", "Raw identity mismatch")
        require(raw["level"] == fact["level"] - 1 and raw["state"] == "observed", "Lineage is not adjacent")
        require(raw["source_type"] == "architecture" and raw["component"] == "Architecture", "Raw source mismatch")
        require([item["path"] for item in raw["evidence"]] == [receipt_path], "Raw-to-receipt citation mismatch")
        require(receipt["schema_version"] == "architecture.v1" and receipt["source"] == "architecture", "Receipt source mismatch")
        data = receipt["data"]
        groups = data["edge_groups"]
        counts = {
            "returned": sum(item["edges"] for item in groups),
            "static": sum(item["edges"] for item in groups if item["has_static"]),
            "observed": sum(item["edges"] for item in groups if item["has_observation"]),
        }
        expected_raw = {
            "cycle_pressure": data["root_metrics"]["cycle_pressure"],
            "internal_dependencies": data["root_metrics"]["internal_dependencies"],
            "model_relations": data["root_metrics"]["model_relations"],
            "observed_at": receipt["observed_at"],
            "observed_edges": counts["observed"],
            "production_files": data["root_metrics"]["production_files"],
            "returned_edges": counts["returned"],
            "revision": data["snapshot"]["code_revision"],
            "score": data["root_score"],
            "static_edges": counts["static"],
        }
        require(raw["observation"] == expected_raw, "Raw observation differs from its receipt")
        source_map = data["map"]
        require(source_map["source"] == "CodeGraph repository structure", "Map source mismatch")
        revision = data["snapshot"]["code_revision"]
        require(source_map["revision"] == source_map["current_revision"] == revision, "Map is not source-aligned")
        require(source_map["state"] == "ok" and data["state"] == "ok", "Source is not fresh at collection")
        require(len(data["sources"]) == 1, "Unexpected score source population")
        score_source = data["sources"][0]
        require(score_source["source"] == "Architectural score" and score_source["state"] == "ok", "Score source mismatch")
        require(score_source["revision"] == score_source["current_revision"] == revision, "Score source is not aligned")
        require(score_source["generated_at"] == source_map["generated_at"] == data["snapshot"]["generated_at"], "Generation identity mismatch")
        require(data["root_partial"] is False and data["traversal_complete"] is True, "Root/traversal completeness changed")
        require(data["truncated"] is False and data["warning_count"] == 0, "Ranking is incomplete")
        require(data["page_complete"] is False and counts == {"returned": 50, "static": 50, "observed": 0}, "Relation-page limits changed")
        entries = {item["path"]: item for item in data["ranked"]}
        require(len(entries) == len(data["ranked"]) == data["total"] == 24, "Ranked population mismatch")
        scripts = entries["scripts"]
        require(scripts["state"] == "unavailable" and scripts["partial"] is True, "Scripts availability changed")
        require(scripts["score"] is None and scripts["evidence"] == "no_internal_dependencies", "Scripts scoring changed")
        observations.append({
            "fact_id": parent_id,
            "receipt": receipt_path,
            "observed_at": receipt["observed_at"],
            "query": receipt["query"],
            "limitations": receipt["limitations"],
            "map": source_map,
            "sources": data["sources"],
            "snapshot": data["snapshot"],
            "completeness": {key: data[key] for key in ("state", "root_partial", "total", "traversal_complete", "truncated", "warning_count", "page_complete")},
            "scripts": scripts,
            "edge_counts": counts,
        })
        receipts.append(data)
        ranked.append(entries)

    before, after = receipts
    require(ranked[0].keys() == ranked[1].keys(), "Ranked membership changed")
    changed = sorted(path for path in ranked[0] if ranked[0][path] != ranked[1][path])
    unchanged = sorted(path for path in ranked[0] if ranked[0][path] == ranked[1][path])
    require(changed == ["scripts"] and len(unchanged) == 23, "Not a scripts-only ranked change")
    root = delta(before["root_metrics"], after["root_metrics"])
    root["score"] = delta({"score": before["root_score"]}, {"score": after["root_score"]})["score"]
    scripts = delta(ranked[0]["scripts"]["metrics"], ranked[1]["scripts"]["metrics"])
    require(root["production_files"] == {"before": 553, "after": 565, "delta": 12}, "Root file claim changed")
    require(scripts["production_files"] == {"before": 65, "after": 77, "delta": 12}, "Scripts file claim changed")
    require(all(item["delta"] == 0 for key, item in root.items() if key != "production_files"), "Root coupling changed")
    require(before["root_score"] == 93 and before["root_metrics"]["internal_dependencies"] == 239 and before["root_metrics"]["model_relations"] == 449, "Root aggregate claim changed")
    require(before["map"]["revision"] != after["map"]["revision"], "Code identity did not change")
    require(before["snapshot"]["mapping_revision"] != after["snapshot"]["mapping_revision"], "Mapping identity did not change")
    require(before["snapshot"]["spec_revision"] == after["snapshot"]["spec_revision"], "Specification identity changed")
    require(observations[0]["query"] == observations[1]["query"], "Collector query changed")
    require(observations[0]["observed_at"] < observations[1]["observed_at"], "Observation order changed")
    expected = {
        "observations": observations,
        "root": root,
        "scripts_metrics": scripts,
        "changed_ranked_paths": changed,
        "unchanged_ranked_paths": unchanged,
    }
    require(fact["comparison"] == expected, "Published comparison differs from independently calculated receipt values")
    for path in (ROOT / FACTS / "synthesized").glob("*.json"):
        other = json.loads(path.read_text(encoding="utf-8"))
        if other["id"] != FACT_ID:
            require(set(other["derived_from"]) != set(PARENTS), "Another synthesis already compares these exact parents")
    print("PASS fk867: 2 adjacent raw parents and receipts; fresh aligned sources; root/scripts +12; 23 identical ranked entries; incomplete 50-edge pages retained")


if __name__ == "__main__":
    main()
