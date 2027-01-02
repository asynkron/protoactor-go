"""Validate saved lineage, citations and arithmetic; novelty needs human review."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
FACT_ID = "level-1-usage-route-composition"
PARENTS = ("usage-20261226t063154z", "usage-20261227t030752z")


def read(relative):
    path = (ROOT / relative).resolve()
    assert ROOT in path.parents and path.is_file(), f"Unresolved citation: {relative}"
    return json.loads(path.read_text(encoding="utf-8"))


def main():
    fact = read(f"docs/control-center/facts/synthesized/{FACT_ID}.json")
    assert fact["id"] == FACT_ID and fact["schema_version"] == "fact.v2"
    assert fact["level"] == 1 and fact["state"] == "synthesized"
    assert fact["kind"] == "comparison"
    assert fact["derived_from"] == list(PARENTS), "Direct parents changed"
    citations = [item["path"] for item in fact["evidence"]]
    assert len(citations) == len(set(citations)), "Duplicate citations"
    for citation in citations:
        read(citation)

    expected = []
    for parent_id in PARENTS:
        raw_path = f"docs/control-center/facts/raw/usage/{parent_id}.json"
        receipt_path = f"docs/control-center/evidence/usage/{parent_id}.json"
        assert raw_path in citations and receipt_path in citations
        parent = read(raw_path)
        receipt = read(receipt_path)
        assert parent["id"] == parent_id and parent["schema_version"] == "fact.v2"
        assert parent["level"] == fact["level"] - 1 and not parent.get("derived_from")
        assert parent["state"] == "observed" and parent["source_type"] == "usage"
        assert receipt_path in [item["path"] for item in parent["evidence"]]
        assert receipt["schema_version"] == "usage.v1" and receipt["source"] == "usage"
        data = receipt["data"]
        routes = data["routes"]
        assert data["omitted"] == 0 and data["endpoints"] == len(routes)
        assert all(type(row["requests"]) is int and row["requests"] >= 0 for row in routes)
        total = sum(row["requests"] for row in routes)
        assert total == data["total"]
        groups = {}
        for row in routes:
            group = row["group"]
            groups[group] = groups.get(group, 0) + row["requests"]
        detail = [row for row in routes if row["route"] == "GET /api/tasks/{issue_ref}"]
        assert len(detail) == 1 and detail[0]["group"] == "task and execution APIs"
        detail_count = detail[0]["requests"]
        reliability = data["reliability"]
        assert reliability["coverage"] == "partial"
        assert reliability["sampling_state"] == "unknown"
        assert reliability["truncated"] is True and reliability["state"] == "non_comparable"
        assert receipt["observed_at"] == receipt["query"]["requested_to"]
        assert parent["observation"] == {
            "observed_at": receipt["observed_at"],
            "requests": total,
            "retained_errors": reliability["error_count"],
            "retained_measured": reliability["measured_count"],
            "routes": len(routes),
            "visible_groups": groups,
        }, "Raw observation disagrees with original receipt"
        expected.append({
            "fact_id": parent_id,
            "receipt": receipt_path,
            "observed_at": receipt["observed_at"],
            "query": receipt["query"],
            "limitations": receipt["limitations"],
            "requests": total,
            "task_detail_requests": detail_count,
            "remaining_requests": total - detail_count,
            "groups": groups,
            "reliability": reliability,
        })

    earlier, later = expected
    assert earlier["query"]["requested_from"] < earlier["query"]["requested_to"]
    assert earlier["query"]["requested_to"] < later["query"]["requested_from"]
    assert later["query"]["requested_from"] < later["query"]["requested_to"]
    assert "docs/control-center/facts/synthesized/level-1-api-usage-inference-limits.json" in citations
    comparison = {
        "observations": expected,
        "request_decrease": earlier["requests"] - later["requests"],
        "task_detail_decrease": earlier["task_detail_requests"] - later["task_detail_requests"],
        "remaining_decrease": earlier["remaining_requests"] - later["remaining_requests"],
        "canvas_increase": later["groups"]["canvas operations"] - earlier["groups"]["canvas operations"],
        "background_context_check_increase": later["groups"].get("background context checks", 0) - earlier["groups"].get("background context checks", 0),
    }
    assert comparison["request_decrease"] == comparison["task_detail_decrease"] + comparison["remaining_decrease"]
    assert comparison["task_detail_decrease"] > comparison["remaining_decrease"] > 0
    assert comparison["canvas_increase"] > 0
    assert fact["comparison"] == comparison, "Published comparison differs from receipt arithmetic"
    print("PASS: fk846 direct parents, adjacent levels, citations, receipt agreement and comparison arithmetic")


if __name__ == "__main__":
    main()
